package textextract

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// minimalPDF builds a PDF with Helvetica text; pages[i] are the lines of page i+1.
func minimalPDF(pages [][]string, title string) []byte {
	objs := []string{"<< /Type /Catalog /Pages 2 0 R >>"}
	var kids []string
	n := 4
	for range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", n))
		n += 2
	}
	objs = append(objs, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pages), strings.Join(kids, " ")))
	objs = append(objs, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i, lines := range pages {
		var c strings.Builder
		for j, l := range lines {
			fmt.Fprintf(&c, "BT /F1 24 Tf 50 %d Td (%s) Tj ET\n", 700-j*40, l)
		}
		objs = append(objs, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R /Resources << /Font << /F1 3 0 R >> >> >>", 5+i*2))
		objs = append(objs, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", c.Len(), c.String()))
	}
	info := ""
	if title != "" {
		objs = append(objs, fmt.Sprintf("<< /Title (%s) >>", title))
		info = fmt.Sprintf(" /Info %d 0 R", len(objs))
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var offs []int
	for i, o := range objs {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R%s >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, info, x)
	return b.Bytes()
}

func TestPDF(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "a.pdf", minimalPDF([][]string{{"Hello page one"}, {"Second page", "two lines"}}, "Report"))
	d := extract(t, p)
	if len(d.Pages) != 2 || d.Title != "Report" {
		t.Fatalf("%+v", d)
	}
	if !strings.Contains(d.Pages[0], "Hello page one") || !strings.Contains(d.Pages[1], "two lines") || !strings.Contains(d.Text, "\n\n") {
		t.Fatalf("%q", d.Pages)
	}
}

func TestPDFNoTextAndBroken(t *testing.T) {
	dir := t.TempDir()
	if _, err := File(context.Background(), write(t, dir, "blank.pdf", minimalPDF([][]string{{}}, ""))); !errors.Is(err, ErrNoText) {
		t.Fatal(err)
	}
	if _, err := File(context.Background(), write(t, dir, "bad.pdf", []byte("not a pdf"))); err == nil {
		t.Fatal("expected error")
	}
}
