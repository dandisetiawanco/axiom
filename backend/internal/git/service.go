package git

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/projects"
)

type StatusEntry struct {
	IndexStatus string `json:"index_status"`
	WorkStatus  string `json:"work_status"`
	Path        string `json:"path"`
}

type BranchInfo struct {
	Name    string `json:"name"`
	Current bool   `json:"current"`
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
}

type CommitInfo struct {
	Hash    string `json:"hash"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

type RemoteInfo struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type RepoOverview struct {
	ProjectID     string        `json:"project_id"`
	ProjectName   string        `json:"project_name"`
	IsGitRepo     bool          `json:"is_git_repo"`
	CurrentBranch string        `json:"current_branch"`
	Status        []StatusEntry `json:"status"`
	Branches      []BranchInfo  `json:"branches"`
	Commits       []CommitInfo  `json:"commits"`
	Stashes       []string      `json:"stashes"`
	Remotes       []RemoteInfo  `json:"remotes"`
}

type Service struct {
	store    *platform.Store
	projects *projects.Service
}

func NewService(store *platform.Store, proj *projects.Service) *Service {
	return &Service{store: store, projects: proj}
}

// runGit executes git strictly via argument slices without any shell interpolation.
func runGit(ctx context.Context, repoRoot string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...)
	cmd.Dir = repoRoot
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), fmt.Errorf("git %s failed: %s", args[0], msg)
	}
	return stdout.String(), nil
}

func (s *Service) Overview(ctx context.Context, projectID string) (RepoOverview, error) {
	proj, err := s.projects.Get(ctx, projectID)
	if err != nil {
		return RepoOverview{}, err
	}
	ov := RepoOverview{
		ProjectID:   proj.ID,
		ProjectName: proj.Name,
		Status:      []StatusEntry{},
		Branches:    []BranchInfo{},
		Commits:     []CommitInfo{},
		Stashes:     []string{},
		Remotes:     []RemoteInfo{},
	}

	if out, err := runGit(ctx, proj.RootPath, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
		return ov, nil
	}
	ov.IsGitRepo = true

	if br, err := runGit(ctx, proj.RootPath, "branch", "--show-current"); err == nil {
		ov.CurrentBranch = strings.TrimSpace(br)
	}

	if st, err := runGit(ctx, proj.RootPath, "status", "--porcelain=v1"); err == nil {
		for _, line := range strings.Split(strings.TrimRight(st, "\n"), "\n") {
			if len(line) < 4 {
				continue
			}
			ov.Status = append(ov.Status, StatusEntry{
				IndexStatus: string(line[0]),
				WorkStatus:  string(line[1]),
				Path:        strings.TrimSpace(line[3:]),
			})
		}
	}

	if brOut, err := runGit(ctx, proj.RootPath, "branch", "--format=%(HEAD)|%(refname:short)|%(objectname:short)|%(subject)"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(brOut), "\n") {
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "|", 4)
			if len(parts) == 4 {
				ov.Branches = append(ov.Branches, BranchInfo{
					Current: strings.TrimSpace(parts[0]) == "*",
					Name:    parts[1],
					Hash:    parts[2],
					Subject: parts[3],
				})
			}
		}
	}

	if logOut, err := runGit(ctx, proj.RootPath, "log", "-n", "25", "--format=%h|%an|%aI|%s"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(logOut), "\n") {
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "|", 4)
			if len(parts) == 4 {
				ov.Commits = append(ov.Commits, CommitInfo{
					Hash:    parts[0],
					Author:  parts[1],
					Date:    parts[2],
					Subject: parts[3],
				})
			}
		}
	}

	if stashOut, err := runGit(ctx, proj.RootPath, "stash", "list", "-n", "15"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(stashOut), "\n") {
			if line != "" {
				ov.Stashes = append(ov.Stashes, line)
			}
		}
	}

	if remOut, err := runGit(ctx, proj.RootPath, "remote", "-v"); err == nil {
		seen := map[string]bool{}
		for _, line := range strings.Split(strings.TrimSpace(remOut), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && !seen[fields[0]] {
				seen[fields[0]] = true
				ov.Remotes = append(ov.Remotes, RemoteInfo{
					Name: fields[0],
					URL:  sanitizeRemoteURL(fields[1]),
				})
			}
		}
	}

	return ov, nil
}

func (s *Service) Diff(ctx context.Context, projectID string, staged bool, filePath string) (string, error) {
	proj, err := s.projects.Get(ctx, projectID)
	if err != nil {
		return "", err
	}
	args := []string{"diff", "--no-color"}
	if staged {
		args = append(args, "--cached")
	}
	if strings.TrimSpace(filePath) != "" {
		args = append(args, "--", strings.TrimSpace(filePath))
	}
	out, err := runGit(ctx, proj.RootPath, args...)
	if err != nil {
		return "", err
	}
	if len(out) > 256*1024 {
		out = out[:256*1024] + "\n... [diff truncated at 256 KiB]"
	}
	return out, nil
}

func (s *Service) Stage(ctx context.Context, projectID string, paths []string) error {
	proj, err := s.projects.Get(ctx, projectID)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("at least one file path is required to stage")
	}
	args := append([]string{"add", "--"}, paths...)
	_, err = runGit(ctx, proj.RootPath, args...)
	if err == nil {
		s.store.RecordAudit(ctx, "git.stage", "project", projectID, "ok", fmt.Sprintf("Staged %d file(s)", len(paths)))
	}
	return err
}

func (s *Service) Unstage(ctx context.Context, projectID string, paths []string) error {
	proj, err := s.projects.Get(ctx, projectID)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("at least one file path is required to unstage")
	}
	args := append([]string{"restore", "--staged", "--"}, paths...)
	_, err = runGit(ctx, proj.RootPath, args...)
	if err == nil {
		s.store.RecordAudit(ctx, "git.unstage", "project", projectID, "ok", fmt.Sprintf("Unstaged %d file(s)", len(paths)))
	}
	return err
}

func (s *Service) Commit(ctx context.Context, projectID, message string) (string, error) {
	proj, err := s.projects.Get(ctx, projectID)
	if err != nil {
		return "", err
	}
	msg := strings.TrimSpace(message)
	if msg == "" {
		return "", fmt.Errorf("commit message is required")
	}
	out, err := runGit(ctx, proj.RootPath, "commit", "-m", msg)
	if err != nil {
		return "", err
	}
	s.store.RecordAudit(ctx, "git.commit", "project", projectID, "ok", "Created local git commit")
	return out, nil
}

func sanitizeRemoteURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.User != nil {
		u.User = url.User("redacted")
	}
	return u.String()
}
