# AXIOM System Architecture

AXIOM is engineered as a **local-first, privacy-first polyglot modular monolith** optimized for sustained daily use on an 8 GB RAM Intel macOS workstation.

## High-Level Topology

```mermaid
flowchart LR
    Browser["Browser Runtime (Rust / Leptos 0.8 CSR WASM)"]
    RustCore["engines/rust-core (axiom-core)"]
    GoServer["Go 1.27 Modular Monolith (127.0.0.1:8787)"]
    SQLite["SQLite WAL + FTS5 (axiom.db)"]
    Vault["AES-256-GCM Developer Vault"]
    LocalFS["Authorized Local Project Roots & Git"]
    External["Optional External Services (SSRF-Guarded APIs, Postgres, Ollama, AI APIs, MCP)"]

    Browser --> RustCore
    Browser -->|"REST / SSE / WebSocket + X-AXIOM-CSRF"| GoServer
    GoServer --> SQLite
    GoServer --> Vault
    GoServer -->|"PathGuard + Non-Shell Git"| LocalFS
    GoServer -->|"SSRF Guard + Approval Gates"| External
```

## Layer Responsibilities

### 1. Go Core Backend (`backend/`)
Single statically built modular monolith with explicit domain packages under `backend/internal/`:
- **`platform/`**: Env config, SQLite WAL + FTS5 store with atomic versioned migrations (`migrations/001_initial.sql`), `VACUUM INTO` backup + validated pre-restore snapshot recovery, in-process EventBus & background task cancellation, and embedded static WASM serving with dynamic SHA-256 CSP hash extraction.
- **`security/`**: OWASP security headers, loopback `HttpOnly; SameSite=Strict` session + `X-AXIOM-CSRF` double-submit middleware, per-client token-bucket rate limiter, `8 MiB` body cap, DNS-resolving SSRF guard (including redirect hops + explicit local dev allowlist), symlink-resolving `PathGuard`, and regex secret scanner with redaction.
- **`vault/`**: Authenticated `AES-256-GCM` credential store with macOS Keychain lookup / `0600` keyfile fallback and server-side `{{vault:NAME}}` template resolution.
- **`projects/` & `git/`**: Ignore-aware incremental project indexer (`go.mod`, `Cargo.toml`, `package.json`, SQL/API/doc/debt/secret detection) and structured non-shell `git` command execution.
- **`api/` & `database/`**: SSRF-guarded REST/GraphQL client with collections/history/monitors, plus SQLite & PostgreSQL (`pgx/v5`) schema/ERD inspector and read-only-by-default SQL runner.
- **`ai/`, `mcp/`, `rag/`, `agents/`, `automation/`**: Multi-provider AI adapters (Ollama, OpenAI-compatible, Anthropic, Gemini), JSON-RPC 2.0 Stdio/Streamable HTTP MCP client, hybrid FTS5 BM25 + local cosine vector RRF RAG engine, bounded Agent runner with human approval checkpoints, Deterministic/Subjective Evaluation Lab, and cycle-checked DAG Automation Engine.

### 2. Pure-Rust Computational Core (`engines/rust-core/`)
`axiom-core` compiles with zero DOM dependencies so every computational utility runs both natively (`cargo test`) and in-browser via WebAssembly:
- `json_yaml.rs`: JSON pretty-print, minify, validation, structural path diff, YAML validation/formatting and JSON conversion.
- `diff.rs`: Memory-bounded LCS line-by-line diff (powers Toolbox Diff & Prompt Studio version diff).
- `encoding.rs`: Base64, URL codec, UUID v4/v7, SHA-256/SHA-512/HMAC-SHA256, local unverified JWT inspector, `.env` validator.
- `time_cron.rs`: Howard Hinnant civil calendar epoch/ISO-8601 converter and 5-field cron next-5-runs predictor.
- `color.rs`: HEX/RGB/HSL/OKLCH converter and exact WCAG 2.x relative luminance & contrast ratio math.
- `text_tools.rs`: Regex capture tester, XSS-safe Markdown-to-HTML renderer, HTTP status reference, fuzzy search scorer.
- `graph.rs`: Deterministic layered DAG coordinate and edge router for Command Center Topology, Project Dependency Graph, Database ERD, Agent Graph, and Automation DAGs.

### 3. Rust + Leptos 0.8 CSR Frontend (`frontend/`)
- Compiled to `wasm32-unknown-unknown` with `trunk build --release` (`CARGO_BUILD_JOBS=2`) and embedded directly into `./bin/axiom` via `//go:embed all:static`.
- **AXIOM Liquid Glass Engine** (`styles/glass.css`, `src/glass/mod.rs`): 10 distinct semantic optical roles (`glass-nav`, `glass-dock`, `glass-palette`, `glass-inspector`, `glass-modal`, `glass-menu`, `glass-toolbar`, `glass-toast`, `glass-selection`, `glass-canvas`) with pointer-aware specular coordinates (`--gx`, `--gy`), zero nested blurs, and `@supports not`, `prefers-reduced-transparency`, and `prefers-reduced-motion` fallbacks.
- **Solid Reading Surfaces**: Code editors, SQL results, logs, diffs, and tables render on opaque `#FFFFFF` / `#F8FAFC` surfaces for uninterrupted legibility.

### 4. Experimental Language Boundary (`engines/experimental/rattle-adapter/`)
Defines an isolated subprocess sandbox contract (timeout, restricted filesystem, no network, JSON schema I/O) for `anthropics/rattle`. Because official Rattle exclusively supports `x86-64 Linux` with `16–32 GiB RAM` (verified in [RATTLE_VERIFICATION_REPORT.md](RATTLE_VERIFICATION_REPORT.md)), the adapter reports honest `unavailable_on_host` status on `darwin/amd64` while native workflow transforms execute in Go + Rust.

For individual architectural rationale decisions, see [ARCHITECTURE_DECISIONS.md](ARCHITECTURE_DECISIONS.md).
