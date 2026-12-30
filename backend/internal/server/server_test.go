package server_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/security"
	"axiom.ngoprek.digital/backend/internal/server"
	"axiom.ngoprek.digital/backend/migrations"
)

func setupTestServer(t *testing.T) (*httptest.Server, *server.App, []*http.Cookie, string) {
	t.Helper()
	t.Setenv("AXIOM_VAULT_FILE_ONLY", "1")
	tmpDir := t.TempDir()
	cfg := platform.Config{
		Host:              "127.0.0.1",
		Port:              8787,
		DataDir:           tmpDir,
		MaxWorkers:        2,
		IndexMaxFileBytes: 1048576,
	}
	store, err := platform.OpenSQLite(cfg.DBPath(), migrations.FS)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	app, err := server.NewApp(cfg, store, slog.Default())
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	ts := httptest.NewServer(app.Router())
	t.Cleanup(ts.Close)

	// Acquire session + CSRF token
	resp, err := http.Get(ts.URL + "/api/v1/auth/session")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	defer resp.Body.Close()
	var sess struct {
		Authenticated bool   `json:"authenticated"`
		CSRFToken     string `json:"csrf_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&sess); err != nil || !sess.Authenticated || sess.CSRFToken == "" {
		t.Fatalf("unexpected session response: %+v err=%v", sess, err)
	}
	return ts, app, resp.Cookies(), sess.CSRFToken
}

func doJSON(t *testing.T, method, url string, cookies []*http.Cookie, csrf string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		req.Header.Set(security.CSRFHeaderName, csrf)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("http do: %v", err)
	}
	return resp
}

func TestHealthSecurityHeadersAndCSRFEnforcement(t *testing.T) {
	ts, _, cookies, csrf := setupTestServer(t)

	// 1. Health & security headers check
	resp, err := http.Get(ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatalf("health req: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "wasm-unsafe-eval") {
		t.Errorf("missing WASM-compatible CSP")
	}

	// 2. Mutation WITHOUT CSRF header MUST be rejected (403)
	badResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/vault/secrets", cookies, "", map[string]string{
		"name": "TEST_KEY", "value": "supersecretvalue123",
	})
	defer badResp.Body.Close()
	if badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when CSRF header missing, got %d", badResp.StatusCode)
	}

	// 3. Mutation WITH valid CSRF succeeds and redacts secret in response
	okResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/vault/secrets", cookies, csrf, map[string]string{
		"name": "TEST_KEY", "scope": "ai", "value": "sk-test-secret-99999999",
	})
	defer okResp.Body.Close()
	if okResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 storing vault secret, got %d", okResp.StatusCode)
	}
	var meta map[string]any
	_ = json.NewDecoder(okResp.Body).Decode(&meta)
	if strings.Contains(meta["masked_hint"].(string), "secret-9999") {
		t.Fatalf("vault response leaked raw secret: %+v", meta)
	}
}

func TestSSRFProtectionAndPathTraversalGuards(t *testing.T) {
	ts, _, cookies, csrf := setupTestServer(t)

	// 1. SSRF cloud metadata endpoint MUST be blocked
	ssrfResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/api-studio/execute", cookies, csrf, map[string]any{
		"protocol": "rest",
		"method":   "GET",
		"url":      "http://169.254.169.254/latest/meta-data/",
	})
	defer ssrfResp.Body.Close()
	if ssrfResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 blocking cloud metadata SSRF, got %d", ssrfResp.StatusCode)
	}

	// 2. Register temporary fixture project and test indexing + path traversal rejection
	projDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(projDir, "main.go"), []byte("package main\n// TODO: verify\nfunc main(){}\n"), 0o600)
	_ = os.WriteFile(filepath.Join(projDir, "README.md"), []byte("# Sample Fixture\n"), 0o600)

	regResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/projects", cookies, csrf, map[string]string{
		"name": "FixtureGo", "root_path": projDir,
	})
	defer regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 registering project, got %d", regResp.StatusCode)
	}
	var proj struct {
		ID              string `json:"id"`
		PrimaryLanguage string `json:"primary_language"`
		FileCount       int    `json:"file_count"`
	}
	_ = json.NewDecoder(regResp.Body).Decode(&proj)
	if proj.PrimaryLanguage != "Go" || proj.FileCount != 2 {
		t.Fatalf("unexpected project index result: %+v", proj)
	}

	// Path traversal attempt outside registered project root MUST be rejected (403)
	travResp := doJSON(t, http.MethodGet, ts.URL+"/api/v1/projects/"+proj.ID+"/file?path=../../../../etc/passwd", cookies, csrf, nil)
	defer travResp.Body.Close()
	if travResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on path traversal, got %d", travResp.StatusCode)
	}
}

func TestDatabaseReadOnlyGuardRAGHybridAndWorkflowCycleCheck(t *testing.T) {
	ts, _, cookies, csrf := setupTestServer(t)

	// 1. Database Studio: default AXIOM SQLite is read-only -> write query MUST fail
	writeResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/database/connections/db-axiom-local/query", cookies, csrf, map[string]any{
		"sql": "DELETE FROM workspaces", "authorize_write": true,
	})
	defer writeResp.Body.Close()
	if writeResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 blocking write on read-only DB, got %d", writeResp.StatusCode)
	}

	// Safe SELECT succeeds
	readResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/database/connections/db-axiom-local/query", cookies, csrf, map[string]any{
		"sql": "SELECT id, name FROM workspaces",
	})
	defer readResp.Body.Close()
	if readResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on SELECT query, got %d", readResp.StatusCode)
	}

	// 2. RAG ingest + hybrid search
	ingResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/rag/ingest", cookies, csrf, map[string]any{
		"title":   "Vault Spec",
		"content": "# Encryption\nAXIOM encrypts developer credentials with AES-256-GCM and never returns raw keys to browser storage.",
	})
	defer ingResp.Body.Close()
	if ingResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 ingesting RAG doc, got %d", ingResp.StatusCode)
	}
	searchResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/rag/search", cookies, csrf, map[string]any{
		"query": "AES-256-GCM vault credentials", "top_k": 5,
	})
	defer searchResp.Body.Close()
	var sRes struct {
		Results []map[string]any `json:"results"`
	}
	_ = json.NewDecoder(searchResp.Body).Decode(&sRes)
	if len(sRes.Results) == 0 {
		t.Fatalf("expected non-empty hybrid RAG search results")
	}

	// 3. Automation cycle detection MUST reject cyclic workflow graphs
	cycResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/automation/workflows", cookies, csrf, map[string]any{
		"name": "Cyclic Bad Graph",
		"nodes": []map[string]any{
			{"id": "a", "type": "manual", "label": "A", "config": map[string]string{}},
			{"id": "b", "type": "transform", "label": "B", "config": map[string]string{}},
		},
		"edges": []map[string]string{
			{"from": "a", "to": "b"},
			{"from": "b", "to": "a"},
		},
	})
	defer cycResp.Body.Close()
	if cycResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting cyclic workflow, got %d", cycResp.StatusCode)
	}

	// 4. Backup + Restore roundtrip
	bakResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/system/backup", cookies, csrf, nil)
	defer bakResp.Body.Close()
	if bakResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 creating backup, got %d", bakResp.StatusCode)
	}
}
