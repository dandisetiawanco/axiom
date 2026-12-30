# Third-Party Notices

AXIOM builds upon open-source libraries across Go, Rust, and WebAssembly. All direct dependencies and their licenses are listed below.

## Go Backend Dependencies (`backend/go.mod`)

| Package | Version | License | Purpose |
|---|---|---|---|
| `github.com/go-chi/chi/v5` | `v5.2.5` | MIT | Lightweight idiomatic HTTP router |
| `modernc.org/sqlite` | `v1.37.1` | BSD-3-Clause | Pure-Go SQLite database engine (WAL, FTS5) |
| `github.com/jackc/pgx/v5` | `v5.7.6` | MIT | PostgreSQL driver & stdlib adapter |
| `github.com/coder/websocket` | `v1.8.14` | ISC | Minimal WebSocket library for Go |
| `github.com/google/uuid` | `v1.6.0` | BSD-3-Clause | RFC 4122/9562 UUID support |

## Rust Core & Frontend Dependencies (`engines/rust-core/Cargo.toml`, `frontend/Cargo.toml`)

| Crate | Version Line | License | Purpose |
|---|---|---|---|
| `leptos` | `0.8` | MIT | Fine-grained reactive Rust WebAssembly UI framework |
| `wasm-bindgen` / `wasm-bindgen-futures` | `0.2` / `0.4` | MIT OR Apache-2.0 | Rust-to-JavaScript / WebAssembly bindings |
| `web-sys` / `js-sys` | `0.3` | MIT OR Apache-2.0 | Raw Web API and JavaScript standard bindings |
| `serde` / `serde_json` | `1` | MIT OR Apache-2.0 | Serialization & JSON parsing/formatting |
| `sha2` / `hmac` | `0.10` / `0.12` | MIT OR Apache-2.0 | RustCrypto SHA-256, SHA-512, and HMAC-SHA256 |
| `base64` | `0.22` | MIT OR Apache-2.0 | Base64 standard & URL-safe encoding/decoding |
| `regex` | `1` | MIT OR Apache-2.0 | Linear-time regular expression engine |

## Build Tooling

| Tool | License | Purpose |
|---|---|---|
| Go Toolchain (`golang.org`) | BSD-3-Clause | Backend compiler, race detector, standard library |
| Rust & Cargo (`rust-lang.org`) | MIT OR Apache-2.0 | Systems & WebAssembly compiler, formatter, Clippy |
| Trunk (`trunk-rs/trunk`) | MIT OR Apache-2.0 | WASM web application bundler (`v0.22.3`) |
| SQLite CLI (`sqlite.org`) | Public Domain | Local database inspection and online backup verification |

## Experimental Language Reference Notice

- **Rattle** (`https://github.com/anthropics/rattle`, Copyright 2026 Anthropic PBC, Apache License 2.0): Evaluated via primary-source repository inspection only. No Rattle source code, binaries, or compiler artifacts are bundled in AXIOM due to x86-64 Linux and 16–32 GiB RAM requirements documented in `docs/RATTLE_VERIFICATION_REPORT.md`.
