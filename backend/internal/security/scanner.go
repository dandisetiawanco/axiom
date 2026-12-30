package security

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type SecretMatch struct {
	Rule        string `json:"rule"`
	Severity    string `json:"severity"`
	RelPath     string `json:"rel_path"`
	Line        int    `json:"line"`
	Redacted    string `json:"redacted"`
	Remediation string `json:"remediation"`
}

type secretPattern struct {
	name        string
	severity    string
	re          *regexp.Regexp
	remediation string
}

var secretPatterns = []secretPattern{
	{
		name:        "Private Key PEM Block",
		severity:    "critical",
		re:          regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----`),
		remediation: "Remove private key material from source tree and store in OS Keychain or AXIOM Vault.",
	},
	{
		name:        "AWS Access Key ID",
		severity:    "high",
		re:          regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
		remediation: "Rotate IAM access key immediately and use short-lived SSO/IAM roles.",
	},
	{
		name:        "GitHub Personal Access Token",
		severity:    "high",
		re:          regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9_]{36,}\b`),
		remediation: "Revoke token in GitHub Settings and store replacement in AXIOM Vault.",
	},
	{
		name:        "Anthropic API Key",
		severity:    "high",
		re:          regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{24,}\b`),
		remediation: "Revoke Anthropic API key and reference via AXIOM Vault ({{vault:ANTHROPIC_API_KEY}}).",
	},
	{
		name:        "OpenAI API Key",
		severity:    "high",
		re:          regexp.MustCompile(`\bsk-(?:proj-)?[A-Za-z0-9_-]{32,}\b`),
		remediation: "Revoke OpenAI API key and reference via AXIOM Vault.",
	},
	{
		name:        "Google API Key",
		severity:    "high",
		re:          regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{35}\b`),
		remediation: "Restrict or rotate Google API key and remove from source files.",
	},
	{
		name:        "Hardcoded Database URL with Password",
		severity:    "medium",
		re:          regexp.MustCompile(`\b(?:postgres|postgresql|mysql|mongodb|redis)://[^:\s/]+:[^@\s]{4,}@[^\s'"]+`),
		remediation: "Move database credentials to environment variables or AXIOM Vault.",
	},
}

func ScanFileForSecrets(rootPath, fullPath string, maxBytes int64) []SecretMatch {
	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() || info.Size() == 0 || info.Size() > maxBytes {
		return nil
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	rel, err := filepath.Rel(rootPath, fullPath)
	if err != nil {
		rel = filepath.Base(fullPath)
	}

	var matches []SecretMatch
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		// Skip binary lines or explicit test placeholders
		if strings.ContainsRune(line, '\x00') || strings.Contains(line, "{{vault:") {
			continue
		}
		for _, p := range secretPatterns {
			if loc := p.re.FindString(line); loc != "" {
				matches = append(matches, SecretMatch{
					Rule:        p.name,
					Severity:    p.severity,
					RelPath:     rel,
					Line:        lineNo,
					Redacted:    RedactSecret(loc),
					Remediation: p.remediation,
				})
			}
		}
	}
	return matches
}

// RedactSecret hides secret content, revealing only a minimal prefix/length hint.
func RedactSecret(raw string) string {
	n := len(raw)
	if n <= 6 {
		return "••••••"
	}
	prefix := raw[:min(4, n)]
	return prefix + "••••••••" + raw[n-2:]
}
