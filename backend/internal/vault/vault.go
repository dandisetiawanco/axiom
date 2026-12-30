package vault

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/security"
)

type SecretMeta struct {
	Name       string `json:"name"`
	Scope      string `json:"scope"`
	MaskedHint string `json:"masked_hint"`
	Reference  string `json:"reference"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type Service struct {
	store     *platform.Store
	masterKey []byte
	keySource string
}

var (
	validNameRe = regexp.MustCompile(`^[A-Z0-9_]{2,64}$`)
	vaultRefRe  = regexp.MustCompile(`\{\{vault:([A-Z0-9_]{2,64})\}\}`)
)

func NewService(store *platform.Store, dataDir string) (*Service, error) {
	key, source, err := loadOrCreateMasterKey(dataDir)
	if err != nil {
		return nil, fmt.Errorf("initialize vault key: %w", err)
	}
	return &Service{
		store:     store,
		masterKey: key,
		keySource: source,
	}, nil
}

func (s *Service) KeySource() string {
	return s.keySource
}

func (s *Service) Set(ctx context.Context, name, scope, plaintext string) (SecretMeta, error) {
	normName := strings.ToUpper(strings.TrimSpace(name))
	if !validNameRe.MatchString(normName) {
		return SecretMeta{}, fmt.Errorf("secret name must be 2 to 64 uppercase letters, digits, or underscores")
	}
	if strings.TrimSpace(plaintext) == "" {
		return SecretMeta{}, fmt.Errorf("secret value cannot be empty")
	}
	if scope == "" {
		scope = "general"
	}

	nonce, ciphertext, err := encryptAESGCM(s.masterKey, []byte(plaintext))
	if err != nil {
		return SecretMeta{}, fmt.Errorf("encrypt secret: %w", err)
	}
	hint := security.RedactSecret(plaintext)
	now := platform.NowUTC()

	_, err = s.store.DB.ExecContext(ctx, `
		INSERT INTO vault_secrets (name, scope, masked_hint, nonce, ciphertext, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			scope = excluded.scope,
			masked_hint = excluded.masked_hint,
			nonce = excluded.nonce,
			ciphertext = excluded.ciphertext,
			updated_at = excluded.updated_at
	`, normName, scope, hint, nonce, ciphertext, now, now)
	if err != nil {
		return SecretMeta{}, err
	}
	s.store.RecordAudit(ctx, "vault.set", "vault_secret", normName, "ok", "Stored encrypted credential in vault (value redacted)")

	return SecretMeta{
		Name:       normName,
		Scope:      scope,
		MaskedHint: hint,
		Reference:  "{{vault:" + normName + "}}",
		CreatedAt:  now,
		UpdatedAt:  now,
	}, nil
}

func (s *Service) List(ctx context.Context) ([]SecretMeta, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT name, scope, masked_hint, created_at, updated_at
		FROM vault_secrets ORDER BY name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SecretMeta
	for rows.Next() {
		var m SecretMeta
		if err := rows.Scan(&m.Name, &m.Scope, &m.MaskedHint, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		m.Reference = "{{vault:" + m.Name + "}}"
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) Delete(ctx context.Context, name string) error {
	normName := strings.ToUpper(strings.TrimSpace(name))
	_, err := s.store.DB.ExecContext(ctx, `DELETE FROM vault_secrets WHERE name = ?`, normName)
	if err == nil {
		s.store.RecordAudit(ctx, "vault.delete", "vault_secret", normName, "ok", "Deleted credential from vault")
	}
	return err
}

// GetRaw retrieves the decrypted secret strictly for server-side execution (never returned to API clients).
func (s *Service) GetRaw(ctx context.Context, name string) (string, error) {
	normName := strings.ToUpper(strings.TrimSpace(name))
	var nonce, ciphertext []byte
	err := s.store.DB.QueryRowContext(ctx, `SELECT nonce, ciphertext FROM vault_secrets WHERE name = ?`, normName).Scan(&nonce, &ciphertext)
	if err != nil {
		return "", fmt.Errorf("secret %q not found in vault", normName)
	}
	plain, err := decryptAESGCM(s.masterKey, nonce, ciphertext)
	if err != nil {
		return "", fmt.Errorf("decrypt secret %q: %w", normName, err)
	}
	return string(plain), nil
}

// ResolveReferences replaces {{vault:NAME}} placeholders server-side right before outbound execution.
func (s *Service) ResolveReferences(ctx context.Context, input string) (string, error) {
	if !strings.Contains(input, "{{vault:") {
		return input, nil
	}
	var resolveErr error
	replaced := vaultRefRe.ReplaceAllStringFunc(input, func(match string) string {
		if resolveErr != nil {
			return match
		}
		sub := vaultRefRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		val, err := s.GetRaw(ctx, sub[1])
		if err != nil {
			resolveErr = err
			return match
		}
		return val
	})
	if resolveErr != nil {
		return "", resolveErr
	}
	return replaced, nil
}

func encryptAESGCM(key, plaintext []byte) ([]byte, []byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}
	ct := gcm.Seal(nil, nonce, plaintext, nil)
	return nonce, ct, nil
}

func decryptAESGCM(key, nonce, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ciphertext, nil)
}

func loadOrCreateMasterKey(dataDir string) ([]byte, string, error) {
	// Prefer OS Keychain on macOS when non-interactive access succeeds; fall back cleanly to 0600 file inside dataDir
	if runtime.GOOS == "darwin" && os.Getenv("AXIOM_VAULT_FILE_ONLY") != "1" {
		if key, ok := tryMacOSKeychain(); ok {
			return key, "macos-keychain", nil
		}
	}

	keyFile := filepath.Join(dataDir, ".axiom-vault.key")
	if raw, err := os.ReadFile(keyFile); err == nil {
		decoded, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if derr == nil && len(decoded) == 32 {
			return decoded, "local-keyfile-0600", nil
		}
	}

	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, "", err
	}
	enc := base64.StdEncoding.EncodeToString(key)
	if err := os.WriteFile(keyFile, []byte(enc+"\n"), 0o600); err != nil {
		return nil, "", err
	}
	return key, "local-keyfile-0600", nil
}

func tryMacOSKeychain() ([]byte, bool) {
	const service = "digital.ngoprek.axiom.vault"
	const account = "master-key"
	out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", service, "-a", account, "-w").Output()
	if err == nil {
		decoded, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
		if derr == nil && len(decoded) == 32 {
			return decoded, true
		}
	}
	return nil, false
}
