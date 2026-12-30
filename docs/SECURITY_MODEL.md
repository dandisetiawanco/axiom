# AXIOM Security Model

AXIOM is a high-privilege local developer studio that inspects source repositories, Git metadata, local databases, and API endpoints. Security is enforced as defense-in-depth across every boundary.

## Network & Access Boundaries
- **Loopback Default**: Server binds strictly to `127.0.0.1:8787` (`AXIOM_HOST=127.0.0.1`). Do not expose AXIOM directly to public networks.
- **Session & CSRF Protection**: `/api/v1/auth/session` issues an `HttpOnly; SameSite=Strict` session cookie plus a CSRF token required in `X-AXIOM-CSRF` on every non-GET/HEAD request. Requests without a matching token receive HTTP `403`.
- **Optional Local Access PIN**: Setting `AXIOM_ACCESS_PIN` requires unlocking via `/api/v1/auth/unlock` using constant-time comparison (`crypto/subtle`).
- **Browser Headers & CSP**: Strict Content Security Policy (`default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; object-src 'none'; frame-ancestors 'none'`), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`.
- **Rate & Size Limits**: Token-bucket rate limiting (120 req/min per loopback client) and `8 MiB` request body caps (`http.MaxBytesReader`).

## Filesystem, Git & SSRF Protections
- **Authorized Project Roots**: `ValidateProjectRoot` blocks sensitive OS and credential directories (`/`, `/etc`, `/private/etc`, `/System`, `/Library`, `/usr`, `~/.ssh`, `~/.aws`, `~/.gnupg`, `~/Library/Keychains`).
- **Path & Symlink Containment**: Every file read and backup restore resolves symlinks (`filepath.EvalSymlinks`) and enforces `filepath.Rel` containment strictly within its authorized root.
- **Structured Git Execution**: All Git commands execute via `exec.CommandContext(ctx, "git", args...)` without shell interpolation; destructive operations (`reset --hard`, `clean`, force push, automatic push) are not exposed.
- **SSRF Guard**: Outbound HTTP calls in API Studio, Monitors, MCP HTTP, and Automation HTTP nodes resolve DNS IPs and block loopback, RFC1918 private, CGNAT (`100.64.0.0/10`), link-local/cloud metadata (`169.254.0.0/16`), and multicast ranges on initial connect and every redirect hop. Local development ports must be explicitly allowlisted in Security Center (`allowed_local_endpoints`).

## Encrypted Developer Vault & Redaction
- **Authenticated Encryption**: Secrets are encrypted with Go standard library `AES-256-GCM` (`crypto/aes`, `crypto/cipher`) with random 96-bit nonces per write.
- **Key Storage**: Attempts non-interactive macOS Keychain lookup (`digital.ngoprek.axiom.vault`) and falls back to an auto-generated 256-bit `0600` local key file inside `AXIOM_DATA_DIR/.axiom-vault.key` (gitignored).
- **Zero Frontend Secret Exposure**: Vault endpoints return only `name`, `scope`, `masked_hint`, and `{{vault:NAME}}` references. Raw secrets are resolved strictly server-side right before outbound execution and are never stored in browser storage, request history logs, or error messages.
- **Honest Caveat**: Encryption at rest protects against casual exposure of the SQLite file, but does not substitute for full workstation disk encryption (FileVault) or OS user isolation.
