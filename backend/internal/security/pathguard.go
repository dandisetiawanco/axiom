package security

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ValidatePathInsideRoot resolves symlinks and verifies that targetPath resides strictly
// within rootPath, preventing path traversal and symlink escape attacks.
func ValidatePathInsideRoot(rootPath, targetPath string) (string, error) {
	absRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return "", fmt.Errorf("invalid root path: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", fmt.Errorf("root path not accessible: %w", err)
	}

	candidate := targetPath
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(realRoot, targetPath)
	}
	absTarget, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("invalid target path: %w", err)
	}
	realTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		return "", fmt.Errorf("target path not accessible: %w", err)
	}

	rel, err := filepath.Rel(realRoot, realTarget)
	if err != nil {
		return "", fmt.Errorf("cannot verify path containment: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("access denied: path escapes authorized project root")
	}
	return realTarget, nil
}

// ValidateProjectRoot ensures a newly registered folder exists, is a directory,
// and does not point to sensitive system or credential directories.
func ValidateProjectRoot(dirPath string) (string, error) {
	cleaned := strings.TrimSpace(dirPath)
	if cleaned == "" {
		return "", fmt.Errorf("project directory path is required")
	}
	if strings.HasPrefix(cleaned, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			cleaned = filepath.Join(home, cleaned[2:])
		}
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", fmt.Errorf("invalid path: %w", err)
	}
	realPath, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("directory does not exist: %w", err)
	}
	info, err := os.Stat(realPath)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("path must be an existing directory")
	}

	// Refuse system roots and credential folders (while allowing macOS /private/var/folders and /private/tmp)
	home, _ := os.UserHomeDir()
	blocked := []string{
		"/", "/etc", "/private/etc", "/System", "/Library", "/usr", "/private/var/db", "/private/var/root",
		filepath.Join(home, ".ssh"),
		filepath.Join(home, ".aws"),
		filepath.Join(home, ".gnupg"),
		filepath.Join(home, "Library", "Keychains"),
	}
	for _, b := range blocked {
		if b != "" && (realPath == b || (b != "/" && strings.HasPrefix(realPath, b+string(filepath.Separator)))) {
			return "", fmt.Errorf("cannot register protected system or credential directory %q", realPath)
		}
	}
	return realPath, nil
}
