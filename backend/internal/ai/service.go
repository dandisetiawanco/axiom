package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/vault"
)

type Provider struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Kind         string            `json:"kind"` // openai | anthropic | gemini | ollama
	BaseURL      string            `json:"base_url"`
	VaultKeyName string            `json:"vault_key_name"`
	HasKey       bool              `json:"has_key"`
	DefaultModel string            `json:"default_model"`
	Models       []string          `json:"models"`
	Pricing      PricingConfig     `json:"pricing"`
	Enabled      bool              `json:"enabled"`
	StatusHint   string            `json:"status_hint"`
	UpdatedAt    string            `json:"updated_at"`
}

type PricingConfig struct {
	InputPer1M  float64 `json:"input_per_1m"`
	OutputPer1M float64 `json:"output_per_1m"`
}

type ChatMessage struct {
	ID               string   `json:"id,omitempty"`
	Role             string   `json:"role"`
	Content          string   `json:"content"`
	Model            string   `json:"model,omitempty"`
	LatencyMs        int64    `json:"latency_ms,omitempty"`
	PromptTokens     *int     `json:"prompt_tokens,omitempty"`
	CompletionTokens *int     `json:"completion_tokens,omitempty"`
	UsageAvailable   bool     `json:"usage_available"`
	EstimatedCostUSD *float64 `json:"estimated_cost_usd,omitempty"`
	CreatedAt        string   `json:"created_at,omitempty"`
}

type Session struct {
	ID           string        `json:"id"`
	Title        string        `json:"title"`
	ProviderID   string        `json:"provider_id"`
	Model        string        `json:"model"`
	SystemPrompt string        `json:"system_prompt"`
	Messages     []ChatMessage `json:"messages,omitempty"`
	CreatedAt    string        `json:"created_at"`
	UpdatedAt    string        `json:"updated_at"`
}

type ChatRequest struct {
	SessionID    string  `json:"session_id,omitempty"`
	ProviderID   string  `json:"provider_id"`
	Model        string  `json:"model"`
	SystemPrompt string  `json:"system_prompt"`
	UserMessage  string  `json:"user_message"`
	Temperature  float64 `json:"temperature"`
	MaxTokens    int     `json:"max_tokens"`
}

type ChatResult struct {
	SessionID        string   `json:"session_id"`
	ProviderID       string   `json:"provider_id"`
	Model            string   `json:"model"`
	Content          string   `json:"content"`
	LatencyMs        int64    `json:"latency_ms"`
	PromptTokens     *int     `json:"prompt_tokens"`
	CompletionTokens *int     `json:"completion_tokens"`
	UsageAvailable   bool     `json:"usage_available"`
	EstimatedCostUSD *float64 `json:"estimated_cost_usd"`
	Error            string   `json:"error,omitempty"`
}

type PromptItem struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Category         string          `json:"category"`
	Tags             []string        `json:"tags"`
	SystemPrompt     string          `json:"system_prompt"`
	UserTemplate     string          `json:"user_template"`
	OutputSchemaJSON string          `json:"output_schema_json"`
	CurrentVersion   int             `json:"current_version"`
	Versions         []PromptVersion `json:"versions,omitempty"`
	CreatedAt        string          `json:"created_at"`
	UpdatedAt        string          `json:"updated_at"`
}

type PromptVersion struct {
	ID               string `json:"id"`
	PromptID         string `json:"prompt_id"`
	Version          int    `json:"version"`
	SystemPrompt     string `json:"system_prompt"`
	UserTemplate     string `json:"user_template"`
	OutputSchemaJSON string `json:"output_schema_json"`
	Note             string `json:"note"`
	CreatedAt        string `json:"created_at"`
}

type ArenaTarget struct {
	ProviderID string `json:"provider_id"`
	Model      string `json:"model"`
}

type ArenaEntry struct {
	ProviderID       string   `json:"provider_id"`
	ProviderName     string   `json:"provider_name"`
	Model            string   `json:"model"`
	Content          string   `json:"content"`
	LatencyMs        int64    `json:"latency_ms"`
	PromptTokens     *int     `json:"prompt_tokens"`
	CompletionTokens *int     `json:"completion_tokens"`
	UsageAvailable   bool     `json:"usage_available"`
	EstimatedCostUSD *float64 `json:"estimated_cost_usd"`
	Error            string   `json:"error,omitempty"`
	Rating           int      `json:"rating"`
}

type ArenaRun struct {
	ID           string       `json:"id"`
	PromptText   string       `json:"prompt_text"`
	SystemPrompt string       `json:"system_prompt"`
	Results      []ArenaEntry `json:"results"`
	WinnerModel  string       `json:"winner_model"`
	CreatedAt    string       `json:"created_at"`
}

type Service struct {
	store      *platform.Store
	vault      *vault.Service
	httpClient *http.Client
}

func NewService(store *platform.Store, v *vault.Service) *Service {
	return &Service{
		store: store,
		vault: v,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func (s *Service) ListProviders(ctx context.Context) ([]Provider, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, name, kind, base_url, vault_key_name, default_model, models_json, pricing_json, enabled, updated_at
		FROM ai_providers ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Provider
	for rows.Next() {
		var p Provider
		var modelsJSON, pricingJSON string
		var en int
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &p.BaseURL, &p.VaultKeyName, &p.DefaultModel, &modelsJSON, &pricingJSON, &en, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.Enabled = en == 1
		_ = json.Unmarshal([]byte(modelsJSON), &p.Models)
		_ = json.Unmarshal([]byte(pricingJSON), &p.Pricing)
		if p.Kind == "ollama" {
			p.HasKey = true
			p.StatusHint = "Local on-demand (start Ollama when needed)"
		} else if p.VaultKeyName != "" {
			if _, kerr := s.vault.GetRaw(ctx, p.VaultKeyName); kerr == nil {
				p.HasKey = true
				p.StatusHint = "Vault key configured"
			} else {
				p.StatusHint = "Referenced vault key missing"
			}
		} else {
			p.StatusHint = "Not configured (optional)"
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) UpdateProvider(ctx context.Context, p Provider) (Provider, error) {
	now := platform.NowUTC()
	en := 0
	if p.Enabled {
		en = 1
	}
	mJSON, _ := json.Marshal(p.Models)
	prJSON, _ := json.Marshal(p.Pricing)
	_, err := s.store.DB.ExecContext(ctx, `
		UPDATE ai_providers
		SET base_url=?, vault_key_name=?, default_model=?, models_json=?, pricing_json=?, enabled=?, updated_at=?
		WHERE id=?
	`, strings.TrimSpace(p.BaseURL), strings.TrimSpace(p.VaultKeyName), strings.TrimSpace(p.DefaultModel), string(mJSON), string(prJSON), en, now, p.ID)
	if err != nil {
		return Provider{}, err
	}
	s.store.RecordAudit(ctx, "ai.provider.update", "ai_provider", p.ID, "ok", "Updated AI provider configuration")
	list, err := s.ListProviders(ctx)
	if err != nil {
		return Provider{}, err
	}
	for _, item := range list {
		if item.ID == p.ID {
			return item, nil
		}
	}
	return Provider{}, fmt.Errorf("provider not found")
}

func (s *Service) GetProvider(ctx context.Context, id string) (Provider, error) {
	list, err := s.ListProviders(ctx)
	if err != nil {
		return Provider{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return Provider{}, fmt.Errorf("AI provider %q not found", id)
}

func (s *Service) Complete(ctx context.Context, req ChatRequest) (ChatResult, error) {
	if strings.TrimSpace(req.UserMessage) == "" {
		return ChatResult{}, fmt.Errorf("user message cannot be empty")
	}
	prov, err := s.GetProvider(ctx, req.ProviderID)
	if err != nil {
		return ChatResult{}, err
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = prov.DefaultModel
	}
	if req.MaxTokens <= 0 || req.MaxTokens > 8192 {
		req.MaxTokens = 1024
	}

	var apiKey string
	if prov.Kind != "ollama" {
		if prov.VaultKeyName == "" {
			return ChatResult{}, fmt.Errorf("provider %s has no API key configured in Developer Vault. Configure a Vault secret or use Local Ollama", prov.Name)
		}
		apiKey, err = s.vault.GetRaw(ctx, prov.VaultKeyName)
		if err != nil {
			return ChatResult{}, fmt.Errorf("unable to load vault key %q: %w", prov.VaultKeyName, err)
		}
	}

	// Ensure session exists
	sessionID := req.SessionID
	now := platform.NowUTC()
	if sessionID == "" {
		sessionID = platform.NewID("ais")
		title := strings.TrimSpace(req.UserMessage)
		if len(title) > 56 {
			title = title[:56] + "..."
		}
		_, _ = s.store.DB.ExecContext(ctx, `
			INSERT INTO ai_sessions (id, title, provider_id, model, system_prompt, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, sessionID, title, prov.ID, model, req.SystemPrompt, now, now)
	}

	_, _ = s.store.DB.ExecContext(ctx, `
		INSERT INTO ai_messages (id, session_id, role, content, model, latency_ms, usage_available, created_at)
		VALUES (?, ?, 'user', ?, ?, 0, 0, ?)
	`, platform.NewID("aim"), sessionID, req.UserMessage, model, now)

	start := time.Now()
	var content string
	var promptTok, compTok *int
	var usageAvail bool
	var callErr error

	switch prov.Kind {
	case "ollama":
		content, promptTok, compTok, usageAvail, callErr = s.callOllama(ctx, prov.BaseURL, model, req.SystemPrompt, req.UserMessage, req.Temperature)
	case "openai":
		content, promptTok, compTok, usageAvail, callErr = s.callOpenAI(ctx, prov.BaseURL, apiKey, model, req.SystemPrompt, req.UserMessage, req.Temperature, req.MaxTokens)
	case "anthropic":
		content, promptTok, compTok, usageAvail, callErr = s.callAnthropic(ctx, prov.BaseURL, apiKey, model, req.SystemPrompt, req.UserMessage, req.Temperature, req.MaxTokens)
	case "gemini":
		content, promptTok, compTok, usageAvail, callErr = s.callGemini(ctx, prov.BaseURL, apiKey, model, req.SystemPrompt, req.UserMessage, req.Temperature, req.MaxTokens)
	default:
		callErr = fmt.Errorf("unsupported provider kind %q", prov.Kind)
	}
	latency := time.Since(start).Milliseconds()

	if callErr != nil {
		return ChatResult{
			SessionID:  sessionID,
			ProviderID: prov.ID,
			Model:      model,
			LatencyMs:  latency,
			Error:      callErr.Error(),
		}, callErr
	}

	var estCost *float64
	if usageAvail && promptTok != nil && compTok != nil && (prov.Pricing.InputPer1M > 0 || prov.Pricing.OutputPer1M > 0 || prov.Kind == "ollama") {
		c := (float64(*promptTok)/1_000_000.0)*prov.Pricing.InputPer1M + (float64(*compTok)/1_000_000.0)*prov.Pricing.OutputPer1M
		estCost = &c
	}

	ua := 0
	if usageAvail {
		ua = 1
	}
	_, _ = s.store.DB.ExecContext(ctx, `
		INSERT INTO ai_messages (id, session_id, role, content, model, latency_ms, prompt_tokens, completion_tokens, usage_available, estimated_cost_usd, created_at)
		VALUES (?, ?, 'assistant', ?, ?, ?, ?, ?, ?, ?, ?)
	`, platform.NewID("aim"), sessionID, content, model, latency, promptTok, compTok, ua, estCost, platform.NowUTC())
	_, _ = s.store.DB.ExecContext(ctx, `UPDATE ai_sessions SET updated_at=? WHERE id=?`, platform.NowUTC(), sessionID)
	s.store.RecordAudit(ctx, "ai.complete", "ai_session", sessionID, "ok", fmt.Sprintf("Invoked %s (%s) in %dms", prov.Name, model, latency))

	return ChatResult{
		SessionID:        sessionID,
		ProviderID:       prov.ID,
		Model:            model,
		Content:          content,
		LatencyMs:        latency,
		PromptTokens:     promptTok,
		CompletionTokens: compTok,
		UsageAvailable:   usageAvail,
		EstimatedCostUSD: estCost,
	}, nil
}

func (s *Service) callOllama(ctx context.Context, baseURL, model, sysPrompt, userMsg string, temp float64) (string, *int, *int, bool, error) {
	msgs := []map[string]string{}
	if strings.TrimSpace(sysPrompt) != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": sysPrompt})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": userMsg})
	payload, _ := json.Marshal(map[string]any{
		"model":    model,
		"messages": msgs,
		"stream":   false,
		"options":  map[string]any{"temperature": temp},
	})
	endpoint := strings.TrimRight(baseURL, "/") + "/api/chat"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", nil, nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", nil, nil, false, fmt.Errorf("cannot reach local Ollama at %s (start Ollama on demand with 'ai-start' or 'ollama serve'): %w", baseURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return "", nil, nil, false, fmt.Errorf("Ollama error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		PromptEvalCount *int `json:"prompt_eval_count"`
		EvalCount       *int `json:"eval_count"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", nil, nil, false, err
	}
	avail := parsed.PromptEvalCount != nil && parsed.EvalCount != nil
	return parsed.Message.Content, parsed.PromptEvalCount, parsed.EvalCount, avail, nil
}

func (s *Service) callOpenAI(ctx context.Context, baseURL, apiKey, model, sysPrompt, userMsg string, temp float64, maxTok int) (string, *int, *int, bool, error) {
	msgs := []map[string]string{}
	if strings.TrimSpace(sysPrompt) != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": sysPrompt})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": userMsg})
	payload, _ := json.Marshal(map[string]any{
		"model":       model,
		"messages":    msgs,
		"temperature": temp,
		"max_tokens":  maxTok,
	})
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", nil, nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", nil, nil, false, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return "", nil, nil, false, fmt.Errorf("OpenAI API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", nil, nil, false, err
	}
	if len(parsed.Choices) == 0 {
		return "", nil, nil, false, fmt.Errorf("provider returned empty choices")
	}
	if parsed.Usage != nil {
		pt, ct := parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens
		return parsed.Choices[0].Message.Content, &pt, &ct, true, nil
	}
	return parsed.Choices[0].Message.Content, nil, nil, false, nil
}

func (s *Service) callAnthropic(ctx context.Context, baseURL, apiKey, model, sysPrompt, userMsg string, temp float64, maxTok int) (string, *int, *int, bool, error) {
	body := map[string]any{
		"model":       model,
		"max_tokens":  maxTok,
		"temperature": temp,
		"messages":    []map[string]string{{"role": "user", "content": userMsg}},
	}
	if strings.TrimSpace(sysPrompt) != "" {
		body["system"] = sysPrompt
	}
	payload, _ := json.Marshal(body)
	endpoint := strings.TrimRight(baseURL, "/") + "/messages"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", nil, nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", nil, nil, false, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return "", nil, nil, false, fmt.Errorf("Anthropic API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Usage *struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", nil, nil, false, err
	}
	var b strings.Builder
	for _, c := range parsed.Content {
		b.WriteString(c.Text)
	}
	if parsed.Usage != nil {
		pt, ct := parsed.Usage.InputTokens, parsed.Usage.OutputTokens
		return b.String(), &pt, &ct, true, nil
	}
	return b.String(), nil, nil, false, nil
}

func (s *Service) callGemini(ctx context.Context, baseURL, apiKey, model, sysPrompt, userMsg string, temp float64, maxTok int) (string, *int, *int, bool, error) {
	body := map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]string{{"text": userMsg}}},
		},
		"generationConfig": map[string]any{
			"temperature":     temp,
			"maxOutputTokens": maxTok,
		},
	}
	if strings.TrimSpace(sysPrompt) != "" {
		body["systemInstruction"] = map[string]any{"parts": []map[string]string{{"text": sysPrompt}}}
	}
	payload, _ := json.Marshal(body)
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", strings.TrimRight(baseURL, "/"), model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", nil, nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", nil, nil, false, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return "", nil, nil, false, fmt.Errorf("Gemini API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata *struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", nil, nil, false, err
	}
	if len(parsed.Candidates) == 0 {
		return "", nil, nil, false, fmt.Errorf("Gemini returned no candidates")
	}
	var b strings.Builder
	for _, p := range parsed.Candidates[0].Content.Parts {
		b.WriteString(p.Text)
	}
	if parsed.UsageMetadata != nil {
		pt, ct := parsed.UsageMetadata.PromptTokenCount, parsed.UsageMetadata.CandidatesTokenCount
		return b.String(), &pt, &ct, true, nil
	}
	return b.String(), nil, nil, false, nil
}

func (s *Service) ListSessions(ctx context.Context) ([]Session, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, title, COALESCE(provider_id,''), model, system_prompt, created_at, updated_at
		FROM ai_sessions ORDER BY updated_at DESC LIMIT 40
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var sess Session
		if err := rows.Scan(&sess.ID, &sess.Title, &sess.ProviderID, &sess.Model, &sess.SystemPrompt, &sess.CreatedAt, &sess.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

func (s *Service) GetSessionMessages(ctx context.Context, sessionID string) ([]ChatMessage, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, role, content, model, latency_ms, prompt_tokens, completion_tokens, usage_available, estimated_cost_usd, created_at
		FROM ai_messages WHERE session_id = ? ORDER BY created_at ASC
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChatMessage
	for rows.Next() {
		var m ChatMessage
		var ua int
		if err := rows.Scan(&m.ID, &m.Role, &m.Content, &m.Model, &m.LatencyMs, &m.PromptTokens, &m.CompletionTokens, &ua, &m.EstimatedCostUSD, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.UsageAvailable = ua == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

// Prompt Studio CRUD + immutable version snapshots
func (s *Service) ListPrompts(ctx context.Context) ([]PromptItem, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, name, category, tags_json, system_prompt, user_template, output_schema_json, current_version, created_at, updated_at
		FROM prompts ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PromptItem
	for rows.Next() {
		var p PromptItem
		var tagsJSON string
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &tagsJSON, &p.SystemPrompt, &p.UserTemplate, &p.OutputSchemaJSON, &p.CurrentVersion, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tagsJSON), &p.Tags)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) SavePrompt(ctx context.Context, p PromptItem, note string) (PromptItem, error) {
	if strings.TrimSpace(p.Name) == "" {
		return PromptItem{}, fmt.Errorf("prompt name is required")
	}
	now := platform.NowUTC()
	if p.Category == "" {
		p.Category = "Engineering"
	}
	tagsJSON, _ := json.Marshal(p.Tags)

	if p.ID == "" {
		p.ID = platform.NewID("prm")
		p.CurrentVersion = 1
		p.CreatedAt = now
		p.UpdatedAt = now
		_, err := s.store.DB.ExecContext(ctx, `
			INSERT INTO prompts (id, name, category, tags_json, system_prompt, user_template, output_schema_json, current_version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
		`, p.ID, p.Name, p.Category, string(tagsJSON), p.SystemPrompt, p.UserTemplate, p.OutputSchemaJSON, now, now)
		if err != nil {
			return PromptItem{}, err
		}
	} else {
		var curVer int
		_ = s.store.DB.QueryRowContext(ctx, `SELECT current_version FROM prompts WHERE id=?`, p.ID).Scan(&curVer)
		p.CurrentVersion = curVer + 1
		p.UpdatedAt = now
		_, err := s.store.DB.ExecContext(ctx, `
			UPDATE prompts SET name=?, category=?, tags_json=?, system_prompt=?, user_template=?, output_schema_json=?, current_version=?, updated_at=?
			WHERE id=?
		`, p.Name, p.Category, string(tagsJSON), p.SystemPrompt, p.UserTemplate, p.OutputSchemaJSON, p.CurrentVersion, now, p.ID)
		if err != nil {
			return PromptItem{}, err
		}
	}

	_, _ = s.store.DB.ExecContext(ctx, `
		INSERT INTO prompt_versions (id, prompt_id, version, system_prompt, user_template, output_schema_json, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, platform.NewID("prv"), p.ID, p.CurrentVersion, p.SystemPrompt, p.UserTemplate, p.OutputSchemaJSON, note, now)

	p.Versions, _ = s.ListPromptVersions(ctx, p.ID)
	return p, nil
}

func (s *Service) ListPromptVersions(ctx context.Context, promptID string) ([]PromptVersion, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, prompt_id, version, system_prompt, user_template, output_schema_json, note, created_at
		FROM prompt_versions WHERE prompt_id = ? ORDER BY version DESC
	`, promptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PromptVersion
	for rows.Next() {
		var v PromptVersion
		if err := rows.Scan(&v.ID, &v.PromptID, &v.Version, &v.SystemPrompt, &v.UserTemplate, &v.OutputSchemaJSON, &v.Note, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) DeletePrompt(ctx context.Context, id string) error {
	_, err := s.store.DB.ExecContext(ctx, `DELETE FROM prompts WHERE id = ?`, id)
	return err
}

// Model Arena side-by-side comparison with explicit cost acknowledgment
func (s *Service) RunArena(ctx context.Context, promptText, sysPrompt string, targets []ArenaTarget, costAcknowledged bool) (ArenaRun, error) {
	if strings.TrimSpace(promptText) == "" {
		return ArenaRun{}, fmt.Errorf("prompt text is required")
	}
	if len(targets) < 1 || len(targets) > 4 {
		return ArenaRun{}, fmt.Errorf("select between 1 and 4 models for Arena comparison")
	}
	// Check if any target uses a paid remote provider without explicit acknowledgment
	for _, t := range targets {
		prov, err := s.GetProvider(ctx, t.ProviderID)
		if err == nil && prov.Kind != "ollama" && !costAcknowledged {
			return ArenaRun{}, fmt.Errorf("explicit cost confirmation is required before invoking paid external AI models")
		}
	}

	results := make([]ArenaEntry, 0, len(targets))
	for _, t := range targets {
		prov, err := s.GetProvider(ctx, t.ProviderID)
		provName := t.ProviderID
		if err == nil {
			provName = prov.Name
		}
		res, callErr := s.Complete(ctx, ChatRequest{
			ProviderID:   t.ProviderID,
			Model:        t.Model,
			SystemPrompt: sysPrompt,
			UserMessage:  promptText,
			Temperature:  0.2,
			MaxTokens:    800,
		})
		entry := ArenaEntry{
			ProviderID:       t.ProviderID,
			ProviderName:     provName,
			Model:            res.Model,
			Content:          res.Content,
			LatencyMs:        res.LatencyMs,
			PromptTokens:     res.PromptTokens,
			CompletionTokens: res.CompletionTokens,
			UsageAvailable:   res.UsageAvailable,
			EstimatedCostUSD: res.EstimatedCostUSD,
		}
		if callErr != nil {
			entry.Error = callErr.Error()
		}
		results = append(results, entry)
	}

	run := ArenaRun{
		ID:           platform.NewID("arn"),
		PromptText:   promptText,
		SystemPrompt: sysPrompt,
		Results:      results,
		CreatedAt:    platform.NowUTC(),
	}
	rJSON, _ := json.Marshal(results)
	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO arena_runs (id, prompt_text, system_prompt, results_json, winner_model, created_at)
		VALUES (?, ?, ?, ?, '', ?)
	`, run.ID, run.PromptText, run.SystemPrompt, string(rJSON), run.CreatedAt)
	return run, err
}

func (s *Service) ListArenaRuns(ctx context.Context) ([]ArenaRun, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, prompt_text, system_prompt, results_json, winner_model, created_at
		FROM arena_runs ORDER BY created_at DESC LIMIT 20
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ArenaRun
	for rows.Next() {
		var r ArenaRun
		var resJSON string
		if err := rows.Scan(&r.ID, &r.PromptText, &r.SystemPrompt, &resJSON, &r.WinnerModel, &r.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(resJSON), &r.Results)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) RateArenaRun(ctx context.Context, runID, winnerModel string) error {
	_, err := s.store.DB.ExecContext(ctx, `UPDATE arena_runs SET winner_model=? WHERE id=?`, winnerModel, runID)
	return err
}
