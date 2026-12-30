package platform

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB     *sql.DB
	DBPath string
}

func OpenSQLite(dbPath string, migrationsFS embed.FS) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single-writer discipline avoids SQLITE_BUSY under concurrent local load on 8 GB RAM
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	store := &Store{DB: db, DBPath: dbPath}
	if err := store.runMigrations(ctx, migrationsFS); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.seedDefaults(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	if s.DB != nil {
		return s.DB.Close()
	}
	return nil
}

func (s *Store) runMigrations(ctx context.Context, migrationsFS embed.FS) error {
	if _, err := s.DB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`); err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	entries, err := migrationsFS.ReadDir(".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var exists int
		err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, name).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if exists > 0 {
			continue
		}
		raw, err := migrationsFS.ReadFile(name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, string(raw)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("execute migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, name, NowUTC()); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}
	return nil
}

func (s *Store) seedDefaults(ctx context.Context) error {
	now := NowUTC()
	_, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO workspaces (id, name, description, is_demo, created_at, updated_at)
		VALUES ('ws-default', 'Ngoprek Engineering Workspace', 'Primary local-first engineering workspace', 0, ?, ?)
	`, now, now)
	if err != nil {
		return err
	}

	// Register AXIOM's own local SQLite DB as a read-only default connection for immediate exploration
	_, err = s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO db_connections (id, name, driver, dsn_ref, read_only, created_at, updated_at)
		VALUES ('db-axiom-local', 'AXIOM Local SQLite', 'sqlite', ?, 1, ?, ?)
	`, s.DBPath, now, now)
	if err != nil {
		return err
	}

	// Seed default AI provider entries (disabled until configured or local Ollama started)
	providers := []struct {
		id, name, kind, url, model, models, pricing string
		enabled                                     int
	}{
		{"prov-ollama", "Local Ollama", "ollama", "http://127.0.0.1:11434", "qwen2.5:1.5b", `["qwen2.5:1.5b","llama3.2:3b","codellama:7b"]`, `{"input_per_1m":0,"output_per_1m":0}`, 1},
		{"prov-openai", "OpenAI Compatible", "openai", "https://api.openai.com/v1", "gpt-4o-mini", `["gpt-4o-mini","gpt-4o","o3-mini"]`, `{"input_per_1m":0.15,"output_per_1m":0.60}`, 0},
		{"prov-anthropic", "Anthropic", "anthropic", "https://api.anthropic.com/v1", "claude-sonnet-4-20250514", `["claude-sonnet-4-20250514","claude-3-5-haiku-latest"]`, `{"input_per_1m":3.0,"output_per_1m":15.0}`, 0},
		{"prov-gemini", "Google Gemini", "gemini", "https://generativelanguage.googleapis.com/v1beta", "gemini-2.5-flash", `["gemini-2.5-flash","gemini-2.5-pro"]`, `{"input_per_1m":0.15,"output_per_1m":0.60}`, 0},
	}
	for _, p := range providers {
		if _, err := s.DB.ExecContext(ctx, `
			INSERT OR IGNORE INTO ai_providers (id, name, kind, base_url, vault_key_name, default_model, models_json, pricing_json, enabled, created_at, updated_at)
			VALUES (?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?)
		`, p.id, p.name, p.kind, p.url, p.model, p.models, p.pricing, p.enabled, now, now); err != nil {
			return err
		}
	}

	// Default preferences
	prefs := map[string]string{
		"language":                `"en"`,
		"allowed_local_endpoints": `["127.0.0.1:8787","127.0.0.1:11434","localhost:8787"]`,
		"sidebar_collapsed":       `false`,
	}
	for k, v := range prefs {
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO app_preferences (key, value_json, updated_at) VALUES (?, ?, ?)`, k, v, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) IntegrityCheck(ctx context.Context) (string, error) {
	var res string
	err := s.DB.QueryRowContext(ctx, `PRAGMA integrity_check;`).Scan(&res)
	return res, err
}

func (s *Store) RecordAudit(ctx context.Context, action, resourceType, resourceID, status, summary string) {
	_, _ = s.DB.ExecContext(ctx, `
		INSERT INTO audit_events (id, actor, action, resource_type, resource_id, status, summary, created_at)
		VALUES (?, 'local-user', ?, ?, ?, ?, ?, ?)
	`, NewID("aud"), action, resourceType, resourceID, status, summary, NowUTC())
}

// CreateBackup exports a clean VACUUM INTO snapshot of the live SQLite database.
func (s *Store) CreateBackup(ctx context.Context, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return err
	}
	_ = os.Remove(destPath)
	escaped := strings.ReplaceAll(destPath, "'", "''")
	if _, err := s.DB.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		return fmt.Errorf("vacuum into backup: %w", err)
	}
	return ValidateSQLiteFile(ctx, destPath)
}

func ValidateSQLiteFile(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	header := make([]byte, 16)
	_, rerr := io.ReadFull(f, header)
	_ = f.Close()
	if rerr != nil || string(header) != "SQLite format 3\x00" {
		return fmt.Errorf("invalid SQLite database file header")
	}

	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()

	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&integrity); err != nil {
		return fmt.Errorf("integrity check failed: %w", err)
	}
	if integrity != "ok" {
		return fmt.Errorf("database integrity check returned: %s", integrity)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(1) FROM sqlite_master WHERE type='table' AND name='schema_migrations'").Scan(&count); err != nil || count == 0 {
		return fmt.Errorf("backup does not contain AXIOM schema_migrations table")
	}
	return nil
}

// RestoreFrom validates the uploaded backup file, captures a pre-restore recovery snapshot,
// and atomically swaps the live SQLite database file.
func (s *Store) RestoreFrom(ctx context.Context, backupFile string, recoveryDir string) (string, error) {
	if err := ValidateSQLiteFile(ctx, backupFile); err != nil {
		return "", fmt.Errorf("backup validation failed: %w", err)
	}
	recoveryPath := filepath.Join(recoveryDir, fmt.Sprintf("pre-restore-%s.db", time.Now().UTC().Format("20060102T150405Z")))
	if err := s.CreateBackup(ctx, recoveryPath); err != nil {
		return "", fmt.Errorf("failed to create pre-restore recovery snapshot: %w", err)
	}
	// Checkpoint WAL before swapping
	_, _ = s.DB.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE);`)

	// Copy validated backup into temp sibling and rename over DBPath
	tmpTarget := s.DBPath + ".restore.tmp"
	src, err := os.Open(backupFile)
	if err != nil {
		return recoveryPath, err
	}
	defer src.Close()

	dst, err := os.OpenFile(tmpTarget, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return recoveryPath, err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpTarget)
		return recoveryPath, err
	}
	if err := dst.Close(); err != nil {
		return recoveryPath, err
	}

	// Re-open live handle cleanly after atomic replace
	_ = s.DB.Close()
	_ = os.Remove(s.DBPath + "-wal")
	_ = os.Remove(s.DBPath + "-shm")
	if err := os.Rename(tmpTarget, s.DBPath); err != nil {
		return recoveryPath, err
	}

	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)", s.DBPath)
	reopened, err := sql.Open("sqlite", dsn)
	if err != nil {
		return recoveryPath, err
	}
	reopened.SetMaxOpenConns(4)
	reopened.SetMaxIdleConns(2)
	s.DB = reopened
	return recoveryPath, nil
}
