package officetools

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"path/filepath"
	"strings"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/xuri/excelize/v2"
)

type convertOptions struct {
	// To is csv, tsv, xlsx, json, jsonl, md, html or sql.
	To string `json:"to"`
	// Sheet for workbook inputs: "first", "all" or a sheet name.
	Sheet string `json:"sheet"`
	// Infer writes numbers / booleans as JSON numbers / booleans (and SQL numbers). Off: everything is a string.
	Infer bool `json:"infer"`
	// Header says the first row holds column names. Off: columns are named col1, col2…
	Header *bool `json:"header"`
	// TableName for SQL output ("" = the file name).
	TableName string `json:"tableName"`
	// BOM writes a UTF-8 byte order mark for csv / tsv so Excel opens Chinese text correctly.
	BOM bool `json:"bom"`
}

var convertExt = map[string]string{"csv": ".csv", "tsv": ".tsv", "xlsx": ".xlsx", "json": ".json", "jsonl": ".jsonl", "md": ".md", "html": ".html", "sql": ".sql"}

func convertTool() jobs.Tool {
	return jobs.Tool{ID: "data.convert", Mode: jobs.Each, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		var o convertOptions
		if err := t.Decode(&o); err != nil {
			return jobs.Result{}, err
		}
		return convertFile(ctx, t, o)
	}}
}

func convertFile(ctx context.Context, t *jobs.Task, o convertOptions) (jobs.Result, error) {
	ext, ok := convertExt[o.To]
	if !ok {
		return jobs.Result{}, fmt.Errorf("unknown target format %q", o.To)
	}
	tables, err := loadForConvert(ctx, t.Input, o.Sheet)
	if err != nil {
		return jobs.Result{}, err
	}
	if len(tables) == 0 {
		return jobs.Result{}, errors.New("no data")
	}
	header := o.Header == nil || *o.Header
	in := stemOf(t.Input)

	if o.To == "xlsx" {
		f := excelize.NewFile()
		defer f.Close()
		def := f.GetSheetName(0)
		used := map[string]bool{}
		for i, tb := range tables {
			name := sheetName(tb.Name, used)
			if i == 0 {
				_ = f.SetSheetName(def, name)
			} else if _, err := f.NewSheet(name); err != nil {
				return jobs.Result{}, err
			}
			if len(tb.Rows) > maxExcelRows {
				return jobs.Result{}, errors.New("too many rows for xlsx")
			}
			sw, err := f.NewStreamWriter(name)
			if err != nil {
				return jobs.Result{}, err
			}
			for r, row := range tb.Rows {
				if r%5000 == 0 {
					if err := ctx.Err(); err != nil {
						return jobs.Result{}, err
					}
				}
				cells := make([]any, len(row))
				for c, v := range row {
					cells[c] = excelValue(v, o.Infer)
				}
				if err := sw.SetRow(cellRef(0, r), cells); err != nil {
					return jobs.Result{}, err
				}
			}
			if err := sw.Flush(); err != nil {
				return jobs.Result{}, err
			}
		}
		r, err := saveWorkbook(f, t.Out, t.Input, in+".xlsx", fmt.Sprintf("%d sheets", len(tables)))
		return r, err
	}

	var outputs []string
	totalRows := 0
	for i, tb := range tables {
		suffix := ""
		if len(tables) > 1 {
			suffix = "-" + sanitizeFileName(tb.Name)
		}
		path := t.Out.Named(t.Input, in+suffix+ext)
		f, err := outpath.Create(path)
		if err != nil {
			return jobs.Result{}, err
		}
		w := bufio.NewWriterSize(f, 1<<16)
		table := o.TableName
		if table == "" {
			table = in
			if len(tables) > 1 {
				table += "_" + tb.Name
			}
		}
		werr := writeTable(ctx, w, o, tb.Rows, header, table)
		if werr == nil {
			werr = w.Flush()
		}
		if werr != nil {
			f.Abort()
			return jobs.Result{}, werr
		}
		if err := f.Commit(); err != nil {
			return jobs.Result{}, err
		}
		outputs = append(outputs, f.Path())
		totalRows += len(tb.Rows)
		if t.Progress != nil {
			t.Progress(float64(i+1) / float64(len(tables)))
		}
	}
	note := fmt.Sprintf("%d rows", totalRows)
	if len(outputs) > 1 {
		note = fmt.Sprintf("%d files · %s", len(outputs), note)
	}
	return jobs.Result{Outputs: outputs, Note: note}, nil
}

func sanitizeFileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 32 {
			return '_'
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if s == "" {
		return "sheet"
	}
	return s
}

// loadForConvert reads the tables to convert: sheet is "first", "all" or a sheet name.
func loadForConvert(ctx context.Context, path, sheet string) ([]Table, error) {
	switch extOf(path) {
	case "xlsx", "xlsm", "xltx", "xltm":
		f, err := openXlsx(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		list := f.GetSheetList()
		if len(list) == 0 {
			return nil, errors.New("convert_no_sheets: workbook has no worksheets · 工作簿没有可读取的工作表")
		}
		switch sheet {
		case "", "first":
			list = list[:1]
		case "all":
		default:
			found := false
			for _, s := range list {
				if s == sheet {
					list, found = []string{s}, true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("convert_sheet_missing: worksheet %q does not exist in %s · 指定工作表不存在，请重新选择", sheet, filepath.Base(path))
			}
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
	}
	return loadTables(ctx, path, "first")
}

// ConvertSheets returns the sheet names of a workbook (empty for other files).
func (s *Service) ConvertSheets(path string) ([]string, error) {
	switch extOf(path) {
	case "xlsx", "xlsm", "xltx", "xltm":
		f, err := openXlsx(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return f.GetSheetList(), nil
	}
	return []string{}, nil
}

func headerAndData(rows [][]string, header bool) ([]string, [][]string) {
	n := widest(rows)
	if len(rows) == 0 {
		return nil, nil
	}
	if header {
		h := padRow(rows[0], n)
		// Reserve explicit names before allocating suffixes, so a generated name
		// cannot steal an existing column such as "a_2" or "col1".
		reserved := make(map[string]bool, n)
		for _, name := range h {
			if name = strings.TrimSpace(name); name != "" {
				reserved[name] = true
			}
		}
		used := make(map[string]bool, n)
		next := make(map[string]int)
		out := make([]string, n)
		for i, raw := range h {
			base := strings.TrimSpace(raw)
			empty := base == ""
			if empty {
				base = fmt.Sprintf("col%d", i+1)
			}
			candidate := base
			if used[candidate] || (empty && reserved[candidate]) {
				suffix := max(2, next[base])
				for {
					candidate = fmt.Sprintf("%s_%d", base, suffix)
					suffix++
					if !used[candidate] && !reserved[candidate] {
						break
					}
				}
				next[base] = suffix
			}
			used[candidate] = true
			out[i] = candidate
		}
		return out, rows[1:]
	}
	h := make([]string, n)
	for i := range h {
		h[i] = fmt.Sprintf("col%d", i+1)
	}
	return h, rows
}

func jsonValue(v string, infer bool) any {
	if infer {
		switch inferKind(v) {
		case "int", "float":
			return json.Number(v)
		case "bool":
			return v == "true"
		}
		if v == "" {
			return nil
		}
	}
	return v
}

func writeTable(ctx context.Context, w *bufio.Writer, o convertOptions, rows [][]string, header bool, table string) error {
	switch o.To {
	case "csv", "tsv":
		if o.BOM {
			w.WriteString("\xEF\xBB\xBF")
		}
		cw := csv.NewWriter(w)
		if o.To == "tsv" {
			cw.Comma = '\t'
		}
		for i, r := range rows {
			if i%5000 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			if err := cw.Write(r); err != nil {
				return err
			}
		}
		cw.Flush()
		return cw.Error()
	case "json", "jsonl":
		head, data := headerAndData(rows, header)
		if o.To == "json" {
			w.WriteString("[")
		}
		for i, r := range data {
			if i%5000 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			if o.To == "json" {
				if i > 0 {
					w.WriteString(",")
				}
				w.WriteString("\n  ")
			}
			if err := writeJSONObject(w, head, r, o.Infer); err != nil {
				return err
			}
			if o.To == "jsonl" {
				w.WriteString("\n")
			}
		}
		if o.To == "json" {
			if len(data) > 0 {
				w.WriteString("\n")
			}
			w.WriteString("]\n")
		}
		return nil
	case "md":
		head, data := headerAndData(rows, header)
		if len(head) == 0 {
			return nil
		}
		esc := func(s string) string {
			s = strings.ReplaceAll(s, "\\", "\\\\")
			s = strings.ReplaceAll(s, "|", "\\|")
			s = strings.ReplaceAll(s, "\r\n", "<br>")
			s = strings.ReplaceAll(s, "\n", "<br>")
			return s
		}
		line := func(cells []string) {
			w.WriteString("|")
			for i := range head {
				c := ""
				if i < len(cells) {
					c = cells[i]
				}
				w.WriteString(" " + esc(c) + " |")
			}
			w.WriteString("\n")
		}
		line(head)
		w.WriteString("|" + strings.Repeat(" --- |", len(head)) + "\n")
		for i, r := range data {
			if i%5000 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			line(r)
		}
		return nil
	case "html":
		head, data := headerAndData(rows, header)
		w.WriteString("<table>\n")
		if header && len(head) > 0 {
			w.WriteString("  <thead>\n    <tr>")
			for _, h := range head {
				w.WriteString("<th>" + html.EscapeString(h) + "</th>")
			}
			w.WriteString("</tr>\n  </thead>\n")
		}
		w.WriteString("  <tbody>\n")
		for i, r := range data {
			if i%5000 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			w.WriteString("    <tr>")
			for j := range head {
				c := ""
				if j < len(r) {
					c = r[j]
				}
				w.WriteString("<td>" + strings.ReplaceAll(html.EscapeString(c), "\n", "<br>") + "</td>")
			}
			w.WriteString("</tr>\n")
		}
		w.WriteString("  </tbody>\n</table>\n")
		return nil
	case "sql":
		head, data := headerAndData(rows, header)
		if len(head) == 0 {
			return nil
		}
		quote := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
		cols := make([]string, len(head))
		for i, h := range head {
			cols[i] = quote(h)
		}
		prefix := "INSERT INTO " + quote(table) + " (" + strings.Join(cols, ", ") + ") VALUES ("
		for i, r := range data {
			if i%5000 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			w.WriteString(prefix)
			for j := range head {
				if j > 0 {
					w.WriteString(", ")
				}
				c := ""
				if j < len(r) {
					c = r[j]
				}
				switch {
				case o.Infer && c == "":
					w.WriteString("NULL")
				case o.Infer && (inferKind(c) == "int" || inferKind(c) == "float"):
					w.WriteString(c)
				default:
					w.WriteString("'" + strings.ReplaceAll(c, "'", "''") + "'")
				}
			}
			w.WriteString(");\n")
		}
		return nil
	}
	return fmt.Errorf("unknown target format %q", o.To)
}

// writeJSONObject writes {"a":..,"b":..} keeping the column order.
func writeJSONObject(w io.Writer, head, row []string, infer bool) error {
	var sb strings.Builder
	sb.WriteString("{")
	for i, h := range head {
		if i > 0 {
			sb.WriteString(", ")
		}
		kb, _ := json.Marshal(h)
		sb.Write(kb)
		sb.WriteString(": ")
		v := ""
		if i < len(row) {
			v = row[i]
		}
		vb, err := marshalNoEscape(jsonValue(v, infer))
		if err != nil {
			return err
		}
		sb.Write(vb)
	}
	sb.WriteString("}")
	_, err := io.WriteString(w, sb.String())
	return err
}

func marshalNoEscape(v any) ([]byte, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(strings.TrimRight(b.String(), "\n")), nil
}
