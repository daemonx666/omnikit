package devtools

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	_ "modernc.org/sqlite" // pure-Go SQLite driver ("sqlite")

	"github.com/daemonx666/omnikit/internal/logx"
)

// Offline English-Chinese dictionary (text.dictionary) built from ECDICT (MIT),
// https://github.com/skywind3000/ECDICT. The CSV is downloaded once, after the user clicks
// Download, and imported into <DataDir>/dictionary/ecdict.db.

const (
	dictToolID = "text.dictionary"
	// DictEvent is the event name progress is emitted on.
	DictEvent = "devtools:dict"
	// DictSourceURL is the ECDICT CSV in the project's repository (no sqlite/csv asset exists in the GitHub releases
	// smaller than this one; the sqlite release zip is 217 MB).
	DictSourceURL = "https://raw.githubusercontent.com/skywind3000/ECDICT/master/ecdict.csv"
	// DictApproxSize is the size of that file when this was written, shown before the user downloads.
	DictApproxSize = 66009548
	dictMinWords   = 100000 // a real download must import at least this many rows
)

// DictInfo describes the dictionary data on disk and where it comes from.
type DictInfo struct {
	Installed      bool   `json:"installed"`
	Downloading    bool   `json:"downloading"`
	Words          int64  `json:"words"`
	DBSize         int64  `json:"dbSize"`
	PartialBytes   int64  `json:"partialBytes"`
	SourceURL      string `json:"sourceUrl"`
	ApproxSize     int64  `json:"approxSize"`
	License        string `json:"license"`
	NetworkAllowed bool   `json:"networkAllowed"`
}

// DictProgress is the payload of the "devtools:dict" event.
// Phase: "download", "verify", "import", "done", "cancelled", "error".
type DictProgress struct {
	Phase   string `json:"phase"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
	Message string `json:"message"`
}

// DictBrief is a line in a suggestion / search result list.
type DictBrief struct {
	Word     string `json:"word"`
	Phonetic string `json:"phonetic"`
	Brief    string `json:"brief"`
	Collins  int    `json:"collins"`
	Oxford   bool   `json:"oxford"`
}

// DictForm is a word form from ECDICT's exchange column. Kind: p past tense, d past participle, i present participle,
// 3 third person singular, r comparative, t superlative, s plural, 0 lemma (this word is a form of Form).
type DictForm struct {
	Kind string `json:"kind"`
	Form string `json:"form"`
}

// DictEntry is the full entry of a word.
type DictEntry struct {
	Word        string     `json:"word"`
	Phonetic    string     `json:"phonetic"`
	Definition  string     `json:"definition"`
	Translation string     `json:"translation"`
	Pos         string     `json:"pos"`
	Collins     int        `json:"collins"`
	Oxford      bool       `json:"oxford"`
	Tags        []string   `json:"tags"`
	Bnc         int        `json:"bnc"`
	Frq         int        `json:"frq"`
	Forms       []DictForm `json:"forms"`
}

type dictState struct {
	mu          sync.Mutex
	db          *sql.DB
	cancel      context.CancelFunc
	downloading bool
}

func (s *Service) dictDir() string { return filepath.Join(s.deps.DataDir, "dictionary") }
func (s *Service) dictDBPath() string {
	return filepath.Join(s.dictDir(), "ecdict.db")
}

// DictStatus reports what is installed.
func (s *Service) DictStatus() DictInfo {
	info := DictInfo{
		SourceURL:      s.dictURL,
		ApproxSize:     DictApproxSize,
		License:        "MIT",
		NetworkAllowed: s.deps.NetworkAllowed != nil && s.deps.NetworkAllowed(dictToolID),
	}
	if st, err := os.Stat(s.dictDBPath()); err == nil {
		info.Installed = true
		info.DBSize = st.Size()
		if db, err := s.openDict(); err == nil {
			_ = db.QueryRow(`SELECT value FROM meta WHERE key='words'`).Scan(&info.Words)
		}
	}
	if st, err := os.Stat(filepath.Join(s.dictDir(), "ecdict.csv.part")); err == nil {
		info.PartialBytes = st.Size()
	}
	s.dict.mu.Lock()
	info.Downloading = s.dict.downloading
	s.dict.mu.Unlock()
	return info
}

func (s *Service) openDict() (*sql.DB, error) {
	s.dict.mu.Lock()
	defer s.dict.mu.Unlock()
	if s.dict.db != nil {
		return s.dict.db, nil
	}
	path := s.dictDBPath()
	if _, err := os.Stat(path); err != nil {
		return nil, errors.New("dictionary is not installed")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	s.dict.db = db
	return db, nil
}

func (s *Service) closeDict() {
	s.dict.mu.Lock()
	defer s.dict.mu.Unlock()
	if s.dict.db != nil {
		s.dict.db.Close()
		s.dict.db = nil
	}
}

// DictCancel stops a running download / import.
func (s *Service) DictCancel() {
	s.dict.mu.Lock()
	c := s.dict.cancel
	s.dict.mu.Unlock()
	if c != nil {
		c()
	}
}

// DictDelete removes the dictionary data (database and partial download).
func (s *Service) DictDelete() error {
	s.DictCancel()
	s.closeDict()
	dir := s.dictDir()
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return nil
}

// DictDownload downloads ECDICT, verifies it and builds the database. Progress goes to the DictEvent event.
// It only runs when the user allowed text.dictionary to go online. A partial download is resumed.
func (s *Service) DictDownload() error {
	if err := s.network(dictToolID); err != nil {
		return err
	}
	s.dict.mu.Lock()
	if s.dict.downloading {
		s.dict.mu.Unlock()
		return errors.New("a download is already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.dict.downloading = true
	s.dict.cancel = cancel
	s.dict.mu.Unlock()
	defer func() {
		cancel()
		s.dict.mu.Lock()
		s.dict.downloading = false
		s.dict.cancel = nil
		s.dict.mu.Unlock()
	}()

	err := s.downloadAndBuild(ctx)
	switch {
	case err == nil:
		s.emit(DictEvent, DictProgress{Phase: "done"})
	case errors.Is(err, context.Canceled):
		s.emit(DictEvent, DictProgress{Phase: "cancelled"})
		return ErrCancelled
	default:
		s.emit(DictEvent, DictProgress{Phase: "error", Message: err.Error()})
	}
	return err
}

func (s *Service) downloadAndBuild(ctx context.Context) error {
	dir := s.dictDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	part := filepath.Join(dir, "ecdict.csv.part")
	if err := s.fetchCSV(ctx, part); err != nil {
		return err
	}
	s.emit(DictEvent, DictProgress{Phase: "verify"})
	tmpDB := filepath.Join(dir, "ecdict.db.tmp")
	_ = os.Remove(tmpDB)
	n, err := ImportECDICT(ctx, part, tmpDB, func(done, total int64) {
		s.emit(DictEvent, DictProgress{Phase: "import", Done: done, Total: total})
	})
	if err != nil {
		_ = os.Remove(tmpDB)
		if !errors.Is(err, context.Canceled) {
			// A complete but broken file would fail the same way again: start over next time.
			_ = os.Remove(part)
			_ = os.Remove(part + ".etag")
		}
		return err
	}
	if n < dictMinWords && s.dictURL == DictSourceURL {
		_ = os.Remove(tmpDB)
		_ = os.Remove(part)
		_ = os.Remove(part + ".etag")
		return fmt.Errorf("downloaded file has only %d entries; expected a full ECDICT", n)
	}
	s.closeDict()
	if err := replaceFile(tmpDB, s.dictDBPath()); err != nil {
		return err
	}
	_ = os.Remove(part)
	_ = os.Remove(part + ".etag")
	return nil
}

func replaceFile(from, to string) error {
	_ = os.Remove(to)
	return os.Rename(from, to)
}

// fetchCSV downloads the source into part, resuming when possible, and checks the size.
func (s *Service) fetchCSV(ctx context.Context, part string) error {
	etagFile := part + ".etag"
	for attempt := 0; attempt < 2; attempt++ {
		var offset int64
		if st, err := os.Stat(part); err == nil {
			offset = st.Size()
		}
		etag, _ := os.ReadFile(etagFile)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.dictURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept-Encoding", "identity") // sizes and ranges must match the file
		req.Header.Set("User-Agent", "OmniKit")
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
			if len(etag) > 0 {
				req.Header.Set("If-Range", string(etag))
			}
		}
		resp, err := dictClient.Do(req)
		if err != nil {
			return err
		}
		restart := false
		var total int64
		var f *os.File
		switch resp.StatusCode {
		case http.StatusPartialContent:
			total = parseContentRangeTotal(resp.Header.Get("Content-Range"))
			f, err = os.OpenFile(part, os.O_WRONLY|os.O_APPEND, 0o644)
		case http.StatusOK:
			offset = 0
			total = resp.ContentLength
			f, err = os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
			if et := resp.Header.Get("Etag"); et != "" {
				_ = os.WriteFile(etagFile, []byte(et), 0o644)
			}
		case http.StatusRequestedRangeNotSatisfiable:
			restart = true
		default:
			resp.Body.Close()
			return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
		}
		if restart {
			resp.Body.Close()
			_ = os.Remove(part)
			_ = os.Remove(etagFile)
			continue
		}
		if err != nil {
			resp.Body.Close()
			return err
		}
		written, copyErr := copyProgress(ctx, f, resp.Body, offset, total, func(done, total int64) {
			s.emit(DictEvent, DictProgress{Phase: "download", Done: done, Total: total})
		})
		resp.Body.Close()
		if cerr := f.Close(); copyErr == nil {
			copyErr = cerr
		}
		if copyErr != nil {
			return copyErr // the partial file stays for resume
		}
		size := offset + written
		if total > 0 && size != total {
			_ = os.Remove(part)
			_ = os.Remove(etagFile)
			return fmt.Errorf("download incomplete: got %d of %d bytes", size, total)
		}
		return nil
	}
	return errors.New("download failed: server rejected resume twice")
}

func parseContentRangeTotal(h string) int64 {
	// "bytes 100-999/1000"
	if i := strings.LastIndex(h, "/"); i >= 0 {
		if n, err := strconv.ParseInt(h[i+1:], 10, 64); err == nil {
			return n
		}
	}
	return 0
}

func copyProgress(ctx context.Context, dst io.Writer, src io.Reader, offset, total int64, report func(done, total int64)) (int64, error) {
	buf := make([]byte, 128<<10)
	var written int64
	last := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return written, werr
			}
			written += int64(n)
			if time.Since(last) > 100*time.Millisecond {
				last = time.Now()
				report(offset+written, total)
			}
		}
		if err == io.EOF {
			report(offset+written, total)
			return written, nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return written, ctx.Err()
			}
			return written, err
		}
	}
}

// ---- Importer ----

// StripWord is ECDICT's "stripped word": lower case, letters and digits only ("Don't" → "dont").
func StripWord(w string) string {
	var b strings.Builder
	for _, r := range w {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// ImportECDICT builds an SQLite database at dbPath from an ECDICT CSV (columns: word, phonetic, definition,
// translation, pos, collins, oxford, tag, bnc, frq, exchange, detail, audio). detail and audio are not kept.
// It returns the number of entries. The file at dbPath must not exist.
func ImportECDICT(ctx context.Context, csvPath, dbPath string, progress func(done, total int64)) (int64, error) {
	f, err := os.Open(csvPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	cr := &countingReader{r: f}
	r := csv.NewReader(cr)
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	r.ReuseRecord = true
	header, err := r.Read()
	if err != nil {
		return 0, fmt.Errorf("not an ECDICT file: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, string(rune(0xFEFF)))))] = i
	}
	if _, ok := col["word"]; !ok {
		return 0, errors.New("not an ECDICT file: no \"word\" column")
	}
	if _, ok := col["translation"]; !ok {
		return 0, errors.New("not an ECDICT file: no \"translation\" column")
	}

	dsn := dbPath + "?_pragma=journal_mode(OFF)&_pragma=synchronous(OFF)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return 0, err
	}

	get := func(rec []string, name string) string {
		if i, ok := col[name]; ok && i < len(rec) {
			return rec[i]
		}
		return ""
	}
	num := func(s string) int {
		n, _ := strconv.Atoi(strings.TrimSpace(s))
		return n
	}
	multiline := strings.NewReplacer(`\n`, "\n", `\r`, "")

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO stardict (word, sw, phonetic, definition, translation, pos, collins, oxford, tag, bnc, frq, exchange) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		tx.Rollback()
		return 0, err
	}
	var count int64
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			tx.Rollback()
			return count, fmt.Errorf("line %d: %w", count+2, err)
		}
		word := strings.TrimSpace(get(rec, "word"))
		if word == "" {
			continue
		}
		if _, err := stmt.ExecContext(ctx, word, StripWord(word),
			get(rec, "phonetic"),
			multiline.Replace(get(rec, "definition")),
			multiline.Replace(get(rec, "translation")),
			get(rec, "pos"),
			num(get(rec, "collins")), num(get(rec, "oxford")),
			get(rec, "tag"),
			num(get(rec, "bnc")), num(get(rec, "frq")),
			get(rec, "exchange")); err != nil {
			tx.Rollback()
			return count, err
		}
		count++
		if count%5000 == 0 {
			if err := ctx.Err(); err != nil {
				tx.Rollback()
				return count, err
			}
			if progress != nil {
				progress(cr.n, st.Size())
			}
		}
	}
	if err := stmt.Close(); err != nil {
		tx.Rollback()
		return count, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES ('words', ?), ('source', 'ECDICT'), ('imported', ?)`, count, time.Now().UTC().Format(time.RFC3339)); err != nil {
		tx.Rollback()
		return count, err
	}
	if err := tx.Commit(); err != nil {
		return count, err
	}
	if progress != nil {
		progress(st.Size(), st.Size())
	}
	// Indexes after the bulk load (much faster).
	if _, err := db.ExecContext(ctx, indexSQL); err != nil {
		return count, err
	}
	return count, nil
}

const schemaSQL = `
CREATE TABLE stardict (
  id INTEGER PRIMARY KEY,
  word TEXT NOT NULL,
  sw TEXT NOT NULL,
  phonetic TEXT,
  definition TEXT,
  translation TEXT,
  pos TEXT,
  collins INTEGER,
  oxford INTEGER,
  tag TEXT,
  bnc INTEGER,
  frq INTEGER,
  exchange TEXT
);
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);`

const indexSQL = `
CREATE INDEX idx_word ON stardict (word COLLATE NOCASE);
CREATE INDEX idx_sw ON stardict (sw);
CREATE INDEX idx_frq ON stardict (frq);`

// ---- Queries ----

func briefLine(translation, definition string, contains string) string {
	text := translation
	if strings.TrimSpace(text) == "" {
		text = definition
	}
	lines := strings.Split(text, "\n")
	pick := ""
	if contains != "" {
		for _, l := range lines {
			if strings.Contains(strings.ToLower(l), contains) {
				pick = l
				break
			}
		}
	}
	if pick == "" {
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				pick = l
				break
			}
		}
	}
	pick = strings.TrimSpace(pick)
	if r := []rune(pick); len(r) > 90 {
		pick = string(r[:90]) + "…"
	}
	return pick
}

func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

const maxRune = string(rune(0x10FFFF))

func clampLimit(n, def, max int) int {
	if n <= 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

// DictSuggest returns words for the search box: prefix matches on the stripped word (so "dont" finds "don't"),
// most frequent first; falls back to "contains" when nothing starts with the text.
func (s *Service) DictSuggest(text string, limit int) ([]DictBrief, error) {
	db, err := s.openDict()
	if err != nil {
		return nil, err
	}
	limit = clampLimit(limit, 12, 100)
	q := StripWord(text)
	if q == "" {
		return []DictBrief{}, nil
	}
	rows, err := db.Query(`SELECT word, phonetic, translation, definition, collins, oxford FROM stardict
WHERE sw >= ?1 AND sw < ?2
ORDER BY (sw = ?1) DESC, (frq > 0) DESC, frq, length(sw) LIMIT ?3`, q, q+maxRune, limit)
	if err != nil {
		return nil, err
	}
	out, err := scanBriefs(rows, "")
	if err != nil || len(out) > 0 || len([]rune(q)) < 3 {
		return out, err
	}
	rows, err = db.Query(`SELECT word, phonetic, translation, definition, collins, oxford FROM stardict
WHERE sw LIKE '%' || ?1 || '%' ORDER BY (frq > 0) DESC, frq, length(sw) LIMIT ?2`, q, limit)
	if err != nil {
		return nil, err
	}
	return scanBriefs(rows, "")
}

func scanBriefs(rows *sql.Rows, contains string) ([]DictBrief, error) {
	defer rows.Close()
	out := []DictBrief{}
	for rows.Next() {
		var b DictBrief
		var ph, tr, def sql.NullString
		var collins, oxford sql.NullInt64
		if err := rows.Scan(&b.Word, &ph, &tr, &def, &collins, &oxford); err != nil {
			return nil, err
		}
		b.Phonetic = ph.String
		b.Brief = briefLine(tr.String, def.String, contains)
		b.Collins = int(collins.Int64)
		b.Oxford = oxford.Int64 > 0
		out = append(out, b)
	}
	return out, rows.Err()
}

// DictSearchZh finds words whose Chinese translation contains text. Candidates are taken in frequency order, then
// words that list the text as a whole meaning ("放弃, 抛弃") come before words that merely contain it.
func (s *Service) DictSearchZh(text string, limit int) ([]DictBrief, error) {
	db, err := s.openDict()
	if err != nil {
		return nil, err
	}
	limit = clampLimit(limit, 30, 100)
	q := strings.ToLower(strings.TrimSpace(text))
	if q == "" {
		return []DictBrief{}, nil
	}
	like := "%" + likeEscape(q) + "%"
	const cols = `SELECT word, phonetic, translation, definition, collins, oxford FROM stardict`
	type cand struct {
		b     DictBrief
		score int
	}
	var cands []cand
	collect := func(rows *sql.Rows) error {
		defer rows.Close()
		for rows.Next() {
			var b DictBrief
			var ph, tr, def sql.NullString
			var collins, oxford sql.NullInt64
			if err := rows.Scan(&b.Word, &ph, &tr, &def, &collins, &oxford); err != nil {
				return err
			}
			b.Phonetic, b.Collins, b.Oxford = ph.String, int(collins.Int64), oxford.Int64 > 0
			b.Brief = briefLine(tr.String, def.String, q)
			cands = append(cands, cand{b, zhScore(tr.String, q)})
		}
		return rows.Err()
	}
	pool := limit * 6
	rows, err := db.Query(cols+` WHERE frq > 0 AND translation LIKE ?1 ESCAPE '\' ORDER BY frq LIMIT ?2`, like, pool)
	if err != nil {
		return nil, err
	}
	if err := collect(rows); err != nil {
		return nil, err
	}
	if len(cands) < pool {
		rows, err = db.Query(cols+` WHERE (frq = 0 OR frq IS NULL) AND translation LIKE ?1 ESCAPE '\' ORDER BY length(word) LIMIT ?2`, like, pool-len(cands))
		if err != nil {
			return nil, err
		}
		if err := collect(rows); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score < cands[j].score })
	out := []DictBrief{}
	for i := 0; i < len(cands) && i < limit; i++ {
		out = append(out, cands[i].b)
	}
	return out, nil
}

// zhScore is 0 when a meaning of the translation is exactly q, 1 when a meaning starts with q, 2 otherwise.
func zhScore(translation, q string) int {
	best := 2
	for _, seg := range strings.FieldsFunc(strings.ToLower(translation), func(r rune) bool {
		return strings.ContainsRune(",;，；、\n()（）[]【】 ", r)
	}) {
		seg = strings.TrimSpace(seg)
		// Drop a leading part-of-speech marker such as "vt." or "n.".
		if i := strings.Index(seg, ". "); i >= 0 && i <= 5 {
			seg = seg[i+2:]
		}
		switch {
		case seg == q:
			return 0
		case strings.HasPrefix(seg, q):
			best = 1
		}
	}
	return best
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// DictLookup returns the entry for word (case-insensitive, falling back to the stripped form), or nil if absent.
func (s *Service) DictLookup(word string) (*DictEntry, error) {
	db, err := s.openDict()
	if err != nil {
		return nil, err
	}
	word = strings.TrimSpace(word)
	if word == "" {
		return nil, nil
	}
	const cols = `SELECT word, phonetic, definition, translation, pos, collins, oxford, tag, bnc, frq, exchange FROM stardict`
	row := db.QueryRow(cols+` WHERE word = ?1 COLLATE NOCASE ORDER BY (word = ?1) DESC, frq LIMIT 1`, word)
	e, err := scanEntry(row)
	if errors.Is(err, sql.ErrNoRows) {
		sw := StripWord(word)
		if sw == "" {
			return nil, nil
		}
		e, err = scanEntry(db.QueryRow(cols+` WHERE sw = ?1 ORDER BY (frq > 0) DESC, frq LIMIT 1`, sw))
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return e, nil
}

func scanEntry(row *sql.Row) (*DictEntry, error) {
	var e DictEntry
	var ph, def, tr, pos, tag, ex sql.NullString
	var collins, oxford, bnc, frq sql.NullInt64
	if err := row.Scan(&e.Word, &ph, &def, &tr, &pos, &collins, &oxford, &tag, &bnc, &frq, &ex); err != nil {
		return nil, err
	}
	e.Phonetic, e.Definition, e.Translation, e.Pos = ph.String, def.String, tr.String, pos.String
	e.Collins, e.Oxford = int(collins.Int64), oxford.Int64 > 0
	e.Bnc, e.Frq = int(bnc.Int64), int(frq.Int64)
	e.Tags = strings.Fields(tag.String)
	if e.Tags == nil {
		e.Tags = []string{}
	}
	e.Forms = ParseExchange(ex.String)
	return &e, nil
}

// ParseExchange splits ECDICT's exchange column ("p:went/d:gone/i:going/3:goes") into forms.
// Kind "1" (lemma form description) is dropped.
func ParseExchange(ex string) []DictForm {
	out := []DictForm{}
	for _, part := range strings.Split(ex, "/") {
		kind, form, ok := strings.Cut(part, ":")
		if !ok || kind == "" || form == "" || kind == "1" {
			continue
		}
		out = append(out, DictForm{Kind: kind, Form: form})
	}
	return out
}

// dictClient logs the download host and status (see logx).
var dictClient = &http.Client{Transport: logx.Transport(nil, "")}
