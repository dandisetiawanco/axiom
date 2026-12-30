# Troubleshooting, Known Limitations & Future Roadmap

## Troubleshooting
- **Port 8787 already in use**: Override via `AXIOM_PORT=8788 ./scripts/start-axiom.sh` (and add `127.0.0.1:8788` to Approved Local Dev Endpoints in Security Center if testing self-endpoints).
- **Local Ollama unreachable**: Ollama is intentionally stopped on 8 GB macOS workstations when unused. Run `ollama serve` (or `ai-start`) only when invoking local models.
- **API Studio blocks localhost request**: By default SSRF protection blocks private and loopback targets. Add `host:port` (e.g., `127.0.0.1:3000`) to **Approved Local Dev Endpoints** in **Security & Vault**.
- **Database Studio blocks INSERT/UPDATE/DELETE**: External and local connections default to read-only. Click **Unlock writes** on the connection AND check **Authorize write SQL** before executing write queries.

## Known Limitations (Documented Honestly)
1. **Rattle Experimental Language**: Official `anthropics/rattle` exclusively targets x86-64 Linux (no glibc) and requires 16–32 GiB RAM + Bazel + 4–6 hours to bootstrap. It is unavailable on macOS Intel 8 GB; AXIOM executes workflow transforms via the native Go/Rust policy engine and reports Rattle honestly as unavailable.
2. **Database Studio WebSocket & Live Streaming UI**: WebSocket event broadcasting (`/api/v1/events/ws`) and SSE AI streaming (`/api/v1/ai/stream`) are implemented in the Go backend; the API Studio UI currently executes REST and GraphQL over HTTP while exposing `/api/v1/events/ws` for live workspace events.
3. **Playwright Global Suite**: Global Playwright browser binaries were not downloaded to preserve SSD/RAM on the 8 GB Intel MacBook Pro; live browser visual and functional QA is executed via the installed `chrome-devtools` MCP server against local Chromium/Brave.
4. **Native Desktop Wrapper**: AXIOM runs as a single local Go binary serving embedded Rust/Leptos WebAssembly on `http://127.0.0.1:8787`. No Tauri/Electron `.app`/`.dmg` wrapper is claimed or packaged in v1.0.0.
5. **RAG Document Extractors**: Plain-text and source formats (`.md`, `.txt`, `.json`, `.go`, `.rs`, `.sql`, `.yaml`, `.csv`, `.html`) are supported natively; binary PDF/DOCX extraction is not bundled in v1.0.0.

## Future Roadmap
- Native WebSocket interactive frame inspector tab inside API Studio UI.
- Drag-to-resize split-pane divider handles persisted per studio.
- Optional PostgreSQL `pgvector` backend adapter when `AXIOM_DATABASE_URL` is configured.
- Linux x86-64 build host integration tests for `engines/experimental/rattle-adapter/` once Rattle supports prebuilt toolchains or macOS targets.
- Optional Tauri v2 native macOS menu-bar wrapper consuming the exact same Go backend and Leptos WASM assets.
