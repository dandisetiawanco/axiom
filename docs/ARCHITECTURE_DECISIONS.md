# AXIOM Architecture Decision Records

## ADR-001: Active Workspace Directory
- **Context**: The prompt referenced `~/Documents/axiom`, while the active workspace opened by the user in Antigravity is `/Users/dandisetiawan/Documents/web/axiom` (empty directory created immediately before the prompt; `~/Documents/axiom` does not exist).
- **Decision**: Implement AXIOM directly inside the opened workspace `/Users/dandisetiawan/Documents/web/axiom` in accordance with workspace containment rules, and report the exact directory in the final summary.

## ADR-002: Go Modular Monolith with Pure-Go SQLite + Optional PostgreSQL
- **Context**: AXIOM must run fast and reliably on an Intel MacBook Pro (x86_64, 8 GB RAM) with minimal external services, local-first persistence, and optional PostgreSQL connectivity.
- **Decision**: Use Go 1.27.4 with `go-chi/chi/v5`, structured `log/slog`, pure-Go SQLite (`modernc.org/sqlite`, WAL mode, `PRAGMA foreign_keys = ON`, FTS5), `jackc/pgx/v5` for PostgreSQL Database Studio connections and optional Postgres profile, and `coder/websocket` for WebSocket support.
- **Consequences**: Zero CGO build friction, single statically linked macOS x86_64 binary serving both REST/SSE/WS APIs and compiled Rust WASM assets on `http://127.0.0.1:8787`.

## ADR-003: Rust + Leptos CSR WebAssembly Frontend + Shared `axiom-core` Crate
- **Context**: Frontend must be powered by Rust and WebAssembly (Leptos CSR + Trunk) without React/Vue/Next.js, while keeping compilation practical on 8 GB RAM (`CARGO_BUILD_JOBS=2`).
- **Decision**: Split pure computational logic into `engines/rust-core` (`axiom-core`, zero DOM dependency) and mount the Leptos CSR SPA in `frontend/`. Native `cargo test` verifies all computational engines in seconds; `trunk build --release` bundles the WASM frontend into `frontend/dist/` which the Go server serves directly.

## ADR-004: Rattle Experimental Language Verification Outcome
- **Context**: Phase 04 requires rigorous 10-point primary-source verification of Anthropic's Rattle language before any installation or integration.
- **Decision**: Verified official repository `https://github.com/anthropics/rattle` (Apache-2.0, Copyright 2026 Anthropic PBC, created 2026-12-17, marked unmaintained research preview, not security audited). Official documentation explicitly states: *"Rattle only supports x86-64 Linux"* and requires 16–32 GiB RAM + 4–6 hours on 12 cores to bootstrap via Bazel. It is incompatible with macOS Intel (`x86_64-apple-darwin`, 8 GB RAM).
- **Consequences**: AXIOM implements an isolated adapter contract in `engines/experimental/rattle-adapter/` reporting honest `unavailable` status on macOS, while executing workflow policies and transformations via the verified Go + Rust native policy engine (never mislabeled as Rattle). See `docs/RATTLE_VERIFICATION_REPORT.md`.

## ADR-005: WCAG AA Contrast Calibration for Apple White + Meta Blue Palette
- **Context**: Mathematical verification with `contrast-check.py` revealed `#0866FF` on `#EAF3FF` is `4.31:1` (fails 4.5:1 normal text) and `#FFFFFF` on `#007AFF` is `4.02:1` (fails 4.5:1 normal text).
- **Decision**: Use `#0866FF` with `#FFFFFF` text (`4.82:1` PASS) for primary actions, `#0054D1` on `#EAF3FF` (`5.88:1` PASS) for active tinted text/selection labels, and restrict `#007AFF` and `#D9F7FF` strictly to non-text optical rims, focus accents, and large graphical markers (`>= 3.0:1`).

## ADR-006: Local Security Posture (Loopback, Session/CSRF, Vault Encryption, SSRF & Path Guards)
- **Context**: AXIOM is a high-privilege local developer tool that inspects source code, Git repos, SQL databases, and APIs.
- **Decision**: Bind strictly to `127.0.0.1:8787` by default; enforce `HttpOnly; SameSite=Strict` session cookies + `X-AXIOM-CSRF` double-submit protection on all mutating endpoints; enforce strict CSP; validate symlink-resolved paths against explicitly registered workspace roots; block private/loopback/metadata IPs in outbound HTTP requests unless explicitly allowlisted by user; encrypt Vault secrets with AES-256-GCM using a local `0600` key (or macOS Keychain when available) and never return raw secret material to browser storage or logs.
