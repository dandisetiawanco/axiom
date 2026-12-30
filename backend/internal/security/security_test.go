package security

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSSRFBlocksPrivateAndAllowsApprovedLocal(t *testing.T) {
	ctx := context.Background()
	blocked := []string{
		"http://127.0.0.1:9999/secret",
		"http://localhost:9999/admin",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/internal",
		"http://192.168.1.1/router",
		"file:///etc/passwd",
		"gopher://127.0.0.1:6379/",
	}
	for _, u := range blocked {
		if err := ValidateOutboundURL(ctx, u, []string{"127.0.0.1:8787"}); err == nil {
			t.Errorf("expected SSRF guard to block %s", u)
		}
	}

	if err := ValidateOutboundURL(ctx, "http://127.0.0.1:8787/api/v1/health", []string{"127.0.0.1:8787"}); err != nil {
		t.Errorf("expected approved local endpoint to pass: %v", err)
	}
}

func TestSecretScannerDetectsAndRedacts(t *testing.T) {
	dir := t.TempDir()
	// Synthetic non-real pattern matching AWS key ID format for scanner verification only
	sample := filepath.Join(dir, "config.txt")
	content := "SAFE=ok\nAWS_ID=AKIA1234567890ABCDEF\nVAULT_REF={{vault:OPENAI_API_KEY}}\n"
	if err := os.WriteFile(sample, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	matches := ScanFileForSecrets(dir, sample, 1024*1024)
	if len(matches) != 1 {
		t.Fatalf("expected 1 secret match, got %d", len(matches))
	}
	if matches[0].Rule != "AWS Access Key ID" {
		t.Errorf("unexpected rule: %s", matches[0].Rule)
	}
	if matches[0].Redacted == "AKIA1234567890ABCDEF" {
		t.Errorf("secret scanner failed to redact matched token")
	}
}
