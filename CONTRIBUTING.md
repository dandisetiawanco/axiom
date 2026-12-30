# Contributing to AXIOM

Thank you for your interest in improving **AXIOM: Engineering Intelligence Studio** by Ngoprek Digital.

## Engineering Principles

1. **Local-First & Privacy-First**: Every core feature must function offline without paid cloud subscriptions or unauthorized external transmission.
2. **8 GB Intel macOS Friendly**: Keep compilation and runtime resource usage disciplined (`CARGO_BUILD_JOBS=2`, zero unnecessary background daemons, zero nested `backdrop-filter` GPU stacks).
3. **Real Functionality Over Placeholders**: Never ship dead controls, fabricated telemetry, fake testimonials, or unverified claims.
4. **Anti-Slop & Accessibility Discipline**:
   - Follow [DESIGN.md](DESIGN.md) (`Apple White #FFFFFF` + `Porcelain #F8FAFC` + `Meta Blue #0866FF` + `Deep Blue #0054D1` on `#EAF3FF`).
   - Verify text contrast mathematically (`>= 4.5:1` normal text, `>= 3.0:1` large text and UI boundaries).
   - Provide explicit Empty, Loading, and Error states on every data view.
   - Maintain keyboard accessibility (`Tab`, `Enter`, `Space`, `Escape`, visible `:focus-visible`) and `>= 44px` touch targets on mobile.
   - Avoid em dashes (`—`) in UI copy.

## Local Development Setup

Prerequisites:
- Go 1.25+ (tested on `go1.27.4 darwin/amd64`)
- Rust + Cargo + `wasm32-unknown-unknown` target (tested on `rustc 1.101.0`)
- `trunk` (`v0.22.3+`)
- `sqlite3`

```bash
# Verify toolchains and tidy Go dependencies
make setup

# Run formatting, strict clippy (native + wasm32), go vet, Rust tests, Go -race tests, and release build
make check

# Run locally on http://127.0.0.1:8787
./scripts/start-axiom.sh
```

## Repository Conventions

- `backend/`: Go modular monolith (`internal/<domain>/service.go`). Keep domain logic cleanly separated from HTTP routing in `internal/server/router.go`.
- `engines/rust-core/`: Pure-Rust computational engine (`axiom-core`) with zero DOM dependencies so every algorithm runs both natively in `cargo test` and in WebAssembly.
- `frontend/`: Rust + Leptos 0.8 CSR frontend. Keep CSS tokens, Liquid Glass roles, motion rules, and shell layout separated in `frontend/styles/`.
- `engines/experimental/`: Isolated adapters for experimental languages (such as `rattle-adapter/`). Never mislabel fallback implementations as experimental compilers.

## Pull Request Checklist

- [ ] `make lint` passes with zero warnings (`cargo fmt --check`, `cargo clippy -D warnings`, `go vet`).
- [ ] `make test` passes (`cargo test` and `go test -race -count=1 ./...`).
- [ ] `make build` builds both WASM dist and embedded `./bin/axiom` binary cleanly.
- [ ] No secrets, `.env`, `data/`, `backups/`, or build artifacts staged in Git.
- [ ] UI changes verified on desktop (`1440px`) and mobile (`390px`) with zero horizontal overflow and zero console errors.
- [ ] Documentation and [CHANGELOG.md](CHANGELOG.md) updated for user-facing changes.
