<p align="left">
  <img src="docs/assets/axiom-logo.svg" alt="AXIOM Engineering Intelligence Studio Logo" width="380" height="80" />
</p>

**AXIOM by Ngoprek Digital** · Engineering without boundaries · `v1.0.0`

A local-first, privacy-first **Engineering Intelligence Studio** for Fullstack Engineering, AI Engineering, software architecture, API testing, SQL exploration, Git workflows, MCP integration, RAG retrieval, evaluation, and DAG automation. Built as a single self-contained Go + Rust/Leptos WebAssembly binary optimized for 8 GB Intel macOS workstations.

![AXIOM Engineering Command Center Hero](docs/assets/axiom-hero.png)

---

## Verified Polyglot Stack

| Layer | Technology | Role |
|---|---|---|
| Core Backend | Go 1.27 (`chi/v5`, `slog`, `coder/websocket`) | REST API, SSE streaming, WebSocket event bus, non-shell Git execution, SSRF-guarded HTTP client, AI/MCP/RAG/Agent/Automation orchestration, AES-256-GCM Vault, Audit logging |
| Local Database | SQLite (`modernc.org/sqlite`, WAL, FTS5, foreign keys) | Default local-first persistence, versioned migrations, online backup (`VACUUM INTO`) & validated restore with pre-restore recovery snapshot |
| External SQL Profile | PostgreSQL (`jackc/pgx/v5`) | Read-only-by-default Database Studio connections and optional Postgres deployment profile |
| Frontend UI | Rust 1.101 + Leptos 0.8 (CSR) + WebAssembly + Trunk | Spatial IDE shell, multi-tab workspace, 10-role AXIOM Liquid Glass Engine, interactive Topology & ERD canvases, EN/ID localization, desktop + mobile responsive layouts |
| Client Compute Engine | `engines/rust-core` (`axiom-core`) | 16 local WASM utilities (JSON/YAML, LCS diff, crypto/hashing, JWT, WCAG OKLCH color, cron, regex, safe Markdown, `.env`, fuzzy search, layered DAG layout) |
| Experimental Language | `anthropics/rattle` | Primary-source verified as **x86-64 Linux only (16–32 GiB RAM required)** and reported honestly as unavailable on macOS Intel 8 GB; native transforms execute in Go/Rust ([Rattle Verification Report](docs/RATTLE_VERIFICATION_REPORT.md)) |

---

## Quick Start (One Command)

```bash
# Build production WASM + embedded Go binary and launch on http://127.0.0.1:8787
make run

# Or start directly using the compiled ./bin/axiom binary:
./scripts/start-axiom.sh
```

Open **http://127.0.0.1:8787** in your browser.

### Development Commands

| Command | Description |
|---|---|
| `make setup` | Verify Go/Rust/WASM/Trunk toolchains and tidy Go modules |
| `make build` | Compile Rust/Leptos WASM (`CARGO_BUILD_JOBS=2`) and embed into `./bin/axiom` |
| `make run` | Build and launch AXIOM on `http://127.0.0.1:8787` |
| `make test` | Run Rust core tests (`cargo test`) and Go race-detected tests (`go test -race ./...`) |
| `make lint` | Run `cargo fmt --check`, `cargo clippy -D warnings` (native + wasm32), and `go vet ./...` |
| `make check` | Full verification gate (`lint` + `test` + `build`) |
| `make backup` | Create an integrity-verified SQLite online backup in `backups/` |

---

## Live Application Gallery (22 Verified Screenshots)

All 22 screenshots in [`docs/screenshots/`](docs/screenshots/) were captured directly from the live running AXIOM binary on `http://127.0.0.1:8787`.

| Studio / View | Screenshot |
|---|---|
| **Engineering Command Center** (Topology Canvas + Live Telemetry) | [`01-command-center-desktop.png`](docs/screenshots/01-command-center-desktop.png) |
| **Contextual Glass Inspector** (`AXIOM Go Core` node inspection) | [`02-command-center-inspector.png`](docs/screenshots/02-command-center-inspector.png) |
| **Global Command Palette** (`Cmd/Ctrl+K` fuzzy search) | [`03-command-palette.png`](docs/screenshots/03-command-palette.png) |
| **Project Intelligence Engine** (Live self-indexing + Dependency Graph) | [`04-project-intelligence.png`](docs/screenshots/04-project-intelligence.png) |
| **Project Source Explorer** (Read-only code viewer & file tree) | [`05-project-source-explorer.png`](docs/screenshots/05-project-source-explorer.png) |
| **API Studio** (SSRF-guarded live `HTTP 200` execution + timing) | [`06-api-studio.png`](docs/screenshots/06-api-studio.png) |
| **Database Studio — SQL Runner** (Read-only default + live query grid) | [`07-database-studio-sql.png`](docs/screenshots/07-database-studio-sql.png) |
| **Database Studio — Auto ERD** (Foreign-key entity graph) | [`08-database-studio-erd.png`](docs/screenshots/08-database-studio-erd.png) |
| **Git Workspace** (Non-shell status, commits & unified diffs) | [`09-git-workspace.png`](docs/screenshots/09-git-workspace.png) |
| **Developer Toolbox — JSON Formatter** (100% client-side Rust/WASM) | [`10-toolbox-json-format.png`](docs/screenshots/10-toolbox-json-format.png) |
| **Developer Toolbox — Color & WCAG** (OKLCH + live `4.82:1` AA check) | [`11-toolbox-color-wcag.png`](docs/screenshots/11-toolbox-color-wcag.png) |
| **Developer Toolbox — JWT Inspector** (Explicit unverified notice) | [`12-toolbox-jwt-inspector.png`](docs/screenshots/12-toolbox-jwt-inspector.png) |
| **AI Playground** (Multi-provider adapters, offline-safe telemetry) | [`13-ai-playground.png`](docs/screenshots/13-ai-playground.png) |
| **Prompt Engineering Studio** (Versioned templates + live `{{var}}` preview) | [`14-prompt-studio.png`](docs/screenshots/14-prompt-studio.png) |
| **Model Arena** (Side-by-side comparison + paid cost confirmation) | [`15-model-arena.png`](docs/screenshots/15-model-arena.png) |
| **MCP Command Center** (JSON-RPC 2.0 Stdio/HTTP discovery + approval gate) | [`16-mcp-command-center.png`](docs/screenshots/16-mcp-command-center.png) |
| **AI Agent Studio** (Visual graph + `awaiting_approval` human checkpoint) | [`17-agent-studio.png`](docs/screenshots/17-agent-studio.png) |
| **RAG Engineering Studio** (Hybrid FTS5 BM25 + vector RRF + citations) | [`18-rag-studio.png`](docs/screenshots/18-rag-studio.png) |
| **AI Evaluation Lab** (Deterministic vs subjective pass-rate runs) | [`19-evaluation-lab.png`](docs/screenshots/19-evaluation-lab.png) |
| **Automation Engine & Rattle Status** (Cycle-checked DAG + Rattle report) | [`20-automation-engine-rattle.png`](docs/screenshots/20-automation-engine-rattle.png) |
| **Security Center & Developer Vault** (AES-256-GCM + SSRF allowlist + audit) | [`21-security-center-vault.png`](docs/screenshots/21-security-center-vault.png) |
| **Mobile Responsive Layout** (`390x844` Floating Liquid Glass Bottom Dock) | [`22-mobile-responsive-dock.png`](docs/screenshots/22-mobile-responsive-dock.png) |

---

## Repository Structure

```text
axiom/
├── backend/                     # Go 1.27 modular monolith (API, SQLite, Vault, Security, Git, AI, MCP, RAG, Agents, Automation)
├── frontend/                    # Rust + Leptos 0.8 CSR WebAssembly SPA + AXIOM Liquid Glass Engine
├── engines/
│   ├── rust-core/               # Pure-Rust axiom-core engine (16 utilities, DAG layout, diff, WCAG, fuzzy search)
│   └── experimental/            # Isolated Rattle adapter contract (verified unavailable on macOS Intel 8 GB)
├── scripts/
│   └── start-axiom.sh           # One-command macOS launcher
├── docs/
│   ├── assets/
│   │   ├── axiom-logo.svg
│   │   ├── axiom-hero.png
│   │   └── axiom-social-preview.png
│   ├── screenshots/             # 22 verified live application screenshots
│   ├── ARCHITECTURE.md
│   ├── QA_REPORT.md
│   └── RATTLE_VERIFICATION_REPORT.md
├── README.md
├── SECURITY.md
├── CONTRIBUTING.md
├── CHANGELOG.md
├── THIRD_PARTY_NOTICES.md
├── .gitignore
├── .env.example
└── Makefile
```

---

## Documentation & Governance

- [Architecture Specification](docs/ARCHITECTURE.md) · [Architecture Decision Records](docs/ARCHITECTURE_DECISIONS.md)
- [Quality Assurance & Performance Report](docs/QA_REPORT.md)
- [Rattle Experimental Verification Report](docs/RATTLE_VERIFICATION_REPORT.md)
- [Security Policy](SECURITY.md) · [Detailed Security Model](docs/SECURITY_MODEL.md)
- [API & Database Reference](docs/API_AND_DATABASE.md)
- [AI, MCP & RAG Configuration Guide](docs/AI_MCP_GUIDE.md)
- [Contributing Guide](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Third-Party Notices](THIRD_PARTY_NOTICES.md)
- [Skill & MCP Execution Log](docs/SKILL_EXECUTION_LOG.md) · [Troubleshooting & Roadmap](docs/TROUBLESHOOTING_AND_ROADMAP.md)
