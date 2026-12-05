package docqa

import (
	"context"
	"encoding/binary"
	"math"
	"sort"
	"strings"
	"unicode"
)

// isCJK reports Han, Hiragana and Katakana: scripts written without spaces,
// indexed one character per token so any substring can be found.
func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r)
}

// ftsTokens prepares text for the unicode61 FTS table: CJK characters become
// separate tokens, everything else is left to the tokenizer.
func ftsTokens(text string) string {
	var b strings.Builder
	b.Grow(len(text) * 2)
	for _, r := range text {
		if isCJK(r) {
			b.WriteByte(' ')
			b.WriteRune(r)
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

const maxQueryTerms = 64

// ftsQuery turns a question into an FTS5 MATCH expression: words become quoted
// terms, CJK runs become adjacent-character bigram phrases, all joined with OR so
// BM25 does the ranking. Returns "" when nothing searchable is left.
func ftsQuery(q string) string {
	var terms []string
	seen := map[string]bool{}
	add := func(t string) {
		if !seen[t] && len(terms) < maxQueryTerms {
			seen[t] = true
			terms = append(terms, `"`+t+`"`)
		}
	}
	var word, cjk []rune
	flushWord := func() {
		if len(word) > 1 || (len(word) == 1 && unicode.IsDigit(word[0])) {
			add(strings.ToLower(string(word)))
		}
		word = word[:0]
	}
	flushCJK := func() {
		switch {
		case len(cjk) == 1:
			add(string(cjk))
		case len(cjk) > 1:
			for i := 0; i+1 < len(cjk); i++ {
				add(string(cjk[i]) + " " + string(cjk[i+1]))
			}
		}
		cjk = cjk[:0]
	}
	for _, r := range q {
		switch {
		case isCJK(r):
			flushWord()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			word = append(word, r)
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	return strings.Join(terms, " OR ")
}

// Passage is a retrieved chunk with where it came from.
type Passage struct {
	ID     int64   `json:"id"`
	Path   string  `json:"path"`
	Name   string  `json:"name"`
	Page   int     `json:"page"` // 0 when the format has no pages
	Offset int     `json:"offset"`
	Text   string  `json:"text"`
	Score  float64 `json:"score"`
}

// SearchResult is the outcome of a search.
type SearchResult struct {
	Passages []Passage `json:"passages"`
	// Mode is "bm25" (local text search) or "hybrid" (BM25 + embeddings).
	Mode string `json:"mode"`
	// Warning explains a fallback, e.g. the embedding request failed; "" normally.
	Warning string `json:"warning"`
}

// Hybrid weights.
const (
	weightBM25 = 0.4
	weightVec  = 0.6
)

type cand struct {
	id  int64
	bm  float64 // positive, larger is better; 0 = not matched by FTS
	cos float64
	has bool // cos is known
}

// searchBM25 returns candidate chunk ids ranked by BM25.
func (s *store) searchBM25(ctx context.Context, q string, limit int) ([]cand, error) {
	m := ftsQuery(q)
	if m == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT rowid, bm25(chunks_fts) FROM chunks_fts WHERE chunks_fts MATCH ? ORDER BY bm25(chunks_fts) LIMIT ?`, m, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cand
	for rows.Next() {
		var c cand
		var sc float64
		if err := rows.Scan(&c.id, &sc); err != nil {
			return nil, err
		}
		c.bm = -sc
		if c.bm <= 0 {
			c.bm = 1e-9 // matched, but BM25 can be ~0 in tiny collections
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// searchVec scans stored embeddings and returns the top limit by cosine similarity.
func (s *store) searchVec(ctx context.Context, qv []float32, limit int) ([]cand, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, emb FROM chunks WHERE emb IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []cand
	for rows.Next() {
		var id int64
		var blob []byte
		if err := rows.Scan(&id, &blob); err != nil {
			return nil, err
		}
		if len(blob) != len(qv)*4 {
			continue // another model's dimension; re-index will fix it
		}
		all = append(all, cand{id: id, cos: dotBlob(qv, blob), has: true})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool { return all[i].cos > all[j].cos })
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// embBlobs loads the stored embeddings of the given chunk ids.
func (s *store) embBlobs(ctx context.Context, ids []int64) (map[int64][]byte, error) {
	out := map[int64][]byte{}
	for _, id := range ids {
		var blob []byte
		if err := s.db.QueryRowContext(ctx, `SELECT emb FROM chunks WHERE id=?`, id).Scan(&blob); err != nil {
			return nil, err
		}
		if blob != nil {
			out[id] = blob
		}
	}
	return out, nil
}

// rank merges BM25 and vector candidates into the final order (best first, at most k).
// qv may be nil for BM25-only search.
func (s *store) rank(ctx context.Context, bm []cand, vec []cand, qv []float32, k int) ([]cand, error) {
	merged := map[int64]*cand{}
	var order []int64
	maxBM := 0.0
	for _, c := range bm {
		c := c
		merged[c.id] = &c
		order = append(order, c.id)
		if c.bm > maxBM {
			maxBM = c.bm
		}
	}
	for _, c := range vec {
		if m, ok := merged[c.id]; ok {
			m.cos, m.has = c.cos, true
		} else {
			c := c
			merged[c.id] = &c
			order = append(order, c.id)
		}
	}
	if qv != nil {
		var need []int64
		for _, id := range order {
			if !merged[id].has {
				need = append(need, id)
			}
		}
		blobs, err := s.embBlobs(ctx, need)
		if err != nil {
			return nil, err
		}
		for id, b := range blobs {
			if len(b) == len(qv)*4 {
				merged[id].cos, merged[id].has = dotBlob(qv, b), true
			}
		}
	}
	type scored struct {
		c cand
		s float64
	}
	var list []scored
	for _, id := range order {
		c := *merged[id]
		bmN := 0.0
		if maxBM > 0 {
			bmN = c.bm / maxBM
		}
		var sc float64
		if qv != nil {
			sc = weightBM25*bmN + weightVec*math.Max(c.cos, 0)
		} else {
			sc = bmN
		}
		list = append(list, scored{c, sc})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].s > list[j].s })
	if len(list) > k {
		list = list[:k]
	}
	out := make([]cand, len(list))
	for i, x := range list {
		x.c.bm = x.s // reuse bm as the final score
		out[i] = x.c
	}
	return out, nil
}

// --- vectors ---

// normalize scales v to unit length in place and returns it.
func normalize(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return v
	}
	inv := float32(1 / math.Sqrt(sum))
	for i := range v {
		v[i] *= inv
	}
	return v
}

func encodeVec(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(x))
	}
	return b
}

func dotBlob(q []float32, blob []byte) float64 {
	var s float64
	for i, x := range q {
		s += float64(x) * float64(math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:])))
	}
	return s
}
