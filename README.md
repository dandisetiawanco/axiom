# AXIOM: Engineering Intelligence Studio

**AXIOM by Ngoprek Digital** · Engineering without boundaries · v1.0.0

A local-first, privacy-first Engineering Intelligence Studio built for daily Fullstack and AI Engineering on macOS Intel (8 GB RAM). AXIOM unites a Go modular monolith backend, a Rust/Leptos WebAssembly frontend with the AXIOM Liquid Glass visual system, a pure-Rust computational core (`axiom-core`), and local SQLite WAL persistence in a single loopback application.

## Verified Technology Stack

| Layer | Technology | Role |
|---|---|---|
| Core Backend | Go 1.27 (`chi/v5`, `slog`, `coder/websocket`) | REST API, SSE streaming, WebSocket events, Git execution, SSRF-guarded HTTP proxy, AI/MCP/RAG/Agent/Automation orchestration, AES-256-GCM Vault, Audit logging |
| Local Database | SQLite (`modernc.org/sqlite`, WAL, FTS5, foreign keys) | Default local-first persistence, versioned migrations, online backup & validated restore |
| External DB Profile | PostgreSQL (`jackc/pgx/v5`) | Read-only-by-default Database Studio connections and optional Postgres profile |
| Frontend UI | Rust 1.101 + Leptos 0.8 (CSR) + WebAssembly + Trunk | Spatial IDE shell, multi-tab workspace, AXIOM Liquid Glass Engine, interactive Topology & ERD canvases, EN/ID localization, desktop + mobile layouts |
| Client Compute Engine | `engines/rust-core` (`axiom-core`) | JSON/YAML format & diff, Myers/LCS line diff, Base64/URL/UUID/SHA/HMAC/JWT/Color+WCAG/Regex/Safe Markdown/Cron/`.env`/DAG Layout/Fuzzy Search running 100% locally in WASM |
| Experimental Language | `anthropics/rattle` | Primary-source verified as **x86-64 Linux only (16-32 GiB RAM required)**; cleanly reported as unavailable on macOS Intel 8 GB. Native policy & transforms run in Go/Rust (see [Rattle Verification Report](docs/RATTLE_VERIFICATION_REPORT.md)). |

## Quick Start (One Command)

```bash
# Build production WASM + embedded Go binary and start AXIOM on http://127.0.0.1:8787
make run
# Or directly:
./scripts/start-axiom.sh
```

Then open **http://127.0.0.1:8787** in your browser.

## Development Commands

| Command | Description |
|---|---|
| `make setup` | Verify Go/Rust/WASM/Trunk toolchains and tidy Go modules |
| `make build` | Build optimized Rust/Leptos WASM bundle (`CARGO_BUILD_JOBS=2`) and embed into `./bin/axiom` |
| `make run` | Build and start AXIOM on `http://127.0.0.1:8787` |
| `make test` | Run Rust core unit tests (`cargo test`) and Go race-detected suite (`go test -race ./...`) |
| `make lint` | Run `cargo fmt --check`, `cargo clippy -D warnings` (core + wasm32), and `go vet ./...` |
| `make check` | Full verification gate (`lint` + `test` + `build`) |
| `make backup` | Create an integrity-checked SQLite online backup in `backups/` |

## Implemented Studios (16 Modules)

1. **Engineering Command Center**: Live telemetry, interactive pan/zoom/select Engineering Topology Canvas, active projects, AI provider statuses, API monitors, audit feed, and an explicit opt-in **Load Demo Workspace** loader.
2. **Project Intelligence Engine**: Register authorized local folders, incremental ignore-aware indexing, language/framework/dependency parsing, health score, file tree, read-only source inspector, code search, and secret exposure scanning.
3. **API Studio**: REST & GraphQL request builder, collections, history, Vault `{{vault:NAME}}` interpolation, SSRF protection with approved local dev allowlist, response timing/size inspection, and API health monitors.
4. **Database Studio**: SQLite & PostgreSQL connections, read-only default with explicit write guard, schema/table/index/FK explorer, statement-timeout SQL editor, CSV export, and auto-derived Entity-Relationship Diagram.
5. **Git Workspace**: Safe structured non-shell `git` execution (status, branches, commits, working/staged diffs, safe stage/unstage/commit; blocks destructive resets and never auto-pushes).
6. **Developer Toolbox (16 Local WASM Utilities)**: JSON Formatter, JSON Diff, YAML Formatter/JSON Converter, Base64, URL Codec, UUID v4/v7, SHA-256/SHA-512/HMAC-SHA256, Timestamp Converter, Regex Tester, JWT Inspector (explicit unverified warning), Color Converter + WCAG AA/AAA Contrast Checker, Text Diff, XSS-Safe Markdown Preview, HTTP Status Reference, Cron Helper + Next 5 Runs, and `.env` Validator.
7. **AI Playground**: Multi-provider adapters (Local Ollama, OpenAI-compatible, Anthropic, Google Gemini), SSE streaming, persisted sessions, honest token/latency/cost display (works 100% offline without paid keys).
8. **Prompt Engineering Studio**: Versioned library, tags/categories, live `{{variable}}` preview, immutable version snapshots, and local Rust revision diff.
9. **Model Arena**: Side-by-side multi-model comparison with mandatory cost-awareness confirmation and winner ratings.
10. **MCP Command Center**: Real JSON-RPC 2.0 Stdio (allowlisted binaries) and Streamable HTTP client with live `initialize` + `tools/resources/prompts` discovery, approval-gated execution, and untrusted-data tagging.
11. **AI Agent Studio**: Visual agent graph, Go bounded execution (max steps, timeout, local RAG context), and human-in-the-loop `awaiting_approval` pause/approve/reject checkpoints.
12. **RAG Engineering Studio**: Local document ingestion (`.md`, `.txt`, `.json`, `.go`, `.rs`, `.sql`, `.yaml`, `.csv`, `.html`), structure-aware chunking, hybrid SQLite FTS5 BM25 + local cosine vector Reciprocal Rank Fusion search, `[doc:chunk]` citations, Recall@k/MRR eval, and external-AI privacy consent toggle.
13. **AI Evaluation Lab**: Datasets and test cases separating deterministic assertions (`exact`, `contains`, `regex`, `json_valid`) from subjective AI-judged rubrics, with regression history.
14. **Automation Engine**: Visual cycle-checked DAG workflow canvas, Go bounded executor (`manual`, `schedule`, `webhook`, SSRF-guarded `http`, `condition`, bounded `delay`, native `transform`, `ai`, approved `mcp`, `notification`, `output`), idempotency keys, and verified Rattle unavailable status.
15. **Security Center & Developer Vault**: Live posture checks, project secret scanner findings, AES-256-GCM encrypted credential vault (raw values never returned to browser), SSRF local allowlist editor, and audit event log.
16. **Settings, Localization & Backup**: English / Bahasa Indonesia UI switcher, AI provider Vault bindings, SQLite `PRAGMA integrity_check`, online backup creation, and validated restore with automatic pre-restore recovery snapshot.

## Documentation Index

- [Implementation Plan](docs/IMPLEMENTATION_PLAN.md)
- [Architecture Decision Records](docs/ARCHITECTURE_DECISIONS.md)
- [Skill & MCP Execution Log](docs/SKILL_EXECUTION_LOG.md)
- [Rattle Verification Report](docs/RATTLE_VERIFICATION_REPORT.md)
- [Security Model](docs/SECURITY_MODEL.md)
- [API & Database Documentation](docs/API_AND_DATABASE.md)
- [AI, MCP & RAG Configuration Guide](docs/AI_MCP_GUIDE.md)
- [Quality Assurance & Performance Report](docs/QA_REPORT.md)
- [Troubleshooting, Limitations & Roadmap](docs/TROUBLESHOOTING_AND_ROADMAP.md)
