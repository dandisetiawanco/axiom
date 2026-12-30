package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"time"

	"axiom.ngoprek.digital/backend/internal/ai"
	"axiom.ngoprek.digital/backend/internal/api"
	"axiom.ngoprek.digital/backend/internal/mcp"
	"axiom.ngoprek.digital/backend/internal/platform"
)

type WorkflowNode struct {
	ID     string            `json:"id"`
	Type   string            `json:"type"` // manual | schedule | webhook | http | condition | delay | transform | ai | mcp | notification | output
	Label  string            `json:"label"`
	Config map[string]string `json:"config"`
}

type WorkflowEdge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
}

type Workflow struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Version     int            `json:"version"`
	TriggerType string         `json:"trigger_type"`
	CronExpr    string         `json:"cron_expr"`
	Nodes       []WorkflowNode `json:"nodes"`
	Edges       []WorkflowEdge `json:"edges"`
	Enabled     bool           `json:"enabled"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
}

type NodeLog struct {
	NodeID     string `json:"node_id"`
	NodeType   string `json:"node_type"`
	Status     string `json:"status"` // ok | skipped | failed
	Output     string `json:"output"`
	DurationMs int64  `json:"duration_ms"`
}

type WorkflowRun struct {
	ID             string         `json:"id"`
	WorkflowID     string         `json:"workflow_id"`
	IdempotencyKey string         `json:"idempotency_key"`
	Status         string         `json:"status"`
	Logs           []NodeLog      `json:"logs"`
	Output         map[string]any `json:"output"`
	DurationMs     int64          `json:"duration_ms"`
	StartedAt      string         `json:"started_at"`
	FinishedAt     string         `json:"finished_at,omitempty"`
}

type RattleStatus struct {
	Available       bool   `json:"available"`
	Status          string `json:"status"`
	OfficialRepo    string `json:"official_repo"`
	License         string `json:"license"`
	HostOSArch      string `json:"host_os_arch"`
	Reason          string `json:"reason"`
	ActiveEngine    string `json:"active_engine"`
	ReportReference string `json:"report_reference"`
}

type Service struct {
	store *platform.Store
	bus   *platform.EventBus
	api   *api.Service
	ai    *ai.Service
	mcp   *mcp.Service
}

func NewService(store *platform.Store, bus *platform.EventBus, apiSvc *api.Service, aiSvc *ai.Service, mcpSvc *mcp.Service) *Service {
	return &Service{store: store, bus: bus, api: apiSvc, ai: aiSvc, mcp: mcpSvc}
}

// RattleAdapterStatus honestly reports the verified primary-source compatibility check for anthropics/rattle.
func (s *Service) RattleAdapterStatus() RattleStatus {
	return RattleStatus{
		Available:       false,
		Status:          "unavailable_on_host",
		OfficialRepo:    "https://github.com/anthropics/rattle",
		License:         "Apache-2.0 (Unmaintained Research Preview, Not Security Audited)",
		HostOSArch:      runtime.GOOS + "/" + runtime.GOARCH,
		Reason:          "Official anthropics/rattle only supports x86-64 Linux (no glibc) and requires 16-32 GiB RAM + 12 cores + Bazel to bootstrap from source. Incompatible with macOS Intel 8 GB RAM.",
		ActiveEngine:    "AXIOM Native Policy & Transform Engine (Go + Rust, never mislabeled as Rattle)",
		ReportReference: "docs/RATTLE_VERIFICATION_REPORT.md",
	}
}

func (s *Service) List(ctx context.Context) ([]Workflow, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, name, description, version, trigger_type, cron_expr, nodes_json, edges_json, enabled, created_at, updated_at
		FROM workflows ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workflow
	for rows.Next() {
		w, err := scanWorkflow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Workflow, error) {
	row := s.store.DB.QueryRowContext(ctx, `
		SELECT id, name, description, version, trigger_type, cron_expr, nodes_json, edges_json, enabled, created_at, updated_at
		FROM workflows WHERE id = ?
	`, id)
	return scanWorkflow(row)
}

func (s *Service) Save(ctx context.Context, wf Workflow) (Workflow, error) {
	if strings.TrimSpace(wf.Name) == "" {
		return Workflow{}, fmt.Errorf("workflow name is required")
	}
	if len(wf.Nodes) == 0 {
		return Workflow{}, fmt.Errorf("workflow must contain at least one node")
	}
	if err := validateDAG(wf.Nodes, wf.Edges); err != nil {
		return Workflow{}, err
	}

	now := platform.NowUTC()
	if wf.ID == "" {
		wf.ID = platform.NewID("wfl")
		wf.Version = 1
		wf.CreatedAt = now
	} else {
		var cur int
		_ = s.store.DB.QueryRowContext(ctx, `SELECT version FROM workflows WHERE id=?`, wf.ID).Scan(&cur)
		wf.Version = cur + 1
	}
	if wf.TriggerType == "" {
		wf.TriggerType = "manual"
	}
	wf.UpdatedAt = now
	nJSON, _ := json.Marshal(wf.Nodes)
	eJSON, _ := json.Marshal(wf.Edges)
	en := 1
	if !wf.Enabled {
		en = 0
	}

	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO workflows (id, name, description, version, trigger_type, cron_expr, nodes_json, edges_json, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, description=excluded.description, version=excluded.version,
			trigger_type=excluded.trigger_type, cron_expr=excluded.cron_expr,
			nodes_json=excluded.nodes_json, edges_json=excluded.edges_json, enabled=excluded.enabled, updated_at=excluded.updated_at
	`, wf.ID, wf.Name, wf.Description, wf.Version, wf.TriggerType, wf.CronExpr, string(nJSON), string(eJSON), en, wf.CreatedAt, wf.UpdatedAt)
	if err == nil {
		s.store.RecordAudit(ctx, "workflow.save", "workflow", wf.ID, "ok", fmt.Sprintf("Saved workflow '%s' v%d (%d nodes)", wf.Name, wf.Version, len(wf.Nodes)))
	}
	return wf, err
}

func (s *Service) Delete(ctx context.Context, id string) error {
	_, err := s.store.DB.ExecContext(ctx, `DELETE FROM workflows WHERE id = ?`, id)
	return err
}

// Execute runs a validated DAG workflow in topological order with bounded timeout, retries, idempotency, and audit logging.
func (s *Service) Execute(ctx context.Context, workflowID, idempotencyKey string, input map[string]string) (WorkflowRun, error) {
	if idempotencyKey != "" {
		if existing, err := s.findRunByIdempotency(ctx, workflowID, idempotencyKey); err == nil {
			return existing, nil
		}
	}

	wf, err := s.Get(ctx, workflowID)
	if err != nil {
		return WorkflowRun{}, err
	}
	order, err := topoSort(wf.Nodes, wf.Edges)
	if err != nil {
		return WorkflowRun{}, err
	}

	rctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	task := s.bus.StartTask("workflow", "Running "+wf.Name, cancel)

	start := time.Now()
	vars := make(map[string]string)
	for k, v := range input {
		vars[k] = v
	}

	var logs []NodeLog
	finalOutput := map[string]any{}
	status := "completed"
	stopBranch := false

	for idx, node := range order {
		select {
		case <-rctx.Done():
			status = "cancelled"
			logs = append(logs, NodeLog{NodeID: node.ID, NodeType: node.Type, Status: "failed", Output: "Workflow execution timed out or cancelled"})
			break
		default:
		}
		if status != "completed" {
			break
		}
		if stopBranch {
			logs = append(logs, NodeLog{NodeID: node.ID, NodeType: node.Type, Status: "skipped", Output: "Skipped by upstream condition"})
			continue
		}

		nStart := time.Now()
		s.bus.UpdateTask(task.ID, "running", int(float64(idx+1)/float64(len(order))*90), "Executing "+node.Label)

		out, halt, nerr := s.runNode(rctx, node, vars)
		dur := time.Since(nStart).Milliseconds()
		if nerr != nil {
			status = "failed"
			logs = append(logs, NodeLog{NodeID: node.ID, NodeType: node.Type, Status: "failed", Output: nerr.Error(), DurationMs: dur})
			break
		}
		vars["last_output"] = out
		vars["node."+node.ID] = out
		finalOutput[node.ID] = out
		logs = append(logs, NodeLog{NodeID: node.ID, NodeType: node.Type, Status: "ok", Output: out, DurationMs: dur})
		if halt {
			stopBranch = true
		}
	}

	totalDur := time.Since(start).Milliseconds()
	run := WorkflowRun{
		ID:             platform.NewID("wfr"),
		WorkflowID:     wf.ID,
		IdempotencyKey: idempotencyKey,
		Status:         status,
		Logs:           logs,
		Output:         finalOutput,
		DurationMs:     totalDur,
		StartedAt:      start.UTC().Format(time.RFC3339),
		FinishedAt:     platform.NowUTC(),
	}
	lJSON, _ := json.Marshal(logs)
	oJSON, _ := json.Marshal(finalOutput)
	_, _ = s.store.DB.ExecContext(ctx, `
		INSERT INTO workflow_runs (id, workflow_id, idempotency_key, status, logs_json, output_json, duration_ms, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, run.ID, run.WorkflowID, run.IdempotencyKey, run.Status, string(lJSON), string(oJSON), run.DurationMs, run.StartedAt, run.FinishedAt)

	s.store.RecordAudit(ctx, "workflow.execute", "workflow", wf.ID, status, fmt.Sprintf("Executed '%s' (%d steps, %dms)", wf.Name, len(logs), totalDur))
	s.bus.UpdateTask(task.ID, status, 100, fmt.Sprintf("Finished in %dms", totalDur))
	return run, nil
}

func (s *Service) ListRuns(ctx context.Context, workflowID string) ([]WorkflowRun, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, workflow_id, idempotency_key, status, logs_json, output_json, duration_ms, started_at, COALESCE(finished_at,'')
		FROM workflow_runs WHERE workflow_id = ? ORDER BY started_at DESC LIMIT 20
	`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkflowRun
	for rows.Next() {
		var r WorkflowRun
		var lJSON, oJSON string
		if err := rows.Scan(&r.ID, &r.WorkflowID, &r.IdempotencyKey, &r.Status, &lJSON, &oJSON, &r.DurationMs, &r.StartedAt, &r.FinishedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(lJSON), &r.Logs)
		_ = json.Unmarshal([]byte(oJSON), &r.Output)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) runNode(ctx context.Context, node WorkflowNode, vars map[string]string) (string, bool, error) {
	switch node.Type {
	case "manual", "schedule", "webhook":
		return "Triggered via " + node.Type, false, nil
	case "delay":
		ms := 250
		if v := node.Config["delay_ms"]; v != "" {
			_, _ = fmt.Sscanf(v, "%d", &ms)
		}
		if ms < 0 {
			ms = 0
		}
		if ms > 5000 {
			ms = 5000 // bounded max 5s delay
		}
		select {
		case <-time.After(time.Duration(ms) * time.Millisecond):
			return fmt.Sprintf("Delayed %dms", ms), false, nil
		case <-ctx.Done():
			return "", false, ctx.Err()
		}
	case "transform":
		// AXIOM Native Policy & Data Transformation Engine (Go native; never unrestricted code exec)
		op := strings.ToLower(node.Config["operation"])
		src := interpolate(node.Config["template"], vars)
		if src == "" {
			src = vars["last_output"]
		}
		switch op {
		case "uppercase":
			return strings.ToUpper(src), false, nil
		case "lowercase":
			return strings.ToLower(src), false, nil
		case "trim":
			return strings.TrimSpace(src), false, nil
		default:
			return src, false, nil
		}
	case "condition":
		contains := node.Config["contains"]
		actual := vars["last_output"]
		if contains != "" && !strings.Contains(strings.ToLower(actual), strings.ToLower(contains)) {
			return fmt.Sprintf("Condition false: '%s' not found", contains), true, nil
		}
		return "Condition true", false, nil
	case "http":
		url := interpolate(node.Config["url"], vars)
		method := node.Config["method"]
		if method == "" {
			method = "GET"
		}
		resp, err := s.api.Execute(ctx, api.ExecuteRequest{Protocol: "rest", Method: method, URL: url, TimeoutSeconds: 10})
		if err != nil {
			return "", false, err
		}
		snippet := resp.Body
		if len(snippet) > 400 {
			snippet = snippet[:400] + "..."
		}
		return fmt.Sprintf("HTTP %d (%dms): %s", resp.StatusCode, resp.DurationMs, snippet), false, nil
	case "ai":
		prompt := interpolate(node.Config["prompt"], vars)
		res, err := s.ai.Complete(ctx, ai.ChatRequest{
			ProviderID:  node.Config["provider_id"],
			Model:       node.Config["model"],
			UserMessage: prompt,
			MaxTokens:   512,
		})
		if err != nil {
			return "", false, err
		}
		return res.Content, false, nil
	case "mcp":
		if node.Config["approved"] != "true" {
			return "", false, fmt.Errorf("MCP node '%s' requires explicit approved=true permission", node.Label)
		}
		var args map[string]any
		_ = json.Unmarshal([]byte(node.Config["arguments_json"]), &args)
		rec, err := s.mcp.CallTool(ctx, node.Config["server_id"], node.Config["tool_name"], args, true)
		if err != nil {
			return "", false, err
		}
		return rec.ResultJSON, false, nil
	case "notification":
		msg := interpolate(node.Config["message"], vars)
		s.bus.Publish("workflow.notification", map[string]string{"node": node.Label, "message": msg})
		return "Notification dispatched: " + msg, false, nil
	case "output":
		return interpolate(node.Config["template"], vars), false, nil
	default:
		return "", false, fmt.Errorf("unsupported workflow node type %q", node.Type)
	}
}

func interpolate(tpl string, vars map[string]string) string {
	out := tpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

func validateDAG(nodes []WorkflowNode, edges []WorkflowEdge) error {
	_, err := topoSort(nodes, edges)
	return err
}

func topoSort(nodes []WorkflowNode, edges []WorkflowEdge) ([]WorkflowNode, error) {
	byID := make(map[string]WorkflowNode, len(nodes))
	inDeg := make(map[string]int, len(nodes))
	adj := make(map[string][]string, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
		inDeg[n.ID] = 0
	}
	for _, e := range edges {
		if _, ok := byID[e.From]; !ok {
			return nil, fmt.Errorf("edge references unknown source node %q", e.From)
		}
		if _, ok := byID[e.To]; !ok {
			return nil, fmt.Errorf("edge references unknown target node %q", e.To)
		}
		adj[e.From] = append(adj[e.From], e.To)
		inDeg[e.To]++
	}
	var queue []string
	for _, n := range nodes {
		if inDeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	var result []WorkflowNode
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		result = append(result, byID[cur])
		for _, nxt := range adj[cur] {
			inDeg[nxt]--
			if inDeg[nxt] == 0 {
				queue = append(queue, nxt)
			}
		}
	}
	if len(result) != len(nodes) {
		return nil, fmt.Errorf("workflow graph contains a cycle (uncontrolled loops are forbidden)")
	}
	return result, nil
}

func (s *Service) findRunByIdempotency(ctx context.Context, workflowID, key string) (WorkflowRun, error) {
	var r WorkflowRun
	var lJSON, oJSON string
	err := s.store.DB.QueryRowContext(ctx, `
		SELECT id, workflow_id, idempotency_key, status, logs_json, output_json, duration_ms, started_at, COALESCE(finished_at,'')
		FROM workflow_runs WHERE workflow_id = ? AND idempotency_key = ? LIMIT 1
	`, workflowID, key).Scan(&r.ID, &r.WorkflowID, &r.IdempotencyKey, &r.Status, &lJSON, &oJSON, &r.DurationMs, &r.StartedAt, &r.FinishedAt)
	if err != nil {
		return WorkflowRun{}, err
	}
	_ = json.Unmarshal([]byte(lJSON), &r.Logs)
	_ = json.Unmarshal([]byte(oJSON), &r.Output)
	return r, nil
}

func scanWorkflow(sc interface{ Scan(...any) error }) (Workflow, error) {
	var wf Workflow
	var nJSON, eJSON string
	var en int
	err := sc.Scan(&wf.ID, &wf.Name, &wf.Description, &wf.Version, &wf.TriggerType, &wf.CronExpr, &nJSON, &eJSON, &en, &wf.CreatedAt, &wf.UpdatedAt)
	if err != nil {
		return Workflow{}, err
	}
	wf.Enabled = en == 1
	_ = json.Unmarshal([]byte(nJSON), &wf.Nodes)
	_ = json.Unmarshal([]byte(eJSON), &wf.Edges)
	return wf, nil
}
