package officetools

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"
	_ "modernc.org/sqlite" // pure-Go SQLite driver
)

// SqlColumn is one column of a loaded table.
type SqlColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// SqlTable describes a file loaded into the in-memory database.
type SqlTable struct {
	Name    string      `json:"name"`
	File    string      `json:"file"`
	Rows    int         `json:"rows"`
	Columns []SqlColumn `json:"columns"`
	Error   string      `json:"error"`
}

// SqlResult is the summary of a query. Rows are fetched with SqlRows.
type SqlResult struct {
	Columns   []string `json:"columns"`
	Total     int      `json:"total"`
	Truncated bool     `json:"truncated"`
	ElapsedMs int64    `json:"elapsedMs"`
	// Message is set for statements that return no rows ("OK", rows affected).
	Message string `json:"message"`
}

type sqlState struct {
	mu      sync.Mutex
	db      *sql.DB
	tables  []SqlTable
	used    map[string]bool
	cancel  context.CancelFunc
	running bool
	last    [][]any
}

const (
	sqlDefaultMaxRows = 50000
	sqlHardMaxRows    = 200000
)

func (st *sqlState) open() (*sql.DB, error) {
	if st.db != nil {
		return st.db, nil
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // every connection to :memory: is its own database
	st.db = db
	st.used = map[string]bool{}
	return db, nil
}

var reFloatAny = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// sqlKind guesses a column type from its values: INTEGER, REAL or TEXT.
// Values with leading zeros (phone numbers, IDs) and integers over 18 digits force TEXT.
func sqlColumnType(rows [][]string, col int) string {
	kind := 0 // 0 unknown, 1 int, 2 real
	for _, r := range rows {
		if col >= len(r) {
			continue
		}
		v := strings.TrimSpace(r[col])
		if v == "" {
			continue
		}
		switch {
		case reInt.MatchString(v) && len(strings.TrimPrefix(v, "-")) <= 18:
			if kind == 0 {
				kind = 1
			}
		case reFloatAny.MatchString(v):
			if f, err := strconv.ParseFloat(v, 64); err != nil || math.IsInf(f, 0) {
				return "TEXT"
			}
			kind = 2
		default:
			return "TEXT"
		}
	}
	switch kind {
	case 1:
		return "INTEGER"
	case 2:
		return "REAL"
	}
	return "TEXT"
}

// sqlIdent makes a table / column name usable: letters, digits and underscores (Chinese allowed).
func sqlIdent(raw, fallback string) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			return r
		}
		return '_'
	}, strings.TrimSpace(raw))
	s = strings.Trim(s, "_")
	if s == "" {
		s = fallback
	}
	if r := []rune(s)[0]; unicode.IsDigit(r) {
		s = "t_" + s
	}
	return s
}

func qIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func uniqueName(base string, used map[string]bool) string {
	n := base
	for i := 2; used[strings.ToLower(n)]; i++ {
		n = fmt.Sprintf("%s_%d", base, i)
	}
	used[strings.ToLower(n)] = true
	return n
}

// SqlLoad copies files (CSV, TSV, XLSX, JSON array, JSONL) into the in-memory database,
// one table per file (per sheet for workbooks with several sheets). Files are only read.
// A file that fails is reported in its entry's Error; the others still load.
func (s *Service) SqlLoad(paths []string) ([]SqlTable, error) {
	st := &s.sql
	st.mu.Lock()
	if st.running {
		st.mu.Unlock()
		return nil, errors.New("a query is running")
	}
	db, err := st.open()
	if err != nil {
		st.mu.Unlock()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.cancel, st.running = cancel, true
	st.mu.Unlock()
	defer func() {
		cancel()
		st.mu.Lock()
		st.running, st.cancel = false, nil
		st.mu.Unlock()
	}()

	var added []SqlTable
	for _, p := range paths {
		tabs, err := loadTables(ctx, p, "all")
		if err != nil {
			added = append(added, SqlTable{Name: stemOf(p), File: p, Error: err.Error()})
			continue
		}
		for _, tb := range tabs {
			base := sqlIdent(stemOf(p), "data")
			if len(tabs) > 1 {
				base += "_" + sqlIdent(tb.Name, "sheet")
			}
			st.mu.Lock()
			name := uniqueName(base, st.used)
			st.mu.Unlock()
			info, err := sqlInsertTable(ctx, db, name, tb.Rows)
			info.File = p
			if err != nil {
				info.Error = err.Error()
				st.mu.Lock()
				delete(st.used, strings.ToLower(name))
				st.mu.Unlock()
			}
			added = append(added, info)
		}
	}
	st.mu.Lock()
	for _, t := range added {
		if t.Error == "" {
			st.tables = append(st.tables, t)
		}
	}
	st.mu.Unlock()
	return added, ctx.Err()
}

func sqlInsertTable(ctx context.Context, db *sql.DB, name string, rows [][]string) (SqlTable, error) {
	info := SqlTable{Name: name}
	if len(rows) == 0 {
		return info, errors.New("empty file")
	}
	n := widest(rows)
	head := padRow(rows[0], n)
	data := rows[1:]
	seen := map[string]bool{}
	cols := make([]SqlColumn, n)
	for i := range cols {
		nm := strings.TrimSpace(head[i])
		if nm == "" {
			nm = fmt.Sprintf("col%d", i+1)
		}
		cols[i] = SqlColumn{Name: uniqueName(nm, seen), Type: sqlColumnType(data, i)}
	}
	info.Columns, info.Rows = cols, len(data)
	defs := make([]string, n)
	marks := make([]string, n)
	for i, c := range cols {
		defs[i] = qIdent(c.Name) + " " + c.Type
		marks[i] = "?"
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return info, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "CREATE TABLE "+qIdent(name)+" ("+strings.Join(defs, ", ")+")"); err != nil {
		return info, err
	}
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO "+qIdent(name)+" VALUES ("+strings.Join(marks, ",")+")")
	if err != nil {
		return info, err
	}
	defer stmt.Close()
	args := make([]any, n)
	for ri, r := range data {
		if ri%2000 == 0 {
			if err := ctx.Err(); err != nil {
				return info, err
			}
		}
		for i := range args {
			v := ""
			if i < len(r) {
				v = r[i]
			}
			switch cols[i].Type {
			case "INTEGER":
				v = strings.TrimSpace(v)
				if v == "" {
					args[i] = nil
				} else {
					x, _ := strconv.ParseInt(v, 10, 64)
					args[i] = x
				}
			case "REAL":
				v = strings.TrimSpace(v)
				if v == "" {
					args[i] = nil
				} else {
					x, _ := strconv.ParseFloat(v, 64)
					args[i] = x
				}
			default:
				args[i] = v
			}
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return info, err
		}
	}
	return info, tx.Commit()
}

// SqlTables lists the tables currently loaded.
func (s *Service) SqlTables() []SqlTable {
	s.sql.mu.Lock()
	defer s.sql.mu.Unlock()
	return append([]SqlTable{}, s.sql.tables...)
}

// SqlDrop removes one table.
func (s *Service) SqlDrop(name string) error {
	st := &s.sql
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.running {
		return errors.New("a query is running")
	}
	db, err := st.open()
	if err != nil {
		return err
	}
	if _, err := db.Exec("DROP TABLE IF EXISTS " + qIdent(name)); err != nil {
		return err
	}
	delete(st.used, strings.ToLower(name))
	out := st.tables[:0]
	for _, t := range st.tables {
		if t.Name != name {
			out = append(out, t)
		}
	}
	st.tables = out
	return nil
}

// SqlReset closes the database and forgets every table and result.
func (s *Service) SqlReset() {
	st := &s.sql
	st.mu.Lock()
	cancel := st.cancel
	st.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.db != nil {
		st.db.Close()
		st.db = nil
	}
	st.tables, st.used, st.last = nil, nil, nil
}

// SqlCancel stops the running query or load.
func (s *Service) SqlCancel() {
	s.sql.mu.Lock()
	c := s.sql.cancel
	s.sql.mu.Unlock()
	if c != nil {
		c()
	}
}

func isRowQuery(q string) bool {
	q = strings.TrimSpace(q)
	for strings.HasPrefix(q, "--") || strings.HasPrefix(q, "/*") {
		if strings.HasPrefix(q, "--") {
			i := strings.Index(q, "\n")
			if i < 0 {
				return false
			}
			q = strings.TrimSpace(q[i+1:])
		} else {
			i := strings.Index(q, "*/")
			if i < 0 {
				return false
			}
			q = strings.TrimSpace(q[i+2:])
		}
	}
	w := strings.ToLower(q)
	for _, p := range []string{"select", "with", "pragma", "explain", "values"} {
		if strings.HasPrefix(w, p) {
			return true
		}
	}
	return false
}

// sqlValue converts a driver value for the WebView (large integers become strings).
func sqlValue(v any) any {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case int64:
		if x > 1<<53 || x < -(1<<53) {
			return strconv.FormatInt(x, 10)
		}
		return x
	case time.Time:
		return x.Format(time.RFC3339)
	}
	return v
}

// SqlQuery runs one statement. Up to maxRows rows (default 50,000, at most 200,000) are kept
// for SqlRows; Truncated says there were more. Long queries stop with SqlCancel.
func (s *Service) SqlQuery(query string, maxRows int) (SqlResult, error) {
	st := &s.sql
	if strings.TrimSpace(query) == "" {
		return SqlResult{}, errors.New("empty query")
	}
	if maxRows <= 0 {
		maxRows = sqlDefaultMaxRows
	}
	if maxRows > sqlHardMaxRows {
		maxRows = sqlHardMaxRows
	}
	st.mu.Lock()
	if st.running {
		st.mu.Unlock()
		return SqlResult{}, errors.New("a query is already running")
	}
	db, err := st.open()
	if err != nil {
		st.mu.Unlock()
		return SqlResult{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.cancel, st.running = cancel, true
	st.mu.Unlock()
	defer func() {
		cancel()
		st.mu.Lock()
		st.running, st.cancel = false, nil
		st.mu.Unlock()
	}()

	start := time.Now()
	res := SqlResult{Columns: []string{}}
	if !isRowQuery(query) {
		r, err := db.ExecContext(ctx, query)
		if err != nil {
			return res, cleanSQLErr(err, ctx)
		}
		n, _ := r.RowsAffected()
		res.Message = fmt.Sprintf("OK · %d", n)
		res.ElapsedMs = time.Since(start).Milliseconds()
		st.mu.Lock()
		st.last = nil
		st.mu.Unlock()
		return res, nil
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return res, cleanSQLErr(err, ctx)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return res, err
	}
	res.Columns = cols
	var out [][]any
	for rows.Next() {
		if len(out) >= maxRows {
			res.Truncated = true
			break
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return res, err
		}
		for i := range vals {
			vals[i] = sqlValue(vals[i])
		}
		out = append(out, vals)
	}
	if err := rows.Err(); err != nil {
		return res, cleanSQLErr(err, ctx)
	}
	res.Total = len(out)
	res.ElapsedMs = time.Since(start).Milliseconds()
	st.mu.Lock()
	st.last = out
	st.mu.Unlock()
	return res, nil
}

func cleanSQLErr(err error, ctx context.Context) error {
	if ctx.Err() != nil {
		return errors.New("cancelled")
	}
	return errors.New(strings.TrimPrefix(err.Error(), "SQL logic error: "))
}

// SqlRows returns a page of the last result.
func (s *Service) SqlRows(offset, count int) [][]any {
	s.sql.mu.Lock()
	defer s.sql.mu.Unlock()
	n := len(s.sql.last)
	if offset < 0 || offset >= n || count <= 0 {
		return [][]any{}
	}
	end := min(offset+count, n)
	return s.sql.last[offset:end]
}

func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []byte:
		return string(x)
	}
	return fmt.Sprint(v)
}

// SqlExport runs the query again without a row limit and writes the full result to path
// (.csv or .xlsx). Returns the number of rows written.
func (s *Service) SqlExport(query, path string) (int, error) {
	st := &s.sql
	st.mu.Lock()
	if st.running {
		st.mu.Unlock()
		return 0, errors.New("a query is already running")
	}
	db, err := st.open()
	if err != nil {
		st.mu.Unlock()
		return 0, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.cancel, st.running = cancel, true
	st.mu.Unlock()
	defer func() {
		cancel()
		st.mu.Lock()
		st.running, st.cancel = false, nil
		st.mu.Unlock()
	}()
	if !isRowQuery(query) {
		return 0, errors.New("only queries that return rows can be exported")
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return 0, cleanSQLErr(err, ctx)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	f, err := createReplace(path)
	if err != nil {
		return 0, err
	}
	defer f.Abort()
	n := 0
	isXlsx := extOf(path) == "xlsx"
	var cw *csv.Writer
	var bw *bufio.Writer
	var xf *excelize.File
	var sw *excelize.StreamWriter
	if isXlsx {
		xf = excelize.NewFile()
		defer xf.Close()
		sw, err = xf.NewStreamWriter(xf.GetSheetName(0))
		if err != nil {
			return 0, err
		}
		hdr := make([]any, len(cols))
		for i, c := range cols {
			hdr[i] = c
		}
		_ = sw.SetRow("A1", hdr)
	} else {
		bw = bufio.NewWriter(f)
		bw.WriteString("\xEF\xBB\xBF")
		cw = csv.NewWriter(bw)
		_ = cw.Write(cols)
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if n%2000 == 0 {
			if err := ctx.Err(); err != nil {
				return n, errors.New("cancelled")
			}
		}
		if err := rows.Scan(ptrs...); err != nil {
			return n, err
		}
		if isXlsx {
			if n+2 > maxExcelRows {
				return n, errors.New("too many rows for xlsx; export as CSV")
			}
			cells := make([]any, len(vals))
			for i, v := range vals {
				if b, ok := v.([]byte); ok {
					v = string(b)
				}
				cells[i] = v
			}
			if err := sw.SetRow(cellRef(0, n+1), cells); err != nil {
				return n, err
			}
		} else {
			rec := make([]string, len(vals))
			for i, v := range vals {
				rec[i] = cellText(v)
			}
			if err := cw.Write(rec); err != nil {
				return n, err
			}
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return n, cleanSQLErr(err, ctx)
	}
	if isXlsx {
		if err := sw.Flush(); err != nil {
			return n, err
		}
		if _, err := xf.WriteTo(f); err != nil {
			return n, err
		}
	} else {
		cw.Flush()
		if err := cw.Error(); err != nil {
			return n, err
		}
		if err := bw.Flush(); err != nil {
			return n, err
		}
	}
	if err := f.Commit(); err != nil {
		return n, err
	}
	return n, nil
}
