package database

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"axiom.ngoprek.digital/backend/internal/platform"
	"axiom.ngoprek.digital/backend/internal/vault"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type Connection struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Driver    string `json:"driver"` // sqlite | postgres
	DSNHint   string `json:"dsn_hint"`
	ReadOnly  bool   `json:"read_only"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type TableSchema struct {
	Name    string        `json:"name"`
	Columns []ColumnDef   `json:"columns"`
	Indexes []string      `json:"indexes"`
	FKs     []ForeignKey  `json:"foreign_keys"`
	RowEst  int64         `json:"row_estimate"`
}

type ColumnDef struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	NotNull    bool   `json:"not_null"`
	PrimaryKey bool   `json:"primary_key"`
	DefaultVal string `json:"default_value"`
}

type ForeignKey struct {
	Column   string `json:"column"`
	RefTable string `json:"ref_table"`
	RefCol   string `json:"ref_column"`
}

type QueryResult struct {
	Columns      []string `json:"columns"`
	Rows         [][]any  `json:"rows"`
	RowCount     int      `json:"row_count"`
	Truncated    bool     `json:"truncated"`
	DurationMs   int64    `json:"duration_ms"`
	RowsAffected int64    `json:"rows_affected,omitempty"`
}

type QueryHistoryItem struct {
	ID           string `json:"id"`
	ConnectionID string `json:"connection_id"`
	SQLText      string `json:"sql_text"`
	DurationMs   int64  `json:"duration_ms"`
	RowCount     int    `json:"row_count"`
	ErrorMessage string `json:"error_message"`
	CreatedAt    string `json:"created_at"`
}

type Service struct {
	store *platform.Store
	vault *vault.Service
}

func NewService(store *platform.Store, v *vault.Service) *Service {
	return &Service{store: store, vault: v}
}

func (s *Service) ListConnections(ctx context.Context) ([]Connection, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, name, driver, dsn_ref, read_only, created_at, updated_at
		FROM db_connections ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Connection
	for rows.Next() {
		var c Connection
		var dsnRef string
		var ro int
		if err := rows.Scan(&c.ID, &c.Name, &c.Driver, &dsnRef, &ro, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.ReadOnly = ro == 1
		c.DSNHint = redactDSN(c.Driver, dsnRef)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) AddConnection(ctx context.Context, name, driver, dsn string, allowWrite bool) (Connection, error) {
	driver = strings.ToLower(strings.TrimSpace(driver))
	if driver != "sqlite" && driver != "postgres" {
		return Connection{}, fmt.Errorf("supported drivers are 'sqlite' and 'postgres'")
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(dsn) == "" {
		return Connection{}, fmt.Errorf("connection name and DSN/file path are required")
	}

	dsnRef := strings.TrimSpace(dsn)
	if driver == "postgres" {
		// Store PostgreSQL credentials encrypted in AXIOM Vault — never plaintext in db_connections!
		secretName := "DB_PG_" + strings.ToUpper(strings.ReplaceAll(platform.NewID("C"), "-", "_"))
		if _, err := s.vault.Set(ctx, secretName, "database", dsnRef); err != nil {
			return Connection{}, fmt.Errorf("store database credential in vault: %w", err)
		}
		dsnRef = "{{vault:" + secretName + "}}"
	} else {
		abs, err := filepath.Abs(dsnRef)
		if err != nil {
			return Connection{}, err
		}
		if _, err := os.Stat(abs); err != nil {
			return Connection{}, fmt.Errorf("SQLite database file not found: %w", err)
		}
		dsnRef = abs
	}

	now := platform.NowUTC()
	id := platform.NewID("dbc")
	ro := 1
	if allowWrite {
		ro = 0
	}
	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO db_connections (id, name, driver, dsn_ref, read_only, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, id, strings.TrimSpace(name), driver, dsnRef, ro, now, now)
	if err != nil {
		return Connection{}, err
	}
	s.store.RecordAudit(ctx, "database.connect", "db_connection", id, "ok", fmt.Sprintf("Added %s connection (read_only=%v)", driver, !allowWrite))
	return Connection{
		ID:        id,
		Name:      strings.TrimSpace(name),
		Driver:    driver,
		DSNHint:   redactDSN(driver, dsnRef),
		ReadOnly:  !allowWrite,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (s *Service) SetReadOnly(ctx context.Context, connID string, readOnly bool) error {
	ro := 1
	if !readOnly {
		ro = 0
	}
	_, err := s.store.DB.ExecContext(ctx, `UPDATE db_connections SET read_only = ?, updated_at = ? WHERE id = ?`, ro, platform.NowUTC(), connID)
	if err == nil {
		s.store.RecordAudit(ctx, "database.permission", "db_connection", connID, "ok", fmt.Sprintf("Updated write access (read_only=%v)", readOnly))
	}
	return err
}

func (s *Service) InspectSchema(ctx context.Context, connID string) ([]TableSchema, error) {
	db, driver, cleanup, err := s.openConnection(ctx, connID, true)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	if driver == "sqlite" {
		return inspectSQLiteSchema(ctx, db)
	}
	return inspectPostgresSchema(ctx, db)
}

func (s *Service) ExecuteQuery(ctx context.Context, connID, sqlText string, authorizeWrite bool, limit int) (QueryResult, error) {
	cleanSQL := strings.TrimSpace(sqlText)
	if cleanSQL == "" {
		return QueryResult{}, fmt.Errorf("SQL query is required")
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}

	var ro int
	if err := s.store.DB.QueryRowContext(ctx, `SELECT read_only FROM db_connections WHERE id = ?`, connID).Scan(&ro); err != nil {
		return QueryResult{}, fmt.Errorf("connection not found")
	}
	isWrite := looksLikeWriteSQL(cleanSQL)
	if isWrite && (ro == 1 || !authorizeWrite) {
		return QueryResult{}, fmt.Errorf("write query blocked: connection is read-only or explicit write authorization was not granted")
	}

	db, _, cleanup, err := s.openConnection(ctx, connID, !isWrite)
	if err != nil {
		return QueryResult{}, err
	}
	defer cleanup()

	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	start := time.Now()

	if isWrite {
		res, err := db.ExecContext(qctx, cleanSQL)
		dur := time.Since(start).Milliseconds()
		if err != nil {
			s.recordQueryHistory(ctx, connID, cleanSQL, dur, 0, err.Error())
			return QueryResult{}, err
		}
		affected, _ := res.RowsAffected()
		s.recordQueryHistory(ctx, connID, cleanSQL, dur, int(affected), "")
		s.store.RecordAudit(ctx, "database.write", "db_connection", connID, "ok", fmt.Sprintf("Executed authorized SQL write (%d rows affected)", affected))
		return QueryResult{
			Columns:      []string{"rows_affected"},
			Rows:         [][]any{{affected}},
			RowCount:     1,
			DurationMs:   dur,
			RowsAffected: affected,
		}, nil
	}

	rows, err := db.QueryContext(qctx, cleanSQL)
	dur := time.Since(start).Milliseconds()
	if err != nil {
		s.recordQueryHistory(ctx, connID, cleanSQL, dur, 0, err.Error())
		return QueryResult{}, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return QueryResult{}, err
	}
	var outRows [][]any
	truncated := false
	for rows.Next() {
		if len(outRows) >= limit {
			truncated = true
			break
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return QueryResult{}, err
		}
		row := make([]any, len(cols))
		for i, v := range vals {
			switch b := v.(type) {
			case []byte:
				row[i] = string(b)
			default:
				row[i] = v
			}
		}
		outRows = append(outRows, row)
	}
	s.recordQueryHistory(ctx, connID, cleanSQL, dur, len(outRows), "")

	return QueryResult{
		Columns:    cols,
		Rows:       outRows,
		RowCount:   len(outRows),
		Truncated:  truncated,
		DurationMs: dur,
	}, nil
}

func (s *Service) ExportCSV(res QueryResult) string {
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	_ = w.Write(res.Columns)
	for _, row := range res.Rows {
		rec := make([]string, len(row))
		for i, cell := range row {
			if cell == nil {
				rec[i] = ""
			} else {
				rec[i] = fmt.Sprint(cell)
			}
		}
		_ = w.Write(rec)
	}
	w.Flush()
	return buf.String()
}

func (s *Service) ListHistory(ctx context.Context, connID string, limit int) ([]QueryHistoryItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, connection_id, sql_text, duration_ms, row_count, error_message, created_at
		FROM db_query_history WHERE connection_id = ? ORDER BY created_at DESC LIMIT ?
	`, connID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QueryHistoryItem
	for rows.Next() {
		var h QueryHistoryItem
		if err := rows.Scan(&h.ID, &h.ConnectionID, &h.SQLText, &h.DurationMs, &h.RowCount, &h.ErrorMessage, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Service) openConnection(ctx context.Context, connID string, readOnly bool) (*sql.DB, string, func(), error) {
	var driver, dsnRef string
	err := s.store.DB.QueryRowContext(ctx, `SELECT driver, dsn_ref FROM db_connections WHERE id = ?`, connID).Scan(&driver, &dsnRef)
	if err != nil {
		return nil, "", func() {}, fmt.Errorf("database connection not found")
	}

	if driver == "sqlite" {
		if connID == "db-axiom-local" && readOnly {
			return s.store.DB, "sqlite", func() {}, nil
		}
		mode := "rw"
		if readOnly {
			mode = "ro"
		}
		dsn := fmt.Sprintf("file:%s?mode=%s&_pragma=busy_timeout(3000)", dsnRef, mode)
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return nil, "", func() {}, err
		}
		return db, "sqlite", func() { _ = db.Close() }, nil
	}

	resolved, err := s.vault.ResolveReferences(ctx, dsnRef)
	if err != nil {
		return nil, "", func() {}, fmt.Errorf("resolve database credentials: %w", err)
	}
	db, err := sql.Open("pgx", resolved)
	if err != nil {
		return nil, "", func() {}, err
	}
	return db, "postgres", func() { _ = db.Close() }, nil
}

func inspectSQLiteSchema(ctx context.Context, db *sql.DB) ([]TableSchema, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE '%_fts%'
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err == nil {
			names = append(names, n)
		}
	}
	_ = rows.Close()

	var schemas []TableSchema
	for _, tbl := range names {
		ts := TableSchema{Name: tbl, Columns: []ColumnDef{}, Indexes: []string{}, FKs: []ForeignKey{}}
		safeIdent := strings.ReplaceAll(tbl, `"`, `""`)

		if colRows, err := db.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_info("%s")`, safeIdent)); err == nil {
			for colRows.Next() {
				var cid, nn, pk int
				var name, typ string
				var dflt sql.NullString
				if err := colRows.Scan(&cid, &name, &typ, &nn, &dflt, &pk); err == nil {
					ts.Columns = append(ts.Columns, ColumnDef{
						Name:       name,
						Type:       typ,
						NotNull:    nn == 1,
						PrimaryKey: pk > 0,
						DefaultVal: dflt.String,
					})
				}
			}
			_ = colRows.Close()
		}

		if idxRows, err := db.QueryContext(ctx, fmt.Sprintf(`PRAGMA index_list("%s")`, safeIdent)); err == nil {
			for idxRows.Next() {
				var seq, unique, partial int
				var idxName, origin string
				if err := idxRows.Scan(&seq, &idxName, &unique, &origin, &partial); err == nil {
					ts.Indexes = append(ts.Indexes, idxName)
				}
			}
			_ = idxRows.Close()
		}

		if fkRows, err := db.QueryContext(ctx, fmt.Sprintf(`PRAGMA foreign_key_list("%s")`, safeIdent)); err == nil {
			for fkRows.Next() {
				var id, seq int
				var refTbl, fromCol, toCol, onUpd, onDel, match string
				if err := fkRows.Scan(&id, &seq, &refTbl, &fromCol, &toCol, &onUpd, &onDel, &match); err == nil {
					ts.FKs = append(ts.FKs, ForeignKey{Column: fromCol, RefTable: refTbl, RefCol: toCol})
				}
			}
			_ = fkRows.Close()
		}

		_ = db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(1) FROM "%s"`, safeIdent)).Scan(&ts.RowEst)
		schemas = append(schemas, ts)
	}
	return schemas, nil
}

func inspectPostgresSchema(ctx context.Context, db *sql.DB) ([]TableSchema, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT table_name, column_name, data_type, is_nullable
		FROM information_schema.columns
		WHERE table_schema = 'public'
		ORDER BY table_name, ordinal_position
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byTable := map[string]*TableSchema{}
	var order []string
	for rows.Next() {
		var tbl, col, typ, nullable string
		if err := rows.Scan(&tbl, &col, &typ, &nullable); err != nil {
			return nil, err
		}
		ts, ok := byTable[tbl]
		if !ok {
			ts = &TableSchema{Name: tbl, Columns: []ColumnDef{}, Indexes: []string{}, FKs: []ForeignKey{}}
			byTable[tbl] = ts
			order = append(order, tbl)
		}
		ts.Columns = append(ts.Columns, ColumnDef{Name: col, Type: typ, NotNull: nullable == "NO"})
	}
	out := make([]TableSchema, 0, len(order))
	for _, name := range order {
		out = append(out, *byTable[name])
	}
	return out, nil
}

func (s *Service) recordQueryHistory(ctx context.Context, connID, sqlText string, dur int64, count int, errMsg string) {
	_, _ = s.store.DB.ExecContext(ctx, `
		INSERT INTO db_query_history (id, connection_id, sql_text, duration_ms, row_count, error_message, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, platform.NewID("dq"), connID, sqlText, dur, count, errMsg, platform.NowUTC())
}

func looksLikeWriteSQL(q string) bool {
	u := strings.ToUpper(strings.TrimSpace(q))
	prefixes := []string{"SELECT", "PRAGMA", "EXPLAIN", "WITH", "SHOW", "DESCRIBE"}
	for _, p := range prefixes {
		if strings.HasPrefix(u, p) {
			// Guard against CTE data-modifying statements
			if p == "WITH" && (strings.Contains(u, "INSERT ") || strings.Contains(u, "UPDATE ") || strings.Contains(u, "DELETE ")) {
				return true
			}
			return false
		}
	}
	return true
}

func redactDSN(driver, dsnRef string) string {
	if driver == "sqlite" {
		return filepath.Base(dsnRef)
	}
	return "postgres://[vault-protected]"
}
