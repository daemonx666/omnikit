package officetools

import (
	"bytes"
	"encoding/csv"
	"errors"
	"os"
	"slices"

	"github.com/xuri/excelize/v2"
)

// ComparisonSheet carries only the selected sheet. Values use the same
// formatted cell representation as the office converter, without evaluating formulas.
type ComparisonSheet struct {
	Sheets []string `json:"sheets"`
	Sheet  string   `json:"sheet"`
	CSV    string   `json:"csv"`
}

func (s *Service) ComparisonSheet(path, selected string) (ComparisonSheet, error) {
	const maxCSV = 5_000_000
	var empty ComparisonSheet
	if extOf(path) != "xlsx" {
		return empty, errors.New("sheet_format")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return empty, errors.New("sheet_file")
	}
	book, err := excelize.OpenFile(path, excelize.Options{UnzipSizeLimit: 96 << 20, UnzipXMLSizeLimit: 16 << 20})
	if err != nil {
		return empty, errors.New("sheet_open")
	}
	defer book.Close()
	names := book.GetSheetList()
	if len(names) == 0 || len(names) > 256 {
		return empty, errors.New("sheet_count")
	}
	if selected == "" {
		selected = names[0]
	}
	if !slices.Contains(names, selected) {
		return empty, errors.New("sheet_missing")
	}
	rows, err := book.Rows(selected)
	if err != nil {
		return empty, errors.New("sheet_open")
	}
	defer rows.Close()
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	columns, count := 0, 0
	for rows.Next() {
		row, err := rows.Columns()
		if err != nil {
			return empty, errors.New("sheet_read")
		}
		if len(row) == 0 {
			continue
		}
		if count == 0 {
			columns = len(row)
		}
		if len(row) > columns {
			return empty, errors.New("sheet_header")
		}
		if columns > 250 || count > 50_000 || columns*count > 1_000_000 {
			return empty, errors.New("sheet_limit")
		}
		row = append(row, make([]string, columns-len(row))...)
		if err := writer.Write(row); err != nil {
			return empty, errors.New("sheet_read")
		}
		if buf.Len() > maxCSV {
			return empty, errors.New("sheet_limit")
		}
		count++
	}
	writer.Flush()
	if writer.Error() != nil || rows.Error() != nil {
		return empty, errors.New("sheet_read")
	}
	if buf.Len() > maxCSV {
		return empty, errors.New("sheet_limit")
	}
	return ComparisonSheet{Sheets: names, Sheet: selected, CSV: buf.String()}, nil
}
