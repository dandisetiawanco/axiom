# Changelog

All notable changes to **AXIOM: Engineering Intelligence Studio** are documented in this file.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and Semantic Versioning.

## [1.0.0] - 2026-12-30

### Added
- **Core Polyglot Architecture**:
  - Go 1.27 modular monolith (`backend/`) with Chi router, structured `slog`, WebSocket event bus (`/api/v1/events/ws`), SSE AI streaming (`/api/v1/ai/stream`), and single-binary embedded WASM hosting.
  - Pure-Rust computational core (`engines/rust-core`, `axiom-core`) with 8 unit test suites covering JSON/YAML formatting & structural diff, Myers/LCS line diff, Base64/URL/UUID v4+v7/SHA-256/SHA-512/HMAC-SHA256/JWT/env validation, Howard Hinnant UTC timestamp & 5-field cron calculator, OKLCH + WCAG 2.x contrast calculator, regex tester, XSS-safe Markdown renderer, HTTP status catalog, fuzzy search, and layered DAG layout engine.
  - Rust + Leptos 0.8 CSR WebAssembly frontend (`frontend/`) compiled via Trunk v0.22.3.
  - Local-first SQLite WAL + FTS5 database with embedded versioned migrations, `PRAGMA integrity_check`, online `VACUUM INTO` backups, and validated restore with automatic pre-restore recovery snapshots.
- **Original Visual Identity & AXIOM Liquid Glass Engine**:
  - Original geometric prism-lattice emblem (`favicon.svg`, `axiom-icon.svg`, `docs/assets/axiom-logo.svg`).
  - WCAG AA mathematically verified Apple White (`#FFFFFF`) + Porcelain (`#F8FAFC`) + Meta Blue (`#0866FF`) + Deep Blue (`#0054D1`) palette.
  - 10-role AXIOM Liquid Glass rendering system with pointer-aware specular highlights, zero nested blurs, `@supports not`, `prefers-reduced-transparency`, and `prefers-reduced-motion` fallbacks.
  - Desktop spatial IDE shell (expandable rail, multi-tab strip, contextual glass inspector, `Cmd/Ctrl+K` Command Palette, bottom status bar) and responsive mobile layout (floating glass bottom dock + expandable Studios sheet).
  - Bilingual English (default) and Bahasa Indonesia (`EN`/`ID`) interface switcher.
- **16 Functional Engineering Studios**:
  - Engineering Command Center with interactive pan/zoom/select Topology Canvas and opt-in explicit `[Demo]` workspace seeder.
  - Project Intelligence Engine with authorized root validation, ignore-aware incremental indexing, dependency parsing, health scoring, source explorer, code search, and secret scanning.
  - API Studio (SSRF-guarded REST & GraphQL client, collections, history, Vault secret interpolation, health monitors).
  - Database Studio (SQLite & PostgreSQL via `pgx/v5`, read-only default with explicit write guard, schema browser, SQL editor, CSV export, auto-derived ERD).
  - Git Workspace (non-shell structured `git` inspection, working/staged diffs, safe stage/unstage/commit).
  - Developer Toolbox (16 local browser-side Rust/WASM utilities).
  - AI Playground (Local Ollama, OpenAI-compatible, Anthropic, Google Gemini adapters; offline-safe; honest usage reporting), Prompt Engineering Studio (immutable versions + diff), and Model Arena (cost-confirmation guard + winner ratings).
  - MCP Command Center (JSON-RPC 2.0 Stdio allowlisted & Streamable HTTP discovery + approval-gated execution).
  - AI Agent Studio (visual graph, bounded steps/timeout, human approval checkpoints), RAG Engineering Studio (hybrid FTS5 BM25 + local cosine vector RRF search + citations + privacy consent toggle), AI Evaluation Lab (deterministic vs subjective mode distinction), and Automation Engine (cycle-checked DAG executor + idempotency keys).
  - Security Center & AES-256-GCM Developer Vault, plus Settings & Backup/Restore.
- **Experimental Language Verification**:
  - Completed primary-source 10-point audit of `anthropics/rattle` (`docs/RATTLE_VERIFICATION_REPORT.md`); documented exact incompatibility on macOS Intel 8 GB RAM (`x86-64 Linux` + `16–32 GiB RAM` required) and isolated adapter boundary in `engines/experimental/rattle-adapter/`.

### Fixed (During Live Visual & Browser QA)
- Dynamically computed exact SHA-256 CSP hashes for Trunk's compiled WASM loader script so strict CSP never requires `'unsafe-inline'`.
- Eliminated initial mount cookie race by keeping `/api/v1/auth/session` as the sole canonical session/CSRF issuer.
- Widened layered topology column spacing (`304px`) with pill backgrounds on edge labels to prevent label-node overlap.
- Raised mobile Studios sheet and modal scrim z-index above toast notifications and hid desktop-only Inspector trigger below `768px`.
