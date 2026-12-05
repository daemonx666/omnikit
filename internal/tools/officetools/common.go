package officetools

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// Table is one grid of text cells (a CSV file, a sheet, a JSON array).
type Table struct {
	Name string
	Rows [][]string
}

// maxExcelRows is the xlsx row limit.
const maxExcelRows = 1048576

// errXLS explains the unsupported legacy format (shown to the user as is).
var errXLS = errors.New(".xls is not supported, save it as .xlsx first · 不支持 .xls，请先另存为 .xlsx")

func extOf(p string) string { return strings.ToLower(strings.TrimPrefix(filepath.Ext(p), ".")) }

func stemOf(p string) string {
	b := filepath.Base(p)
	return strings.TrimSuffix(b, filepath.Ext(b))
}

// decodeText turns file bytes into a UTF-8 string: UTF-8 (with or without BOM) or GB18030 as the fallback.
func decodeText(b []byte) string {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(b) {
		return string(b)
	}
	if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
		return string(out)
	}
	return strings.ToValidUTF8(string(b), "�")
}

// guessDelimiter picks , ; tab or | from the first lines of text.
func guessDelimiter(text string) rune {
	lines := strings.SplitN(text, "\n", 12)
	if len(lines) > 10 {
		lines = lines[:10]
	}
	best, bestScore := ',', -1
	for _, d := range []rune{',', '\t', ';', '|'} {
		minC, total := -1, 0
		for _, l := range lines {
			if strings.TrimSpace(l) == "" {
				continue
			}
			c := countOutsideQuotes(l, d)
			total += c
			if minC < 0 || c < minC {
				minC = c
			}
		}
		if minC <= 0 {
			continue
		}
		score := minC*1000 + total
		if score > bestScore {
			best, bestScore = d, score
		}
	}
	return best
}

func countOutsideQuotes(l string, d rune) int {
	in, n := false, 0
	for _, r := range l {
		switch {
		case r == '"':
			in = !in
		case r == d && !in:
			n++
		}
	}
	return n
}

// parseDelimited parses text with the given delimiter (0 = guess from the extension / content).
func parseDelimited(text string, delim rune) ([][]string, error) {
	if delim == 0 {
		delim = guessDelimiter(text)
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var rows [][]string
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		rows = append(rows, rec)
	}
	return rows, nil
}

// readCSVFile reads a CSV / TSV / TXT file.
func readCSVFile(path string) ([][]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d rune
	if extOf(path) == "tsv" {
		d = '\t'
	}
	return parseDelimited(decodeText(b), d)
}

// xlsxSheets lists sheet names that have content.
func openXlsx(path string) (*excelize.File, error) {
	if extOf(path) == "xls" {
		return nil, errXLS
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return f, nil
}

// readSheet reads one sheet as text cells (formatted the way Excel shows them).
func readSheet(ctx context.Context, f *excelize.File, sheet string) ([][]string, error) {
	rows, err := f.Rows(sheet)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]string
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cols, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		out = append(out, cols)
	}
	return out, rows.Error()
}

// readJSONTable reads a JSON array (of objects, arrays or scalars) or JSON Lines.
func readJSONTable(path string, lines bool) ([][]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := decodeText(b)
	var items []any
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	if lines {
		for dec.More() {
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, fmt.Errorf("invalid JSON line %d: %w", len(items)+1, err)
			}
			items = append(items, v)
		}
	} else {
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("invalid JSON: %w", err)
		}
		switch x := v.(type) {
		case []any:
			items = x
		case map[string]any:
			items = []any{x}
		default:
			return nil, errors.New("JSON must be an array of objects")
		}
	}
	return jsonItemsToRows(items, text, lines), nil
}

func jsonScalar(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// jsonItemsToRows builds header + rows; object keys keep their order of first appearance.
func jsonItemsToRows(items []any, raw string, lines bool) [][]string {
	var keys []string
	seen := map[string]bool{}
	hasObj := false
	for i, it := range items {
		if m, ok := it.(map[string]any); ok {
			hasObj = true
			for _, k := range orderedKeys(m, raw, lines, i) {
				if !seen[k] {
					seen[k] = true
					keys = append(keys, k)
				}
			}
		}
	}
	var rows [][]string
	if !hasObj {
		for _, it := range items {
			if a, ok := it.([]any); ok {
				r := make([]string, len(a))
				for i, v := range a {
					r[i] = jsonScalar(v)
				}
				rows = append(rows, r)
			} else {
				rows = append(rows, []string{jsonScalar(it)})
			}
		}
		return rows
	}
	rows = append(rows, keys)
	for _, it := range items {
		r := make([]string, len(keys))
		if m, ok := it.(map[string]any); ok {
			for i, k := range keys {
				r[i] = jsonScalar(m[k])
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// orderedKeys returns the keys of m. Go maps lose JSON key order, so the keys are
// sorted by their first position in the raw text when it can be found, else alphabetically.
func orderedKeys(m map[string]any, raw string, lines bool, idx int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	pos := map[string]int{}
	for _, k := range keys {
		kb, _ := json.Marshal(k)
		p := strings.Index(raw, string(kb)+":")
		if p < 0 {
			p = strings.Index(raw, string(kb))
		}
		pos[k] = p
	}
	sort.SliceStable(keys, func(i, j int) bool {
		a, b := pos[keys[i]], pos[keys[j]]
		if a == b {
			return keys[i] < keys[j]
		}
		if a < 0 {
			return false
		}
		if b < 0 {
			return true
		}
		return a < b
	})
	return keys
}

// loadTables reads every table of a data file. sheets: "first" or "all" for workbooks.
func loadTables(ctx context.Context, path string, sheets string) ([]Table, error) {
	switch extOf(path) {
	case "xlsx", "xlsm", "xltx", "xltm":
		f, err := openXlsx(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		list := f.GetSheetList()
		if sheets != "all" && len(list) > 1 {
			list = list[:1]
		}
		var out []Table
		for _, s := range list {
			rows, err := readSheet(ctx, f, s)
			if err != nil {
				return nil, err
			}
			out = append(out, Table{Name: s, Rows: rows})
		}
		return out, nil
	case "xls":
		return nil, errXLS
	case "json":
		rows, err := readJSONTable(path, false)
		return []Table{{Name: stemOf(path), Rows: rows}}, err
	case "jsonl", "ndjson":
		rows, err := readJSONTable(path, true)
		return []Table{{Name: stemOf(path), Rows: rows}}, err
	case "csv", "tsv", "txt":
		rows, err := readCSVFile(path)
		return []Table{{Name: stemOf(path), Rows: rows}}, err
	}
	return nil, fmt.Errorf("unsupported file type .%s", extOf(path))
}

// --- type inference ---

var (
	reInt   = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
	reFloat = regexp.MustCompile(`^-?(0|[1-9][0-9]*)\.[0-9]+([eE][+-]?[0-9]+)?$`)
)

// inferKind says whether a cell is safely a number: "int", "float", "bool" or "" (keep as text).
// Leading zeros, "+", thousands separators and integers that don't fit JS / Excel precision
// (more than 15 digits) stay text.
func inferKind(s string) string {
	switch s {
	case "true", "false":
		return "bool"
	}
	if reInt.MatchString(s) {
		d := strings.TrimPrefix(s, "-")
		if len(d) > 15 {
			return ""
		}
		return "int"
	}
	if reFloat.MatchString(s) {
		if len(strings.TrimPrefix(s, "-")) > 17 {
			return ""
		}
		return "float"
	}
	return ""
}

// excelValue converts a text cell into what to write into an xlsx cell.
func excelValue(s string, numbers bool) any {
	if s == "" {
		return nil
	}
	if numbers {
		switch inferKind(s) {
		case "int":
			n, _ := strconv.ParseInt(s, 10, 64)
			return n
		case "float":
			if x, err := strconv.ParseFloat(s, 64); err == nil {
				return x
			}
		}
	}
	return s
}

// cellRef returns the spreadsheet column letters for a 0-based index.
func cellRef(col, row int) string {
	n, _ := excelize.CoordinatesToCellName(col+1, row+1)
	return n
}

func widest(rows [][]string) int {
	w := 0
	for _, r := range rows {
		if len(r) > w {
			w = len(r)
		}
	}
	return w
}

func padRow(r []string, n int) []string {
	if len(r) >= n {
		return r
	}
	out := make([]string, n)
	copy(out, r)
	return out
}

// atomicFile writes to a temporary file beside path and replaces path on Commit.
// Used when the user picked the exact path in a Save dialog (replacing is intended).
type atomicFile struct {
	*os.File
	final string
	done  bool
}

func createReplace(path string) (*atomicFile, error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".omnikit-*.part")
	if err != nil {
		return nil, err
	}
	return &atomicFile{File: f, final: path}, nil
}

func (a *atomicFile) Commit() error {
	a.done = true
	if err := a.File.Close(); err != nil {
		os.Remove(a.File.Name())
		return err
	}
	if err := os.Rename(a.File.Name(), a.final); err != nil {
		os.Remove(a.File.Name())
		return err
	}
	return nil
}

func (a *atomicFile) Abort() {
	if a.done {
		return
	}
	a.done = true
	a.File.Close()
	os.Remove(a.File.Name())
}
