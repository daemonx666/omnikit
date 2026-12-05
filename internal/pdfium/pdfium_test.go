package pdfium

import (
	"context"
	"testing"

	"github.com/klippa-app/go-pdfium/requests"
)

// A one-page blank PDF.
const blankPDF = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n"

func TestOpenAndCountPages(t *testing.T) {
	err := With(context.Background(), func(p Pdfium) error {
		data := []byte(blankPDF)
		doc, err := p.OpenDocument(&requests.OpenDocument{File: &data})
		if err != nil {
			return err
		}
		defer p.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
		n, err := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
		if err != nil {
			return err
		}
		if n.PageCount != 1 {
			t.Fatalf("pages = %d", n.PageCount)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
