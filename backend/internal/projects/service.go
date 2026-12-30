package projects

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/security"
)

type Project struct {
	ID              string         `json:"id"`
	WorkspaceID     string         `json:"workspace_id"`
	Name            string         `json:"name"`
	RootPath        string         `json:"root_path"`
	Description     string         `json:"description"`
	PrimaryLanguage string         `json:"primary_language"`
	Frameworks      []string       `json:"frameworks"`
	Summary         ProjectSummary `json:"summary"`
	HealthScore     int            `json:"health_score"`
	FileCount       int            `json:"file_count"`
	TotalBytes      int64          `json:"total_bytes"`
	LastIndexedAt   string         `json:"last_indexed_at"`
	CreatedAt       string         `json:"created_at"`
	UpdatedAt       string         `json:"updated_at"`
}

type ProjectSummary struct {
	Languages        map[string]int         `json:"languages"`
	BuildSystems     []string               `json:"build_systems"`
	Dependencies     []DependencyItem       `json:"dependencies"`
	APIDefinitions   []string               `json:"api_definitions"`
	DatabaseSchemas  []string               `json:"database_schemas"`
	ConfigFiles      []string               `json:"config_files"`
	Documentation    []string               `json:"documentation"`
	TestFiles        int                    `json:"test_files"`
	TodoCount        int                    `json:"todo_count"`
	LargeFiles       []string               `json:"large_files"`
	SecretFindings   int                    `json:"secret_findings"`
	Recommendations  []string               `json:"recommendations"`
	ArchitectureLink []ArchitectureRelation `json:"architecture_links"`
}

type DependencyItem struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
}

type ArchitectureRelation struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
}

type ProjectFile struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	RelPath   string `json:"rel_path"`
	Language  string `json:"language"`
	SizeBytes int64  `json:"size_bytes"`
	LineCount int    `json:"line_count"`
	TodoCount int    `json:"todo_count"`
	SHA256    string `json:"sha256"`
	UpdatedAt string `json:"updated_at"`
}

type SearchHit struct {
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	RelPath     string `json:"rel_path"`
	Line        int    `json:"line"`
	Snippet     string `json:"snippet"`
}

type Service struct {
	store        *platform.Store
	bus          *platform.EventBus
	maxFileBytes int64
}

func NewService(store *platform.Store, bus *platform.EventBus, maxFileBytes int64) *Service {
	if maxFileBytes <= 0 {
		maxFileBytes = 1048576
	}
	return &Service{store: store, bus: bus, maxFileBytes: maxFileBytes}
}

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "target": true, "dist": true, "build": true,
	"vendor": true, ".venv": true, "venv": true, "__pycache__": true, ".next": true,
	".nuxt": true, ".gradle": true, "Pods": true, "DerivedData": true, ".idea": true,
	".vscode": true, "coverage": true, "backups": true, "data": true, "bin": true,
}

func (s *Service) Register(ctx context.Context, name, rootPath, description string) (Project, error) {
	realRoot, err := security.ValidateProjectRoot(rootPath)
	if err != nil {
		return Project{}, err
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(realRoot)
	}

	now := platform.NowUTC()
	id := platform.NewID("prj")
	_, err = s.store.DB.ExecContext(ctx, `
		INSERT INTO projects (id, workspace_id, name, root_path, description, created_at, updated_at)
		VALUES (?, 'ws-default', ?, ?, ?, ?, ?)
	`, id, strings.TrimSpace(name), realRoot, strings.TrimSpace(description), now, now)
	if err != nil {
		return Project{}, fmt.Errorf("register project: %w", err)
	}
	s.store.RecordAudit(ctx, "project.register", "project", id, "ok", "Registered authorized project root: "+realRoot)

	// Immediately index so the user gets live intelligence right away
	proj, err := s.IndexProject(ctx, id)
	if err != nil {
		return s.Get(ctx, id)
	}
	return proj, nil
}

func (s *Service) List(ctx context.Context) ([]Project, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, workspace_id, name, root_path, description, primary_language, frameworks_json,
		       summary_json, health_score, file_count, total_bytes, COALESCE(last_indexed_at,''), created_at, updated_at
		FROM projects ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Project, error) {
	row := s.store.DB.QueryRowContext(ctx, `
		SELECT id, workspace_id, name, root_path, description, primary_language, frameworks_json,
		       summary_json, health_score, file_count, total_bytes, COALESCE(last_indexed_at,''), created_at, updated_at
		FROM projects WHERE id = ?
	`, id)
	return scanProject(row)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	_, err := s.store.DB.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id)
	if err == nil {
		s.store.RecordAudit(ctx, "project.delete", "project", id, "ok", "Unregistered project folder (disk files untouched)")
	}
	return err
}

func (s *Service) ListFiles(ctx context.Context, projectID, query string, limit int) ([]ProjectFile, error) {
	if limit <= 0 || limit > 1000 {
		limit = 400
	}
	var rows interface {
		Next() bool
		Scan(...any) error
		Close() error
		Err() error
	}
	var err error
	if strings.TrimSpace(query) != "" {
		like := "%" + strings.TrimSpace(query) + "%"
		rows, err = s.store.DB.QueryContext(ctx, `
			SELECT id, project_id, rel_path, language, size_bytes, line_count, todo_count, sha256, updated_at
			FROM project_files WHERE project_id = ? AND rel_path LIKE ? ORDER BY rel_path ASC LIMIT ?
		`, projectID, like, limit)
	} else {
		rows, err = s.store.DB.QueryContext(ctx, `
			SELECT id, project_id, rel_path, language, size_bytes, line_count, todo_count, sha256, updated_at
			FROM project_files WHERE project_id = ? ORDER BY rel_path ASC LIMIT ?
		`, projectID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjectFile
	for rows.Next() {
		var f ProjectFile
		if err := rows.Scan(&f.ID, &f.ProjectID, &f.RelPath, &f.Language, &f.SizeBytes, &f.LineCount, &f.TodoCount, &f.SHA256, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Service) ReadFile(ctx context.Context, projectID, relPath string) (string, error) {
	proj, err := s.Get(ctx, projectID)
	if err != nil {
		return "", err
	}
	safePath, err := security.ValidatePathInsideRoot(proj.RootPath, relPath)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(safePath)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("file not found")
	}
	if info.Size() > s.maxFileBytes {
		return "", fmt.Errorf("file exceeds max preview limit (%d bytes)", s.maxFileBytes)
	}
	raw, err := os.ReadFile(safePath)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Service) SearchContent(ctx context.Context, projectID, query string) ([]SearchHit, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if len(q) < 2 {
		return []SearchHit{}, nil
	}
	var targets []Project
	if projectID != "" {
		p, err := s.Get(ctx, projectID)
		if err != nil {
			return nil, err
		}
		targets = []Project{p}
	} else {
		var err error
		targets, err = s.List(ctx)
		if err != nil {
			return nil, err
		}
	}

	var hits []SearchHit
	for _, p := range targets {
		files, err := s.ListFiles(ctx, p.ID, "", 300)
		if err != nil {
			continue
		}
		for _, f := range files {
			if len(hits) >= 60 {
				return hits, nil
			}
			fullPath, err := security.ValidatePathInsideRoot(p.RootPath, f.RelPath)
			if err != nil {
				continue
			}
			file, err := os.Open(fullPath)
			if err != nil {
				continue
			}
			sc := bufio.NewScanner(file)
			sc.Buffer(make([]byte, 0, 32*1024), 256*1024)
			lineNo := 0
			for sc.Scan() {
				lineNo++
				line := sc.Text()
				if strings.Contains(strings.ToLower(line), q) {
					snippet := strings.TrimSpace(line)
					if len(snippet) > 160 {
						snippet = snippet[:160] + "..."
					}
					hits = append(hits, SearchHit{
						ProjectID:   p.ID,
						ProjectName: p.Name,
						RelPath:     f.RelPath,
						Line:        lineNo,
						Snippet:     snippet,
					})
					if len(hits) >= 60 {
						break
					}
				}
			}
			_ = file.Close()
		}
	}
	return hits, nil
}

// IndexProject performs incremental ignore-aware indexing, dependency parsing,
// architecture inference, technical debt analysis, and secret scanning.
func (s *Service) IndexProject(ctx context.Context, projectID string) (Project, error) {
	proj, err := s.Get(ctx, projectID)
	if err != nil {
		return Project{}, err
	}

	taskCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	task := s.bus.StartTask("index", "Indexing "+proj.Name, cancel)

	ignorePatterns := loadGitignorePatterns(proj.RootPath)
	summary := ProjectSummary{
		Languages: make(map[string]int),
	}
	frameworkSet := make(map[string]bool)
	buildSet := make(map[string]bool)
	var filesFound []ProjectFile
	var allSecrets []security.SecretMatch
	var totalBytes int64
	now := platform.NowUTC()

	walkErr := filepath.WalkDir(proj.RootPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		select {
		case <-taskCtx.Done():
			return taskCtx.Err()
		default:
		}
		name := d.Name()
		if d.IsDir() {
			if path != proj.RootPath && (skipDirs[name] || strings.HasPrefix(name, ".") && name != ".github") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(proj.RootPath, path)
		if rerr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if matchesSimpleIgnore(relSlash, ignorePatterns) {
			return nil
		}

		info, serr := d.Info()
		if serr != nil || !info.Mode().IsRegular() {
			return nil
		}
		size := info.Size()
		totalBytes += size

		lang := detectLanguage(name)
		summary.Languages[lang]++

		// Detect build systems, frameworks, schemas, docs, configs
		lowerBase := strings.ToLower(name)
		switch lowerBase {
		case "go.mod":
			buildSet["Go Modules"] = true
			frameworkSet["Go"] = true
			deps, fws := parseGoMod(path)
			summary.Dependencies = append(summary.Dependencies, deps...)
			for _, fw := range fws {
				frameworkSet[fw] = true
			}
		case "cargo.toml":
			buildSet["Cargo"] = true
			frameworkSet["Rust"] = true
			deps, fws := parseCargoToml(path)
			summary.Dependencies = append(summary.Dependencies, deps...)
			for _, fw := range fws {
				frameworkSet[fw] = true
			}
		case "trunk.toml":
			buildSet["Trunk (WASM)"] = true
			frameworkSet["WebAssembly"] = true
		case "package.json":
			buildSet["npm / Node.js"] = true
			deps, fws := parsePackageJSON(path)
			summary.Dependencies = append(summary.Dependencies, deps...)
			for _, fw := range fws {
				frameworkSet[fw] = true
			}
		case "makefile":
			buildSet["GNU Make"] = true
		case "dockerfile":
			buildSet["Docker"] = true
		case "requirements.txt", "pyproject.toml":
			buildSet["Python"] = true
			frameworkSet["Python"] = true
		}

		if strings.HasSuffix(lowerBase, ".sql") {
			summary.DatabaseSchemas = append(summary.DatabaseSchemas, relSlash)
		}
		if strings.HasSuffix(lowerBase, ".md") || strings.HasSuffix(lowerBase, ".mdx") {
			summary.Documentation = append(summary.Documentation, relSlash)
		}
		if strings.Contains(lowerBase, "openapi") || strings.Contains(lowerBase, "swagger") || strings.HasSuffix(lowerBase, ".graphql") || strings.HasSuffix(lowerBase, ".proto") {
			summary.APIDefinitions = append(summary.APIDefinitions, relSlash)
		}
		if strings.HasSuffix(lowerBase, ".toml") || strings.HasSuffix(lowerBase, ".yaml") || strings.HasSuffix(lowerBase, ".yml") || strings.HasSuffix(lowerBase, ".json") || strings.HasPrefix(lowerBase, ".env") {
			if len(summary.ConfigFiles) < 40 {
				summary.ConfigFiles = append(summary.ConfigFiles, relSlash)
			}
		}
		if strings.Contains(lowerBase, "_test.") || strings.Contains(lowerBase, ".test.") || strings.Contains(lowerBase, ".spec.") || strings.HasPrefix(relSlash, "tests/") {
			summary.TestFiles++
		}

		lineCount, todoCount, hashHex := inspectTextFile(path, s.maxFileBytes)
		summary.TodoCount += todoCount
		if lineCount > 600 && len(summary.LargeFiles) < 20 {
			summary.LargeFiles = append(summary.LargeFiles, fmt.Sprintf("%s (%d lines)", relSlash, lineCount))
		}

		// Scan source/config files for exposed secrets
		if size > 0 && size <= s.maxFileBytes && !strings.HasSuffix(lowerBase, ".lock") && !strings.HasSuffix(lowerBase, ".sum") && !strings.HasSuffix(lowerBase, ".wasm") {
			matches := security.ScanFileForSecrets(proj.RootPath, path, s.maxFileBytes)
			if len(matches) > 0 {
				allSecrets = append(allSecrets, matches...)
			}
		}

		filesFound = append(filesFound, ProjectFile{
			ID:        platform.NewID("pf"),
			ProjectID: proj.ID,
			RelPath:   relSlash,
			Language:  lang,
			SizeBytes: size,
			LineCount: lineCount,
			TodoCount: todoCount,
			SHA256:    hashHex,
			UpdatedAt: now,
		})
		return nil
	})
	if walkErr != nil {
		s.bus.UpdateTask(task.ID, "failed", 100, walkErr.Error())
		return Project{}, walkErr
	}

	s.bus.UpdateTask(task.ID, "running", 75, fmt.Sprintf("Persisting %d indexed files", len(filesFound)))

	// Sort and finalize metadata
	primaryLang := "Unknown"
	bestCount := 0
	for l, c := range summary.Languages {
		if l != "Other" && l != "Markdown" && l != "JSON" && c > bestCount {
			bestCount = c
			primaryLang = l
		}
	}
	frameworks := mapKeysSorted(frameworkSet)
	summary.BuildSystems = mapKeysSorted(buildSet)
	summary.SecretFindings = len(allSecrets)
	summary.ArchitectureLink = inferArchitectureRelations(proj.Name, frameworks, summary)
	summary.Recommendations = buildRecommendations(summary)
	healthScore := computeHealthScore(summary, len(filesFound))

	// Persist atomically in SQLite
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		s.bus.UpdateTask(task.ID, "failed", 100, err.Error())
		return Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_files WHERE project_id = ?`, proj.ID); err != nil {
		_ = tx.Rollback()
		return Project{}, err
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO project_files (id, project_id, rel_path, language, size_bytes, line_count, todo_count, sha256, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		_ = tx.Rollback()
		return Project{}, err
	}
	for _, f := range filesFound {
		if _, err := stmt.ExecContext(ctx, f.ID, f.ProjectID, f.RelPath, f.Language, f.SizeBytes, f.LineCount, f.TodoCount, f.SHA256, f.UpdatedAt); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			return Project{}, err
		}
	}
	_ = stmt.Close()

	// Refresh secret findings for this project
	_, _ = tx.ExecContext(ctx, `DELETE FROM security_findings WHERE project_id = ? AND category = 'secret'`, proj.ID)
	for _, m := range allSecrets {
		_, _ = tx.ExecContext(ctx, `
			INSERT INTO security_findings (id, project_id, category, severity, title, location, detail, remediation, resolved, created_at)
			VALUES (?, ?, 'secret', ?, ?, ?, ?, ?, 0, ?)
		`, platform.NewID("sec"), proj.ID, m.Severity, m.Rule, fmt.Sprintf("%s:%d", m.RelPath, m.Line), "Redacted match: "+m.Redacted, m.Remediation, now)
	}

	fwJSON, _ := json.Marshal(frameworks)
	sumJSON, _ := json.Marshal(summary)
	_, err = tx.ExecContext(ctx, `
		UPDATE projects
		SET primary_language = ?, frameworks_json = ?, summary_json = ?, health_score = ?,
		    file_count = ?, total_bytes = ?, last_indexed_at = ?, updated_at = ?
		WHERE id = ?
	`, primaryLang, string(fwJSON), string(sumJSON), healthScore, len(filesFound), totalBytes, now, now, proj.ID)
	if err != nil {
		_ = tx.Rollback()
		return Project{}, err
	}
	if err := tx.Commit(); err != nil {
		return Project{}, err
	}

	s.store.RecordAudit(ctx, "project.index", "project", proj.ID, "ok", fmt.Sprintf("Indexed %d files (%s, health %d/100)", len(filesFound), primaryLang, healthScore))
	s.bus.UpdateTask(task.ID, "completed", 100, fmt.Sprintf("Indexed %d files", len(filesFound)))
	return s.Get(ctx, proj.ID)
}

func scanProject(scanner interface{ Scan(...any) error }) (Project, error) {
	var p Project
	var fwJSON, sumJSON string
	err := scanner.Scan(
		&p.ID, &p.WorkspaceID, &p.Name, &p.RootPath, &p.Description,
		&p.PrimaryLanguage, &fwJSON, &sumJSON, &p.HealthScore,
		&p.FileCount, &p.TotalBytes, &p.LastIndexedAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return Project{}, err
	}
	_ = json.Unmarshal([]byte(fwJSON), &p.Frameworks)
	if p.Frameworks == nil {
		p.Frameworks = []string{}
	}
	_ = json.Unmarshal([]byte(sumJSON), &p.Summary)
	if p.Summary.Languages == nil {
		p.Summary.Languages = map[string]int{}
	}
	return p, nil
}

func detectLanguage(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".go":
		return "Go"
	case ".rs":
		return "Rust"
	case ".ts", ".tsx":
		return "TypeScript"
	case ".js", ".jsx", ".mjs":
		return "JavaScript"
	case ".py":
		return "Python"
	case ".sql":
		return "SQL"
	case ".html", ".htm":
		return "HTML"
	case ".css", ".scss":
		return "CSS"
	case ".json":
		return "JSON"
	case ".toml":
		return "TOML"
	case ".yaml", ".yml":
		return "YAML"
	case ".md", ".mdx":
		return "Markdown"
	case ".sh", ".zsh", ".bash":
		return "Shell"
	case ".kt", ".kts":
		return "Kotlin"
	case ".swift":
		return "Swift"
	case ".dart":
		return "Dart"
	default:
		return "Other"
	}
}

func inspectTextFile(path string, maxBytes int64) (int, int, string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 || info.Size() > maxBytes {
		return 0, 0, ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, ""
	}
	sum := sha256.Sum256(raw)
	hashHex := hex.EncodeToString(sum[:8])
	// Binary check in first 512 bytes
	checkLen := min(len(raw), 512)
	for i := 0; i < checkLen; i++ {
		if raw[i] == 0 {
			return 0, 0, hashHex
		}
	}
	text := string(raw)
	lines := strings.Count(text, "\n") + 1
	upper := strings.ToUpper(text)
	todos := strings.Count(upper, "TODO") + strings.Count(upper, "FIXME") + strings.Count(upper, "HACK:")
	return lines, todos, hashHex
}

func parseGoMod(path string) ([]DependencyItem, []string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	var deps []DependencyItem
	fw := map[string]bool{}
	re := regexp.MustCompile(`^\s*([a-zA-Z0-9.\-_/]+)\s+(v[0-9][^\s]*)`)
	for _, line := range strings.Split(string(raw), "\n") {
		if m := re.FindStringSubmatch(line); len(m) == 3 {
			deps = append(deps, DependencyItem{Ecosystem: "go", Name: m[1], Version: m[2]})
			if strings.Contains(m[1], "chi") {
				fw["Chi HTTP"] = true
			}
			if strings.Contains(m[1], "pgx") {
				fw["PostgreSQL (pgx)"] = true
			}
			if strings.Contains(m[1], "sqlite") {
				fw["SQLite"] = true
			}
		}
	}
	return deps, mapKeysSorted(fw)
}

func parseCargoToml(path string) ([]DependencyItem, []string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	var deps []DependencyItem
	fw := map[string]bool{}
	inDeps := false
	for _, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			inDeps = strings.Contains(t, "dependencies")
			continue
		}
		if !inDeps || t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if k, v, ok := strings.Cut(t, "="); ok {
			name := strings.TrimSpace(k)
			ver := strings.Trim(strings.TrimSpace(v), `"`)
			if len(ver) > 48 {
				ver = ver[:48] + "..."
			}
			deps = append(deps, DependencyItem{Ecosystem: "cargo", Name: name, Version: ver})
			if name == "leptos" {
				fw["Leptos"] = true
			}
			if name == "wasm-bindgen" {
				fw["WebAssembly"] = true
			}
			if name == "tokio" {
				fw["Tokio"] = true
			}
		}
	}
	return deps, mapKeysSorted(fw)
}

func parsePackageJSON(path string) ([]DependencyItem, []string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	var parsed struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, nil
	}
	var deps []DependencyItem
	fw := map[string]bool{}
	for name, ver := range parsed.Dependencies {
		deps = append(deps, DependencyItem{Ecosystem: "npm", Name: name, Version: ver})
		switch name {
		case "react":
			fw["React"] = true
		case "next":
			fw["Next.js"] = true
		case "vue":
			fw["Vue"] = true
		case "svelte":
			fw["Svelte"] = true
		}
	}
	for name, ver := range parsed.DevDependencies {
		if len(deps) < 80 {
			deps = append(deps, DependencyItem{Ecosystem: "npm-dev", Name: name, Version: ver})
		}
	}
	return deps, mapKeysSorted(fw)
}

func inferArchitectureRelations(name string, frameworks []string, summary ProjectSummary) []ArchitectureRelation {
	var links []ArchitectureRelation
	for _, fw := range frameworks {
		links = append(links, ArchitectureRelation{From: name, To: fw, Label: "uses"})
	}
	if len(summary.DatabaseSchemas) > 0 {
		links = append(links, ArchitectureRelation{From: name, To: "SQL Schema (" + fmt.Sprintf("%d", len(summary.DatabaseSchemas)) + ")", Label: "persists"})
	}
	return links
}

func buildRecommendations(s ProjectSummary) []string {
	var recs []string
	if s.SecretFindings > 0 {
		recs = append(recs, fmt.Sprintf("Resolve %d potential exposed secret finding(s) in Security Center before committing.", s.SecretFindings))
	}
	if s.TestFiles == 0 {
		recs = append(recs, "No automated test files detected. Add unit and integration tests for core domain paths.")
	}
	if len(s.Documentation) == 0 {
		recs = append(recs, "No Markdown documentation found. Add README.md with setup and architecture notes.")
	}
	if len(s.LargeFiles) > 0 {
		recs = append(recs, fmt.Sprintf("Review %d source file(s) exceeding 600 lines for modular decomposition.", len(s.LargeFiles)))
	}
	if len(recs) == 0 {
		recs = append(recs, "Project structure has documentation, tests, and zero scanned secret exposures.")
	}
	return recs
}

func computeHealthScore(s ProjectSummary, fileCount int) int {
	score := 100
	if fileCount == 0 {
		return 0
	}
	if s.SecretFindings > 0 {
		score -= min(40, s.SecretFindings*15)
	}
	if s.TestFiles == 0 {
		score -= 15
	}
	if len(s.Documentation) == 0 {
		score -= 10
	}
	if len(s.LargeFiles) > 3 {
		score -= 10
	}
	if s.TodoCount > 25 {
		score -= 5
	}
	return max(10, score)
}

func loadGitignorePatterns(root string) []string {
	raw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "!") {
			continue
		}
		out = append(out, strings.TrimPrefix(t, "/"))
	}
	return out
}

func matchesSimpleIgnore(rel string, patterns []string) bool {
	for _, p := range patterns {
		clean := strings.TrimSuffix(p, "/")
		if clean == "" {
			continue
		}
		if rel == clean || strings.HasPrefix(rel, clean+"/") {
			return true
		}
		if matched, _ := filepath.Match(clean, filepath.Base(rel)); matched {
			return true
		}
	}
	return false
}

func mapKeysSorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
