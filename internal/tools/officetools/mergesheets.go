package officetools

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/xuri/excelize/v2"
)

type mergeOptions struct {
	// Mode is "single" (all rows into one sheet) or "sheets" (one sheet per file / source sheet).
	Mode string `json:"mode"`
	// Sheets is "first" or "all": which sheets of each workbook are used.
	Sheets string `json:"sheets"`
	// SourceColumn adds a first column with the source file name (single mode).
	SourceColumn bool `json:"sourceColumn"`
	// SourceLabel is the header of that column.
	SourceLabel string `json:"sourceLabel"`
	// Header says the first row of each table is a header (repeated headers are skipped).
	Header *bool `json:"header"`
	// Numbers writes numeric-looking text as numbers (leading zeros and long digit strings stay text).
	Numbers *bool `json:"numbers"`
}

func mergeSheetsTool() jobs.Tool {
	return jobs.Tool{ID: "office.merge-sheets", Mode: jobs.Combine, Heavy: true, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		var o mergeOptions
		if err := t.Decode(&o); err != nil {
			return jobs.Result{}, err
		}
		return mergeSheets(ctx, t, o)
	}}
}

var sheetBad = strings.NewReplacer("[", "", "]", "", ":", "", "*", "", "?", "", "/", "", "\\", "")

// sheetName makes a valid, unique (case-insensitive) sheet name of at most 31 characters.
func sheetName(raw string, used map[string]bool) string {
	n := strings.Trim(strings.TrimSpace(sheetBad.Replace(raw)), "'")
	if n == "" {
		n = "Sheet"
	}
	cut := func(s string, max int) string {
		for utf8.RuneCountInString(s) > max {
			_, sz := utf8.DecodeLastRuneInString(s)
			s = s[:len(s)-sz]
		}
		return s
	}
	n = cut(n, 31)
	cand := n
	for i := 2; used[strings.ToLower(cand)]; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		cand = cut(n, 31-utf8.RuneCountInString(suffix)) + suffix
	}
	used[strings.ToLower(cand)] = true
	return cand
}

func sameRow(a, b []string) bool {
	n := max(len(a), len(b))
	for i := 0; i < n; i++ {
		var x, y string
		if i < len(a) {
			x = strings.TrimSpace(a[i])
		}
		if i < len(b) {
			y = strings.TrimSpace(b[i])
		}
		if x != y {
			return false
		}
	}
	return true
}

// mergeColumnOrder maps destination columns to source columns. Identical
// headers retain their positional meaning, including existing blank/duplicate
// names. Reordering is allowed only when every name identifies one column.
func mergeColumnOrder(header, source []string) ([]int, error) {
	if len(header) != len(source) {
		return nil, errors.New("merge_header_mismatch: column counts differ · 表头列数不一致，请统一表头后再合并")
	}
	order := make([]int, len(header))
	if sameRow(header, source) {
		for i := range order {
			order[i] = i
		}
		return order, nil
	}
	positions := make(map[string]int, len(source))
	for i, name := range source {
		name = strings.TrimSpace(name)
		if _, exists := positions[name]; name == "" || exists {
			return nil, errors.New("merge_header_ambiguous: reordered headers contain blank or duplicate names · 表头顺序不同且存在空白或重复列名，无法安全对齐")
		}
		positions[name] = i
	}
	seen := make(map[string]bool, len(header))
	for i, name := range header {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			return nil, errors.New("merge_header_ambiguous: reordered headers contain blank or duplicate names · 表头顺序不同且存在空白或重复列名，无法安全对齐")
		}
		seen[name] = true
		position, exists := positions[name]
		if !exists {
			return nil, errors.New("merge_header_mismatch: column names differ · 表头列名不一致，请统一表头后再合并")
		}
		order[i] = position
	}
	return order, nil
}

type srcTable struct {
	file  string
	label string
	rows  [][]string
}

func mergeSheets(ctx context.Context, t *jobs.Task, o mergeOptions) (jobs.Result, error) {
	if len(t.Inputs) == 0 {
		return jobs.Result{}, errors.New("no files")
	}
	if o.Mode == "" {
		o.Mode = "single"
	}
	if o.Sheets == "" {
		o.Sheets = "first"
	}
	header := o.Header == nil || *o.Header
	numbers := o.Numbers == nil || *o.Numbers

	var tables []srcTable
	for i, in := range t.Inputs {
		if err := ctx.Err(); err != nil {
			return jobs.Result{}, err
		}
		tabs, err := loadTables(ctx, in, o.Sheets)
		if err != nil {
			return jobs.Result{}, fmt.Errorf("%s: %w", filepath.Base(in), err)
		}
		multi := len(tabs) > 1
		for _, tb := range tabs {
			label := stemOf(in)
			if multi {
				label += "-" + tb.Name
			}
			tables = append(tables, srcTable{file: filepath.Base(in), label: label, rows: tb.Rows})
		}
		if t.Progress != nil {
			t.Progress(0.4 * float64(i+1) / float64(len(t.Inputs)))
		}
	}

	out := excelize.NewFile()
	defer out.Close()
	defaultSheet := out.GetSheetName(0)
	used := map[string]bool{}
	totalRows := 0

	write := func(sheet string, rows [][]any, first bool) error {
		if first {
			if err := out.SetSheetName(defaultSheet, sheet); err != nil {
				return err
			}
		} else if _, err := out.NewSheet(sheet); err != nil {
			return err
		}
		sw, err := out.NewStreamWriter(sheet)
		if err != nil {
			return err
		}
		for i, r := range rows {
			if i%2000 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			if err := sw.SetRow(cellRef(0, i), r); err != nil {
				return err
			}
		}
		return sw.Flush()
	}
	conv := func(r []string, src string, srcCol bool) []any {
		row := make([]any, 0, len(r)+1)
		if srcCol {
			row = append(row, src)
		}
		for _, c := range r {
			row = append(row, excelValue(c, numbers))
		}
		return row
	}

	if o.Mode == "sheets" {
		for i, tb := range tables {
			rows := make([][]any, len(tb.rows))
			for j, r := range tb.rows {
				rows[j] = conv(r, "", false)
			}
			if len(rows) > maxExcelRows {
				return jobs.Result{}, fmt.Errorf("%s: too many rows for xlsx", tb.label)
			}
			totalRows += len(rows)
			if err := write(sheetName(tb.label, used), rows, i == 0); err != nil {
				return jobs.Result{}, err
			}
			if t.Progress != nil {
				t.Progress(0.4 + 0.5*float64(i+1)/float64(len(tables)))
			}
		}
	} else {
		var rows [][]any
		var head []string
		haveHead := false
		for _, tb := range tables {
			data := tb.rows
			if len(data) == 0 {
				continue
			}
			var order []int
			if header {
				if !haveHead {
					head = data[0]
					haveHead = true
					label := ""
					if o.SourceColumn {
						label = o.SourceLabel
						if label == "" {
							label = "Source"
						}
					}
					rows = append(rows, conv(head, label, o.SourceColumn))
				}
				var err error
				order, err = mergeColumnOrder(head, data[0])
				if err != nil {
					return jobs.Result{}, fmt.Errorf("%s: %w", tb.label, err)
				}
				data = data[1:]
			}
			for index, r := range data {
				if header {
					if len(r) > len(order) {
						return jobs.Result{}, fmt.Errorf("%s: merge_row_width: row %d exceeds its header width · 数据行列数超过表头，无法安全合并", tb.label, index+2)
					}
					aligned := make([]string, len(order))
					for target, source := range order {
						if source < len(r) {
							aligned[target] = r[source]
						}
					}
					r = aligned
				}
				rows = append(rows, conv(r, tb.file, o.SourceColumn))
			}
			if len(rows) > maxExcelRows {
				return jobs.Result{}, errors.New("too many rows for one xlsx sheet (1,048,576); use one sheet per file")
			}
		}
		totalRows = len(rows)
		if err := write(sheetName("Merged", used), rows, true); err != nil {
			return jobs.Result{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return jobs.Result{}, err
	}
	return saveWorkbook(out, t.Out, t.Inputs[0], "merged.xlsx", fmt.Sprintf("%d rows", totalRows))
}

func saveWorkbook(out *excelize.File, pol outpath.Policy, input, name, note string) (jobs.Result, error) {
	path := pol.Named(input, name)
	f, err := outpath.Create(path)
	if err != nil {
		return jobs.Result{}, err
	}
	if _, err := out.WriteTo(f); err != nil {
		f.Abort()
		return jobs.Result{}, err
	}
	if err := f.Commit(); err != nil {
		return jobs.Result{}, err
	}
	return jobs.Result{Outputs: []string{f.Path()}, Note: note}, nil
}
