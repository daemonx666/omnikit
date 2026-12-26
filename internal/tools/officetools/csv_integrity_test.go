package officetools

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestCSVFilterFindsDecodedEscapedQuotes(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "quotes.csv", "id,note\n1,\"a\"\"b\"\n2,plain\n3,\"prefix A\"\"B suffix\"\n")
	s := New(Deps{})
	defer s.CsvClose()
	if _, err := s.CsvOpen(path, CsvOpenOptions{Header: "yes"}); err != nil {
		t.Fatal(err)
	}
	for _, column := range []int{-1, 1} {
		for _, query := range []string{"a\"b", "A\"B"} {
			count, err := s.CsvView(CsvQuery{Filter: query, FilterCol: column, SortCol: -1})
			if err != nil || count != 2 {
				t.Fatalf("column=%d query=%q count=%d err=%v", column, query, count, err)
			}
			ids, err := s.CsvRowIDs(0, 10)
			if err != nil || !reflect.DeepEqual(ids, []int{0, 2}) {
				t.Fatalf("filtered IDs=%v err=%v", ids, err)
			}
		}
	}
	if err := s.CsvSetCell(1, 1, "edited a\"b"); err != nil {
		t.Fatal(err)
	}
	if count, err := s.CsvView(CsvQuery{Filter: "a\"b", FilterCol: -1, SortCol: -1}); err != nil || count != 3 {
		t.Fatalf("edited quoted value not found: count=%d err=%v", count, err)
	}
}

func TestCSVRowIDsFollowCurrentViewAndStableIDs(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "rows.csv", "id,name\n3,Gamma\n1,Alpha\n2,Beta\n4,Betamax\n")
	s := New(Deps{})
	defer s.CsvClose()
	if _, err := s.CsvOpen(path, CsvOpenOptions{Header: "yes"}); err != nil {
		t.Fatal(err)
	}
	query := CsvQuery{Filter: "beta", FilterCol: -1, SortCol: 0, SortDesc: true}
	if _, err := s.CsvView(query); err != nil {
		t.Fatal(err)
	}
	ids, err := s.CsvRowIDs(0, 100)
	if err != nil || !reflect.DeepEqual(ids, []int{3, 2}) {
		t.Fatalf("view IDs=%v err=%v", ids, err)
	}
	ids[0] = 999
	if tail, err := s.CsvRowIDs(1, 100); err != nil || !reflect.DeepEqual(tail, []int{2}) {
		t.Fatalf("tail=%v err=%v", tail, err)
	}
	if again, _ := s.CsvRowIDs(0, 2); !reflect.DeepEqual(again, []int{3, 2}) {
		t.Fatalf("returned slice aliased the view: %v", again)
	}
	added, _, err := s.CsvAddRow(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CsvSetCell(added.ID, 0, "5"); err != nil {
		t.Fatal(err)
	}
	if err := s.CsvSetCell(added.ID, 1, "Beta-new"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CsvView(query); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CsvDeleteRows([]int{3}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.CsvRowIDs(0, 100); err != nil || !reflect.DeepEqual(got, []int{added.ID, 2}) {
		t.Fatalf("IDs changed after insert/delete: %v err=%v", got, err)
	}
}

func TestCSVRowIDsBoundariesAndLimit(t *testing.T) {
	s := New(Deps{})
	if _, err := s.CsvRowIDs(0, 1); err == nil || !strings.Contains(err.Error(), "no file open") {
		t.Fatalf("missing session: %v", err)
	}
	dir := t.TempDir()
	var data strings.Builder
	for i := 0; i < 10_005; i++ {
		fmt.Fprintf(&data, "%d\n", i)
	}
	path := writeFile(t, dir, "many.csv", data.String())
	if _, err := s.CsvOpen(path, CsvOpenOptions{Header: "no"}); err != nil {
		t.Fatal(err)
	}
	defer s.CsvClose()
	for _, args := range [][2]int{{-1, 1}, {0, -1}, {0, 10_001}, {1, int(^uint(0) >> 1)}} {
		if _, err := s.CsvRowIDs(args[0], args[1]); err == nil {
			t.Fatalf("invalid range accepted: %v", args)
		}
	}
	maxInt := int(^uint(0) >> 1)
	for _, args := range [][2]int{{0, 0}, {10_005, 1}, {maxInt, 10_000}, {maxInt, 0}} {
		if ids, err := s.CsvRowIDs(args[0], args[1]); err != nil || ids == nil || len(ids) != 0 {
			t.Fatalf("empty range=%v IDs=%v err=%v", args, ids, err)
		}
	}
	if ids, err := s.CsvRowIDs(0, 10_000); err != nil || len(ids) != 10_000 || ids[9999] != 9999 {
		t.Fatalf("limit-length range: len=%d err=%v", len(ids), err)
	}
	if ids, err := s.CsvRowIDs(9999, 10_000); err != nil || len(ids) != 6 || ids[5] != 10_004 {
		t.Fatalf("truncated tail: IDs=%v err=%v", ids, err)
	}
}

func TestCSVFailedOpenPreservesEditsAndView(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "original.csv", "id,name\n1,Alpha\n2,Beta\n")
	s := New(Deps{})
	defer s.CsvClose()
	if _, err := s.CsvOpen(path, CsvOpenOptions{Header: "yes"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CsvSetCell(1, 1, "edited beta"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CsvView(CsvQuery{Filter: "beta", FilterCol: 1, SortCol: -1}); err != nil {
		t.Fatal(err)
	}
	handle := s.csv.f
	for _, invalid := range []string{filepath.Join(dir, "missing.csv"), dir} {
		if _, err := s.CsvOpen(invalid, CsvOpenOptions{}); err == nil {
			t.Fatalf("expected open failure: %s", invalid)
		}
		if s.csv.f != handle || !s.CsvStatus().Dirty || s.csv.path != path {
			t.Fatal("failed open replaced the session")
		}
		rows := s.CsvRows(0, 10)
		if len(rows) != 1 || rows[0].ID != 1 || rows[0].Cells[1] != "edited beta" {
			t.Fatalf("failed open discarded edits/view: %v", rows)
		}
	}
}

func TestCSVFailedSaveKeepsHandleEditsAndView(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "original.csv", "id,name\n1,Alpha\n2,Beta\n")
	s := New(Deps{})
	defer s.CsvClose()
	if _, err := s.CsvOpen(path, CsvOpenOptions{Header: "yes"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CsvSetCell(1, 1, "edited beta"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CsvView(CsvQuery{Filter: "beta", FilterCol: 1, SortCol: -1}); err != nil {
		t.Fatal(err)
	}
	handle := s.csv.f
	target := t.TempDir()
	if _, err := s.CsvSave(target, false); err == nil {
		t.Fatal("expected save failure")
	}
	if s.csv.f != handle || !s.CsvStatus().Dirty || s.csv.path != path {
		t.Fatal("failed save closed/replaced the original session")
	}
	if rows := s.CsvRows(0, 10); len(rows) != 1 || rows[0].ID != 1 || rows[0].Cells[1] != "edited beta" {
		t.Fatalf("failed save discarded edits/view: %v", rows)
	}
	if _, err := s.CsvSave(filepath.Join(dir, "recovered.csv"), false); err != nil {
		t.Fatalf("could not retry after a save failure: %v", err)
	}
}

func TestCSVFailedSaveAfterSourceMovePreservesReadableSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows may prevent moving an open source; covered by failure/session tests")
	}
	dir := t.TempDir()
	path := writeFile(t, dir, "original.csv", "id,name\n1,Alpha\n")
	s := New(Deps{})
	defer s.CsvClose()
	if _, err := s.CsvOpen(path, CsvOpenOptions{Header: "yes"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CsvSetCell(0, 1, "edited"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, filepath.Join(dir, "moved.csv")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CsvSave(t.TempDir(), false); err == nil {
		t.Fatal("expected save failure")
	}
	rows := s.CsvRows(0, 10)
	if len(rows) != 1 || rows[0].Cells[0] != "1" || rows[0].Cells[1] != "edited" || !s.CsvStatus().Dirty {
		t.Fatalf("source move + failed save destroyed the session: %v", rows)
	}
	if _, err := s.CsvSave(filepath.Join(dir, "restored.csv"), false); err != nil {
		t.Fatalf("retry after moved source failed: %v", err)
	}
}

func TestCSVSaveRejectsIncompleteSourceReads(t *testing.T) {
	for _, truncated := range []string{"", "id,name\n1,part"} {
		t.Run(fmt.Sprintf("length_%d", len(truncated)), func(t *testing.T) {
			dir := t.TempDir()
			original := "id,name\n1,original\n2,unchanged\n"
			path := writeFile(t, dir, "original.csv", original)
			s := New(Deps{})
			defer s.CsvClose()
			if _, err := s.CsvOpen(path, CsvOpenOptions{Header: "yes"}); err != nil {
				t.Fatal(err)
			}
			if err := s.CsvSetCell(0, 1, "edited"); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(truncated), 0o600); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(dir, "must-not-exist.csv")
			if _, err := s.CsvSave(output, false); err == nil || !strings.Contains(err.Error(), "csv_source_read") {
				t.Fatalf("partial input was silently saved: %v", err)
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("failed save published output: %v", err)
			}
			if !s.CsvStatus().Dirty {
				t.Fatal("read failure cleared edits")
			}
			if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			if rows := s.CsvRows(0, 1); len(rows) != 1 || rows[0].Cells[1] != "edited" {
				t.Fatalf("read failure discarded session: %v", rows)
			}
		})
	}
}

func TestCSVSaveInPlacePreservesContentAndClearsEdits(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "original.csv", "id,name,note\r\n001,Before,\"a\"\"b\"\r\n002,After,tail\r\n")
	s := New(Deps{})
	defer s.CsvClose()
	if _, err := s.CsvOpen(path, CsvOpenOptions{Header: "yes"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CsvSetCell(0, 1, "Changed"); err != nil {
		t.Fatal(err)
	}
	info, err := s.CsvSave(path, false)
	if err != nil || info.Rows != 2 || s.CsvStatus().Dirty {
		t.Fatalf("save in place: info=%+v err=%v status=%+v", info, err, s.CsvStatus())
	}
	want := "id,name,note\r\n001,Changed,\"a\"\"b\"\r\n002,After,tail\r\n"
	actual, err := os.ReadFile(path)
	if err != nil || string(actual) != want {
		t.Fatalf("saved bytes changed: got=%q err=%v", actual, err)
	}
	if rows := s.CsvRows(0, 1); len(rows) != 1 || rows[0].Cells[2] != "a\"b" {
		t.Fatalf("saved session not readable: %v", rows)
	}
}
