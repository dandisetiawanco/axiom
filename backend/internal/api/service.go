package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/security"
	"axiom.ngoprek.digital/backend/internal/vault"
)

type Collection struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

type SavedRequest struct {
	ID           string            `json:"id"`
	CollectionID string            `json:"collection_id"`
	Name         string            `json:"name"`
	Protocol     string            `json:"protocol"` // rest | graphql | websocket
	Method       string            `json:"method"`
	URL          string            `json:"url"`
	Headers      map[string]string `json:"headers"`
	QueryParams  map[string]string `json:"query_params"`
	Body         string            `json:"body"`
	BodyType     string            `json:"body_type"`
	Auth         AuthConfig        `json:"auth"`
	CreatedAt    string            `json:"created_at"`
	UpdatedAt    string            `json:"updated_at"`
}

type AuthConfig struct {
	Type     string `json:"type"` // none | bearer | basic | api_key
	Token    string `json:"token,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	KeyName  string `json:"key_name,omitempty"`
	KeyValue string `json:"key_value,omitempty"`
}

type ExecuteRequest struct {
	Protocol       string            `json:"protocol"` // rest | graphql
	Method         string            `json:"method"`
	URL            string            `json:"url"`
	Headers        map[string]string `json:"headers"`
	QueryParams    map[string]string `json:"query_params"`
	Body           string            `json:"body"`
	BodyType       string            `json:"body_type"`
	GraphQLVars    string            `json:"graphql_vars,omitempty"`
	Auth           AuthConfig        `json:"auth"`
	EnvironmentID  string            `json:"environment_id,omitempty"`
	TimeoutSeconds int               `json:"timeout_seconds,omitempty"`
}

type ExecuteResponse struct {
	StatusCode  int               `json:"status_code"`
	StatusText  string            `json:"status_text"`
	Headers     map[string]string `json:"headers"`
	Body        string            `json:"body"`
	DurationMs  int64             `json:"duration_ms"`
	SizeBytes   int               `json:"size_bytes"`
	ContentType string            `json:"content_type"`
	Truncated   bool              `json:"truncated"`
}

type HistoryEntry struct {
	ID            string `json:"id"`
	Protocol      string `json:"protocol"`
	Method        string `json:"method"`
	URL           string `json:"url"`
	StatusCode    int    `json:"status_code"`
	DurationMs    int64  `json:"duration_ms"`
	ResponseBytes int    `json:"response_bytes"`
	ErrorMessage  string `json:"error_message"`
	CreatedAt     string `json:"created_at"`
}

type Monitor struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Method          string `json:"method"`
	URL             string `json:"url"`
	ExpectedStatus  int    `json:"expected_status"`
	IntervalSeconds int    `json:"interval_seconds"`
	Enabled         bool   `json:"enabled"`
	LastStatus      int    `json:"last_status"`
	LastLatencyMs   int64  `json:"last_latency_ms"`
	LastError       string `json:"last_error"`
	LastCheckedAt   string `json:"last_checked_at"`
	CreatedAt       string `json:"created_at"`
}

type Environment struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Variables map[string]string `json:"variables"`
	IsActive  bool              `json:"is_active"`
	CreatedAt string            `json:"created_at"`
	UpdatedAt string            `json:"updated_at"`
}

type Service struct {
	store *platform.Store
	vault *vault.Service
}

func NewService(store *platform.Store, v *vault.Service) *Service {
	return &Service{store: store, vault: v}
}

func (s *Service) AllowedLocalEndpoints(ctx context.Context) []string {
	var raw string
	err := s.store.DB.QueryRowContext(ctx, `SELECT value_json FROM app_preferences WHERE key = 'allowed_local_endpoints'`).Scan(&raw)
	if err != nil {
		return []string{"127.0.0.1:8787", "127.0.0.1:11434", "localhost:8787"}
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	return list
}

func (s *Service) Execute(ctx context.Context, req ExecuteRequest) (ExecuteResponse, error) {
	envVars := s.loadEnvVars(ctx, req.EnvironmentID)
	resolve := func(input string) (string, error) {
		val := applyEnvVars(input, envVars)
		return s.vault.ResolveReferences(ctx, val)
	}

	targetURL, err := resolve(strings.TrimSpace(req.URL))
	if err != nil {
		return ExecuteResponse{}, fmt.Errorf("resolve URL secret reference: %w", err)
	}

	u, err := url.Parse(targetURL)
	if err != nil {
		return ExecuteResponse{}, fmt.Errorf("invalid request URL: %w", err)
	}
	q := u.Query()
	for k, v := range req.QueryParams {
		if strings.TrimSpace(k) == "" {
			continue
		}
		rv, rerr := resolve(v)
		if rerr != nil {
			return ExecuteResponse{}, rerr
		}
		q.Set(k, rv)
	}
	u.RawQuery = q.Encode()
	finalURL := u.String()

	allowed := s.AllowedLocalEndpoints(ctx)
	if err := security.ValidateOutboundURL(ctx, finalURL, allowed); err != nil {
		s.recordHistory(ctx, req.Protocol, req.Method, sanitizeURLForLog(finalURL), 0, 0, 0, err.Error())
		return ExecuteResponse{}, err
	}

	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	if strings.ToLower(req.Protocol) == "graphql" {
		method = http.MethodPost
	}

	var bodyBytes []byte
	if strings.ToLower(req.Protocol) == "graphql" {
		gqlPayload := map[string]any{"query": req.Body}
		if strings.TrimSpace(req.GraphQLVars) != "" {
			var vars map[string]any
			if err := json.Unmarshal([]byte(req.GraphQLVars), &vars); err != nil {
				return ExecuteResponse{}, fmt.Errorf("invalid GraphQL variables JSON: %w", err)
			}
			gqlPayload["variables"] = vars
		}
		bodyBytes, _ = json.Marshal(gqlPayload)
	} else if req.Body != "" {
		resolvedBody, rerr := resolve(req.Body)
		if rerr != nil {
			return ExecuteResponse{}, rerr
		}
		bodyBytes = []byte(resolvedBody)
	}

	timeoutSec := req.TimeoutSeconds
	if timeoutSec <= 0 || timeoutSec > 45 {
		timeoutSec = 15
	}
	client := security.NewSSRFProtectedClient(time.Duration(timeoutSec)*time.Second, allowed)

	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, finalURL, bodyReader)
	if err != nil {
		return ExecuteResponse{}, err
	}
	httpReq.Header.Set("User-Agent", "AXIOM-API-Studio/1.0")
	if strings.ToLower(req.Protocol) == "graphql" || (req.BodyType == "json" && len(bodyBytes) > 0) {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	for k, v := range req.Headers {
		if strings.TrimSpace(k) == "" {
			continue
		}
		rv, rerr := resolve(v)
		if rerr != nil {
			return ExecuteResponse{}, rerr
		}
		httpReq.Header.Set(k, rv)
	}

	// Auth injection (server-side only; never logged)
	switch strings.ToLower(req.Auth.Type) {
	case "bearer":
		tok, rerr := resolve(req.Auth.Token)
		if rerr != nil {
			return ExecuteResponse{}, rerr
		}
		if tok != "" {
			httpReq.Header.Set("Authorization", "Bearer "+tok)
		}
	case "basic":
		user, _ := resolve(req.Auth.Username)
		pass, rerr := resolve(req.Auth.Password)
		if rerr != nil {
			return ExecuteResponse{}, rerr
		}
		httpReq.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+pass)))
	case "api_key":
		val, rerr := resolve(req.Auth.KeyValue)
		if rerr != nil {
			return ExecuteResponse{}, rerr
		}
		if req.Auth.KeyName != "" && val != "" {
			httpReq.Header.Set(req.Auth.KeyName, val)
		}
	}

	start := time.Now()
	resp, err := client.Do(httpReq)
	durationMs := time.Since(start).Milliseconds()
	if err != nil {
		s.recordHistory(ctx, req.Protocol, method, sanitizeURLForLog(finalURL), 0, durationMs, 0, err.Error())
		return ExecuteResponse{}, err
	}
	defer resp.Body.Close()

	const maxRespBytes = 4 << 20 // 4 MiB response safety cap
	limited := io.LimitReader(resp.Body, maxRespBytes+1)
	rawResp, err := io.ReadAll(limited)
	if err != nil {
		return ExecuteResponse{}, err
	}
	truncated := len(rawResp) > maxRespBytes
	if truncated {
		rawResp = rawResp[:maxRespBytes]
	}

	respHeaders := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		respHeaders[k] = strings.Join(vals, ", ")
	}

	s.recordHistory(ctx, req.Protocol, method, sanitizeURLForLog(finalURL), resp.StatusCode, durationMs, len(rawResp), "")

	return ExecuteResponse{
		StatusCode:  resp.StatusCode,
		StatusText:  resp.Status,
		Headers:     respHeaders,
		Body:        string(rawResp),
		DurationMs:  durationMs,
		SizeBytes:   len(rawResp),
		ContentType: resp.Header.Get("Content-Type"),
		Truncated:   truncated,
	}, nil
}

func (s *Service) ListCollections(ctx context.Context) ([]Collection, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id, name, description, created_at, updated_at FROM api_collections ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Collection
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) CreateCollection(ctx context.Context, name, desc string) (Collection, error) {
	if strings.TrimSpace(name) == "" {
		return Collection{}, fmt.Errorf("collection name is required")
	}
	now := platform.NowUTC()
	c := Collection{ID: platform.NewID("col"), Name: strings.TrimSpace(name), Description: strings.TrimSpace(desc), CreatedAt: now, UpdatedAt: now}
	_, err := s.store.DB.ExecContext(ctx, `INSERT INTO api_collections (id, name, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, c.ID, c.Name, c.Description, c.CreatedAt, c.UpdatedAt)
	return c, err
}

func (s *Service) ListRequests(ctx context.Context) ([]SavedRequest, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, COALESCE(collection_id,''), name, protocol, method, url, headers_json, query_params_json, body, body_type, auth_json, created_at, updated_at
		FROM api_requests ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedRequest
	for rows.Next() {
		var r SavedRequest
		var hJSON, qJSON, aJSON string
		if err := rows.Scan(&r.ID, &r.CollectionID, &r.Name, &r.Protocol, &r.Method, &r.URL, &hJSON, &qJSON, &r.Body, &r.BodyType, &aJSON, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(hJSON), &r.Headers)
		_ = json.Unmarshal([]byte(qJSON), &r.QueryParams)
		_ = json.Unmarshal([]byte(aJSON), &r.Auth)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) SaveRequest(ctx context.Context, req SavedRequest) (SavedRequest, error) {
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.URL) == "" {
		return SavedRequest{}, fmt.Errorf("request name and URL are required")
	}
	now := platform.NowUTC()
	if req.ID == "" {
		req.ID = platform.NewID("req")
		req.CreatedAt = now
	}
	req.UpdatedAt = now
	if req.Protocol == "" {
		req.Protocol = "rest"
	}
	if req.Method == "" {
		req.Method = "GET"
	}
	if req.BodyType == "" {
		req.BodyType = "json"
	}
	hJSON, _ := json.Marshal(req.Headers)
	qJSON, _ := json.Marshal(req.QueryParams)
	aJSON, _ := json.Marshal(req.Auth)

	var colID any = nil
	if req.CollectionID != "" {
		colID = req.CollectionID
	}
	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO api_requests (id, collection_id, name, protocol, method, url, headers_json, query_params_json, body, body_type, auth_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			collection_id=excluded.collection_id, name=excluded.name, protocol=excluded.protocol,
			method=excluded.method, url=excluded.url, headers_json=excluded.headers_json,
			query_params_json=excluded.query_params_json, body=excluded.body, body_type=excluded.body_type,
			auth_json=excluded.auth_json, updated_at=excluded.updated_at
	`, req.ID, colID, req.Name, req.Protocol, req.Method, req.URL, string(hJSON), string(qJSON), req.Body, req.BodyType, string(aJSON), req.CreatedAt, req.UpdatedAt)
	return req, err
}

func (s *Service) ListHistory(ctx context.Context, limit int) ([]HistoryEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, protocol, method, url, status_code, duration_ms, response_bytes, error_message, created_at
		FROM api_history ORDER BY created_at DESC LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HistoryEntry
	for rows.Next() {
		var h HistoryEntry
		if err := rows.Scan(&h.ID, &h.Protocol, &h.Method, &h.URL, &h.StatusCode, &h.DurationMs, &h.ResponseBytes, &h.ErrorMessage, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Service) ListEnvironments(ctx context.Context) ([]Environment, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id, name, variables_json, is_active, created_at, updated_at FROM api_environments ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Environment
	for rows.Next() {
		var e Environment
		var vJSON string
		var active int
		if err := rows.Scan(&e.ID, &e.Name, &vJSON, &active, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		e.IsActive = active == 1
		_ = json.Unmarshal([]byte(vJSON), &e.Variables)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) SaveEnvironment(ctx context.Context, env Environment) (Environment, error) {
	if strings.TrimSpace(env.Name) == "" {
		return Environment{}, fmt.Errorf("environment name is required")
	}
	now := platform.NowUTC()
	if env.ID == "" {
		env.ID = platform.NewID("env")
		env.CreatedAt = now
	}
	env.UpdatedAt = now
	vJSON, _ := json.Marshal(env.Variables)
	active := 0
	if env.IsActive {
		active = 1
	}
	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO api_environments (id, name, variables_json, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, variables_json=excluded.variables_json, is_active=excluded.is_active, updated_at=excluded.updated_at
	`, env.ID, env.Name, string(vJSON), active, env.CreatedAt, env.UpdatedAt)
	return env, err
}

func (s *Service) ListMonitors(ctx context.Context) ([]Monitor, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, name, method, url, expected_status, interval_seconds, enabled,
		       last_status, last_latency_ms, last_error, COALESCE(last_checked_at,''), created_at
		FROM api_monitors ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Monitor
	for rows.Next() {
		var m Monitor
		var en int
		if err := rows.Scan(&m.ID, &m.Name, &m.Method, &m.URL, &m.ExpectedStatus, &m.IntervalSeconds, &en, &m.LastStatus, &m.LastLatencyMs, &m.LastError, &m.LastCheckedAt, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Enabled = en == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) CreateMonitor(ctx context.Context, m Monitor) (Monitor, error) {
	if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.URL) == "" {
		return Monitor{}, fmt.Errorf("monitor name and URL are required")
	}
	if m.Method == "" {
		m.Method = "GET"
	}
	if m.ExpectedStatus == 0 {
		m.ExpectedStatus = 200
	}
	if m.IntervalSeconds < 30 {
		m.IntervalSeconds = 300
	}
	m.ID = platform.NewID("mon")
	m.Enabled = true
	m.CreatedAt = platform.NowUTC()
	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO api_monitors (id, name, method, url, expected_status, interval_seconds, enabled, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, ?)
	`, m.ID, m.Name, m.Method, m.URL, m.ExpectedStatus, m.IntervalSeconds, m.CreatedAt)
	return m, err
}

func (s *Service) RunMonitor(ctx context.Context, monitorID string) (Monitor, error) {
	var m Monitor
	var en int
	err := s.store.DB.QueryRowContext(ctx, `
		SELECT id, name, method, url, expected_status, interval_seconds, enabled, last_status, last_latency_ms, last_error, COALESCE(last_checked_at,''), created_at
		FROM api_monitors WHERE id = ?
	`, monitorID).Scan(&m.ID, &m.Name, &m.Method, &m.URL, &m.ExpectedStatus, &m.IntervalSeconds, &en, &m.LastStatus, &m.LastLatencyMs, &m.LastError, &m.LastCheckedAt, &m.CreatedAt)
	if err != nil {
		return Monitor{}, err
	}
	m.Enabled = en == 1

	resp, err := s.Execute(ctx, ExecuteRequest{Protocol: "rest", Method: m.Method, URL: m.URL, TimeoutSeconds: 10})
	now := platform.NowUTC()
	m.LastCheckedAt = now
	if err != nil {
		m.LastStatus = 0
		m.LastError = err.Error()
		m.LastLatencyMs = 0
	} else {
		m.LastStatus = resp.StatusCode
		m.LastLatencyMs = resp.DurationMs
		if resp.StatusCode != m.ExpectedStatus {
			m.LastError = fmt.Sprintf("Expected HTTP %d, got %d", m.ExpectedStatus, resp.StatusCode)
		} else {
			m.LastError = ""
		}
	}
	_, _ = s.store.DB.ExecContext(ctx, `
		UPDATE api_monitors SET last_status=?, last_latency_ms=?, last_error=?, last_checked_at=? WHERE id=?
	`, m.LastStatus, m.LastLatencyMs, m.LastError, m.LastCheckedAt, m.ID)
	return m, nil
}

func (s *Service) recordHistory(ctx context.Context, proto, method, cleanURL string, status int, durMs int64, size int, errMsg string) {
	if proto == "" {
		proto = "rest"
	}
	_, _ = s.store.DB.ExecContext(ctx, `
		INSERT INTO api_history (id, protocol, method, url, status_code, duration_ms, response_bytes, error_message, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, platform.NewID("his"), proto, method, cleanURL, status, durMs, size, errMsg, platform.NowUTC())
}

func (s *Service) loadEnvVars(ctx context.Context, envID string) map[string]string {
	if envID == "" {
		return nil
	}
	var raw string
	if err := s.store.DB.QueryRowContext(ctx, `SELECT variables_json FROM api_environments WHERE id = ?`, envID).Scan(&raw); err != nil {
		return nil
	}
	var m map[string]string
	_ = json.Unmarshal([]byte(raw), &m)
	return m
}

func applyEnvVars(s string, vars map[string]string) string {
	for k, v := range vars {
		s = strings.ReplaceAll(s, "{{"+k+"}}", v)
	}
	return s
}

func sanitizeURLForLog(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.User = nil
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "key") || strings.Contains(lk, "token") || strings.Contains(lk, "secret") || strings.Contains(lk, "password") {
			q.Set(k, "REDACTED")
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}
