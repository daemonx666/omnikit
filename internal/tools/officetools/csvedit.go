package officetools

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// CsvOpenOptions overrides the detected settings ("" or "auto" = detect).
type CsvOpenOptions struct {
	// Delimiter is "," ";" "\t" "|" or "".
	Delimiter string `json:"delimiter"`
	// Encoding is "utf-8", "gb18030" or "".
	Encoding string `json:"encoding"`
	// Header is "yes", "no" or "auto".
	Header string `json:"header"`
}

// CsvInfo describes the open file.
type CsvInfo struct {
	Path      string   `json:"path"`
	Name      string   `json:"name"`
	Size      int64    `json:"size"`
	Rows      int      `json:"rows"`
	Cols      int      `json:"cols"`
	Delimiter string   `json:"delimiter"`
	Encoding  string   `json:"encoding"`
	HasHeader bool     `json:"hasHeader"`
	Header    []string `json:"header"`
	BOM       bool     `json:"bom"`
}

// CsvQuery is the filter and sort applied to the view.
type CsvQuery struct {
	// Filter keeps rows where a cell contains this text (case-insensitive).
	Filter string `json:"filter"`
	// FilterCol limits the filter to one column; -1 = any column.
	FilterCol int `json:"filterCol"`
	// SortCol sorts by this column; -1 = file order.
	SortCol  int  `json:"sortCol"`
	SortDesc bool `json:"sortDesc"`
}

// CsvRow is one row of the view with its stable id.
type CsvRow struct {
	ID    int      `json:"id"`
	Cells []string `json:"cells"`
}

// CsvStatus tells whether there are unsaved changes.
type CsvStatus struct {
	Open    bool `json:"open"`
	Dirty   bool `json:"dirty"`
	Edits   int  `json:"edits"`
	Rows    int  `json:"rows"`
	Visible int  `json:"visible"`
}

// csvSortLimit is the largest file Sort will load key columns for.
const csvSortLimit = 600 << 20

// Bound bridge responses and allocations for range selection.
const csvRowIDLimit = 10_000

type csvState struct {
	mu       sync.Mutex
	cancelMu sync.Mutex
	cancel   context.CancelFunc
	csvData
}

// csvData is everything about the open file (replaced as a whole on open / close).
type csvData struct {
	f         *os.File
	path      string
	size      int64
	delim     byte
	enc       string
	bom       bool
	hasHeader bool
	eol       string
	offs      []int64 // start offset of every record, plus the end of the file
	ncols     int
	nData     int // data rows in the file
	header    []string
	headerEd  map[int]string
	doc       []int32 // ids in document order, deleted removed
	view      []int32
	added     [][]string
	patch     map[int]map[int]string
	deleted   map[int]bool
	opts      CsvOpenOptions
}

// CsvOpen indexes a CSV / TSV file (row byte offsets; nothing else is loaded) and
// returns what was detected. Any previously open file is closed.
func (s *Service) CsvOpen(path string, o CsvOpenOptions) (CsvInfo, error) {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.open(path, o)
}

func (st *csvState) open(path string, o CsvOpenOptions) (CsvInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return CsvInfo{}, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return CsvInfo{}, err
	}
	if fi.IsDir() {
		f.Close()
		return CsvInfo{}, errors.New("not a file")
	}
	head := make([]byte, 1<<20)
	n, _ := f.ReadAt(head, 0)
	head = head[:n]

	n2 := &csvData{f: f, path: path, size: fi.Size(), opts: o}
	n2.bom = bytes.HasPrefix(head, []byte{0xEF, 0xBB, 0xBF})
	switch o.Encoding {
	case "utf-8", "gb18030":
		n2.enc = o.Encoding
	default:
		n2.enc = "utf-8"
		sample := bytes.TrimPrefix(head, []byte{0xEF, 0xBB, 0xBF})
		if !validUTF8Prefix(sample, n >= len(head) && fi.Size() > int64(len(head))) {
			n2.enc = "gb18030"
		}
	}
	text := n2.decode(head)
	switch o.Delimiter {
	case ",", ";", "\t", "|":
		n2.delim = o.Delimiter[0]
	default:
		if extOf(path) == "tsv" {
			n2.delim = '\t'
		} else {
			n2.delim = byte(guessDelimiter(text))
		}
	}
	if err := n2.index(); err != nil {
		f.Close()
		return CsvInfo{}, err
	}
	n2.eol = "\n"
	if i := bytes.IndexByte(head, '\n'); i > 0 && head[i-1] == '\r' {
		n2.eol = "\r\n"
	}
	nrec := len(n2.offs) - 1
	var first []string
	if nrec > 0 {
		first = n2.parseRecord(0)
	}
	switch o.Header {
	case "yes":
		n2.hasHeader = nrec > 0
	case "no":
		n2.hasHeader = false
	default:
		n2.hasHeader = detectHeader(first, func() []string {
			if nrec > 1 {
				return n2.parseRecord(1)
			}
			return nil
		}())
	}
	base := 0
	if n2.hasHeader {
		base = 1
	}
	n2.nData = max(nrec-base, 0)
	if n2.hasHeader {
		n2.header = padRow(first, n2.ncols)
	} else {
		n2.header = make([]string, n2.ncols)
		for i := range n2.header {
			n2.header[i] = fmt.Sprintf("%d", i+1)
		}
	}
	n2.resetEdits()

	if st.f != nil {
		st.f.Close()
	}
	st.csvData = *n2
	return st.info(), nil
}

func validUTF8Prefix(b []byte, truncated bool) bool {
	if truncated {
		// the sample may end in the middle of a character: drop up to 3 trailing bytes
		for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b); i++ {
			b = b[:len(b)-1]
		}
	}
	return utf8.Valid(b)
}

func detectHeader(first, second []string) bool {
	if len(first) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, c := range first {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			return false
		}
		if _, err := strconv.ParseFloat(c, 64); err == nil {
			return false
		}
		seen[c] = true
	}
	return true
}

func (st *csvData) resetEdits() {
	st.headerEd = map[int]string{}
	st.patch = map[int]map[int]string{}
	st.deleted = map[int]bool{}
	st.added = nil
	st.doc = make([]int32, st.nData)
	for i := range st.doc {
		st.doc[i] = int32(i)
	}
	st.view = st.doc
}

func (st *csvData) info() CsvInfo {
	d := string(rune(st.delim))
	return CsvInfo{
		Path: st.path, Name: filepath.Base(st.path), Size: st.size, Rows: len(st.doc), Cols: st.ncols,
		Delimiter: d, Encoding: st.enc, HasHeader: st.hasHeader, Header: st.currentHeader(), BOM: st.bom,
	}
}

func (st *csvData) currentHeader() []string {
	h := append([]string{}, st.header...)
	for c, v := range st.headerEd {
		if c < len(h) {
			h[c] = v
		}
	}
	return h
}

// index records the start offset of every record and the widest row.
func (st *csvData) index() error {
	const (
		fieldStart = iota
		unquoted
		quoted
		quoteInQuoted
	)
	st.offs = st.offs[:0]
	st.ncols = 0
	var pos int64
	state := fieldStart
	cols := 1
	recStart := int64(0)
	if st.bom {
		pos, recStart = 3, 3
	}
	pending := false // there are bytes in the current record
	buf := make([]byte, 1<<20)
	r := io.NewSectionReader(st.f, pos, st.size-pos)
	endRec := func(at int64) {
		st.offs = append(st.offs, recStart)
		if cols > st.ncols {
			st.ncols = cols
		}
		recStart = at
		cols = 1
		state = fieldStart
		pending = false
	}
	for {
		n, err := r.Read(buf)
		for i := 0; i < n; i++ {
			c := buf[i]
			pos++
			if c != '\n' {
				pending = true
			}
			switch state {
			case fieldStart:
				switch c {
				case '"':
					state = quoted
				case st.delim:
					cols++
				case '\n':
					endRec(pos)
				default:
					state = unquoted
				}
			case unquoted:
				switch c {
				case st.delim:
					cols++
					state = fieldStart
				case '\n':
					endRec(pos)
				}
			case quoted:
				if c == '"' {
					state = quoteInQuoted
				}
			case quoteInQuoted:
				switch c {
				case '"':
					state = quoted
				case st.delim:
					cols++
					state = fieldStart
				case '\n':
					endRec(pos)
				default:
					state = unquoted
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
	}
	if pending {
		endRec(pos)
	}
	st.offs = append(st.offs, pos)
	if len(st.offs) > 1<<31-2 {
		return errors.New("too many rows")
	}
	return nil
}

func (st *csvData) decode(b []byte) string {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	if st.enc == "gb18030" {
		if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
			return string(out)
		}
	}
	return strings.ToValidUTF8(string(b), "�")
}

func (st *csvData) encode(s string) []byte {
	if st.enc == "gb18030" {
		if out, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(s)); err == nil {
			return out
		}
	}
	return []byte(s)
}

func (st *csvData) readRecord(i int) ([]byte, error) {
	if i < 0 || i >= len(st.offs)-1 {
		return nil, errors.New("record out of range")
	}
	a, b := st.offs[i], st.offs[i+1]
	buf := make([]byte, b-a)
	n, err := st.f.ReadAt(buf, a)
	if err != nil && (err != io.EOF || n != len(buf)) {
		return nil, fmt.Errorf("csv_source_read: could not read complete source record · 无法完整读取原始记录，未保存: %w", err)
	}
	if n != len(buf) {
		return nil, errors.New("csv_source_read: incomplete source record · 原始记录不完整，未保存")
	}
	return bytes.TrimRight(buf, "\r\n"), nil
}

func (st *csvData) rawRecord(i int) []byte {
	raw, _ := st.readRecord(i)
	return raw
}

// splitFields splits one record into fields (quotes removed, "" unescaped). Unquoted fields are
// sub-slices of raw. A stray quote inside a field is kept as text, like encoding/csv's LazyQuotes.
func splitFields(raw []byte, delim byte) [][]byte {
	var out [][]byte
	n := len(raw)
	i := 0
	for {
		if i < n && raw[i] == '"' {
			var buf []byte
			j := i + 1
			closed := false
			for j < n {
				c := raw[j]
				if c == '"' {
					if j+1 < n && raw[j+1] == '"' {
						buf = append(buf, '"')
						j += 2
						continue
					}
					if j+1 == n || raw[j+1] == delim {
						closed = true
						j++
						break
					}
					buf = append(buf, '"') // lazy quote
					j++
					continue
				}
				buf = append(buf, c)
				j++
			}
			_ = closed
			out = append(out, buf)
			i = j
		} else {
			j := i
			for j < n && raw[j] != delim {
				j++
			}
			out = append(out, raw[i:j])
			i = j
		}
		if i >= n {
			break
		}
		i++ // skip the delimiter
		if i == n {
			out = append(out, nil) // trailing delimiter: one more empty field
			break
		}
	}
	return out
}

func (st *csvData) decodeField(b []byte) string {
	if st.enc == "gb18030" {
		for _, c := range b {
			if c >= 0x80 {
				if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
					return string(out)
				}
				break
			}
		}
	}
	if utf8.Valid(b) {
		return string(b)
	}
	return strings.ToValidUTF8(string(b), "\uFFFD")
}

func (st *csvData) parseRecord(i int) []string {
	return st.parseRecordBytes(st.rawRecord(i))
}

func (st *csvData) parseRecordBytes(raw []byte) []string {
	if len(raw) == 0 {
		return []string{""}
	}
	parts := splitFields(raw, st.delim)
	out := make([]string, len(parts))
	for k, p := range parts {
		out[k] = st.decodeField(p)
	}
	return out
}

// row returns the cells of a logical row with edits applied, padded to the column count.
func (st *csvData) row(id int) []string {
	var cells []string
	if id >= st.nData {
		k := id - st.nData
		if k < len(st.added) {
			cells = append([]string{}, st.added[k]...)
		}
	} else {
		rec := id
		if st.hasHeader {
			rec++
		}
		return st.rowFromRecord(id, st.rawRecord(rec))
	}
	return padRow(cells, st.ncols)
}

func (st *csvData) rowFromRecord(id int, raw []byte) []string {
	cells := st.parseRecordBytes(raw)
	if p := st.patch[id]; p != nil {
		for c, v := range p {
			for len(cells) <= c {
				cells = append(cells, "")
			}
			cells[c] = v
		}
	}
	return padRow(cells, st.ncols)
}

// CsvRows returns rows [offset, offset+count) of the current view.
func (s *Service) CsvRows(offset, count int) []CsvRow {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []CsvRow{}
	if st.f == nil || offset < 0 {
		return out
	}
	for i := offset; i < len(st.view) && i < offset+count; i++ {
		id := int(st.view[i])
		out = append(out, CsvRow{ID: id, Cells: st.row(id)})
	}
	return out
}

// CsvRowIDs returns a copy of the stable row IDs in the current filtered/sorted
// view. Negative ranges and counts above 10,000 fail; a range past the end is
// empty or truncated. Callers fetching multiple chunks must discard the result
// if their view changes between calls.
func (s *Service) CsvRowIDs(offset, count int) ([]int, error) {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f == nil {
		return nil, errors.New("no file open")
	}
	if offset < 0 || count < 0 {
		return nil, errors.New("csv_row_ids_range: offset and count must be nonnegative · 行范围不能为负数")
	}
	if count > csvRowIDLimit {
		return nil, errors.New("csv_row_ids_limit: at most 10000 row IDs per call · 每次最多读取 10000 个行标识")
	}
	if count == 0 || offset >= len(st.view) {
		return []int{}, nil
	}
	// Subtract before adding so even MaxInt offset/count cannot overflow.
	n := min(count, len(st.view)-offset)
	ids := make([]int, n)
	for i := range ids {
		ids[i] = int(st.view[offset+i])
	}
	return ids, nil
}

// CsvView applies a filter and sort. Returns the number of visible rows.
// Sorting reads the sort column of every row; files over 600 MB are refused ("too big").
func (s *Service) CsvView(q CsvQuery) (int, error) {
	st := &s.csv
	ctx, cancel := context.WithCancel(context.Background())
	st.cancelMu.Lock()
	st.cancel = cancel
	st.cancelMu.Unlock()
	defer cancel()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f == nil {
		return 0, errors.New("no file open")
	}
	if q.SortCol >= st.ncols || q.FilterCol >= st.ncols {
		return 0, errors.New("column out of range")
	}
	ids := st.doc
	if f := strings.ToLower(q.Filter); f != "" {
		kept := make([]int32, 0, 1024)
		fb := []byte(f)
		// CSV doubles quotes inside fields, so a decoded query containing a quote
		// is not necessarily present verbatim in the raw record.
		prefilter := st.enc == "utf-8" && q.FilterCol < 0 && !strings.ContainsRune(f, '"')
		for i, id := range st.doc {
			if i%4096 == 0 && ctx.Err() != nil {
				return len(st.view), errors.New("cancelled")
			}
			if prefilter && int(id) < st.nData && st.patch[int(id)] == nil {
				rec := int(id)
				if st.hasHeader {
					rec++
				}
				if !bytes.Contains(bytes.ToLower(st.rawRecord(rec)), fb) {
					continue
				}
			}
			row := st.row(int(id))
			hit := false
			if q.FilterCol >= 0 {
				hit = strings.Contains(strings.ToLower(row[q.FilterCol]), f)
			} else {
				for _, c := range row {
					if strings.Contains(strings.ToLower(c), f) {
						hit = true
						break
					}
				}
			}
			if hit {
				kept = append(kept, id)
			}
		}
		ids = kept
	}
	if q.SortCol >= 0 {
		if st.size > csvSortLimit {
			return len(st.view), errors.New("too big to sort (over 600 MB)")
		}
		type key struct {
			s, lower string
			f        float64
			num      bool
		}
		keys := make([]key, len(ids))
		for i, id := range ids {
			if i%4096 == 0 && ctx.Err() != nil {
				return len(st.view), errors.New("cancelled")
			}
			var v string
			if int(id) < st.nData && st.patch[int(id)] == nil {
				rec := int(id)
				if st.hasHeader {
					rec++
				}
				if parts := splitFields(st.rawRecord(rec), st.delim); q.SortCol < len(parts) {
					v = st.decodeField(parts[q.SortCol])
				}
			} else {
				v = st.row(int(id))[q.SortCol]
			}
			k := key{s: v, lower: strings.ToLower(v)}
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				k.f, k.num = f, true
			}
			keys[i] = k
		}
		order := make([]int32, len(ids))
		for i := range order {
			order[i] = int32(i)
		}
		cmp := func(a, b *key) int {
			switch {
			case a.num && b.num:
				switch {
				case a.f < b.f:
					return -1
				case a.f > b.f:
					return 1
				}
				return 0
			case a.num:
				return -1
			case b.num:
				return 1
			}
			if a.lower != b.lower {
				return strings.Compare(a.lower, b.lower)
			}
			return strings.Compare(a.s, b.s)
		}
		sort.SliceStable(order, func(x, y int) bool {
			c := cmp(&keys[order[x]], &keys[order[y]])
			if q.SortDesc {
				return c > 0
			}
			return c < 0
		})
		sorted := make([]int32, len(ids))
		for i, o := range order {
			sorted[i] = ids[o]
		}
		ids = sorted
	}
	st.view = ids
	return len(ids), nil
}

// CsvCancel stops a running CsvView.
func (s *Service) CsvCancel() {
	s.csv.cancelMu.Lock()
	c := s.csv.cancel
	s.csv.cancelMu.Unlock()
	if c != nil {
		c()
	}
}

// CsvSetCell changes one cell. id -1 edits the header row.
func (s *Service) CsvSetCell(id, col int, value string) error {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f == nil {
		return errors.New("no file open")
	}
	if col < 0 || col >= st.ncols {
		return errors.New("column out of range")
	}
	switch {
	case id == -1:
		if st.header[col] == value {
			delete(st.headerEd, col)
		} else {
			st.headerEd[col] = value
		}
	case id >= st.nData:
		k := id - st.nData
		if k >= len(st.added) {
			return errors.New("row not found")
		}
		st.added[k] = padRow(st.added[k], st.ncols)
		st.added[k][col] = value
	case id >= 0:
		if st.patch[id] == nil {
			st.patch[id] = map[int]string{}
		}
		st.patch[id][col] = value
	default:
		return errors.New("row not found")
	}
	return nil
}

// CsvAddRow inserts an empty row after view row afterViewIndex (-1 = at the end).
// Returns the new row's id and its position in the view.
func (s *Service) CsvAddRow(afterViewIndex int) (CsvRow, int, error) {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f == nil {
		return CsvRow{}, 0, errors.New("no file open")
	}
	id := int32(st.nData + len(st.added))
	st.added = append(st.added, make([]string, st.ncols))
	docPos := len(st.doc)
	viewPos := len(st.view)
	if afterViewIndex >= 0 && afterViewIndex < len(st.view) {
		anchor := st.view[afterViewIndex]
		for i, d := range st.doc {
			if d == anchor {
				docPos = i + 1
				break
			}
		}
		viewPos = afterViewIndex + 1
	}
	// st.view may alias st.doc; copy before inserting into both
	view := append([]int32{}, st.view...)
	view = append(view[:viewPos], append([]int32{id}, view[viewPos:]...)...)
	doc := append([]int32{}, st.doc...)
	doc = append(doc[:docPos], append([]int32{id}, doc[docPos:]...)...)
	st.doc, st.view = doc, view
	return CsvRow{ID: int(id), Cells: make([]string, st.ncols)}, viewPos, nil
}

// CsvDeleteRows removes rows by id. Returns the visible row count.
func (s *Service) CsvDeleteRows(ids []int) (int, error) {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f == nil {
		return 0, errors.New("no file open")
	}
	del := map[int32]bool{}
	for _, id := range ids {
		del[int32(id)] = true
		st.deleted[id] = true
	}
	keep := func(in []int32) []int32 {
		out := make([]int32, 0, len(in))
		for _, id := range in {
			if !del[id] {
				out = append(out, id)
			}
		}
		return out
	}
	st.doc = keep(st.doc)
	st.view = keep(st.view)
	return len(st.view), nil
}

// CsvStatus reports unsaved changes.
func (s *Service) CsvStatus() CsvStatus {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f == nil {
		return CsvStatus{}
	}
	edits := len(st.headerEd) + len(st.added) + len(st.deleted)
	for _, p := range st.patch {
		edits += len(p)
	}
	return CsvStatus{Open: true, Dirty: edits > 0, Edits: edits, Rows: len(st.doc), Visible: len(st.view)}
}

// CsvDiscard drops every unsaved change.
func (s *Service) CsvDiscard() (CsvInfo, error) {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f == nil {
		return CsvInfo{}, errors.New("no file open")
	}
	st.resetEdits()
	return st.info(), nil
}

// CsvClose closes the file and forgets the edits.
func (s *Service) CsvClose() {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f != nil {
		st.f.Close()
	}
	st.csvData = csvData{}
}

func (st *csvData) encodeRow(row []string) []byte {
	var b strings.Builder
	for i, c := range row {
		if i > 0 {
			b.WriteByte(st.delim)
		}
		need := c == "" && len(row) == 1
		if !need {
			need = strings.ContainsAny(c, "\"\r\n") || strings.IndexByte(c, st.delim) >= 0 ||
				(c != "" && (unicode.IsSpace([]rune(c)[0]) || unicode.IsSpace([]rune(c)[len([]rune(c))-1])))
		}
		if need {
			b.WriteByte('"')
			b.WriteString(strings.ReplaceAll(c, `"`, `""`))
			b.WriteByte('"')
		} else {
			b.WriteString(c)
		}
	}
	return st.encode(b.String())
}

// CsvSave writes the file to path (the open file's own path = Save, another path = Save As).
// Untouched rows are copied byte for byte; edited rows are re-encoded in the file's delimiter
// and encoding. With useView the visible (filtered / sorted) rows are written instead of all rows.
// The saved file stays open afterwards (edits are cleared).
func (s *Service) CsvSave(path string, useView bool) (CsvInfo, error) {
	st := &s.csv
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.f == nil {
		return CsvInfo{}, errors.New("no file open")
	}
	out, err := createReplace(path)
	if err != nil {
		return CsvInfo{}, err
	}
	defer out.Abort()
	w := bufio.NewWriterSize(out, 1<<20)
	if st.bom {
		w.WriteString("\xEF\xBB\xBF")
	}
	eol := []byte(st.eol)
	if st.hasHeader {
		if len(st.headerEd) == 0 && len(st.offs) > 1 {
			raw, err := st.readRecord(0)
			if err != nil {
				return CsvInfo{}, err
			}
			w.Write(raw)
		} else {
			w.Write(st.encodeRow(padRow(st.currentHeader(), st.ncols)))
		}
		w.Write(eol)
	}
	ids := st.doc
	if useView {
		ids = st.view
	}
	for _, id := range ids {
		i := int(id)
		if i < st.nData {
			rec := i
			if st.hasHeader {
				rec++
			}
			raw, err := st.readRecord(rec)
			if err != nil {
				return CsvInfo{}, err
			}
			if st.patch[i] == nil {
				w.Write(raw)
			} else {
				w.Write(st.encodeRow(st.rowFromRecord(i, raw)))
			}
		} else {
			w.Write(st.encodeRow(st.row(i)))
		}
		if _, err := w.Write(eol); err != nil {
			return CsvInfo{}, err
		}
	}
	if err := w.Flush(); err != nil {
		return CsvInfo{}, err
	}
	// Keep the source handle and all edit/view state until the replacement and
	// re-open succeed. Only Windows replacing that same file requires closing
	// the old handle before the rename.
	closedSource := false
	if runtime.GOOS == "windows" {
		original, originalErr := st.f.Stat()
		target, targetErr := os.Stat(path)
		if originalErr == nil && targetErr == nil && os.SameFile(original, target) {
			if err := st.f.Close(); err != nil {
				return CsvInfo{}, err
			}
			closedSource = true
		}
	}
	if err := out.Commit(); err != nil {
		if closedSource {
			f, reopenErr := os.Open(st.path)
			if reopenErr != nil {
				st.f = nil
				return CsvInfo{}, errors.Join(err, fmt.Errorf("csv_source_reopen: could not reopen original source · 无法重新打开原文件: %w", reopenErr))
			}
			st.f = f
		}
		return CsvInfo{}, err
	}
	if closedSource {
		st.f = nil
	}

	o := st.opts
	o.Delimiter, o.Encoding = string(rune(st.delim)), st.enc
	if st.hasHeader {
		o.Header = "yes"
	} else {
		o.Header = "no"
	}
	return st.open(path, o)
}
