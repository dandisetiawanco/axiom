package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"unicode"

	"axiom.ngoprek.digital/backend/internal/platform"
)

const vectorDim = 64

type Document struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	SourcePath      string `json:"source_path"`
	MimeType        string `json:"mime_type"`
	ContentHash     string `json:"content_hash"`
	ChunkCount      int    `json:"chunk_count"`
	ByteSize        int    `json:"byte_size"`
	AllowExternalAI bool   `json:"allow_external_ai"`
	CreatedAt       string `json:"created_at"`
}

type SearchResult struct {
	ChunkID       string  `json:"chunk_id"`
	DocumentID    string  `json:"document_id"`
	DocumentTitle string  `json:"document_title"`
	ChunkIndex    int     `json:"chunk_index"`
	Heading       string  `json:"heading"`
	Content       string  `json:"content"`
	Citation      string  `json:"citation"`
	VectorScore   float64 `json:"vector_score"`
	LexicalRank   int     `json:"lexical_rank"`
	HybridScore   float64 `json:"hybrid_score"`
}

type EvalQuery struct {
	Query               string `json:"query"`
	ExpectedDocumentID  string `json:"expected_document_id"`
}

type RetrievalEvalReport struct {
	QueriesTested int     `json:"queries_tested"`
	RecallAtK     float64 `json:"recall_at_k"`
	MRR           float64 `json:"mrr"`
	K             int     `json:"k"`
}

type Service struct {
	store *platform.Store
}

func NewService(store *platform.Store) *Service {
	return &Service{store: store}
}

func SupportedFormats() []string {
	return []string{".md", ".txt", ".json", ".go", ".rs", ".sql", ".yaml", ".yml", ".csv", ".html"}
}

func (s *Service) Ingest(ctx context.Context, title, sourcePath, content string, chunkChars, overlapChars int, allowExternal bool) (Document, error) {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(content) == "" {
		return Document{}, fmt.Errorf("document title and content are required")
	}
	if chunkChars < 120 || chunkChars > 4000 {
		chunkChars = 700
	}
	if overlapChars < 0 || overlapChars >= chunkChars/2 {
		overlapChars = chunkChars / 8
	}

	sum := sha256.Sum256([]byte(content))
	hashHex := hex.EncodeToString(sum[:12])
	chunks := chunkStructuredText(content, chunkChars, overlapChars)

	now := platform.NowUTC()
	doc := Document{
		ID:              platform.NewID("doc"),
		Title:           strings.TrimSpace(title),
		SourcePath:      strings.TrimSpace(sourcePath),
		MimeType:        "text/plain",
		ContentHash:     hashHex,
		ChunkCount:      len(chunks),
		ByteSize:        len(content),
		AllowExternalAI: allowExternal,
		CreatedAt:       now,
	}
	extFlag := 0
	if allowExternal {
		extFlag = 1
	}

	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		return Document{}, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO rag_documents (id, title, source_path, mime_type, content_hash, chunk_count, byte_size, allow_external_ai, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, doc.ID, doc.Title, doc.SourcePath, doc.MimeType, doc.ContentHash, doc.ChunkCount, doc.ByteSize, extFlag, now)
	if err != nil {
		_ = tx.Rollback()
		return Document{}, err
	}

	for idx, ch := range chunks {
		chunkID := platform.NewID("chk")
		vec := embedLocalDeterministic(ch.heading + " " + ch.content)
		vJSON, _ := json.Marshal(vec)
		tokEst := max(1, len(ch.content)/4)

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rag_chunks (id, document_id, chunk_index, heading, content, token_estimate, vector_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, chunkID, doc.ID, idx, ch.heading, ch.content, tokEst, string(vJSON), now); err != nil {
			_ = tx.Rollback()
			return Document{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rag_chunks_fts (chunk_id, document_id, heading, content)
			VALUES (?, ?, ?, ?)
		`, chunkID, doc.ID, ch.heading, ch.content); err != nil {
			_ = tx.Rollback()
			return Document{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Document{}, err
	}
	s.store.RecordAudit(ctx, "rag.ingest", "rag_document", doc.ID, "ok", fmt.Sprintf("Ingested '%s' into %d local chunks (allow_external=%v)", doc.Title, len(chunks), allowExternal))
	return doc, nil
}

func (s *Service) ListDocuments(ctx context.Context) ([]Document, error) {
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, title, source_path, mime_type, content_hash, chunk_count, byte_size, allow_external_ai, created_at
		FROM rag_documents ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Document
	for rows.Next() {
		var d Document
		var ext int
		if err := rows.Scan(&d.ID, &d.Title, &d.SourcePath, &d.MimeType, &d.ContentHash, &d.ChunkCount, &d.ByteSize, &ext, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.AllowExternalAI = ext == 1
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) DeleteDocument(ctx context.Context, id string) error {
	_, _ = s.store.DB.ExecContext(ctx, `DELETE FROM rag_chunks_fts WHERE document_id = ?`, id)
	_, err := s.store.DB.ExecContext(ctx, `DELETE FROM rag_documents WHERE id = ?`, id)
	return err
}

// Search performs Hybrid BM25 (SQLite FTS5) + Local Vector Cosine Similarity merged with Reciprocal Rank Fusion (RRF).
func (s *Service) Search(ctx context.Context, query string, topK int) ([]SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []SearchResult{}, nil
	}
	if topK <= 0 || topK > 25 {
		topK = 6
	}

	// 1. Lexical ranking via SQLite FTS5 BM25
	ftsRank := map[string]int{}
	ftsQuery := buildSafeFTSQuery(q)
	if ftsQuery != "" {
		if rows, err := s.store.DB.QueryContext(ctx, `
			SELECT chunk_id FROM rag_chunks_fts WHERE rag_chunks_fts MATCH ? ORDER BY bm25(rag_chunks_fts) LIMIT 40
		`, ftsQuery); err == nil {
			rank := 1
			for rows.Next() {
				var cid string
				if err := rows.Scan(&cid); err == nil {
					ftsRank[cid] = rank
					rank++
				}
			}
			_ = rows.Close()
		}
	}

	// 2. Vector cosine similarity across local chunks
	qVec := embedLocalDeterministic(q)
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT c.id, c.document_id, d.title, c.chunk_index, c.heading, c.content, c.vector_json
		FROM rag_chunks c
		JOIN rag_documents d ON d.id = c.document_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type scored struct {
		item     SearchResult
		vecScore float64
		vecRank  int
	}
	var all []scored
	for rows.Next() {
		var r SearchResult
		var vJSON string
		if err := rows.Scan(&r.ChunkID, &r.DocumentID, &r.DocumentTitle, &r.ChunkIndex, &r.Heading, &r.Content, &vJSON); err != nil {
			return nil, err
		}
		var vec []float64
		_ = json.Unmarshal([]byte(vJSON), &vec)
		sim := cosineSim(qVec, vec)
		r.VectorScore = math.Round(sim*1000) / 1000
		r.Citation = fmt.Sprintf("[%s:%d]", r.DocumentID, r.ChunkIndex+1)
		all = append(all, scored{item: r, vecScore: sim})
	}
	if len(all) == 0 {
		return []SearchResult{}, nil
	}

	sort.Slice(all, func(i, j int) bool { return all[i].vecScore > all[j].vecScore })
	for i := range all {
		all[i].vecRank = i + 1
	}

	// 3. Reciprocal Rank Fusion (k = 60)
	const rrfK = 60.0
	for i := range all {
		score := 1.0 / (rrfK + float64(all[i].vecRank))
		if lr, ok := ftsRank[all[i].item.ChunkID]; ok {
			all[i].item.LexicalRank = lr
			score += 1.0 / (rrfK + float64(lr))
		}
		all[i].item.HybridScore = math.Round(score*10000) / 10000
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].item.HybridScore == all[j].item.HybridScore {
			return all[i].vecScore > all[j].vecScore
		}
		return all[i].item.HybridScore > all[j].item.HybridScore
	})

	limit := min(topK, len(all))
	out := make([]SearchResult, 0, limit)
	for i := 0; i < limit; i++ {
		if all[i].vecScore <= 0.01 && all[i].item.LexicalRank == 0 {
			continue
		}
		out = append(out, all[i].item)
	}
	return out, nil
}

func (s *Service) EvaluateRetrieval(ctx context.Context, queries []EvalQuery, k int) (RetrievalEvalReport, error) {
	if len(queries) == 0 {
		return RetrievalEvalReport{K: k}, nil
	}
	if k <= 0 {
		k = 5
	}
	hits := 0
	mrrSum := 0.0
	for _, eq := range queries {
		res, err := s.Search(ctx, eq.Query, k)
		if err != nil {
			continue
		}
		for idx, item := range res {
			if item.DocumentID == eq.ExpectedDocumentID {
				hits++
				mrrSum += 1.0 / float64(idx+1)
				break
			}
		}
	}
	n := float64(len(queries))
	return RetrievalEvalReport{
		QueriesTested: len(queries),
		RecallAtK:     math.Round((float64(hits)/n)*1000) / 1000,
		MRR:           math.Round((mrrSum/n)*1000) / 1000,
		K:             k,
	}, nil
}

type rawChunk struct {
	heading string
	content string
}

func chunkStructuredText(content string, maxChars, overlap int) []rawChunk {
	lines := strings.Split(content, "\n")
	var chunks []rawChunk
	curHeading := "Document Root"
	var buf strings.Builder

	flush := func() {
		text := strings.TrimSpace(buf.String())
		if text != "" {
			chunks = append(chunks, rawChunk{heading: curHeading, content: text})
		}
		if overlap > 0 && len(text) > overlap {
			tail := text[len(text)-overlap:]
			buf.Reset()
			buf.WriteString(tail)
			buf.WriteString("\n")
		} else {
			buf.Reset()
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") || strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "### ") {
			if buf.Len() > 60 {
				flush()
			}
			curHeading = strings.TrimLeft(trimmed, "# ")
		}
		if buf.Len()+len(line)+1 > maxChars && buf.Len() > 0 {
			flush()
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	if strings.TrimSpace(buf.String()) != "" {
		chunks = append(chunks, rawChunk{heading: curHeading, content: strings.TrimSpace(buf.String())})
	}
	return chunks
}

func embedLocalDeterministic(text string) []float64 {
	vec := make([]float64, vectorDim)
	tokens := tokenize(text)
	for _, tok := range tokens {
		h := fnv.New32a()
		_, _ = h.Write([]byte(tok))
		idx := int(h.Sum32() % vectorDim)
		vec[idx] += 1.0
	}
	var norm float64
	for _, v := range vec {
		norm += v * v
	}
	norm = math.Sqrt(norm)
	if norm > 0 {
		for i := range vec {
			vec[i] = math.Round((vec[i]/norm)*10000) / 10000
		}
	}
	return vec
}

func cosineSim(a, b []float64) float64 {
	n := min(len(a), len(b))
	if n == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := 0; i < n; i++ {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func tokenize(s string) []string {
	var out []string
	var cur strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			cur.WriteRune(r)
		} else if cur.Len() > 1 {
			out = append(out, cur.String())
			cur.Reset()
		} else {
			cur.Reset()
		}
	}
	if cur.Len() > 1 {
		out = append(out, cur.String())
	}
	return out
}

func buildSafeFTSQuery(q string) string {
	tokens := tokenize(q)
	if len(tokens) == 0 {
		return ""
	}
	quoted := make([]string, 0, min(len(tokens), 8))
	for _, t := range tokens {
		quoted = append(quoted, `"`+strings.ReplaceAll(t, `"`, "")+`"`)
		if len(quoted) == 8 {
			break
		}
	}
	return strings.Join(quoted, " OR ")
}
