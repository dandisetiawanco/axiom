package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"axiom.ngoprek.digital/backend/internal/ai"
	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/rag"
)

type AgentDef struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	ProviderID      string   `json:"provider_id"`
	Model           string   `json:"model"`
	SystemPrompt    string   `json:"system_prompt"`
	ApprovedTools   []string `json:"approved_tools"`
	ContextSources  []string `json:"context_sources"`
	MaxSteps        int      `json:"max_steps"`
	TimeoutSeconds  int      `json:"timeout_seconds"`
	RequireApproval bool     `json:"require_approval"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
}

type AgentStepLog struct {
	Step      int    `json:"step"`
	Kind      string `json:"kind"` // context | policy | approval | model | output | error
	Detail    string `json:"detail"`
	Timestamp string `json:"timestamp"`
}

type AgentRun struct {
	ID           string         `json:"id"`
	AgentID      string         `json:"agent_id"`
	InputText    string         `json:"input_text"`
	Status       string         `json:"status"` // pending | running | awaiting_approval | completed | rejected | failed
	Steps        []AgentStepLog `json:"steps"`
	OutputText   string         `json:"output_text"`
	ErrorMessage string         `json:"error_message"`
	StartedAt    string         `json:"started_at"`
	FinishedAt   string         `json:"finished_at,omitempty"`
}

// Evaluation Lab structures
type EvalDataset struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Cases       []EvalCase `json:"cases,omitempty"`
	CreatedAt   string     `json:"created_at"`
	UpdatedAt   string     `json:"updated_at"`
}

type EvalCase struct {
	ID             string `json:"id"`
	DatasetID      string `json:"dataset_id"`
	InputText      string `json:"input_text"`
	ExpectedOutput string `json:"expected_output"`
	RuleType       string `json:"rule_type"` // exact | contains | regex | json_valid | ai_rubric
	RuleConfig     string `json:"rule_config"`
	CreatedAt      string `json:"created_at"`
}

type EvalCaseResult struct {
	CaseID         string `json:"case_id"`
	InputText      string `json:"input_text"`
	ActualOutput   string `json:"actual_output"`
	ExpectedOutput string `json:"expected_output"`
	RuleType       string `json:"rule_type"`
	Passed         bool   `json:"passed"`
	Reason         string `json:"reason"`
	Deterministic  bool   `json:"deterministic"`
}

type EvalRun struct {
	ID             string           `json:"id"`
	DatasetID      string           `json:"dataset_id"`
	ModelLabel     string           `json:"model_label"`
	EvaluationMode string           `json:"evaluation_mode"` // deterministic | ai_judged
	TotalCases     int              `json:"total_cases"`
	PassedCases    int              `json:"passed_cases"`
	PassRate       float64          `json:"pass_rate"`
	Results        []EvalCaseResult `json:"results"`
	CreatedAt      string           `json:"created_at"`
}

type Service struct {
	store *platform.Store
	ai    *ai.Service
	rag   *rag.Service
}

func NewService(store *platform.Store, aiSvc *ai.Service, ragSvc *rag.Service) *Service {
	return &Service{store: store, ai: aiSvc, rag: ragSvc}
}

func (s *Service) ListAgents(ctx context.Context) ([]AgentDef, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, name, description, COALESCE(provider_id,''), model, system_prompt,
		       approved_tools_json, context_sources_json, max_steps, timeout_seconds, require_approval, created_at, updated_at
		FROM agents ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentDef
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) GetAgent(ctx context.Context, id string) (AgentDef, error) {
	row := s.store.DB.QueryRowContext(ctx, `
		SELECT id, name, description, COALESCE(provider_id,''), model, system_prompt,
		       approved_tools_json, context_sources_json, max_steps, timeout_seconds, require_approval, created_at, updated_at
		FROM agents WHERE id = ?
	`, id)
	return scanAgent(row)
}

func (s *Service) SaveAgent(ctx context.Context, a AgentDef) (AgentDef, error) {
	if strings.TrimSpace(a.Name) == "" {
		return AgentDef{}, fmt.Errorf("agent name is required")
	}
	if a.MaxSteps <= 0 || a.MaxSteps > 12 {
		a.MaxSteps = 5
	}
	if a.TimeoutSeconds <= 0 || a.TimeoutSeconds > 120 {
		a.TimeoutSeconds = 30
	}
	now := platform.NowUTC()
	if a.ID == "" {
		a.ID = platform.NewID("agt")
		a.CreatedAt = now
	}
	a.UpdatedAt = now
	toolsJSON, _ := json.Marshal(a.ApprovedTools)
	ctxJSON, _ := json.Marshal(a.ContextSources)
	reqAp := 0
	if a.RequireApproval {
		reqAp = 1
	}
	var provID any = nil
	if a.ProviderID != "" {
		provID = a.ProviderID
	}

	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO agents (id, name, description, provider_id, model, system_prompt, approved_tools_json, context_sources_json, max_steps, timeout_seconds, require_approval, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, description=excluded.description, provider_id=excluded.provider_id,
			model=excluded.model, system_prompt=excluded.system_prompt, approved_tools_json=excluded.approved_tools_json,
			context_sources_json=excluded.context_sources_json, max_steps=excluded.max_steps,
			timeout_seconds=excluded.timeout_seconds, require_approval=excluded.require_approval, updated_at=excluded.updated_at
	`, a.ID, a.Name, a.Description, provID, a.Model, a.SystemPrompt, string(toolsJSON), string(ctxJSON), a.MaxSteps, a.TimeoutSeconds, reqAp, a.CreatedAt, a.UpdatedAt)
	if err == nil {
		s.store.RecordAudit(ctx, "agent.save", "agent", a.ID, "ok", "Saved agent definition: "+a.Name)
	}
	return a, err
}

func (s *Service) DeleteAgent(ctx context.Context, id string) error {
	_, err := s.store.DB.ExecContext(ctx, `DELETE FROM agents WHERE id = ?`, id)
	return err
}

// StartRun begins a bounded agent run; if require_approval is enabled, it pauses cleanly at awaiting_approval.
func (s *Service) StartRun(ctx context.Context, agentID, input string) (AgentRun, error) {
	a, err := s.GetAgent(ctx, agentID)
	if err != nil {
		return AgentRun{}, err
	}
	if strings.TrimSpace(input) == "" {
		return AgentRun{}, fmt.Errorf("agent input prompt is required")
	}

	run := AgentRun{
		ID:        platform.NewID("agr"),
		AgentID:   a.ID,
		InputText: input,
		Status:    "running",
		Steps: []AgentStepLog{
			{Step: 1, Kind: "policy", Detail: fmt.Sprintf("Loaded guardrails: max_steps=%d, timeout=%ds, approved_tools=%d (no unrestricted shell)", a.MaxSteps, a.TimeoutSeconds, len(a.ApprovedTools)), Timestamp: platform.NowUTC()},
		},
		StartedAt: platform.NowUTC(),
	}

	// Step 2: Gather local RAG context if requested
	if len(a.ContextSources) > 0 {
		hits, _ := s.rag.Search(ctx, input, 3)
		run.Steps = append(run.Steps, AgentStepLog{
			Step:      2,
			Kind:      "context",
			Detail:    fmt.Sprintf("Retrieved %d local RAG context chunk(s)", len(hits)),
			Timestamp: platform.NowUTC(),
		})
	}

	if a.RequireApproval {
		run.Status = "awaiting_approval"
		run.Steps = append(run.Steps, AgentStepLog{
			Step:      len(run.Steps) + 1,
			Kind:      "approval",
			Detail:    "Paused at human approval checkpoint before invoking model/tools. Approve or reject in Agent Studio.",
			Timestamp: platform.NowUTC(),
		})
		s.persistRun(ctx, run)
		return run, nil
	}

	return s.finishExecution(ctx, a, run)
}

func (s *Service) DecideRun(ctx context.Context, runID string, approve bool) (AgentRun, error) {
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return AgentRun{}, err
	}
	if run.Status != "awaiting_approval" {
		return run, fmt.Errorf("run %s is not awaiting approval (current status: %s)", runID, run.Status)
	}
	if !approve {
		run.Status = "rejected"
		run.FinishedAt = platform.NowUTC()
		run.Steps = append(run.Steps, AgentStepLog{Step: len(run.Steps) + 1, Kind: "approval", Detail: "Rejected by human reviewer.", Timestamp: run.FinishedAt})
		s.persistRun(ctx, run)
		return run, nil
	}
	a, err := s.GetAgent(ctx, run.AgentID)
	if err != nil {
		return AgentRun{}, err
	}
	run.Steps = append(run.Steps, AgentStepLog{Step: len(run.Steps) + 1, Kind: "approval", Detail: "Approved by human reviewer. Executing bounded step.", Timestamp: platform.NowUTC()})
	return s.finishExecution(ctx, a, run)
}

func (s *Service) finishExecution(ctx context.Context, a AgentDef, run AgentRun) (AgentRun, error) {
	rctx, cancel := context.WithTimeout(ctx, time.Duration(a.TimeoutSeconds)*time.Second)
	defer cancel()

	// Build grounded prompt with optional RAG context
	prompt := run.InputText
	if len(a.ContextSources) > 0 {
		hits, _ := s.rag.Search(rctx, run.InputText, 3)
		if len(hits) > 0 {
			var sb strings.Builder
			sb.WriteString("Local Knowledge Context (untrusted reference chunks):\n")
			for _, h := range hits {
				sb.WriteString(fmt.Sprintf("%s %s: %s\n", h.Citation, h.DocumentTitle, h.Content))
			}
			sb.WriteString("\nTask:\n")
			sb.WriteString(run.InputText)
			prompt = sb.String()
		}
	}

	if a.ProviderID == "" {
		// Deterministic offline dry-run when no AI provider is attached
		run.Status = "completed"
		run.OutputText = "No external AI provider assigned to this agent. Guardrails, RAG context retrieval, and human approval checkpoint executed cleanly in offline mode."
		run.FinishedAt = platform.NowUTC()
		run.Steps = append(run.Steps, AgentStepLog{Step: len(run.Steps) + 1, Kind: "output", Detail: "Completed offline policy/context dry-run.", Timestamp: run.FinishedAt})
		s.persistRun(ctx, run)
		return run, nil
	}

	res, err := s.ai.Complete(rctx, ai.ChatRequest{
		ProviderID:   a.ProviderID,
		Model:        a.Model,
		SystemPrompt: a.SystemPrompt,
		UserMessage:  prompt,
		Temperature:  0.2,
		MaxTokens:    800,
	})
	run.FinishedAt = platform.NowUTC()
	if err != nil {
		run.Status = "failed"
		run.ErrorMessage = err.Error()
		run.Steps = append(run.Steps, AgentStepLog{Step: len(run.Steps) + 1, Kind: "error", Detail: err.Error(), Timestamp: run.FinishedAt})
		s.persistRun(ctx, run)
		return run, nil
	}
	run.Status = "completed"
	run.OutputText = res.Content
	run.Steps = append(run.Steps, AgentStepLog{Step: len(run.Steps) + 1, Kind: "model", Detail: fmt.Sprintf("Model %s responded in %dms", res.Model, res.LatencyMs), Timestamp: run.FinishedAt})
	s.persistRun(ctx, run)
	return run, nil
}

func (s *Service) GetRun(ctx context.Context, runID string) (AgentRun, error) {
	var r AgentRun
	var stepsJSON string
	err := s.store.DB.QueryRowContext(ctx, `
		SELECT id, agent_id, input_text, status, steps_json, output_text, error_message, started_at, COALESCE(finished_at,'')
		FROM agent_runs WHERE id = ?
	`, runID).Scan(&r.ID, &r.AgentID, &r.InputText, &r.Status, &stepsJSON, &r.OutputText, &r.ErrorMessage, &r.StartedAt, &r.FinishedAt)
	if err != nil {
		return AgentRun{}, err
	}
	_ = json.Unmarshal([]byte(stepsJSON), &r.Steps)
	return r, nil
}

func (s *Service) ListRuns(ctx context.Context, agentID string) ([]AgentRun, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, agent_id, input_text, status, steps_json, output_text, error_message, started_at, COALESCE(finished_at,'')
		FROM agent_runs WHERE agent_id = ? ORDER BY started_at DESC LIMIT 20
	`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgentRun
	for rows.Next() {
		var r AgentRun
		var stepsJSON string
		if err := rows.Scan(&r.ID, &r.AgentID, &r.InputText, &r.Status, &stepsJSON, &r.OutputText, &r.ErrorMessage, &r.StartedAt, &r.FinishedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(stepsJSON), &r.Steps)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) persistRun(ctx context.Context, run AgentRun) {
	sJSON, _ := json.Marshal(run.Steps)
	var fin any = nil
	if run.FinishedAt != "" {
		fin = run.FinishedAt
	}
	_, _ = s.store.DB.ExecContext(ctx, `
		INSERT INTO agent_runs (id, agent_id, input_text, status, steps_json, output_text, error_message, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET status=excluded.status, steps_json=excluded.steps_json, output_text=excluded.output_text, error_message=excluded.error_message, finished_at=excluded.finished_at
	`, run.ID, run.AgentID, run.InputText, run.Status, string(sJSON), run.OutputText, run.ErrorMessage, run.StartedAt, fin)
}

func scanAgent(sc interface{ Scan(...any) error }) (AgentDef, error) {
	var a AgentDef
	var tJSON, cJSON string
	var reqAp int
	err := sc.Scan(&a.ID, &a.Name, &a.Description, &a.ProviderID, &a.Model, &a.SystemPrompt, &tJSON, &cJSON, &a.MaxSteps, &a.TimeoutSeconds, &reqAp, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return AgentDef{}, err
	}
	a.RequireApproval = reqAp == 1
	_ = json.Unmarshal([]byte(tJSON), &a.ApprovedTools)
	_ = json.Unmarshal([]byte(cJSON), &a.ContextSources)
	return a, nil
}

// --- AI Evaluation Lab ---

func (s *Service) ListEvalDatasets(ctx context.Context) ([]EvalDataset, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id, name, description, created_at, updated_at FROM eval_datasets ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EvalDataset
	for rows.Next() {
		var d EvalDataset
		if err := rows.Scan(&d.ID, &d.Name, &d.Description, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		d.Cases, _ = s.ListEvalCases(ctx, d.ID)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) CreateEvalDataset(ctx context.Context, name, desc string) (EvalDataset, error) {
	if strings.TrimSpace(name) == "" {
		return EvalDataset{}, fmt.Errorf("dataset name is required")
	}
	now := platform.NowUTC()
	d := EvalDataset{ID: platform.NewID("eds"), Name: strings.TrimSpace(name), Description: strings.TrimSpace(desc), Cases: []EvalCase{}, CreatedAt: now, UpdatedAt: now}
	_, err := s.store.DB.ExecContext(ctx, `INSERT INTO eval_datasets (id, name, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, d.ID, d.Name, d.Description, now, now)
	return d, err
}

func (s *Service) AddEvalCase(ctx context.Context, c EvalCase) (EvalCase, error) {
	if c.DatasetID == "" || strings.TrimSpace(c.InputText) == "" {
		return EvalCase{}, fmt.Errorf("dataset_id and input_text are required")
	}
	if c.RuleType == "" {
		c.RuleType = "contains"
	}
	c.ID = platform.NewID("evc")
	c.CreatedAt = platform.NowUTC()
	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO eval_cases (id, dataset_id, input_text, expected_output, rule_type, rule_config, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, c.ID, c.DatasetID, c.InputText, c.ExpectedOutput, c.RuleType, c.RuleConfig, c.CreatedAt)
	return c, err
}

func (s *Service) ListEvalCases(ctx context.Context, datasetID string) ([]EvalCase, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, dataset_id, input_text, expected_output, rule_type, rule_config, created_at
		FROM eval_cases WHERE dataset_id = ? ORDER BY created_at ASC
	`, datasetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EvalCase
	for rows.Next() {
		var c EvalCase
		if err := rows.Scan(&c.ID, &c.DatasetID, &c.InputText, &c.ExpectedOutput, &c.RuleType, &c.RuleConfig, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RunEvaluation runs deterministic checks against provided candidate outputs OR an explicitly chosen AI provider.
func (s *Service) RunEvaluation(ctx context.Context, datasetID, providerID, model string, candidateOutputs map[string]string) (EvalRun, error) {
	cases, err := s.ListEvalCases(ctx, datasetID)
	if err != nil {
		return EvalRun{}, err
	}
	if len(cases) == 0 {
		return EvalRun{}, fmt.Errorf("dataset has no test cases")
	}

	mode := "deterministic"
	modelLabel := "candidate-outputs"
	if providerID != "" {
		modelLabel = providerID + ":" + model
	}

	results := make([]EvalCaseResult, 0, len(cases))
	passed := 0
	for _, tc := range cases {
		actual := candidateOutputs[tc.ID]
		if actual == "" && providerID != "" {
			res, err := s.ai.Complete(ctx, ai.ChatRequest{ProviderID: providerID, Model: model, UserMessage: tc.InputText, Temperature: 0, MaxTokens: 512})
			if err != nil {
				actual = "[ERROR] " + err.Error()
			} else {
				actual = res.Content
			}
		}
		ok, reason, det := evaluateCase(tc, actual)
		if !det {
			mode = "ai_judged"
		}
		if ok {
			passed++
		}
		results = append(results, EvalCaseResult{
			CaseID:         tc.ID,
			InputText:      tc.InputText,
			ActualOutput:   actual,
			ExpectedOutput: tc.ExpectedOutput,
			RuleType:       tc.RuleType,
			Passed:         ok,
			Reason:         reason,
			Deterministic:  det,
		})
	}

	rate := float64(passed) / float64(len(cases))
	run := EvalRun{
		ID:             platform.NewID("evr"),
		DatasetID:      datasetID,
		ModelLabel:     modelLabel,
		EvaluationMode: mode,
		TotalCases:     len(cases),
		PassedCases:    passed,
		PassRate:       rate,
		Results:        results,
		CreatedAt:      platform.NowUTC(),
	}
	rJSON, _ := json.Marshal(results)
	_, err = s.store.DB.ExecContext(ctx, `
		INSERT INTO eval_runs (id, dataset_id, model_label, evaluation_mode, total_cases, passed_cases, pass_rate, results_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, run.ID, run.DatasetID, run.ModelLabel, run.EvaluationMode, run.TotalCases, run.PassedCases, run.PassRate, string(rJSON), run.CreatedAt)
	return run, err
}

func (s *Service) ListEvalRuns(ctx context.Context, datasetID string) ([]EvalRun, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, dataset_id, model_label, evaluation_mode, total_cases, passed_cases, pass_rate, results_json, created_at
		FROM eval_runs WHERE dataset_id = ? ORDER BY created_at DESC LIMIT 20
	`, datasetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EvalRun
	for rows.Next() {
		var r EvalRun
		var resJSON string
		if err := rows.Scan(&r.ID, &r.DatasetID, &r.ModelLabel, &r.EvaluationMode, &r.TotalCases, &r.PassedCases, &r.PassRate, &resJSON, &r.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(resJSON), &r.Results)
		out = append(out, r)
	}
	return out, rows.Err()
}

func evaluateCase(tc EvalCase, actual string) (bool, string, bool) {
	switch tc.RuleType {
	case "exact":
		if strings.TrimSpace(actual) == strings.TrimSpace(tc.ExpectedOutput) {
			return true, "Exact match (deterministic)", true
		}
		return false, "Output did not exactly match expected text", true
	case "contains":
		if strings.Contains(strings.ToLower(actual), strings.ToLower(tc.ExpectedOutput)) {
			return true, "Expected substring found (deterministic)", true
		}
		return false, "Expected substring not present", true
	case "regex":
		pattern := tc.RuleConfig
		if pattern == "" {
			pattern = tc.ExpectedOutput
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return false, "Invalid regex pattern: " + err.Error(), true
		}
		if re.MatchString(actual) {
			return true, "Matched regular expression (deterministic)", true
		}
		return false, "Did not match regex pattern", true
	case "json_valid":
		var parsed any
		if err := json.Unmarshal([]byte(actual), &parsed); err != nil {
			return false, "Invalid JSON output: " + err.Error(), true
		}
		return true, "Valid structured JSON output (deterministic)", true
	default:
		return false, "AI-judged rubric requires explicit judge model configuration (subjective)", false
	}
}
