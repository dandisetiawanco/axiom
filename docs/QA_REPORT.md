# AXIOM Quality Assurance & Performance Report

Date: 2026-12-30
Target Host: MacBook Pro 13-inch 2019 (Intel Core i5 x86_64, 8 GB RAM, macOS Sequoia 15.8.5)
Build Verified: `./bin/axiom` (29 MB single self-contained Go + embedded Rust/Leptos WASM binary)
Overall Status: **PASS**

## 1. Automated Backend & Rust Test Evidence

| Suite | Command | Result |
|---|---|---|
| Rust Core Formatting | `cargo fmt --manifest-path engines/rust-core/Cargo.toml --check` | PASS |
| Rust Core Clippy | `CARGO_BUILD_JOBS=2 cargo clippy --manifest-path engines/rust-core/Cargo.toml --all-targets -- -D warnings` | PASS (0 warnings) |
| Rust Core Unit Tests | `CARGO_BUILD_JOBS=2 cargo test --manifest-path engines/rust-core/Cargo.toml` | PASS (8/8 passed in 0.02s) |
| Rust WASM Frontend Formatting | `cargo fmt --manifest-path frontend/Cargo.toml --check` | PASS |
| Rust WASM Frontend Clippy | `CARGO_BUILD_JOBS=2 cargo clippy --manifest-path frontend/Cargo.toml --target wasm32-unknown-unknown -- -D warnings` | PASS (0 warnings) |
| Go Vet | `cd backend && go vet ./...` | PASS |
| Go Race-Detected Test Suite | `cd backend && go test -race -count=1 ./...` | PASS (`security` 1.55s, `server` 2.47s, `vault` 2.40s — 6 test suites passing) |
| Trunk Release WASM Build | `CARGO_BUILD_JOBS=2 trunk build --release` | PASS (incremental 53.75s) |
| SQLite Online Backup Verification | `make backup` (`sqlite3 .backup` + `PRAGMA integrity_check`) | PASS (`ok`, 364 KB verified snapshot) |
| Playwright Global Suite | N/A | NOT INSTALLED (per 8 GB Intel workstation constraints; live browser QA performed via `chrome-devtools` MCP) |

## 2. Live Browser Click-Through & Functional QA (`chrome-devtools` MCP)

Executed against live `http://127.0.0.1:8787/` with **0 console errors** and **0 HTTP 5xx network errors**:
- **All 16 Navigation Studios**: Clicked every rail destination (`Command Center`, `Project Intelligence`, `API Studio`, `Database Studio`, `Git Workspace`, `Developer Toolbox`, `AI Playground`, `Prompt Studio`, `Model Arena`, `MCP Command`, `Agent Studio`, `RAG Studio`, `Evaluation Lab`, `Automation Engine`, `Security & Vault`, `Settings & Backup`) -> 16/16 rendered distinct headings, 0 em dashes (`hasEmDash: false`), 0 horizontal overflow (`scrollW === winW`).
- **Command Center -> Load Demo Workspace**: Clicked button -> CSRF-protected `POST /api/v1/workspace/demo` succeeded, explicit `DEMO WORKSPACE ACTIVE` banner appeared, topology updated live to `6 nodes · 5 links`, audit log updated.
- **Topology Node -> Contextual Glass Inspector**: Clicked `AXIOM Go Core` node -> right-hand `glass-inspector` panel opened displaying structured backend metadata, closed cleanly on `Close`.
- **Project Intelligence -> Live Self-Indexing**: Registered `/Users/dandisetiawan/Documents/web/axiom` -> indexed 80 real source files, 3 test files, generated 13-node dependency graph, detected 2 synthetic test patterns in security fixtures.
- **API Studio -> Live Execution**: Executed `GET http://127.0.0.1:8787/api/v1/health` -> returned `HTTP 200` with formatted JSON body, timing, and byte count; SSRF guard verified blocking `169.254.169.254` in automated test.
- **Database Studio -> Live SQL**: Executed `SELECT id, name, description, created_at FROM workspaces LIMIT 20;` -> rendered live SQLite table row (`Ngoprek Engineering Workspace`); write queries blocked on read-only connection in automated test.
- **Developer Toolbox (Rust/WASM)**: Verified `Color & WCAG` (`#FFFFFF` on `#0866FF` -> `4.82:1 Normal AA: PASS`), `JWT Inspector` (explicit unverified signature warning displayed), `Cron Helper` (computed next 5 scheduled UTC runs locally).
- **RAG Studio -> Hybrid RRF Search**: Executed retrieval query -> returned ranked chunks with `RRF` + cosine similarity scores and `[doc:chunk]` attribution.
- **Automation Engine -> DAG Execution + Rattle Status**: Executed multi-node workflow -> completed cleanly with per-node logs; confirmed `Experimental Rattle Language Adapter: Unavailable on darwin/amd64` banner visible.
- **Command Palette & Keyboard Navigation**: Opened Command Palette, dismissed via `Escape` key cleanly.
- **Localization (EN / ID)**: Toggled `EN` -> `ID` (`<html lang="id">`) -> `EN` (`<html lang="en">`) cleanly.

## 3. Defects Found During Live Visual QA and Fixed
1. **CSP Blocked Trunk Inline WASM Loader**: Initial strict `script-src 'self' 'wasm-unsafe-eval'` blocked Trunk's generated `<script type="module">` bootstrap. Fixed cleanly in `backend/internal/platform/static.go` & `middleware.go` by dynamically computing the exact SHA-256 hash (`'sha256-...'`) of `index.html`'s compiled bootstrap script on startup without adding `'unsafe-inline'`.
2. **Parallel Mount Cookie Race**: Simultaneous initial `GET /auth/session` and `GET /workspace/overview` previously triggered competing `Set-Cookie` headers, causing CSRF mismatch on first mutation. Fixed cleanly in `middleware.go` so `/api/v1/auth/session` is the single canonical session issuer.
3. **Topology Edge Label Spacing**: Increased `col_gap` to `304px` in `engines/rust-core/src/graph.rs` and added crisp pill backgrounds in `components/mod.rs` so edge labels never collide with nodes.
4. **Mobile Sheet z-index & Narrow Toolbar**: Raised `.mobile-sheet-scrim` (`z-index: 80`) and `.backdrop-scrim` (`z-index: 85`) above `.toast-stack` (`z-index: 55`), capped concurrent toasts to 2, and hid `.toolbar-inspector-btn` below `768px`.

## 4. Responsive Viewport Verification (8 Breakpoints)

| Viewport | `innerWidth` | `scrollWidth` | Horizontal Overflow | Mobile Dock / Touch Targets |
|---|---|---|---|---|
| `360 x 800` (Small Phone) | 360 | 360 | None (PASS) | Floating Glass Dock active (`48px` height >= `44px`) |
| `390 x 844` (iPhone) | 390 | 390 | None (PASS) | Floating Glass Dock (`48px`) + Expandable Studios Sheet (`46px`) |
| `430 x 932` (Large Phone) | 430 | 430 | None (PASS) | Floating Glass Dock active |
| `768 x 1024` (Tablet) | 768 | 768 | None (PASS) | Desktop rail + stacked single-column splits |
| `1024 x 768` (Small Laptop) | 1024 | 1024 | None (PASS) | Full rail + workspace |
| `1280 x 800` (13" MBP) | 1280 | 1280 | None (PASS) | Full desktop split panes |
| `1440 x 900` (Desktop) | 1440 | 1440 | None (PASS) | Full desktop + inspector |
| `1920 x 1080` (Full HD) | 1920 | 1920 | None (PASS) | Full desktop + inspector |

## 5. Measured Performance Metrics (Intel Core i5, 8 GB RAM, macOS 15.8.5)
- **Live Server Idle RSS Memory**: `28.18 MB` (`28,176 KB`) after full indexing & QA workload (`0.0%` idle CPU)
- **Live API Latency (20 consecutive runs)**:
  - `GET /api/v1/health`: `p50 = 1.80 ms`, `p95 = 3.07 ms`
  - `GET /api/v1/workspace/overview`: `p50 = 1.73 ms`, `p95 = 3.24 ms`, `max = 3.30 ms`
- **Production Artifacts**:
  - `./bin/axiom` (embedded Go + WASM binary): `29 MB`
  - `axiom-frontend_bg.wasm` (`opt-level = "z"`): `12 MB`
  - `axiom-frontend.js`: `41 KB`
  - Combined CSS (`tokens` + `glass` + `motion` + `app`): `28.2 KB`
  - `favicon.svg`: `884 B`

## 6. Anti-Slop Delivery Gate Summary
- **R-02 (No Em Dashes)**: PASS (automated DOM scan verified `hasEmDash: false` across all 16 studios).
- **R-03 (Mobile Responsiveness)**: PASS (0 overflow across 360–1920 px; 48 px mobile dock buttons & 46 px sheet buttons).
- **R-17 / R-18 / R-36 / R-38 (Evidence Over Fabrication)**: PASS (all counts come live from SQLite; Demo Workspace is opt-in and explicitly labeled `[Demo]`; Rattle verified unavailable; zero fake testimonials or stats).
- **R-25 (WCAG AA Contrast)**: PASS (all 14 palette pairs verified via `contrast-check.py`; `#0866FF` on `#EAF3FF` fail replaced with `#0054D1` 5.88:1 pass; `#FFFFFF` on `#007AFF` avoided for text).
- **R-26 / R-35 (Interactive Completeness)**: PASS (all 16 studios and primary workflows clicked and verified live with 0 console errors).
- **R-27 (Empty / Loading / Error States)**: PASS (explicit informative empty, loading, and error containers across views).
- **R-32 / R-39 (Keyboard & Semantics)**: PASS (native `<button>`, landmarks, `:focus-visible`, `cursor: pointer`, `Cmd/Ctrl+K/P/B`, `Escape` modal dismissal, `prefers-reduced-motion` and `prefers-reduced-transparency` fallbacks).
