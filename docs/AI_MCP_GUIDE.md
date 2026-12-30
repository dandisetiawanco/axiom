# AI Providers, MCP & RAG Configuration Guide

## Optional AI Providers (Zero Paid Keys Required)
AXIOM functions fully without any paid AI subscriptions.

### 1. Local Ollama (Recommended for 8 GB Intel MacBook)
- Keep Ollama stopped when idle to conserve RAM (`ai-stop`).
- Start on demand (`ai-start` or `ollama serve`) before invoking `Local Ollama` (`http://127.0.0.1:11434`, default model `qwen2.5:1.5b`).

### 2. Cloud Providers (OpenAI-Compatible, Anthropic, Google Gemini)
1. Open **Security & Vault** -> add a secret (for example `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, or `GEMINI_API_KEY`).
2. Open **Settings & Backup** -> bind the provider row's **Vault Key Name** to that secret name and click **Update**.
3. Raw API keys remain encrypted in SQLite (`AES-256-GCM`) and are resolved strictly server-side.
4. Token usage is reported directly from provider responses; when a provider omits usage metadata, AXIOM displays `Unavailable` instead of fabricating numbers.

## MCP Command Center Integration
- **Streamable HTTP**: Point to an authorized local or HTTPS `/mcp` endpoint (e.g., `http://127.0.0.1:7979/mcp`).
- **Local Stdio**: Only allowlisted executables (`python3`, `node`, `npx`, `uvx`, `figcraft-mcp`, `figcraft-cli`) can be registered to prevent arbitrary command execution.
- **Discovery & Approval**: Click **Discover** to run a real JSON-RPC 2.0 `initialize` handshake and query `tools/list`, `resources/list`, and `prompts/list`. Tool execution requires explicit `approved=true` confirmation and tags every response as untrusted external data.

## RAG Engineering Studio Privacy Rules
- Supported formats: `.md`, `.txt`, `.json`, `.go`, `.rs`, `.sql`, `.yaml`, `.yml`, `.csv`, `.html`.
- Indexing and hybrid search (`FTS5 BM25` + deterministic local cosine vectors merged via Reciprocal Rank Fusion) execute 100% locally in Go + SQLite with zero external API calls.
- Documents default to `Local Only` (`allow_external_ai = false`); explicit opt-in consent is required before permitting external AI transmission.
