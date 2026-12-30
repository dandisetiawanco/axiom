package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/security"
)

type ServerConfig struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Transport      string         `json:"transport"` // stdio | http
	Command        string         `json:"command"`
	Args           []string       `json:"args"`
	EndpointURL    string         `json:"endpoint_url"`
	AllowMutations bool           `json:"allow_mutations"`
	Status         string         `json:"status"` // disconnected | connected | error
	Tools          []MCPPrimitive `json:"tools"`
	Resources      []MCPPrimitive `json:"resources"`
	Prompts        []MCPPrimitive `json:"prompts"`
	LastError      string         `json:"last_error"`
	CreatedAt      string         `json:"created_at"`
	UpdatedAt      string         `json:"updated_at"`
}

type MCPPrimitive struct {
	Name        string         `json:"name"`
	URI         string         `json:"uri,omitempty"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"inputSchema,omitempty"`
	ReadOnly    bool           `json:"read_only"`
}

type ExecutionRecord struct {
	ID             string `json:"id"`
	ServerID       string `json:"server_id"`
	ToolName       string `json:"tool_name"`
	ArgumentsJSON  string `json:"arguments_json"`
	ResultJSON     string `json:"result_json"`
	IsError        bool   `json:"is_error"`
	DurationMs     int64  `json:"duration_ms"`
	ApprovedByUser bool   `json:"approved_by_user"`
	UntrustedNote  string `json:"untrusted_note"`
	CreatedAt      string `json:"created_at"`
}

type Service struct {
	store *platform.Store
}

func NewService(store *platform.Store) *Service {
	return &Service{store: store}
}

// Allowed safe runtime basenames for local Stdio MCP servers (prevents arbitrary shell execution)
var allowedStdioBinaries = map[string]bool{
	"python3": true, "node": true, "npx": true, "uvx": true,
	"figcraft-mcp": true, "figcraft-cli": true,
}

func (s *Service) Register(ctx context.Context, cfg ServerConfig) (ServerConfig, error) {
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Transport = strings.ToLower(strings.TrimSpace(cfg.Transport))
	if cfg.Name == "" {
		return ServerConfig{}, fmt.Errorf("MCP server name is required")
	}
	if cfg.Transport != "stdio" && cfg.Transport != "http" {
		return ServerConfig{}, fmt.Errorf("transport must be 'stdio' or 'http' (Streamable HTTP)")
	}
	if cfg.Transport == "stdio" {
		base := filepath.Base(strings.TrimSpace(cfg.Command))
		if base == "" || !allowedStdioBinaries[base] {
			return ServerConfig{}, fmt.Errorf("unverified Stdio binary %q rejected. Allowed binaries: python3, node, npx, uvx, figcraft-mcp, figcraft-cli", cfg.Command)
		}
		if _, err := exec.LookPath(strings.TrimSpace(cfg.Command)); err != nil {
			return ServerConfig{}, fmt.Errorf("command %q not found on PATH", cfg.Command)
		}
	} else {
		if err := security.ValidateOutboundURL(ctx, cfg.EndpointURL, []string{"127.0.0.1:7979", "127.0.0.1:8787", "localhost:7979"}); err != nil {
			return ServerConfig{}, err
		}
	}

	now := platform.NowUTC()
	cfg.ID = platform.NewID("mcp")
	cfg.Status = "disconnected"
	cfg.CreatedAt = now
	cfg.UpdatedAt = now
	argsJSON, _ := json.Marshal(cfg.Args)
	mut := 0
	if cfg.AllowMutations {
		mut = 1
	}

	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO mcp_servers (id, name, transport, command, args_json, endpoint_url, allow_mutations, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'disconnected', ?, ?)
	`, cfg.ID, cfg.Name, cfg.Transport, strings.TrimSpace(cfg.Command), string(argsJSON), strings.TrimSpace(cfg.EndpointURL), mut, now, now)
	if err != nil {
		return ServerConfig{}, err
	}
	s.store.RecordAudit(ctx, "mcp.register", "mcp_server", cfg.ID, "ok", "Registered MCP server: "+cfg.Name)
	return cfg, nil
}

func (s *Service) List(ctx context.Context) ([]ServerConfig, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, name, transport, command, args_json, endpoint_url, allow_mutations, status,
		       tools_json, resources_json, prompts_json, last_error, created_at, updated_at
		FROM mcp_servers ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ServerConfig
	for rows.Next() {
		cfg, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (ServerConfig, error) {
	row := s.store.DB.QueryRowContext(ctx, `
		SELECT id, name, transport, command, args_json, endpoint_url, allow_mutations, status,
		       tools_json, resources_json, prompts_json, last_error, created_at, updated_at
		FROM mcp_servers WHERE id = ?
	`, id)
	return scanServer(row)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	_, err := s.store.DB.ExecContext(ctx, `DELETE FROM mcp_servers WHERE id = ?`, id)
	return err
}

// Discover performs a genuine JSON-RPC 2.0 MCP initialize handshake and discovers tools, resources, and prompts.
func (s *Service) Discover(ctx context.Context, serverID string) (ServerConfig, error) {
	cfg, err := s.Get(ctx, serverID)
	if err != nil {
		return ServerConfig{}, err
	}

	dctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	var tools, resources, prompts []MCPPrimitive
	var derr error
	if cfg.Transport == "http" {
		tools, resources, prompts, derr = discoverHTTP(dctx, cfg.EndpointURL)
	} else {
		tools, resources, prompts, derr = discoverStdio(dctx, cfg.Command, cfg.Args)
	}

	now := platform.NowUTC()
	if derr != nil {
		_, _ = s.store.DB.ExecContext(ctx, `UPDATE mcp_servers SET status='error', last_error=?, updated_at=? WHERE id=?`, derr.Error(), now, cfg.ID)
		return s.Get(ctx, cfg.ID)
	}

	tJSON, _ := json.Marshal(tools)
	rJSON, _ := json.Marshal(resources)
	pJSON, _ := json.Marshal(prompts)
	_, _ = s.store.DB.ExecContext(ctx, `
		UPDATE mcp_servers SET status='connected', tools_json=?, resources_json=?, prompts_json=?, last_error='', updated_at=?
		WHERE id=?
	`, string(tJSON), string(rJSON), string(pJSON), now, cfg.ID)
	s.store.RecordAudit(ctx, "mcp.discover", "mcp_server", cfg.ID, "ok", fmt.Sprintf("Discovered %d tools, %d resources, %d prompts", len(tools), len(resources), len(prompts)))
	return s.Get(ctx, cfg.ID)
}

// CallTool executes an MCP tool call with explicit user approval enforcement.
func (s *Service) CallTool(ctx context.Context, serverID, toolName string, arguments map[string]any, approved bool) (ExecutionRecord, error) {
	cfg, err := s.Get(ctx, serverID)
	if err != nil {
		return ExecutionRecord{}, err
	}
	if !approved {
		return ExecutionRecord{}, fmt.Errorf("explicit user approval is required before executing external MCP tool %q", toolName)
	}

	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	start := time.Now()

	var rawResult string
	var isErr bool
	if cfg.Transport == "http" {
		rawResult, isErr, err = callToolHTTP(cctx, cfg.EndpointURL, toolName, arguments)
	} else {
		rawResult, isErr, err = callToolStdio(cctx, cfg.Command, cfg.Args, toolName, arguments)
	}
	dur := time.Since(start).Milliseconds()
	if err != nil {
		rawResult = err.Error()
		isErr = true
	}

	argsBytes, _ := json.Marshal(arguments)
	rec := ExecutionRecord{
		ID:             platform.NewID("mcx"),
		ServerID:       cfg.ID,
		ToolName:       toolName,
		ArgumentsJSON:  string(argsBytes),
		ResultJSON:     rawResult,
		IsError:        isErr,
		DurationMs:     dur,
		ApprovedByUser: approved,
		UntrustedNote:  "External MCP response treated strictly as untrusted data.",
		CreatedAt:      platform.NowUTC(),
	}
	ie, ap := 0, 0
	if isErr {
		ie = 1
	}
	if approved {
		ap = 1
	}
	_, _ = s.store.DB.ExecContext(ctx, `
		INSERT INTO mcp_executions (id, server_id, tool_name, arguments_json, result_json, is_error, duration_ms, approved_by_user, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rec.ID, rec.ServerID, rec.ToolName, rec.ArgumentsJSON, rec.ResultJSON, ie, rec.DurationMs, ap, rec.CreatedAt)
	s.store.RecordAudit(ctx, "mcp.call_tool", "mcp_server", cfg.ID, "ok", fmt.Sprintf("Executed MCP tool %s (approved=%v, err=%v)", toolName, approved, isErr))
	return rec, err
}

func (s *Service) ListExecutions(ctx context.Context, serverID string) ([]ExecutionRecord, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, server_id, tool_name, arguments_json, result_json, is_error, duration_ms, approved_by_user, created_at
		FROM mcp_executions WHERE server_id = ? ORDER BY created_at DESC LIMIT 30
	`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExecutionRecord
	for rows.Next() {
		var r ExecutionRecord
		var ie, ap int
		if err := rows.Scan(&r.ID, &r.ServerID, &r.ToolName, &r.ArgumentsJSON, &r.ResultJSON, &ie, &r.DurationMs, &ap, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.IsError = ie == 1
		r.ApprovedByUser = ap == 1
		r.UntrustedNote = "External MCP response treated strictly as untrusted data."
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanServer(sc interface{ Scan(...any) error }) (ServerConfig, error) {
	var c ServerConfig
	var argsJSON, tJSON, rJSON, pJSON string
	var mut int
	err := sc.Scan(&c.ID, &c.Name, &c.Transport, &c.Command, &argsJSON, &c.EndpointURL, &mut, &c.Status, &tJSON, &rJSON, &pJSON, &c.LastError, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return ServerConfig{}, err
	}
	c.AllowMutations = mut == 1
	_ = json.Unmarshal([]byte(argsJSON), &c.Args)
	_ = json.Unmarshal([]byte(tJSON), &c.Tools)
	_ = json.Unmarshal([]byte(rJSON), &c.Resources)
	_ = json.Unmarshal([]byte(pJSON), &c.Prompts)
	return c, nil
}

func discoverHTTP(ctx context.Context, endpoint string) ([]MCPPrimitive, []MCPPrimitive, []MCPPrimitive, error) {
	client := security.NewSSRFProtectedClient(10*time.Second, []string{"127.0.0.1:7979", "127.0.0.1:8787", "localhost:7979"})
	if _, err := rpcHTTP(ctx, client, endpoint, 1, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "AXIOM", "version": "1.0.0"},
	}); err != nil {
		return nil, nil, nil, err
	}
	toolsRes, _ := rpcHTTP(ctx, client, endpoint, 2, "tools/list", map[string]any{})
	resRes, _ := rpcHTTP(ctx, client, endpoint, 3, "resources/list", map[string]any{})
	prmRes, _ := rpcHTTP(ctx, client, endpoint, 4, "prompts/list", map[string]any{})
	return parsePrimitives(toolsRes, "tools"), parsePrimitives(resRes, "resources"), parsePrimitives(prmRes, "prompts"), nil
}

func callToolHTTP(ctx context.Context, endpoint, toolName string, args map[string]any) (string, bool, error) {
	client := security.NewSSRFProtectedClient(12*time.Second, []string{"127.0.0.1:7979", "127.0.0.1:8787", "localhost:7979"})
	raw, err := rpcHTTP(ctx, client, endpoint, 5, "tools/call", map[string]any{"name": toolName, "arguments": args})
	if err != nil {
		return "", true, err
	}
	return string(raw), false, nil
}

func rpcHTTP(ctx context.Context, client *http.Client, endpoint string, id int, method string, params any) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("MCP HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Error != nil {
		return nil, fmt.Errorf("MCP error: %s", env.Error.Message)
	}
	return env.Result, nil
}

func discoverStdio(ctx context.Context, command string, args []string) ([]MCPPrimitive, []MCPPrimitive, []MCPPrimitive, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	reader := bufio.NewReader(stdout)
	send := func(msg map[string]any) error {
		b, _ := json.Marshal(msg)
		_, werr := stdin.Write(append(b, '\n'))
		return werr
	}
	readResp := func() (json.RawMessage, error) {
		line, rerr := reader.ReadBytes('\n')
		if rerr != nil {
			return nil, rerr
		}
		var env struct {
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(line, &env); err != nil {
			return nil, err
		}
		if env.Error != nil {
			return nil, fmt.Errorf("%s", env.Error.Message)
		}
		return env.Result, nil
	}

	if err := send(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]string{"name": "AXIOM", "version": "1.0.0"},
		},
	}); err != nil {
		return nil, nil, nil, err
	}
	if _, err := readResp(); err != nil {
		return nil, nil, nil, fmt.Errorf("MCP stdio initialize failed: %w", err)
	}
	_ = send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})

	_ = send(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}})
	toolsRaw, _ := readResp()
	return parsePrimitives(toolsRaw, "tools"), []MCPPrimitive{}, []MCPPrimitive{}, nil
}

func callToolStdio(ctx context.Context, command string, args []string, toolName string, arguments map[string]any) (string, bool, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", true, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", true, err
	}
	if err := cmd.Start(); err != nil {
		return "", true, err
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	reader := bufio.NewReader(stdout)
	writeLine := func(v any) error {
		b, _ := json.Marshal(v)
		_, werr := stdin.Write(append(b, '\n'))
		return werr
	}
	_ = writeLine(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "AXIOM", "version": "1.0.0"}},
	})
	_, _ = reader.ReadBytes('\n')
	_ = writeLine(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	_ = writeLine(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": toolName, "arguments": arguments}})
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return "", true, err
	}
	return strings.TrimSpace(string(line)), false, nil
}

func parsePrimitives(raw json.RawMessage, field string) []MCPPrimitive {
	if len(raw) == 0 {
		return []MCPPrimitive{}
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return []MCPPrimitive{}
	}
	var items []MCPPrimitive
	if sub, ok := m[field]; ok {
		_ = json.Unmarshal(sub, &items)
	}
	if items == nil {
		items = []MCPPrimitive{}
	}
	return items
}
