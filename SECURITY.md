# Security Policy

## Supported Versions

| Version | Supported | Notes |
|---|---|---|
| `1.0.x` | Yes | Local loopback engineering workstation release |

## Security Architecture Summary

AXIOM operates as a privileged local developer workspace capable of inspecting local repositories, Git trees, SQL databases, and outbound HTTP endpoints. Defense-in-depth controls are enforced across all runtime boundaries:

1. **Loopback-Only Default Binding**: Binds strictly to `127.0.0.1:8787` (`AXIOM_HOST=127.0.0.1`). Do not expose AXIOM directly to untrusted public networks.
2. **Local Session, Optional PIN & CSRF Protection**: `/api/v1/auth/session` issues an `HttpOnly; SameSite=Strict` session cookie plus a CSRF token required in `X-AXIOM-CSRF` on all mutating HTTP verbs (`POST`, `PUT`, `PATCH`, `DELETE`). Setting `AXIOM_ACCESS_PIN` gates workspace access behind constant-time PIN verification (`crypto/subtle`).
3. **Strict Content Security Policy**: Computes exact SHA-256 CSP hashes dynamically for the compiled Trunk WebAssembly loader (`script-src 'self' 'wasm-unsafe-eval' 'sha256-...'`), with `object-src 'none'`, `frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy: no-referrer`.
4. **SSRF Protection**: Outbound HTTP requests (API Studio, API Monitors, MCP HTTP, Automation HTTP nodes) resolve DNS IPs and block loopback, RFC1918 private, CGNAT (`100.64.0.0/10`), link-local/cloud metadata (`169.254.0.0/16`), and multicast ranges across initial connections and redirects. Local development endpoints require explicit opt-in via `allowed_local_endpoints`.
5. **Path Traversal & Symlink Containment**: Project registration rejects protected system and credential folders (`/`, `/etc`, `/private/etc`, `/System`, `/Library`, `/usr`, `~/.ssh`, `~/.aws`, `~/.gnupg`, `~/Library/Keychains`). File reads and backup restores resolve symlinks (`filepath.EvalSymlinks`) and verify containment within authorized roots.
6. **Non-Shell Git Execution**: All Git commands execute via `exec.CommandContext(ctx, "git", args...)` without shell interpolation; destructive operations (`reset --hard`, `clean`, force push, automatic push) are blocked.
7. **Authenticated Vault Encryption (`AES-256-GCM`)**: Secrets are encrypted server-side using Go stdlib `crypto/aes` + `crypto/cipher` GCM with 96-bit random nonces. Master keys load from macOS Keychain (`digital.ngoprek.axiom.vault`) when available or a `0600` local key file inside `AXIOM_DATA_DIR`. Raw credentials are never returned to browser storage, logs, or API history; only masked hints and `{{vault:NAME}}` references are exposed to the UI.
8. **Human-in-the-Loop Execution Guardrails**: External MCP tool calls require explicit user approval (`approved=true`) and tag responses as untrusted data; AI Agents support mandatory `awaiting_approval` pause checkpoints; external databases default to read-only.

> Encryption at rest does not by itself make a workstation secure. Keep macOS FileVault, OS updates, and repository `.gitignore` hygiene enabled.

## Reporting a Vulnerability

If you discover a security issue in AXIOM:

- **Do not** open a public issue containing exploit payloads, credentials, or private vault data.
- Report privately to the maintainer (**Ngoprek Digital / Dandi Setiawan**) with:
  - Affected component and exact file path / endpoint
  - Minimal reproduction steps
  - Impact assessment and suggested remediation
- Include zero real secrets, tokens, or personal data in any reproduction artifact.

See [docs/SECURITY_MODEL.md](docs/SECURITY_MODEL.md) for the detailed threat and control breakdown.
