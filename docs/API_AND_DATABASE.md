# AXIOM API & Database Documentation

## Local-First Database Architecture
- **Default Engine**: SQLite (`modernc.org/sqlite`) at `${AXIOM_DATA_DIR}/axiom.db` configured with:
  - `PRAGMA foreign_keys = ON`
  - `PRAGMA journal_mode = WAL`
  - `PRAGMA busy_timeout = 5000`
  - `PRAGMA synchronous = NORMAL`
- **Migrations**: Versioned SQL migrations embedded in `backend/migrations/` tracked in `schema_migrations` inside atomic transactions.
- **Full-Text Hybrid Search**: SQLite FTS5 virtual table `rag_chunks_fts` paired with local vector embeddings in `rag_chunks`.
- **PostgreSQL Support**: Database Studio natively connects to PostgreSQL via `jackc/pgx/v5/stdlib` with connection strings stored encrypted inside AXIOM Developer Vault (`{{vault:DB_PG_...}}`) and locked read-only by default.

## Backup & Restore Procedure
1. **Via UI**: Open **Settings & Backup** -> click **Create Verified Backup** (executes SQLite `VACUUM INTO` followed by `PRAGMA integrity_check` and schema verification).
2. **Via CLI**: Run `make backup` to generate a verified `.db` snapshot in `backups/`.
3. **Validated Restore**: `POST /api/v1/system/restore` validates the SQLite magic header, runs `PRAGMA integrity_check`, confirms `schema_migrations` exists, captures an automatic pre-restore recovery snapshot in `${AXIOM_DATA_DIR}/recovery/`, and atomically swaps the database file.

## REST, SSE & WebSocket Endpoint Reference (`/api/v1`)
All mutating routes (`POST`, `PUT`, `PATCH`, `DELETE`) require the `axiom_session` cookie and matching `X-AXIOM-CSRF` header.

- **System & Auth**: `GET /health`, `GET /auth/session`, `POST /auth/unlock`, `GET /workspace/overview`, `POST /workspace/demo`, `GET /tasks`, `POST /tasks/{id}/cancel`, `GET /events/ws` (WebSocket), `POST /system/backup`, `POST /system/restore`
- **Projects**: `GET/POST /projects`, `GET/DELETE /projects/{id}`, `POST /projects/{id}/index`, `GET /projects/{id}/files`, `GET /projects/{id}/file?path=...`, `GET /projects/search?q=...`
- **Git**: `GET /git/{projectId}/overview`, `GET /git/{projectId}/diff?staged=true|false`, `POST /git/{projectId}/stage`, `POST /git/{projectId}/unstage`, `POST /git/{projectId}/commit`
- **API Studio**: `POST /api-studio/execute`, `GET/POST /api-studio/collections`, `GET/POST /api-studio/requests`, `GET/POST /api-studio/environments`, `GET /api-studio/history`, `GET/POST /api-studio/monitors`, `POST /api-studio/monitors/{id}/run`
- **Database Studio**: `GET/POST /database/connections`, `PATCH /database/connections/{id}/readonly`, `GET /database/connections/{id}/schema`, `POST /database/connections/{id}/query`, `POST /database/connections/{id}/export-csv`, `GET /database/connections/{id}/history`
- **AI, Prompts & Arena**: `GET /ai/providers`, `PUT /ai/providers/{id}`, `GET /ai/sessions`, `GET /ai/sessions/{id}/messages`, `POST /ai/chat`, `POST /ai/stream` (SSE), `GET/POST /prompts`, `GET /prompts/{id}/versions`, `DELETE /prompts/{id}`, `GET/POST /arena/runs`, `POST /arena/runs/{id}/rate`
- **MCP**: `GET/POST /mcp/servers`, `DELETE /mcp/servers/{id}`, `POST /mcp/servers/{id}/discover`, `POST /mcp/servers/{id}/call`, `GET /mcp/servers/{id}/executions`
- **Agents & Evals**: `GET/POST /agents`, `DELETE /agents/{id}`, `POST /agents/{id}/run`, `GET /agents/{id}/runs`, `POST /agents/runs/{runId}/decide`, `GET/POST /evals/datasets`, `POST /evals/datasets/{id}/cases`, `POST /evals/datasets/{id}/run`, `GET /evals/datasets/{id}/runs`
- **RAG**: `GET /rag/documents`, `POST /rag/ingest`, `DELETE /rag/documents/{id}`, `POST /rag/search`, `POST /rag/evaluate`, `GET /rag/formats`
- **Automation**: `GET /automation/rattle-status`, `GET/POST /automation/workflows`, `DELETE /automation/workflows/{id}`, `POST /automation/workflows/{id}/execute`, `GET /automation/workflows/{id}/runs`
- **Security & Vault**: `GET /security/overview`, `GET/POST /vault/secrets`, `DELETE /vault/secrets/{name}`, `GET /audit`, `GET/PUT /preferences`
