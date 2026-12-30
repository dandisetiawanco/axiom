package vault

import (
	"context"
	"strings"
	"testing"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/migrations"
)

func TestVaultEncryptDecryptAndTemplateResolution(t *testing.T) {
	t.Setenv("AXIOM_VAULT_FILE_ONLY", "1")
	dir := t.TempDir()
	store, err := platform.OpenSQLite(dir+"/test.db", migrations.FS)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer store.Close()

	svc, err := NewService(store, dir)
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}

	ctx := context.Background()
	meta, err := svc.Set(ctx, "DEMO_API_TOKEN", "api", "tok_live_998877665544")
	if err != nil {
		t.Fatalf("set secret: %v", err)
	}
	if meta.Reference != "{{vault:DEMO_API_TOKEN}}" {
		t.Errorf("unexpected reference: %s", meta.Reference)
	}
	if strings.Contains(meta.MaskedHint, "99887766") {
		t.Errorf("masked hint leaked secret body: %s", meta.MaskedHint)
	}

	resolved, err := svc.ResolveReferences(ctx, "Bearer {{vault:DEMO_API_TOKEN}}")
	if err != nil {
		t.Fatalf("resolve ref: %v", err)
	}
	if resolved != "Bearer tok_live_998877665544" {
		t.Errorf("unexpected resolved value: %s", resolved)
	}

	if err := svc.Delete(ctx, "DEMO_API_TOKEN"); err != nil {
		t.Fatalf("delete secret: %v", err)
	}
	if _, err := svc.GetRaw(ctx, "DEMO_API_TOKEN"); err == nil {
		t.Errorf("expected error after deleting secret")
	}
}
