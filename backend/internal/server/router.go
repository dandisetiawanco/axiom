package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"axiom.ngoprek.digital/backend/internal/agents"
	"axiom.ngoprek.digital/backend/internal/ai"
	"axiom.ngoprek.digital/backend/internal/api"
	"axiom.ngoprek.digital/backend/internal/automation"
	"axiom.ngoprek.digital/backend/internal/database"
	"axiom.ngoprek.digital/backend/internal/git"
	"axiom.ngoprek.digital/backend/internal/mcp"
	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/projects"
	"axiom.ngoprek.digital/backend/internal/rag"
	"axiom.ngoprek.digital/backend/internal/security"
	"axiom.ngoprek.digital/backend/internal/vault"
	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type App struct {
	Config     platform.Config
	Logger     *slog.Logger
	Store      *platform.Store
	Bus        *platform.EventBus
	Guard      *security.Guard
	Vault      *vault.Service
	Projects   *projects.Service
	Git        *git.Service
	APIStudio  *api.Service
	DBStudio   *database.Service
	AI         *ai.Service
	MCP        *mcp.Service
	RAG        *rag.Service
	Agents     *agents.Service
	Automation *automation.Service
	StartedAt  time.Time
}

func NewApp(cfg platform.Config, store *platform.Store, logger *slog.Logger) (*App, error) {
	vSvc, err := vault.NewService(store, cfg.DataDir)
	if err != nil {
		return nil, err
	}
	bus := platform.NewEventBus()
	projSvc := projects.NewService(store, bus, cfg.IndexMaxFileBytes)
	gitSvc := git.NewService(store, projSvc)
	apiSvc := api.NewService(store, vSvc)
	dbSvc := database.NewService(store, vSvc)
	aiSvc := ai.NewService(store, vSvc)
	mcpSvc := mcp.NewService(store)
	ragSvc := rag.NewService(store)
	agentSvc := agents.NewService(store, aiSvc, ragSvc)
	autoSvc := automation.NewService(store, bus, apiSvc, aiSvc, mcpSvc)

	return &App{
		Config:     cfg,
		Logger:     logger,
		Store:      store,
		Bus:        bus,
		Guard:      security.NewGuard(cfg.AccessPIN),
		Vault:      vSvc,
		Projects:   projSvc,
		Git:        gitSvc,
		APIStudio:  apiSvc,
		DBStudio:   dbSvc,
		AI:         aiSvc,
		MCP:        mcpSvc,
		RAG:        ragSvc,
		Agents:     agentSvc,
		Automation: autoSvc,
		StartedAt:  time.Now().UTC(),
	}, nil
}

func (a *App) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(security.SecurityHeaders(platform.InlineScriptHashes(a.Config.StaticDir)...))
	r.Use(a.Guard.BodyLimit)
	r.Use(a.Guard.RateLimit)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(a.Guard.ProtectAPI)

		// System & Auth
		r.Get("/health", a.handleHealth)
		r.Get("/auth/session", a.handleSession)
		r.Post("/auth/unlock", a.handleUnlock)
		r.Get("/workspace/overview", a.handleWorkspaceOverview)
		r.Post("/workspace/demo", a.handleSeedDemo)
		r.Get("/tasks", a.handleListTasks)
		r.Post("/tasks/{id}/cancel", a.handleCancelTask)
		r.Get("/events/ws", a.handleEventsWS)

		// Projects & Intelligence
		r.Get("/projects", a.handleListProjects)
		r.Post("/projects", a.handleRegisterProject)
		r.Get("/projects/search", a.handleSearchProjects)
		r.Get("/projects/{id}", a.handleGetProject)
		r.Delete("/projects/{id}", a.handleDeleteProject)
		r.Post("/projects/{id}/index", a.handleIndexProject)
		r.Get("/projects/{id}/files", a.handleListProjectFiles)
		r.Get("/projects/{id}/file", a.handleReadProjectFile)

		// Git Workspace
		r.Get("/git/{projectId}/overview", a.handleGitOverview)
		r.Get("/git/{projectId}/diff", a.handleGitDiff)
		r.Post("/git/{projectId}/stage", a.handleGitStage)
		r.Post("/git/{projectId}/unstage", a.handleGitUnstage)
		r.Post("/git/{projectId}/commit", a.handleGitCommit)

		// API Studio
		r.Post("/api-studio/execute", a.handleAPIExecute)
		r.Get("/api-studio/collections", a.handleListCollections)
		r.Post("/api-studio/collections", a.handleCreateCollection)
		r.Get("/api-studio/requests", a.handleListRequests)
		r.Post("/api-studio/requests", a.handleSaveRequest)
		r.Get("/api-studio/environments", a.handleListEnvironments)
		r.Post("/api-studio/environments", a.handleSaveEnvironment)
		r.Get("/api-studio/history", a.handleListAPIHistory)
		r.Get("/api-studio/monitors", a.handleListMonitors)
		r.Post("/api-studio/monitors", a.handleCreateMonitor)
		r.Post("/api-studio/monitors/{id}/run", a.handleRunMonitor)

		// Database Studio
		r.Get("/database/connections", a.handleListDBConnections)
		r.Post("/database/connections", a.handleAddDBConnection)
		r.Patch("/database/connections/{id}/readonly", a.handleToggleDBReadOnly)
		r.Get("/database/connections/{id}/schema", a.handleDBSchema)
		r.Post("/database/connections/{id}/query", a.handleDBQuery)
		r.Post("/database/connections/{id}/export-csv", a.handleDBExportCSV)
		r.Get("/database/connections/{id}/history", a.handleDBHistory)

		// AI Playground, Prompts & Model Arena
		r.Get("/ai/providers", a.handleListProviders)
		r.Put("/ai/providers/{id}", a.handleUpdateProvider)
		r.Get("/ai/sessions", a.handleListAISessions)
		r.Get("/ai/sessions/{id}/messages", a.handleGetAIMessages)
		r.Post("/ai/chat", a.handleAIChat)
		r.Post("/ai/stream", a.handleAIStreamSSE)
		r.Get("/prompts", a.handleListPrompts)
		r.Post("/prompts", a.handleSavePrompt)
		r.Get("/prompts/{id}/versions", a.handlePromptVersions)
		r.Delete("/prompts/{id}", a.handleDeletePrompt)
		r.Get("/arena/runs", a.handleListArenaRuns)
		r.Post("/arena/runs", a.handleRunArena)
		r.Post("/arena/runs/{id}/rate", a.handleRateArena)

		// MCP Command Center
		r.Get("/mcp/servers", a.handleListMCP)
		r.Post("/mcp/servers", a.handleRegisterMCP)
		r.Delete("/mcp/servers/{id}", a.handleDeleteMCP)
		r.Post("/mcp/servers/{id}/discover", a.handleDiscoverMCP)
		r.Post("/mcp/servers/{id}/call", a.handleCallMCPTool)
		r.Get("/mcp/servers/{id}/executions", a.handleListMCPExecs)

		// Agent Studio & Evaluation Lab
		r.Get("/agents", a.handleListAgents)
		r.Post("/agents", a.handleSaveAgent)
		r.Delete("/agents/{id}", a.handleDeleteAgent)
		r.Post("/agents/{id}/run", a.handleRunAgent)
		r.Get("/agents/{id}/runs", a.handleListAgentRuns)
		r.Post("/agents/runs/{runId}/decide", a.handleDecideAgentRun)
		r.Get("/evals/datasets", a.handleListEvalDatasets)
		r.Post("/evals/datasets", a.handleCreateEvalDataset)
		r.Post("/evals/datasets/{id}/cases", a.handleAddEvalCase)
		r.Post("/evals/datasets/{id}/run", a.handleRunEval)
		r.Get("/evals/datasets/{id}/runs", a.handleListEvalRuns)

		// RAG Studio
		r.Get("/rag/documents", a.handleListRAGDocs)
		r.Post("/rag/ingest", a.handleIngestRAG)
		r.Delete("/rag/documents/{id}", a.handleDeleteRAGDoc)
		r.Post("/rag/search", a.handleSearchRAG)
		r.Post("/rag/evaluate", a.handleEvalRAG)
		r.Get("/rag/formats", a.handleRAGFormats)

		// Automation Engine & Experimental Rattle Status
		r.Get("/automation/rattle-status", a.handleRattleStatus)
		r.Get("/automation/workflows", a.handleListWorkflows)
		r.Post("/automation/workflows", a.handleSaveWorkflow)
		r.Delete("/automation/workflows/{id}", a.handleDeleteWorkflow)
		r.Post("/automation/workflows/{id}/execute", a.handleExecuteWorkflow)
		r.Get("/automation/workflows/{id}/runs", a.handleListWorkflowRuns)

		// Security Center, Vault, Audit & Backup
		r.Get("/security/overview", a.handleSecurityOverview)
		r.Get("/vault/secrets", a.handleListVault)
		r.Post("/vault/secrets", a.handleSetVault)
		r.Delete("/vault/secrets/{name}", a.handleDeleteVault)
		r.Get("/audit", a.handleListAudit)
		r.Get("/preferences", a.handleGetPreferences)
		r.Put("/preferences", a.handlePutPreference)
		r.Post("/system/backup", a.handleBackup)
		r.Post("/system/restore", a.handleRestore)
	})

	// Serve compiled Rust/Leptos WASM frontend
	r.Handle("/*", platform.StaticHandler(a.Config.StaticDir))
	return r
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	integrity, err := a.Store.IntegrityCheck(r.Context())
	if err != nil {
		integrity = "error: " + err.Error()
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"product":        "AXIOM Engineering Intelligence Studio",
		"version":        "1.0.0",
		"uptime_seconds": int(time.Since(a.StartedAt).Seconds()),
		"go_version":     runtime.Version(),
		"host_os_arch":   runtime.GOOS + "/" + runtime.GOARCH,
		"bind_addr":      a.Config.Addr(),
		"sqlite_status":  integrity,
		"vault_backend":  a.Vault.KeySource(),
		"rattle":         a.Automation.RattleAdapterStatus(),
	})
}

func (a *App) handleSession(w http.ResponseWriter, r *http.Request) {
	if csrf, ok := a.Guard.ValidateSession(r); ok {
		platform.WriteJSON(w, http.StatusOK, map[string]any{
			"authenticated": true,
			"requires_pin":  a.Guard.RequiresPIN(),
			"csrf_token":    csrf,
		})
		return
	}
	if a.Guard.RequiresPIN() {
		platform.WriteJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
			"requires_pin":  true,
		})
		return
	}
	_, csrf := a.Guard.IssueSession(w)
	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"requires_pin":  false,
		"csrf_token":    csrf,
	})
}

func (a *App) handleUnlock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PIN string `json:"pin"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", "Invalid request body")
		return
	}
	if !a.Guard.VerifyPIN(body.PIN) {
		a.Store.RecordAudit(r.Context(), "auth.unlock", "session", "local", "denied", "Invalid local workspace PIN attempt")
		platform.WriteError(w, http.StatusUnauthorized, "invalid_pin", "Incorrect workspace access PIN")
		return
	}
	_, csrf := a.Guard.IssueSession(w)
	a.Store.RecordAudit(r.Context(), "auth.unlock", "session", "local", "ok", "Unlocked local workspace session")
	platform.WriteJSON(w, http.StatusOK, map[string]any{"authenticated": true, "csrf_token": csrf})
}

type topologyNode struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Layer  int    `json:"layer"`
	Meta   string `json:"meta"`
}

type topologyEdge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
}

func (a *App) handleWorkspaceOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	projs, _ := a.Projects.List(ctx)
	monitors, _ := a.APIStudio.ListMonitors(ctx)
	conns, _ := a.DBStudio.ListConnections(ctx)
	provs, _ := a.AI.ListProviders(ctx)
	sessions, _ := a.AI.ListSessions(ctx)
	mcps, _ := a.MCP.List(ctx)
	workflows, _ := a.Automation.List(ctx)
	ragDocs, _ := a.RAG.ListDocuments(ctx)
	audits := a.queryRecentAudits(ctx, 12)
	secCount := a.countOpenFindings(ctx)

	var isDemo int
	_ = a.Store.DB.QueryRowContext(ctx, `SELECT is_demo FROM workspaces WHERE id = 'ws-default'`).Scan(&isDemo)

	// Assemble REAL engineering topology nodes & edges from live workspace records
	nodes := []topologyNode{
		{ID: "axiom-fe", Label: "AXIOM WebAssembly UI", Kind: "frontend", Status: "healthy", Layer: 0, Meta: "Rust / Leptos CSR"},
		{ID: "axiom-be", Label: "AXIOM Go Core", Kind: "backend", Status: "healthy", Layer: 1, Meta: a.Config.Addr()},
	}
	edges := []topologyEdge{
		{From: "axiom-fe", To: "axiom-be", Label: "REST / SSE / WS"},
	}

	for _, c := range conns {
		st := "healthy"
		nodes = append(nodes, topologyNode{ID: c.ID, Label: c.Name, Kind: "database", Status: st, Layer: 2, Meta: c.Driver + " (RO=" + fmt.Sprint(c.ReadOnly) + ")"})
		edges = append(edges, topologyEdge{From: "axiom-be", To: c.ID, Label: strings.ToUpper(c.Driver)})
	}
	for _, p := range projs {
		nodes = append(nodes, topologyNode{ID: p.ID, Label: p.Name, Kind: "project", Status: "healthy", Layer: 0, Meta: fmt.Sprintf("%s · %d files · Health %d", p.PrimaryLanguage, p.FileCount, p.HealthScore)})
		edges = append(edges, topologyEdge{From: p.ID, To: "axiom-be", Label: "Indexed"})
	}
	for _, prov := range provs {
		if prov.Enabled || prov.HasKey {
			st := "idle"
			if prov.HasKey {
				st = "ready"
			}
			nodes = append(nodes, topologyNode{ID: prov.ID, Label: prov.Name, Kind: "ai", Status: st, Layer: 2, Meta: prov.DefaultModel})
			edges = append(edges, topologyEdge{From: "axiom-be", To: prov.ID, Label: "AI Adapter"})
		}
	}
	for _, m := range mcps {
		nodes = append(nodes, topologyNode{ID: m.ID, Label: m.Name, Kind: "mcp", Status: m.Status, Layer: 2, Meta: m.Transport})
		edges = append(edges, topologyEdge{From: "axiom-be", To: m.ID, Label: "MCP JSON-RPC"})
	}
	for _, wf := range workflows {
		nodes = append(nodes, topologyNode{ID: wf.ID, Label: wf.Name, Kind: "workflow", Status: "ready", Layer: 3, Meta: fmt.Sprintf("v%d · %d nodes", wf.Version, len(wf.Nodes))})
		edges = append(edges, topologyEdge{From: "axiom-be", To: wf.ID, Label: "Automation"})
	}
	for _, mon := range monitors {
		st := "idle"
		if mon.LastStatus == mon.ExpectedStatus && mon.LastStatus > 0 {
			st = "healthy"
		} else if mon.LastError != "" {
			st = "degraded"
		}
		nodes = append(nodes, topologyNode{ID: mon.ID, Label: mon.Name, Kind: "api", Status: st, Layer: 3, Meta: mon.URL})
		edges = append(edges, topologyEdge{From: "axiom-be", To: mon.ID, Label: "Monitor"})
	}

	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"workspace": map[string]any{
			"id":      "ws-default",
			"name":    "Ngoprek Engineering Workspace",
			"is_demo": isDemo == 1,
		},
		"counts": map[string]int{
			"projects":          len(projs),
			"monitors":          len(monitors),
			"db_connections":    len(conns),
			"ai_providers":      len(provs),
			"ai_sessions":       len(sessions),
			"mcp_servers":       len(mcps),
			"workflows":         len(workflows),
			"rag_documents":     len(ragDocs),
			"security_findings": secCount,
		},
		"projects":     projs,
		"monitors":     monitors,
		"ai_providers": provs,
		"ai_sessions":  sessions,
		"tasks":        a.Bus.ListTasks(),
		"recent_audit": audits,
		"topology": map[string]any{
			"nodes": nodes,
			"edges": edges,
		},
		"rattle": a.Automation.RattleAdapterStatus(),
	})
}

// handleSeedDemo populates an explicitly labeled demonstration dataset so users can explore
// every studio module immediately without fabricating hidden production data.
func (a *App) handleSeedDemo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, _ = a.Store.DB.ExecContext(ctx, `UPDATE workspaces SET is_demo = 1, updated_at = ? WHERE id = 'ws-default'`, platform.NowUTC())

	// 1. Sample API Collection & Health Monitor targeting AXIOM's own real /api/v1/health endpoint
	col, _ := a.APIStudio.CreateCollection(ctx, "AXIOM Local Endpoints [Demo]", "Verified local engineering endpoints")
	_, _ = a.APIStudio.SaveRequest(ctx, api.SavedRequest{
		CollectionID: col.ID,
		Name:         "AXIOM Health Check",
		Protocol:     "rest",
		Method:       "GET",
		URL:          fmt.Sprintf("http://%s/api/v1/health", a.Config.Addr()),
		BodyType:     "json",
	})
	_, _ = a.APIStudio.CreateMonitor(ctx, api.Monitor{
		Name:            "AXIOM Core Health [Demo]",
		Method:          "GET",
		URL:             fmt.Sprintf("http://%s/api/v1/health", a.Config.Addr()),
		ExpectedStatus:  200,
		IntervalSeconds: 300,
	})

	// 2. Sample Prompt Template
	_, _ = a.AI.SavePrompt(ctx, ai.PromptItem{
		Name:         "Go Code Review Checklist [Demo]",
		Category:     "Code Review",
		Tags:         []string{"golang", "security", "demo"},
		SystemPrompt: "You are a principal Go engineer reviewing code for concurrency safety, SQL injection, and error handling.",
		UserTemplate: "Review the following {{language}} module {{module_name}} for race conditions and boundary errors:\n\n{{code_snippet}}",
	}, "Initial demo template")

	// 3. Sample Local RAG Knowledge Document
	_, _ = a.RAG.Ingest(ctx, "AXIOM Architecture Overview [Demo]", "docs/ARCHITECTURE_DECISIONS.md",
		"# AXIOM Architecture\n\nAXIOM combines a Go modular monolith backend with a Rust Leptos WebAssembly frontend and SQLite WAL storage.\n\n## Security Model\n\nAXIOM binds to loopback 127.0.0.1 by default, enforces CSRF headers on mutations, encrypts vault credentials with AES-256-GCM, and blocks SSRF to private IP ranges unless explicitly allowlisted.\n\n## Rattle Verification\n\nAnthropic's Rattle language targets x86-64 Linux only and requires 16-32 GiB RAM, so AXIOM marks Rattle unavailable on macOS Intel 8 GB and runs native Go/Rust policy evaluation.",
		450, 50, false)

	// 4. Sample Evaluation Dataset (Deterministic)
	ds, _ := a.Agents.CreateEvalDataset(ctx, "JSON Contract Validation [Demo]", "Deterministic schema & format checks")
	_, _ = a.Agents.AddEvalCase(ctx, agents.EvalCase{
		DatasetID:      ds.ID,
		InputText:      "Return a JSON object with status ok",
		ExpectedOutput: `{"status":"ok"}`,
		RuleType:       "json_valid",
	})
	_, _ = a.Agents.AddEvalCase(ctx, agents.EvalCase{
		DatasetID:      ds.ID,
		InputText:      "Mention loopback security",
		ExpectedOutput: "127.0.0.1",
		RuleType:       "contains",
	})

	// 5. Sample Agent Definition
	_, _ = a.Agents.SaveAgent(ctx, agents.AgentDef{
		Name:            "Architecture Grounding Assistant [Demo]",
		Description:     "Retrieves local RAG context and pauses for human approval before model invocation.",
		SystemPrompt:    "Cite local RAG chunk IDs accurately and refuse unsupported claims.",
		ApprovedTools:   []string{"rag.search"},
		ContextSources:  []string{"local-rag"},
		MaxSteps:        4,
		TimeoutSeconds:  25,
		RequireApproval: true,
	})

	// 6. Sample Automation Workflow (DAG)
	_, _ = a.Automation.Save(ctx, automation.Workflow{
		Name:        "Local Health & Policy Pipeline [Demo]",
		Description: "Calls AXIOM health endpoint, verifies HTTP 200 condition, transforms summary, and emits workspace notification.",
		TriggerType: "manual",
		Enabled:     true,
		Nodes: []automation.WorkflowNode{
			{ID: "n1", Type: "manual", Label: "Manual Trigger", Config: map[string]string{}},
			{ID: "n2", Type: "http", Label: "Probe AXIOM Health", Config: map[string]string{"method": "GET", "url": fmt.Sprintf("http://%s/api/v1/health", a.Config.Addr())}},
			{ID: "n3", Type: "condition", Label: "Verify OK Status", Config: map[string]string{"contains": `"status":"ok"`}},
			{ID: "n4", Type: "transform", Label: "Format Summary", Config: map[string]string{"operation": "trim", "template": "Health probe passed: {{last_output}}"}},
			{ID: "n5", Type: "notification", Label: "Notify Cockpit", Config: map[string]string{"message": "AXIOM local health check passed"}},
		},
		Edges: []automation.WorkflowEdge{
			{From: "n1", To: "n2", Label: "start"},
			{From: "n2", To: "n3", Label: "response"},
			{From: "n3", To: "n4", Label: "passed"},
			{From: "n4", To: "n5", Label: "emit"},
		},
	})

	a.Store.RecordAudit(ctx, "workspace.demo", "workspace", "ws-default", "ok", "Loaded explicitly labeled demonstration workspace items")
	platform.WriteJSON(w, http.StatusOK, map[string]any{"status": "demo_loaded"})
}

func (a *App) handleListTasks(w http.ResponseWriter, r *http.Request) {
	platform.WriteJSON(w, http.StatusOK, map[string]any{"tasks": a.Bus.ListTasks()})
}

func (a *App) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ok := a.Bus.CancelTask(id)
	platform.WriteJSON(w, http.StatusOK, map[string]any{"cancelled": ok})
}

func (a *App) handleEventsWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{"127.0.0.1:*", "localhost:*"},
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ch := a.Bus.Subscribe()
	defer a.Bus.Unsubscribe(ch)

	ctx := r.Context()
	// Send initial handshake event
	initBytes, _ := json.Marshal(platform.EventMessage{Type: "connected", Payload: map[string]string{"engine": "AXIOM"}, Timestamp: platform.NowUTC()})
	_ = conn.Write(ctx, websocket.MessageText, initBytes)

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			raw, _ := json.Marshal(msg)
			if err := conn.Write(ctx, websocket.MessageText, raw); err != nil {
				return
			}
		case <-ticker.C:
			if err := conn.Ping(ctx); err != nil {
				return
			}
		}
	}
}

// --- Projects Handlers ---

func (a *App) handleListProjects(w http.ResponseWriter, r *http.Request) {
	items, err := a.Projects.List(r.Context())
	if err != nil {
		platform.WriteError(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	if items == nil {
		items = []projects.Project{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"projects": items})
}

func (a *App) handleRegisterProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		RootPath    string `json:"root_path"`
		Description string `json:"description"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	p, err := a.Projects.Register(r.Context(), body.Name, body.RootPath, body.Description)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "project_register_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, p)
}

func (a *App) handleGetProject(w http.ResponseWriter, r *http.Request) {
	p, err := a.Projects.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		platform.WriteError(w, http.StatusNotFound, "not_found", "Project not found")
		return
	}
	platform.WriteJSON(w, http.StatusOK, p)
}

func (a *App) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	if err := a.Projects.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		platform.WriteError(w, http.StatusInternalServerError, "delete_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (a *App) handleIndexProject(w http.ResponseWriter, r *http.Request) {
	p, err := a.Projects.IndexProject(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "index_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, p)
}

func (a *App) handleListProjectFiles(w http.ResponseWriter, r *http.Request) {
	files, err := a.Projects.ListFiles(r.Context(), chi.URLParam(r, "id"), r.URL.Query().Get("q"), 400)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "files_error", err.Error())
		return
	}
	if files == nil {
		files = []projects.ProjectFile{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"files": files})
}

func (a *App) handleReadProjectFile(w http.ResponseWriter, r *http.Request) {
	relPath := r.URL.Query().Get("path")
	content, err := a.Projects.ReadFile(r.Context(), chi.URLParam(r, "id"), relPath)
	if err != nil {
		platform.WriteError(w, http.StatusForbidden, "file_access_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"path": relPath, "content": content})
}

func (a *App) handleSearchProjects(w http.ResponseWriter, r *http.Request) {
	hits, err := a.Projects.SearchContent(r.Context(), r.URL.Query().Get("project_id"), r.URL.Query().Get("q"))
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "search_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"hits": hits})
}

// --- Git Handlers ---

func (a *App) handleGitOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := a.Git.Overview(r.Context(), chi.URLParam(r, "projectId"))
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "git_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, ov)
}

func (a *App) handleGitDiff(w http.ResponseWriter, r *http.Request) {
	staged := r.URL.Query().Get("staged") == "true"
	file := r.URL.Query().Get("file")
	diff, err := a.Git.Diff(r.Context(), chi.URLParam(r, "projectId"), staged, file)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "git_diff_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"diff": diff})
}

func (a *App) handleGitStage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths []string `json:"paths"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	if err := a.Git.Stage(r.Context(), chi.URLParam(r, "projectId"), body.Paths); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "git_stage_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleGitUnstage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths []string `json:"paths"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	if err := a.Git.Unstage(r.Context(), chi.URLParam(r, "projectId"), body.Paths); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "git_unstage_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleGitCommit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Message string `json:"message"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	out, err := a.Git.Commit(r.Context(), chi.URLParam(r, "projectId"), body.Message)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "git_commit_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"output": out})
}

// --- API Studio Handlers ---

func (a *App) handleAPIExecute(w http.ResponseWriter, r *http.Request) {
	var req api.ExecuteRequest
	if err := platform.DecodeJSONLenient(r, &req); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	resp, err := a.APIStudio.Execute(r.Context(), req)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "api_execute_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, resp)
}

func (a *App) handleListCollections(w http.ResponseWriter, r *http.Request) {
	cols, _ := a.APIStudio.ListCollections(r.Context())
	if cols == nil {
		cols = []api.Collection{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"collections": cols})
}

func (a *App) handleCreateCollection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	c, err := a.APIStudio.CreateCollection(r.Context(), body.Name, body.Description)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "collection_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, c)
}

func (a *App) handleListRequests(w http.ResponseWriter, r *http.Request) {
	reqs, _ := a.APIStudio.ListRequests(r.Context())
	if reqs == nil {
		reqs = []api.SavedRequest{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"requests": reqs})
}

func (a *App) handleSaveRequest(w http.ResponseWriter, r *http.Request) {
	var req api.SavedRequest
	if err := platform.DecodeJSONLenient(r, &req); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	saved, err := a.APIStudio.SaveRequest(r.Context(), req)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "save_request_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, saved)
}

func (a *App) handleListEnvironments(w http.ResponseWriter, r *http.Request) {
	envs, _ := a.APIStudio.ListEnvironments(r.Context())
	if envs == nil {
		envs = []api.Environment{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"environments": envs})
}

func (a *App) handleSaveEnvironment(w http.ResponseWriter, r *http.Request) {
	var env api.Environment
	if err := platform.DecodeJSONLenient(r, &env); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	saved, err := a.APIStudio.SaveEnvironment(r.Context(), env)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "env_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, saved)
}

func (a *App) handleListAPIHistory(w http.ResponseWriter, r *http.Request) {
	hist, _ := a.APIStudio.ListHistory(r.Context(), 50)
	if hist == nil {
		hist = []api.HistoryEntry{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"history": hist})
}

func (a *App) handleListMonitors(w http.ResponseWriter, r *http.Request) {
	mons, _ := a.APIStudio.ListMonitors(r.Context())
	if mons == nil {
		mons = []api.Monitor{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"monitors": mons})
}

func (a *App) handleCreateMonitor(w http.ResponseWriter, r *http.Request) {
	var m api.Monitor
	if err := platform.DecodeJSONLenient(r, &m); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	created, err := a.APIStudio.CreateMonitor(r.Context(), m)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "monitor_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, created)
}

func (a *App) handleRunMonitor(w http.ResponseWriter, r *http.Request) {
	m, err := a.APIStudio.RunMonitor(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "monitor_run_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, m)
}

// --- Database Studio Handlers ---

func (a *App) handleListDBConnections(w http.ResponseWriter, r *http.Request) {
	conns, err := a.DBStudio.ListConnections(r.Context())
	if err != nil {
		platform.WriteError(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	if conns == nil {
		conns = []database.Connection{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"connections": conns})
}

func (a *App) handleAddDBConnection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		Driver     string `json:"driver"`
		DSN        string `json:"dsn"`
		AllowWrite bool   `json:"allow_write"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	c, err := a.DBStudio.AddConnection(r.Context(), body.Name, body.Driver, body.DSN, body.AllowWrite)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "db_connect_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, c)
}

func (a *App) handleToggleDBReadOnly(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ReadOnly bool `json:"read_only"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	if err := a.DBStudio.SetReadOnly(r.Context(), chi.URLParam(r, "id"), body.ReadOnly); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "db_perm_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"read_only": body.ReadOnly})
}

func (a *App) handleDBSchema(w http.ResponseWriter, r *http.Request) {
	tables, err := a.DBStudio.InspectSchema(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "schema_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"tables": tables})
}

func (a *App) handleDBQuery(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SQL            string `json:"sql"`
		AuthorizeWrite bool   `json:"authorize_write"`
		Limit          int    `json:"limit"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	res, err := a.DBStudio.ExecuteQuery(r.Context(), chi.URLParam(r, "id"), body.SQL, body.AuthorizeWrite, body.Limit)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "query_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, res)
}

func (a *App) handleDBExportCSV(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SQL string `json:"sql"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	res, err := a.DBStudio.ExecuteQuery(r.Context(), chi.URLParam(r, "id"), body.SQL, false, 500)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "csv_export_error", err.Error())
		return
	}
	csvData := a.DBStudio.ExportCSV(res)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="axiom-query-export.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(csvData))
}

func (a *App) handleDBHistory(w http.ResponseWriter, r *http.Request) {
	hist, _ := a.DBStudio.ListHistory(r.Context(), chi.URLParam(r, "id"), 30)
	if hist == nil {
		hist = []database.QueryHistoryItem{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"history": hist})
}

// --- AI, Prompts & Arena Handlers ---

func (a *App) handleListProviders(w http.ResponseWriter, r *http.Request) {
	provs, _ := a.AI.ListProviders(r.Context())
	platform.WriteJSON(w, http.StatusOK, map[string]any{"providers": provs})
}

func (a *App) handleUpdateProvider(w http.ResponseWriter, r *http.Request) {
	var p ai.Provider
	if err := platform.DecodeJSONLenient(r, &p); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	p.ID = chi.URLParam(r, "id")
	updated, err := a.AI.UpdateProvider(r.Context(), p)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "provider_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, updated)
}

func (a *App) handleListAISessions(w http.ResponseWriter, r *http.Request) {
	sess, _ := a.AI.ListSessions(r.Context())
	if sess == nil {
		sess = []ai.Session{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"sessions": sess})
}

func (a *App) handleGetAIMessages(w http.ResponseWriter, r *http.Request) {
	msgs, _ := a.AI.GetSessionMessages(r.Context(), chi.URLParam(r, "id"))
	if msgs == nil {
		msgs = []ai.ChatMessage{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (a *App) handleAIChat(w http.ResponseWriter, r *http.Request) {
	var req ai.ChatRequest
	if err := platform.DecodeJSONLenient(r, &req); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	res, err := a.AI.Complete(r.Context(), req)
	if err != nil {
		platform.WriteError(w, http.StatusBadGateway, "ai_provider_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, res)
}

func (a *App) handleAIStreamSSE(w http.ResponseWriter, r *http.Request) {
	var req ai.ChatRequest
	if err := platform.DecodeJSONLenient(r, &req); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		platform.WriteError(w, http.StatusInternalServerError, "sse_unsupported", "Streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	res, err := a.AI.Complete(r.Context(), req)
	if err != nil {
		errPayload, _ := json.Marshal(map[string]string{"error": err.Error()})
		_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", errPayload)
		flusher.Flush()
		return
	}
	// Stream clean chunks over SSE and finish with real metadata envelope
	words := strings.Split(res.Content, " ")
	for i := 0; i < len(words); i += 6 {
		end := min(len(words), i+6)
		chunk := strings.Join(words[i:end], " ")
		if end < len(words) {
			chunk += " "
		}
		ev, _ := json.Marshal(map[string]string{"delta": chunk})
		_, _ = fmt.Fprintf(w, "event: token\ndata: %s\n\n", ev)
		flusher.Flush()
	}
	donePayload, _ := json.Marshal(res)
	_, _ = fmt.Fprintf(w, "event: done\ndata: %s\n\n", donePayload)
	flusher.Flush()
}

func (a *App) handleListPrompts(w http.ResponseWriter, r *http.Request) {
	items, _ := a.AI.ListPrompts(r.Context())
	if items == nil {
		items = []ai.PromptItem{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"prompts": items})
}

func (a *App) handleSavePrompt(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ai.PromptItem
		Note string `json:"note"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	saved, err := a.AI.SavePrompt(r.Context(), body.PromptItem, body.Note)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "prompt_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, saved)
}

func (a *App) handlePromptVersions(w http.ResponseWriter, r *http.Request) {
	vers, _ := a.AI.ListPromptVersions(r.Context(), chi.URLParam(r, "id"))
	platform.WriteJSON(w, http.StatusOK, map[string]any{"versions": vers})
}

func (a *App) handleDeletePrompt(w http.ResponseWriter, r *http.Request) {
	_ = a.AI.DeletePrompt(r.Context(), chi.URLParam(r, "id"))
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (a *App) handleListArenaRuns(w http.ResponseWriter, r *http.Request) {
	runs, _ := a.AI.ListArenaRuns(r.Context())
	if runs == nil {
		runs = []ai.ArenaRun{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (a *App) handleRunArena(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PromptText       string           `json:"prompt_text"`
		SystemPrompt     string           `json:"system_prompt"`
		Targets          []ai.ArenaTarget `json:"targets"`
		CostAcknowledged bool             `json:"cost_acknowledged"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	run, err := a.AI.RunArena(r.Context(), body.PromptText, body.SystemPrompt, body.Targets, body.CostAcknowledged)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "arena_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, run)
}

func (a *App) handleRateArena(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WinnerModel string `json:"winner_model"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	_ = a.AI.RateArenaRun(r.Context(), chi.URLParam(r, "id"), body.WinnerModel)
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- MCP Handlers ---

func (a *App) handleListMCP(w http.ResponseWriter, r *http.Request) {
	items, _ := a.MCP.List(r.Context())
	if items == nil {
		items = []mcp.ServerConfig{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"servers": items})
}

func (a *App) handleRegisterMCP(w http.ResponseWriter, r *http.Request) {
	var cfg mcp.ServerConfig
	if err := platform.DecodeJSONLenient(r, &cfg); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	created, err := a.MCP.Register(r.Context(), cfg)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "mcp_register_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, created)
}

func (a *App) handleDeleteMCP(w http.ResponseWriter, r *http.Request) {
	_ = a.MCP.Delete(r.Context(), chi.URLParam(r, "id"))
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (a *App) handleDiscoverMCP(w http.ResponseWriter, r *http.Request) {
	srv, err := a.MCP.Discover(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "mcp_discover_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, srv)
}

func (a *App) handleCallMCPTool(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ToolName  string         `json:"tool_name"`
		Arguments map[string]any `json:"arguments"`
		Approved  bool           `json:"approved"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	rec, err := a.MCP.CallTool(r.Context(), chi.URLParam(r, "id"), body.ToolName, body.Arguments, body.Approved)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "mcp_call_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, rec)
}

func (a *App) handleListMCPExecs(w http.ResponseWriter, r *http.Request) {
	recs, _ := a.MCP.ListExecutions(r.Context(), chi.URLParam(r, "id"))
	if recs == nil {
		recs = []mcp.ExecutionRecord{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"executions": recs})
}

// --- Agents & Eval Lab Handlers ---

func (a *App) handleListAgents(w http.ResponseWriter, r *http.Request) {
	items, _ := a.Agents.ListAgents(r.Context())
	if items == nil {
		items = []agents.AgentDef{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"agents": items})
}

func (a *App) handleSaveAgent(w http.ResponseWriter, r *http.Request) {
	var def agents.AgentDef
	if err := platform.DecodeJSONLenient(r, &def); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	saved, err := a.Agents.SaveAgent(r.Context(), def)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "agent_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, saved)
}

func (a *App) handleDeleteAgent(w http.ResponseWriter, r *http.Request) {
	_ = a.Agents.DeleteAgent(r.Context(), chi.URLParam(r, "id"))
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (a *App) handleRunAgent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Input string `json:"input"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	run, err := a.Agents.StartRun(r.Context(), chi.URLParam(r, "id"), body.Input)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "agent_run_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, run)
}

func (a *App) handleListAgentRuns(w http.ResponseWriter, r *http.Request) {
	runs, _ := a.Agents.ListRuns(r.Context(), chi.URLParam(r, "id"))
	if runs == nil {
		runs = []agents.AgentRun{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (a *App) handleDecideAgentRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Approve bool `json:"approve"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	run, err := a.Agents.DecideRun(r.Context(), chi.URLParam(r, "runId"), body.Approve)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "agent_decide_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, run)
}

func (a *App) handleListEvalDatasets(w http.ResponseWriter, r *http.Request) {
	ds, _ := a.Agents.ListEvalDatasets(r.Context())
	if ds == nil {
		ds = []agents.EvalDataset{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"datasets": ds})
}

func (a *App) handleCreateEvalDataset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	ds, err := a.Agents.CreateEvalDataset(r.Context(), body.Name, body.Description)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "eval_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, ds)
}

func (a *App) handleAddEvalCase(w http.ResponseWriter, r *http.Request) {
	var c agents.EvalCase
	if err := platform.DecodeJSONLenient(r, &c); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	c.DatasetID = chi.URLParam(r, "id")
	saved, err := a.Agents.AddEvalCase(r.Context(), c)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "eval_case_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, saved)
}

func (a *App) handleRunEval(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProviderID       string            `json:"provider_id"`
		Model            string            `json:"model"`
		CandidateOutputs map[string]string `json:"candidate_outputs"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	run, err := a.Agents.RunEvaluation(r.Context(), chi.URLParam(r, "id"), body.ProviderID, body.Model, body.CandidateOutputs)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "eval_run_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, run)
}

func (a *App) handleListEvalRuns(w http.ResponseWriter, r *http.Request) {
	runs, _ := a.Agents.ListEvalRuns(r.Context(), chi.URLParam(r, "id"))
	if runs == nil {
		runs = []agents.EvalRun{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

// --- RAG Handlers ---

func (a *App) handleListRAGDocs(w http.ResponseWriter, r *http.Request) {
	docs, _ := a.RAG.ListDocuments(r.Context())
	if docs == nil {
		docs = []rag.Document{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"documents": docs, "supported_formats": rag.SupportedFormats()})
}

func (a *App) handleIngestRAG(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title           string `json:"title"`
		SourcePath      string `json:"source_path"`
		Content         string `json:"content"`
		ChunkChars      int    `json:"chunk_chars"`
		OverlapChars    int    `json:"overlap_chars"`
		AllowExternalAI bool   `json:"allow_external_ai"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	doc, err := a.RAG.Ingest(r.Context(), body.Title, body.SourcePath, body.Content, body.ChunkChars, body.OverlapChars, body.AllowExternalAI)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "rag_ingest_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, doc)
}

func (a *App) handleDeleteRAGDoc(w http.ResponseWriter, r *http.Request) {
	_ = a.RAG.DeleteDocument(r.Context(), chi.URLParam(r, "id"))
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (a *App) handleSearchRAG(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Query string `json:"query"`
		TopK  int    `json:"top_k"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	hits, err := a.RAG.Search(r.Context(), body.Query, body.TopK)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "rag_search_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"results": hits})
}

func (a *App) handleEvalRAG(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Queries []rag.EvalQuery `json:"queries"`
		K       int             `json:"k"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	rep, err := a.RAG.EvaluateRetrieval(r.Context(), body.Queries, body.K)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "rag_eval_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, rep)
}

func (a *App) handleRAGFormats(w http.ResponseWriter, r *http.Request) {
	platform.WriteJSON(w, http.StatusOK, map[string]any{"formats": rag.SupportedFormats()})
}

// --- Automation Handlers ---

func (a *App) handleRattleStatus(w http.ResponseWriter, r *http.Request) {
	platform.WriteJSON(w, http.StatusOK, a.Automation.RattleAdapterStatus())
}

func (a *App) handleListWorkflows(w http.ResponseWriter, r *http.Request) {
	wfs, _ := a.Automation.List(r.Context())
	if wfs == nil {
		wfs = []automation.Workflow{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"workflows": wfs,
		"rattle":    a.Automation.RattleAdapterStatus(),
	})
}

func (a *App) handleSaveWorkflow(w http.ResponseWriter, r *http.Request) {
	var wf automation.Workflow
	if err := platform.DecodeJSONLenient(r, &wf); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	saved, err := a.Automation.Save(r.Context(), wf)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "workflow_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, saved)
}

func (a *App) handleDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	_ = a.Automation.Delete(r.Context(), chi.URLParam(r, "id"))
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (a *App) handleExecuteWorkflow(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IdempotencyKey string            `json:"idempotency_key"`
		Input          map[string]string `json:"input"`
	}
	_ = platform.DecodeJSONLenient(r, &body)
	run, err := a.Automation.Execute(r.Context(), chi.URLParam(r, "id"), body.IdempotencyKey, body.Input)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "workflow_exec_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, run)
}

func (a *App) handleListWorkflowRuns(w http.ResponseWriter, r *http.Request) {
	runs, _ := a.Automation.ListRuns(r.Context(), chi.URLParam(r, "id"))
	if runs == nil {
		runs = []automation.WorkflowRun{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

// --- Security, Vault, Preferences & Backup Handlers ---

type securityFinding struct {
	ID          string `json:"id"`
	ProjectID   string `json:"project_id"`
	Category    string `json:"category"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Location    string `json:"location"`
	Detail      string `json:"detail"`
	Remediation string `json:"remediation"`
	CreatedAt   string `json:"created_at"`
}

func (a *App) handleSecurityOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := a.Store.DB.QueryContext(ctx, `
		SELECT id, COALESCE(project_id,''), category, severity, title, location, detail, remediation, created_at
		FROM security_findings WHERE resolved = 0 ORDER BY created_at DESC LIMIT 100
	`)
	findings := []securityFinding{}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var f securityFinding
			if err := rows.Scan(&f.ID, &f.ProjectID, &f.Category, &f.Severity, &f.Title, &f.Location, &f.Detail, &f.Remediation, &f.CreatedAt); err == nil {
				findings = append(findings, f)
			}
		}
	}
	secrets, _ := a.Vault.List(ctx)
	if secrets == nil {
		secrets = []vault.SecretMeta{}
	}
	checks := []map[string]any{
		{"name": "Loopback Network Binding", "status": a.Config.Host == "127.0.0.1" || a.Config.Host == "localhost", "detail": "Bound to " + a.Config.Addr()},
		{"name": "Vault Encryption (AES-256-GCM)", "status": true, "detail": "Key source: " + a.Vault.KeySource() + " (encryption alone does not guarantee full system security)"},
		{"name": "CSRF & HttpOnly Session Protection", "status": true, "detail": "SameSite=Strict session cookie + X-AXIOM-CSRF header required on mutations"},
		{"name": "SSRF Outbound Guard", "status": true, "detail": "Private, loopback, link-local, and cloud metadata ranges blocked unless explicitly allowlisted"},
		{"name": "Strict Content Security Policy", "status": true, "detail": "script-src 'self' 'wasm-unsafe-eval'; frame-ancestors 'none'"},
	}

	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"findings":                findings,
		"vault_secrets":           secrets,
		"posture_checks":          checks,
		"allowed_local_endpoints": a.APIStudio.AllowedLocalEndpoints(ctx),
		"recent_audit":            a.queryRecentAudits(ctx, 25),
	})
}

func (a *App) handleListVault(w http.ResponseWriter, r *http.Request) {
	items, err := a.Vault.List(r.Context())
	if err != nil {
		platform.WriteError(w, http.StatusInternalServerError, "vault_error", err.Error())
		return
	}
	if items == nil {
		items = []vault.SecretMeta{}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"secrets": items, "key_source": a.Vault.KeySource()})
}

func (a *App) handleSetVault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string `json:"name"`
		Scope string `json:"scope"`
		Value string `json:"value"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	meta, err := a.Vault.Set(r.Context(), body.Name, body.Scope, body.Value)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "vault_set_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusCreated, meta)
}

func (a *App) handleDeleteVault(w http.ResponseWriter, r *http.Request) {
	if err := a.Vault.Delete(r.Context(), chi.URLParam(r, "name")); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "vault_delete_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

type auditItem struct {
	ID           string `json:"id"`
	Actor        string `json:"actor"`
	Action       string `json:"action"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	Status       string `json:"status"`
	Summary      string `json:"summary"`
	CreatedAt    string `json:"created_at"`
}

func (a *App) handleListAudit(w http.ResponseWriter, r *http.Request) {
	platform.WriteJSON(w, http.StatusOK, map[string]any{"events": a.queryRecentAudits(r.Context(), 60)})
}

func (a *App) queryRecentAudits(ctx context.Context, limit int) []auditItem {
	rows, err := a.Store.DB.QueryContext(ctx, `
		SELECT id, actor, action, resource_type, resource_id, status, summary, created_at
		FROM audit_events ORDER BY created_at DESC LIMIT ?
	`, limit)
	if err != nil {
		return []auditItem{}
	}
	defer rows.Close()
	out := []auditItem{}
	for rows.Next() {
		var it auditItem
		if err := rows.Scan(&it.ID, &it.Actor, &it.Action, &it.ResourceType, &it.ResourceID, &it.Status, &it.Summary, &it.CreatedAt); err == nil {
			out = append(out, it)
		}
	}
	return out
}

func (a *App) countOpenFindings(ctx context.Context) int {
	var c int
	_ = a.Store.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM security_findings WHERE resolved = 0`).Scan(&c)
	return c
}

func (a *App) handleGetPreferences(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Store.DB.QueryContext(r.Context(), `SELECT key, value_json FROM app_preferences`)
	prefs := map[string]any{}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err == nil {
				var parsed any
				if json.Unmarshal([]byte(v), &parsed) == nil {
					prefs[k] = parsed
				} else {
					prefs[k] = v
				}
			}
		}
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"preferences": prefs})
}

func (a *App) handlePutPreference(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key   string `json:"key"`
		Value any    `json:"value"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil || strings.TrimSpace(body.Key) == "" {
		platform.WriteError(w, http.StatusBadRequest, "bad_pref", "Preference key and value required")
		return
	}
	raw, _ := json.Marshal(body.Value)
	_, err := a.Store.DB.ExecContext(r.Context(), `
		INSERT INTO app_preferences (key, value_json, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at
	`, strings.TrimSpace(body.Key), string(raw), platform.NowUTC())
	if err != nil {
		platform.WriteError(w, http.StatusInternalServerError, "pref_error", err.Error())
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"key": body.Key, "value": body.Value})
}

func (a *App) handleBackup(w http.ResponseWriter, r *http.Request) {
	backupDir := filepath.Join(a.Config.DataDir, "backups")
	filename := fmt.Sprintf("axiom-backup-%s.db", time.Now().UTC().Format("20060102T150405Z"))
	dest := filepath.Join(backupDir, filename)
	if err := a.Store.CreateBackup(r.Context(), dest); err != nil {
		platform.WriteError(w, http.StatusInternalServerError, "backup_error", err.Error())
		return
	}
	info, _ := os.Stat(dest)
	var size int64
	if info != nil {
		size = info.Size()
	}
	a.Store.RecordAudit(r.Context(), "system.backup", "database", filename, "ok", fmt.Sprintf("Created verified SQLite backup (%d bytes)", size))
	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"filename":   filename,
		"path":       dest,
		"size_bytes": size,
		"integrity":  "ok",
	})
}

func (a *App) handleRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BackupPath string `json:"backup_path"`
	}
	if err := platform.DecodeJSONLenient(r, &body); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "bad_json", err.Error())
		return
	}
	backupDir := filepath.Join(a.Config.DataDir, "backups")
	safePath, err := security.ValidatePathInsideRoot(backupDir, body.BackupPath)
	if err != nil {
		platform.WriteError(w, http.StatusForbidden, "restore_path_denied", "Restore path must reside inside AXIOM backups directory: "+err.Error())
		return
	}
	recoveryDir := filepath.Join(a.Config.DataDir, "recovery")
	recoveryPath, err := a.Store.RestoreFrom(r.Context(), safePath, recoveryDir)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "restore_error", err.Error())
		return
	}
	a.Store.RecordAudit(r.Context(), "system.restore", "database", filepath.Base(safePath), "ok", "Restored validated backup (recovery snapshot saved)")
	platform.WriteJSON(w, http.StatusOK, map[string]any{
		"restored":          true,
		"recovery_snapshot": recoveryPath,
	})
}

var _ = io.EOF
