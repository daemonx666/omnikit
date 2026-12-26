package officetools

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestMergeAlignsReorderedUniqueHeaders(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	a := writeFile(t, dir, "baseline.csv", "id,name,amount\n001,Alice,10\n")
	b := writeFile(t, dir, "incoming.csv", " name ,amount,id\nBob,20,002\n")
	numbers := false
	o := mergeOptions{Mode: "single", SourceColumn: true, SourceLabel: "origin", Numbers: &numbers}
	res, err := mergeSheets(context.Background(), task(out, o, a, b), o)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"origin", "id", "name", "amount"},
		{"baseline.csv", "001", "Alice", "10"},
		{"incoming.csv", "002", "Bob", "20"},
	}
	if got := readAll(t, res.Outputs[0], ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMergeRejectsUnreliableColumnMappings(t *testing.T) {
	cases := []struct {
		name, first, second, code string
	}{
		{"different names", "id,name\n001,Alice\n", "id,email\n002,b@example.test\n", "merge_header_mismatch"},
		{"different widths", "id,name\n001,Alice\n", "id,name,amount\n002,Bob,20\n", "merge_header_mismatch"},
		{"reordered duplicates", "id,name,name\n001,Alice,A\n", "name,id,name\nBob,002,B\n", "merge_header_ambiguous"},
		{"reordered blanks", "id,,name\n001,x,Alice\n", "name,id,\nBob,002,y\n", "merge_header_ambiguous"},
		{"wider baseline data", "id,name\n001,Alice,extra\n", "id,name\n002,Bob\n", "merge_row_width"},
		{"wider reordered data", "id,name\n001,Alice\n", "name,id\nBob,002,extra\n", "merge_row_width"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, out := t.TempDir(), t.TempDir()
			a := writeFile(t, dir, "a.csv", tc.first)
			b := writeFile(t, dir, "b.csv", tc.second)
			o := mergeOptions{Mode: "single"}
			res, err := mergeSheets(context.Background(), task(out, o, a, b), o)
			if err == nil || !strings.Contains(err.Error(), tc.code) {
				t.Fatalf("got result=%+v err=%v, want %s", res, err, tc.code)
			}
			if len(res.Outputs) != 0 {
				t.Fatalf("failed merge published output: %v", res.Outputs)
			}
			files, err := os.ReadDir(out)
			if err != nil || len(files) != 0 {
				t.Fatalf("failed merge wrote files: %v, %v", files, err)
			}
		})
	}
}

func TestMergeKeepsIdenticalAmbiguousHeadersPositional(t *testing.T) {
	for _, header := range []string{"id,name,name", "id,,name"} {
		t.Run(header, func(t *testing.T) {
			dir, out := t.TempDir(), t.TempDir()
			a := writeFile(t, dir, "a.csv", header+"\n001,first,second\n")
			b := writeFile(t, dir, "b.csv", header+"\n002,third,fourth\n")
			o := mergeOptions{Mode: "single"}
			res, err := mergeSheets(context.Background(), task(out, o, a, b), o)
			if err != nil {
				t.Fatal(err)
			}
			rows := readAll(t, res.Outputs[0], "")
			if len(rows) != 3 || !reflect.DeepEqual(rows[2], []string{"002", "third", "fourth"}) {
				t.Fatalf("identical positional headers changed data: %v", rows)
			}
		})
	}
}

func TestMergePadsShortReorderedRowsWithoutMovingValues(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	a := writeFile(t, dir, "a.csv", "id,name,note\n001,Alice,first\n")
	b := writeFile(t, dir, "b.csv", "note,id,name\nsecond,002\n")
	o := mergeOptions{Mode: "single"}
	res, err := mergeSheets(context.Background(), task(out, o, a, b), o)
	if err != nil {
		t.Fatal(err)
	}
	rows := readAll(t, res.Outputs[0], "")
	if len(rows) != 3 || !reflect.DeepEqual(rows[2], []string{"002", "", "second"}) {
		t.Fatalf("short reordered row lost its position: %v", rows)
	}
}

func TestMergeWithoutHeaderStillUsesPositions(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	a := writeFile(t, dir, "a.csv", "001,Alice\n")
	b := writeFile(t, dir, "b.csv", "Bob,002\n")
	header := false
	o := mergeOptions{Mode: "single", Header: &header}
	res, err := mergeSheets(context.Background(), task(out, o, a, b), o)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"001", "Alice"}, {"Bob", "002"}}
	if rows := readAll(t, res.Outputs[0], ""); !reflect.DeepEqual(rows, want) {
		t.Fatalf("headerless data changed: %v", rows)
	}
}

func TestConversionAllocatesGloballyUniqueHeaders(t *testing.T) {
	cases := []struct {
		name string
		head []string
		want []string
	}{
		{"existing suffix", []string{"a", "a", "a_2"}, []string{"a", "a_3", "a_2"}},
		{"nested suffixes", []string{"a", "a", "a_2", "a_3", "a_2"}, []string{"a", "a_4", "a_2", "a_3", "a_2_2"}},
		{"blank name collision", []string{"", "col1", "col1_2"}, []string{"col1_3", "col1", "col1_2"}},
		{"trim collision", []string{" a ", "a", "a_2"}, []string{"a", "a_3", "a_2"}},
		{"ordinary names", []string{"id", "name"}, []string{"id", "name"}},
		{"ordinary duplicate", []string{"name", "name"}, []string{"name", "name_2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			head := append([]string(nil), tc.head...)
			data := make([]string, len(head))
			for i := range data {
				data[i] = "original"
			}
			rows := [][]string{head, data}
			got, body := headerAndData(rows, true)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got names %v, want %v", got, tc.want)
			}
			if !reflect.DeepEqual(rows[0], tc.head) || !reflect.DeepEqual(body, [][]string{data}) {
				t.Fatalf("name allocation mutated input: %v", rows)
			}
		})
	}
	got, body := headerAndData([][]string{{"id"}, {"001", "extra"}}, true)
	if !reflect.DeepEqual(got, []string{"id", "col2"}) || !reflect.DeepEqual(body, [][]string{{"001", "extra"}}) {
		t.Fatalf("ragged header changed values: %v %v", got, body)
	}
}

func TestConvertDuplicateHeadersRetainsEveryJSONValue(t *testing.T) {
	for _, target := range []string{"json", "jsonl"} {
		t.Run(target, func(t *testing.T) {
			dir, out := t.TempDir(), t.TempDir()
			in := writeFile(t, dir, "source.csv", "a,a,a_2\n001,002,003\n")
			o := convertOptions{To: target}
			res, err := convertFile(context.Background(), task(out, o, in), o)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(res.Outputs[0])
			if err != nil {
				t.Fatal(err)
			}
			var row map[string]string
			if target == "json" {
				var rows []map[string]string
				if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 1 {
					t.Fatalf("invalid JSON: %v, %s", err, raw)
				}
				row = rows[0]
			} else if err := json.Unmarshal(raw, &row); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"a": "001", "a_3": "002", "a_2": "003"}
			if !reflect.DeepEqual(row, want) {
				t.Fatalf("converted values were overwritten: %v", row)
			}
		})
	}
}

func TestConvertExplicitSheetDoesNotFallBack(t *testing.T) {
	dir := t.TempDir()
	in := writeXlsx(t, dir, "book.xlsx", map[string][][]any{
		"Summary": {{"id"}, {"summary-only"}},
		"Data":    {{"id"}, {"007"}},
	}, []string{"Summary", "Data"})
	for _, tc := range []struct {
		name, sheet string
		want        []string
	}{
		{"default", "", []string{"Summary"}},
		{"first", "first", []string{"Summary"}},
		{"all", "all", []string{"Summary", "Data"}},
		{"explicit", "Data", []string{"Data"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tables, err := loadForConvert(context.Background(), in, tc.sheet)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, table := range tables {
				names = append(names, table.Name)
			}
			if !reflect.DeepEqual(names, tc.want) {
				t.Fatalf("got sheets %v, want %v", names, tc.want)
			}
			if tc.sheet == "Data" && !reflect.DeepEqual(tables[0].Rows, [][]string{{"id"}, {"007"}}) {
				t.Fatalf("wrong sheet data: %v", tables[0].Rows)
			}
		})
	}
	out := t.TempDir()
	o := convertOptions{To: "csv", Sheet: "Missing"}
	res, err := convertFile(context.Background(), task(out, o, in), o)
	if err == nil || !strings.Contains(err.Error(), "convert_sheet_missing") || !strings.Contains(err.Error(), "book.xlsx") {
		t.Fatalf("missing sheet was not reported: result=%+v err=%v", res, err)
	}
	files, readErr := os.ReadDir(out)
	if readErr != nil || len(files) != 0 || len(res.Outputs) != 0 {
		t.Fatalf("missing sheet published output: files=%v result=%+v err=%v", files, res, readErr)
	}
}
