.PHONY: setup dev test lint build check backup run clean

CARGO_JOBS ?= 2
AXIOM_HOST ?= 127.0.0.1
AXIOM_PORT ?= 8787
AXIOM_DATA_DIR ?= ./data

setup:
	@echo "==> Checking toolchains..."
	@go version
	@rustc --version
	@cargo --version
	@rustup target list --installed | grep -q wasm32-unknown-unknown || rustup target add wasm32-unknown-unknown
	@command -v trunk >/dev/null 2>&1 || cargo-binstall -y trunk
	@cd backend && go mod tidy
	@echo "==> Setup complete."

build-core:
	@CARGO_BUILD_JOBS=$(CARGO_JOBS) cargo build --manifest-path engines/rust-core/Cargo.toml

build-frontend:
	@mkdir -p backend/internal/platform/static/dist
	@cd frontend && CARGO_BUILD_JOBS=$(CARGO_JOBS) trunk build --release --dist ../backend/internal/platform/static/dist

build-backend:
	@mkdir -p bin
	@cd backend && go build -trimpath -ldflags="-s -w" -o ../bin/axiom ./cmd/axiom

build: build-frontend build-backend
	@echo "==> Production binary built at ./bin/axiom"

run: build
	@./scripts/start-axiom.sh

dev:
	@./scripts/start-axiom.sh

test:
	@echo "==> Testing Rust core engine..."
	@CARGO_BUILD_JOBS=$(CARGO_JOBS) cargo test --manifest-path engines/rust-core/Cargo.toml
	@echo "==> Testing Go backend (with race detector)..."
	@cd backend && go test -race -count=1 ./...

lint:
	@echo "==> Linting Rust core & frontend..."
	@cargo fmt --manifest-path engines/rust-core/Cargo.toml --check
	@CARGO_BUILD_JOBS=$(CARGO_JOBS) cargo clippy --manifest-path engines/rust-core/Cargo.toml --all-targets -- -D warnings
	@cargo fmt --manifest-path frontend/Cargo.toml --check
	@CARGO_BUILD_JOBS=$(CARGO_JOBS) cargo clippy --manifest-path frontend/Cargo.toml --target wasm32-unknown-unknown -- -D warnings
	@echo "==> Vetting Go backend..."
	@cd backend && go vet ./...

check: lint test build

backup:
	@mkdir -p backups
	@if [ -f "$(AXIOM_DATA_DIR)/axiom.db" ]; then \
		TS=$$(date -u +"%Y%m%dT%H%M%SZ"); \
		sqlite3 "$(AXIOM_DATA_DIR)/axiom.db" ".backup 'backups/axiom-$${TS}.db'"; \
		sqlite3 "backups/axiom-$${TS}.db" "PRAGMA integrity_check;"; \
		echo "==> Backup created: backups/axiom-$${TS}.db"; \
	else \
		echo "No database found at $(AXIOM_DATA_DIR)/axiom.db"; \
	fi

clean:
	@rm -rf bin/ frontend/dist/ backend/internal/platform/static/dist/*
