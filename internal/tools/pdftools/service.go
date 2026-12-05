package pdftools

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"path/filepath"
	"strings"
	"sync"

	"github.com/daemonx666/omnikit/internal/imageio"
)

// maxOpenDocs bounds how many PDFs the editor tools keep in memory; the oldest is dropped.
const maxOpenDocs = 6

// Service holds methods the front end calls directly (the sign and redact editors).
// An opened PDF stays in memory (as bytes) until ClosePDF; PDFium opens it per call.
type Service struct {
	deps Deps
	mu   sync.Mutex
	docs map[string]*heldDoc
	seq  []string
}

type heldDoc struct {
	path     string
	data     []byte
	password string
	pages    []PageInfo
}

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d, docs: map[string]*heldDoc{}} }

// DocInfo describes an opened PDF.
type DocInfo struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Path  string     `json:"path"`
	Size  int64      `json:"size"`
	Pages []PageInfo `json:"pages"`
}

// Box is a rectangle on a page as fractions (0..1) of the displayed page, origin top-left.
type Box struct {
	Page int     `json:"page"` // 1-based
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// SaveResult describes a saved file.
type SaveResult struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Pages int    `json:"pages"`
}

// OpenPDF reads a PDF for the editor tools. The error text starts with
// PASSWORD_REQUIRED or PASSWORD_WRONG when a password is needed.
func (s *Service) OpenPDF(path, password string) (DocInfo, error) {
	data, err := readPDFFile(path)
	if err != nil {
		return DocInfo{}, err
	}
	pages, err := readPageInfos(context.Background(), data, password)
	if err != nil {
		return DocInfo{}, err
	}
	if len(pages) == 0 {
		return DocInfo{}, errors.New("the PDF has no pages")
	}
	var raw [8]byte
	rand.Read(raw[:])
	id := hex.EncodeToString(raw[:])
	s.mu.Lock()
	s.docs[id] = &heldDoc{path: path, data: data, password: password, pages: pages}
	s.seq = append(s.seq, id)
	for len(s.seq) > maxOpenDocs {
		delete(s.docs, s.seq[0])
		s.seq = s.seq[1:]
	}
	s.mu.Unlock()
	return DocInfo{ID: id, Name: filepath.Base(path), Path: path, Size: int64(len(data)), Pages: pages}, nil
}

// ClosePDF forgets an opened PDF.
func (s *Service) ClosePDF(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.docs, id)
	for i, v := range s.seq {
		if v == id {
			s.seq = append(s.seq[:i], s.seq[i+1:]...)
			break
		}
	}
}

// Close drops every opened PDF (called when the app quits).
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.docs = map[string]*heldDoc{}
	s.seq = nil
}

func (s *Service) doc(id string) (*heldDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.docs[id]
	if d == nil {
		return nil, errors.New("the PDF is no longer open; open it again")
	}
	return d, nil
}

// RenderPage returns page (1-based) as a JPEG data URL about widthPx wide (100..3000).
func (s *Service) RenderPage(id string, page, widthPx int) (string, error) {
	d, err := s.doc(id)
	if err != nil {
		return "", err
	}
	if page < 1 || page > len(d.pages) {
		return "", fmt.Errorf("page %d does not exist", page)
	}
	widthPx = max(100, min(3000, widthPx))
	pi := d.pages[page-1]
	dpi := max(10, min(600, int(float64(widthPx)/pi.W*72+0.5)))
	var out string
	err = renderPages(context.Background(), d.data, d.password, []int{page}, dpi, func(_ int, img *image.RGBA) error {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
			return err
		}
		out = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
		return nil
	})
	return out, err
}

// ImageDataURL reads an image file for use as a signature: a PNG data URL, scaled down to maxPx.
func (s *Service) ImageDataURL(path string, maxPx int) (string, error) {
	img, _, err := imageio.Decode(path)
	if err != nil {
		return "", err
	}
	img = imageio.Fit(img, max(64, maxPx), max(64, maxPx))
	var buf bytes.Buffer
	if err := encodePNG(&buf, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func decodeDataURL(u string) ([]byte, error) {
	i := strings.Index(u, ",")
	if !strings.HasPrefix(u, "data:image/") || i < 0 {
		return nil, errors.New("invalid image data")
	}
	return base64.StdEncoding.DecodeString(u[i+1:])
}
