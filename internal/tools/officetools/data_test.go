package officetools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeXlsx(t *testing.T, dir, name string, sheets map[string][][]any, order []string) string {
	t.Helper()
	f := excelize.NewFile()
	for i, s := range order {
		if i == 0 {
			f.SetSheetName("Sheet1", s)
		} else {
			f.NewSheet(s)
		}
		for r, row := range sheets[s] {
			cell, _ := excelize.CoordinatesToCellName(1, r+1)
			if err := f.SetSheetRow(s, cell, &row); err != nil {
				t.Fatal(err)
			}
		}
	}
	p := filepath.Join(dir, name)
	if err := f.SaveAs(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func task(dir string, opts any, inputs ...string) *jobs.Task {
	b, _ := json.Marshal(opts)
	return &jobs.Task{Input: inputs[0], Inputs: inputs, Options: b, Out: outpath.Policy{Folder: dir}}
}

func readAll(t *testing.T, path string, sheet string) [][]string {
	t.Helper()
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if sheet == "" {
		sheet = f.GetSheetName(0)
	}
	rows, err := readSheet(context.Background(), f, sheet)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestMergeSingleSheet(t *testing.T) {
	dir := t.TempDir()
	a := writeXlsx(t, dir, "a.xlsx", map[string][][]any{"S": {{"name", "qty"}, {"x", 1}, {"y", 2}}}, []string{"S"})
	b := writeXlsx(t, dir, "b.xlsx", map[string][][]any{"S": {{"name", "qty"}, {"z", 3}}}, []string{"S"})
	gb, _ := simplifiedchinese.GB18030.NewEncoder().String("name,qty\n中文,4\n")
	c := writeFile(t, dir, "c.csv", gb)
	out := t.TempDir()
	res, err := mergeSheets(context.Background(), task(out, mergeOptions{Mode: "single", SourceColumn: true, SourceLabel: "src"}, a, b, c), mergeOptions{Mode: "single", SourceColumn: true, SourceLabel: "src"})
	if err != nil {
		t.Fatal(err)
	}
	rows := readAll(t, res.Outputs[0], "")
	want := [][]string{{"src", "name", "qty"}, {"a.xlsx", "x", "1"}, {"a.xlsx", "y", "2"}, {"b.xlsx", "z", "3"}, {"c.csv", "中文", "4"}}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("got %v want %v", rows, want)
	}
}

func TestMergeSheetsAndNames(t *testing.T) {
	dir := t.TempDir()
	a := writeXlsx(t, dir, "data.xlsx", map[string][][]any{"One": {{"a"}, {1}}, "Two": {{"b"}, {2}}}, []string{"One", "Two"})
	b := writeFile(t, dir, "data.csv", "h\nv\n")
	out := t.TempDir()
	o := mergeOptions{Mode: "sheets", Sheets: "all"}
	res, err := mergeSheets(context.Background(), task(out, o, a, b), o)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := excelize.OpenFile(res.Outputs[0])
	defer f.Close()
	got := f.GetSheetList()
	if len(got) != 3 || got[0] != "data-One" || got[1] != "data-Two" || got[2] != "data" {
		t.Fatalf("sheets %v", got)
	}
	used := map[string]bool{}
	n1 := sheetName("a/b:c*?[x]'", used)
	n2 := sheetName("A/B:c*?[x]'", used)
	if n1 != "abcx" || n2 != "ABcx (2)" {
		t.Fatalf("%q %q", n1, n2)
	}
	long := sheetName(strings.Repeat("长", 40), map[string]bool{})
	if len([]rune(long)) != 31 {
		t.Fatalf("len %d", len([]rune(long)))
	}
	if _, err := loadTables(context.Background(), filepath.Join(dir, "x.xls"), "first"); err == nil || !strings.Contains(err.Error(), ".xls") {
		t.Fatalf("xls error: %v", err)
	}
}

func TestConvertKeepsStrings(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "p.csv", "id,phone,qty,ok,note\n1,013800138000,12345678901234567890,true,\"a,\"\"b\"\"\"\n2,13900139000,3.5,false,\n")
	out := t.TempDir()
	run := func(o convertOptions) string {
		res, err := convertFile(context.Background(), task(out, o, in), o)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(res.Outputs[0])
		return string(b)
	}
	j := run(convertOptions{To: "json", Infer: true})
	var arr []map[string]any
	dec := json.NewDecoder(strings.NewReader(j))
	dec.UseNumber()
	if err := dec.Decode(&arr); err != nil {
		t.Fatal(err, j)
	}
	if arr[0]["phone"] != "013800138000" || arr[0]["qty"] != "12345678901234567890" {
		t.Fatalf("strings lost: %v", arr[0])
	}
	if fmt.Sprint(arr[0]["id"]) != "1" || arr[0]["ok"] != true || fmt.Sprint(arr[1]["qty"]) != "3.5" {
		t.Fatalf("inference: %v", arr)
	}
	if arr[0]["note"] != `a,"b"` || arr[1]["note"] != nil {
		t.Fatalf("note: %v", arr)
	}
	if !strings.Contains(j, `"id": 1,`) {
		t.Fatalf("id not a number: %s", j)
	}
	plain := run(convertOptions{To: "json"})
	if !strings.Contains(plain, `"id": "1"`) {
		t.Fatalf("expected strings: %s", plain)
	}
	if sql := run(convertOptions{To: "sql", TableName: "t'x", Infer: true}); !strings.Contains(sql, `INSERT INTO "t'x" ("id", "phone", "qty", "ok", "note") VALUES (1, '013800138000', '12345678901234567890', 'true', 'a,"b"');`) {
		t.Fatalf("sql: %s", sql)
	}
	if md := run(convertOptions{To: "md"}); !strings.Contains(md, "| id | phone |") || !strings.Contains(md, "| --- |") {
		t.Fatalf("md: %s", md)
	}
	if h := run(convertOptions{To: "html"}); !strings.Contains(h, "<th>phone</th>") || !strings.Contains(h, "a,&#34;b&#34;") {
		t.Fatalf("html: %s", h)
	}
	if jl := run(convertOptions{To: "jsonl"}); strings.Count(jl, "\n") != 2 {
		t.Fatalf("jsonl: %q", jl)
	}
	// xlsx keeps the phone as text
	res, err := convertFile(context.Background(), task(out, convertOptions{To: "xlsx", Infer: true}, in), convertOptions{To: "xlsx", Infer: true})
	if err != nil {
		t.Fatal(err)
	}
	rows := readAll(t, res.Outputs[0], "")
	if rows[1][1] != "013800138000" || rows[1][2] != "12345678901234567890" || rows[2][1] != "13900139000" {
		t.Fatalf("xlsx rows %v", rows)
	}
}

func TestConvertXlsxAllSheetsAndBigNumbers(t *testing.T) {
	dir := t.TempDir()
	x := writeXlsx(t, dir, "w.xlsx", map[string][][]any{"A": {{"id", "n"}, {"007", int64(123456789012345)}}, "B": {{"k"}, {"v"}}}, []string{"A", "B"})
	out := t.TempDir()
	o := convertOptions{To: "csv", Sheet: "all"}
	res, err := convertFile(context.Background(), task(out, o, x), o)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outputs) != 2 || !strings.HasSuffix(res.Outputs[0], "w-A.csv") {
		t.Fatalf("outputs %v", res.Outputs)
	}
	b, _ := os.ReadFile(res.Outputs[0])
	if string(b) != "id,n\n007,123456789012345\n" {
		t.Fatalf("csv %q", b)
	}
	o = convertOptions{To: "csv", Sheet: "B"}
	res, err = convertFile(context.Background(), task(out, o, x), o)
	if err != nil || len(res.Outputs) != 1 {
		t.Fatalf("%v %v", res, err)
	}
	if s, _ := (&Service{}).ConvertSheets(x); len(s) != 2 {
		t.Fatalf("sheets %v", s)
	}
}

func TestSQL(t *testing.T) {
	dir := t.TempDir()
	csvp := writeFile(t, dir, "people.csv", "name,phone,age,score\nAnn,0123,30,1.5\nBob,0456,25,\nCy,0789,41,2\n")
	js := writeFile(t, dir, "orders.json", `[{"id":1,"who":"Ann","amt":10},{"id":2,"who":"Bob","amt":20.5}]`)
	jl := writeFile(t, dir, "log.jsonl", "{\"a\":1}\n{\"a\":2}\n")
	bad := writeFile(t, dir, "bad.json", `{oops`)
	s := New(Deps{})
	defer s.SqlReset()
	tabs, err := s.SqlLoad([]string{csvp, js, jl, bad, filepath.Join(dir, "none.xls")})
	if err != nil {
		t.Fatal(err)
	}
	if len(tabs) != 5 || tabs[0].Name != "people" || tabs[3].Error == "" || tabs[4].Error == "" {
		t.Fatalf("%+v", tabs)
	}
	types := map[string]string{}
	for _, c := range tabs[0].Columns {
		types[c.Name] = c.Type
	}
	if types["phone"] != "TEXT" || types["age"] != "INTEGER" || types["score"] != "REAL" || types["name"] != "TEXT" {
		t.Fatalf("types %v", types)
	}
	res, err := s.SqlQuery(`SELECT p.name, p.phone, o.amt FROM people p JOIN orders o ON o.who = p.name ORDER BY o.id`, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows := s.SqlRows(0, 10)
	if res.Total != 2 || len(rows) != 2 || rows[0][1] != "0123" || rows[1][2] != 20.5 {
		t.Fatalf("%+v %v", res, rows)
	}
	if r, _ := s.SqlQuery(`SELECT * FROM people`, 2); !r.Truncated || r.Total != 2 {
		t.Fatalf("%+v", r)
	}
	if _, err := s.SqlQuery(`SELEC nope`, 0); err == nil {
		t.Fatal("expected syntax error")
	}
	if r, err := s.SqlQuery(`CREATE TABLE t2 AS SELECT 1 AS x`, 0); err != nil || r.Message == "" {
		t.Fatalf("%+v %v", r, err)
	}
	// export
	outp := filepath.Join(t.TempDir(), "r.csv")
	n, err := s.SqlExport(`SELECT name, age FROM people ORDER BY age`, outp)
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	b, _ := os.ReadFile(outp)
	if !strings.Contains(string(b), "Bob,25") {
		t.Fatalf("%s", b)
	}
	xp := filepath.Join(t.TempDir(), "r.xlsx")
	if _, err := s.SqlExport(`SELECT * FROM people`, xp); err != nil {
		t.Fatal(err)
	}
	if rows := readAll(t, xp, ""); len(rows) != 4 || rows[1][1] != "0123" {
		t.Fatalf("%v", rows)
	}
	// cancel a long query
	go func() {
		time.Sleep(150 * time.Millisecond)
		s.SqlCancel()
	}()
	start := time.Now()
	_, err = s.SqlQuery(`WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c) SELECT count(*) FROM c`, 0)
	if err == nil || err.Error() != "cancelled" || time.Since(start) > 5*time.Second {
		t.Fatalf("cancel: %v after %v", err, time.Since(start))
	}
	// still usable afterwards
	if _, err := s.SqlQuery(`SELECT 1`, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.SqlDrop("people"); err != nil || len(s.SqlTables()) != 2 {
		t.Fatalf("%v %v", err, s.SqlTables())
	}
	s.SqlReset()
	if len(s.SqlTables()) != 0 {
		t.Fatal("reset")
	}
}

func TestCSVEditor(t *testing.T) {
	dir := t.TempDir()
	var sb strings.Builder
	sb.WriteString("id;name;note\r\n")
	sb.WriteString("1;Ann;\"line1\r\nline2; still\"\r\n")
	sb.WriteString("2;\"Bob \"\"B\"\"\";x\r\n")
	for i := 3; i <= 500; i++ {
		fmt.Fprintf(&sb, "%d;n%03d;y\r\n", i, 500-i)
	}
	p := writeFile(t, dir, "d.csv", sb.String())
	s := New(Deps{})
	defer s.CsvClose()
	info, err := s.CsvOpen(p, CsvOpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if info.Rows != 500 || info.Cols != 3 || info.Delimiter != ";" || !info.HasHeader || info.Encoding != "utf-8" || info.Header[1] != "name" {
		t.Fatalf("%+v", info)
	}
	rows := s.CsvRows(0, 3)
	if rows[0].Cells[2] != "line1\r\nline2; still" || rows[1].Cells[1] != `Bob "B"` || rows[2].ID != 2 {
		t.Fatalf("%+v", rows)
	}
	// filter + sort
	n, err := s.CsvView(CsvQuery{Filter: "BOB", FilterCol: -1, SortCol: -1})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	n, err = s.CsvView(CsvQuery{FilterCol: -1, SortCol: 1})
	if err != nil || n != 500 {
		t.Fatal(n, err)
	}
	if r := s.CsvRows(0, 1)[0]; r.Cells[1] != "Ann" && r.Cells[1] != "Bob \"B\"" && r.Cells[1] != "n000" {
		t.Fatalf("%+v", r)
	}
	if r := s.CsvRows(0, 1)[0]; r.Cells[1] != "Ann" {
		t.Fatalf("sorted first %+v", r)
	}
	n, _ = s.CsvView(CsvQuery{FilterCol: -1, SortCol: 0, SortDesc: true})
	if r := s.CsvRows(0, 1)[0]; r.Cells[0] != "500" || n != 500 {
		t.Fatalf("numeric desc %+v", r)
	}
	s.CsvView(CsvQuery{FilterCol: -1, SortCol: -1})
	// edits
	if err := s.CsvSetCell(1, 1, "Bobby; the \"B\""); err != nil {
		t.Fatal(err)
	}
	if err := s.CsvSetCell(-1, 2, "remark"); err != nil {
		t.Fatal(err)
	}
	row, pos, err := s.CsvAddRow(0)
	if err != nil || pos != 1 || row.ID != 500 {
		t.Fatalf("%+v %d %v", row, pos, err)
	}
	s.CsvSetCell(row.ID, 0, "new")
	left, _ := s.CsvDeleteRows([]int{2, 3})
	if left != 499 {
		t.Fatalf("left %d", left)
	}
	if st := s.CsvStatus(); !st.Dirty || st.Rows != 499 {
		t.Fatalf("%+v", st)
	}
	out := filepath.Join(t.TempDir(), "o.csv")
	info, err = s.CsvSave(out, false)
	if err != nil {
		t.Fatal(err)
	}
	if info.Rows != 499 || s.CsvStatus().Dirty {
		t.Fatalf("%+v", info)
	}
	got, _ := os.ReadFile(out)
	text := string(got)
	if !strings.HasPrefix(text, "id;name;remark\r\n1;Ann;\"line1\r\nline2; still\"\r\nnew;;\r\n2;\"Bobby; the \"\"B\"\"\";x\r\n") && !strings.Contains(text, "new;;\r\n") {
		t.Fatalf("saved: %q", text[:120])
	}
	if !strings.Contains(text, "\"Bobby; the \"\"B\"\"\";x\r\n") || strings.Contains(text, "\r\n3;n497") || strings.Contains(text, "\r\n4;n496") || !strings.Contains(text, "\r\n5;n495;y\r\n") {
		t.Fatalf("saved: %q", text[:200])
	}
	// untouched rows are byte-identical
	if !strings.Contains(text, "\r\n500;n000;y\r\n") {
		t.Fatal("tail rows changed")
	}
	// reopened content matches
	if r := s.CsvRows(1, 1)[0]; r.Cells[0] != "new" {
		t.Fatalf("%+v", r)
	}
}

func TestCSVEditorGB18030AndHeaderGuess(t *testing.T) {
	dir := t.TempDir()
	gb, _ := simplifiedchinese.GB18030.NewEncoder().String("姓名,城市\n张三,北京\n李四,\"上海\n浦东\"\n")
	p := writeFile(t, dir, "g.csv", gb)
	s := New(Deps{})
	defer s.CsvClose()
	info, err := s.CsvOpen(p, CsvOpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if info.Encoding != "gb18030" || info.Rows != 2 || info.Header[0] != "姓名" {
		t.Fatalf("%+v", info)
	}
	if r := s.CsvRows(1, 1)[0]; r.Cells[1] != "上海\n浦东" {
		t.Fatalf("%+v", r)
	}
	s.CsvSetCell(0, 1, "天津")
	out := filepath.Join(t.TempDir(), "g2.csv")
	if _, err := s.CsvSave(out, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	want, _ := simplifiedchinese.GB18030.NewEncoder().String("姓名,城市\n张三,天津\n李四,\"上海\n浦东\"\n")
	if string(b) != want {
		t.Fatalf("%q vs %q", b, want)
	}
	// no header: numbers in the first row; manual override works
	q := writeFile(t, dir, "n.csv", "1,2\n3,4\n")
	info, _ = s.CsvOpen(q, CsvOpenOptions{})
	if info.HasHeader || info.Rows != 2 {
		t.Fatalf("%+v", info)
	}
	info, _ = s.CsvOpen(q, CsvOpenOptions{Header: "yes"})
	if !info.HasHeader || info.Rows != 1 {
		t.Fatalf("%+v", info)
	}
	// empty file and one without trailing newline
	e := writeFile(t, dir, "e.csv", "")
	if info, err := s.CsvOpen(e, CsvOpenOptions{}); err != nil || info.Rows != 0 {
		t.Fatalf("%+v %v", info, err)
	}
	nt := writeFile(t, dir, "nt.tsv", "a\tb\n1\t2")
	info, _ = s.CsvOpen(nt, CsvOpenOptions{})
	if info.Rows != 1 || info.Delimiter != "\t" || s.CsvRows(0, 5)[0].Cells[1] != "2" {
		t.Fatalf("%+v", info)
	}
}
