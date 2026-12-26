package officetools

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestComparisonSheet(t *testing.T) {
	s := new(Service)
	path := writeXlsx(t, t.TempDir(), "reports.xlsx", map[string][][]any{
		"摘要":      {{"id", "region", "details"}, {"001", "cn", "red,blue"}, {"002", "eu"}},
		"changes": {{"name", "notes"}, {"api", "one\ntwo"}},
		"invalid": {{"a"}, {"one", "no header"}},
	}, []string{"摘要", "changes", "invalid"})
	doc, err := s.ComparisonSheet(path, "")
	if err != nil || len(doc.Sheets) != 3 || doc.Sheet != "摘要" {
		t.Fatalf("%#v %v", doc, err)
	}
	values, err := csv.NewReader(strings.NewReader(doc.CSV)).ReadAll()
	if err != nil || len(values) != 3 || values[1][0] != "001" || values[1][2] != "red,blue" || values[2][2] != "" {
		t.Fatalf("%v %v", values, err)
	}
	next, err := s.ComparisonSheet(path, "changes")
	if err != nil || !strings.Contains(next.CSV, "one\ntwo") {
		t.Fatalf("%#v %v", next, err)
	}
	for _, name := range []string{"nonexistent", "invalid"} {
		if _, err := s.ComparisonSheet(path, name); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	if _, err := s.ComparisonSheet("reports.xls", ""); err == nil {
		t.Fatal("accepted legacy file")
	}
}

func TestComparisonSheetLimits(t *testing.T) {
	row := make([]any, 251)
	for i := range row {
		row[i] = "column"
	}
	path := writeXlsx(t, t.TempDir(), "wide.xlsx", map[string][][]any{"wide": {row}}, []string{"wide"})
	if _, err := new(Service).ComparisonSheet(path, ""); err == nil || err.Error() != "sheet_limit" {
		t.Fatalf("unexpected wide table result: %v", err)
	}
}
