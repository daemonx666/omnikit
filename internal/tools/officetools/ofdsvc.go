package officetools

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/daemonx666/omnikit/internal/outpath"
)

// OfdPageSize is a page's size in millimetres.
type OfdPageSize struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// OfdInfo describes the open document.
type OfdInfo struct {
	Path  string        `json:"path"`
	Name  string        `json:"name"`
	Pages int           `json:"pages"`
	Sizes []OfdPageSize `json:"sizes"`
	// Warnings lists things that could not be drawn ("image": an image format is not supported).
	Warnings []string `json:"warnings"`
}

type ofdState struct {
	mu   sync.Mutex
	doc  *ofdDoc
	path string
	pdf  map[int][]byte
}

const ofdMaxFile = 300 << 20

// OfdOpen opens an .ofd file. Any previously open document is closed.
func (s *Service) OfdOpen(path string) (OfdInfo, error) {
	st := &s.ofd
	st.mu.Lock()
	defer st.mu.Unlock()
	fi, err := os.Stat(path)
	if err != nil {
		return OfdInfo{}, err
	}
	if fi.Size() > ofdMaxFile {
		return OfdInfo{}, errors.New("file too large")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return OfdInfo{}, err
	}
	d, err := openOFD(b)
	if err != nil {
		return OfdInfo{}, err
	}
	info := OfdInfo{Path: path, Name: filepath.Base(path), Pages: len(d.pages), Sizes: make([]OfdPageSize, len(d.pages)), Warnings: []string{}}
	for i := range d.pages {
		w, h, _, err := d.pageSize(i)
		if err != nil {
			return OfdInfo{}, fmt.Errorf("page %d: %w", i+1, err)
		}
		info.Sizes[i] = OfdPageSize{W: w, H: h}
	}
	st.doc, st.path, st.pdf = d, path, nil
	return info, nil
}

// OfdPage renders page index (0-based) as an SVG document string.
func (s *Service) OfdPage(index int) (string, error) {
	st := &s.ofd
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.doc == nil {
		return "", errors.New("no document open")
	}
	svg, _, _, err := st.doc.pageSVG(index)
	return svg, err
}

// OfdWarnings lists drawing problems seen so far (call after rendering pages).
func (s *Service) OfdWarnings() []string {
	st := &s.ofd
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []string{}
	if st.doc != nil {
		for k := range st.doc.warnings {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// OfdClose closes the document.
func (s *Service) OfdClose() {
	st := &s.ofd
	st.mu.Lock()
	defer st.mu.Unlock()
	st.doc, st.path, st.pdf = nil, "", nil
}

// OfdPdfBegin starts a PDF export: the front end then draws each page to a canvas at 200 DPI
// and sends it with OfdPdfAddPage.
func (s *Service) OfdPdfBegin() error {
	st := &s.ofd
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.doc == nil {
		return errors.New("no document open")
	}
	st.pdf = map[int][]byte{}
	return nil
}

// OfdPdfAddPage stores page index as a JPEG (base64, with or without a data: prefix).
func (s *Service) OfdPdfAddPage(index int, jpegBase64 string) error {
	st := &s.ofd
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.pdf == nil {
		return errors.New("export not started")
	}
	if i := strings.Index(jpegBase64, ","); i >= 0 && strings.HasPrefix(jpegBase64, "data:") {
		jpegBase64 = jpegBase64[i+1:]
	}
	b, err := base64.StdEncoding.DecodeString(jpegBase64)
	if err != nil {
		return err
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(b)); err != nil {
		return fmt.Errorf("page %d is not a JPEG image", index+1)
	}
	st.pdf[index] = b
	return nil
}

// OfdPdfFinish writes the PDF. path "" = beside the .ofd file (never overwriting); otherwise
// the exact path chosen in a Save dialog. Returns the written path.
func (s *Service) OfdPdfFinish(path string) (string, error) {
	st := &s.ofd
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.doc == nil || st.pdf == nil {
		return "", errors.New("export not started")
	}
	defer func() { st.pdf = nil }()
	pages := make([]pdfPage, len(st.doc.pages))
	for i := range pages {
		jb, ok := st.pdf[i]
		if !ok {
			return "", fmt.Errorf("page %d is missing", i+1)
		}
		w, h, _, err := st.doc.pageSize(i)
		if err != nil {
			return "", err
		}
		pages[i] = pdfPage{jpeg: jb, wPt: w / 25.4 * 72, hPt: h / 25.4 * 72}
	}
	if path == "" {
		out := outpath.Policy{}.For(st.path, "", ".pdf")
		f, err := outpath.Create(out)
		if err != nil {
			return "", err
		}
		if err := writePDF(f, pages); err != nil {
			f.Abort()
			return "", err
		}
		if err := f.Commit(); err != nil {
			return "", err
		}
		return f.Path(), nil
	}
	f, err := createReplace(path)
	if err != nil {
		return "", err
	}
	defer f.Abort()
	if err := writePDF(f, pages); err != nil {
		return "", err
	}
	return path, f.Commit()
}

type pdfPage struct {
	jpeg     []byte
	wPt, hPt float64
}

// writePDF builds a PDF where every page is one full-page JPEG image.
func writePDF(w interface{ Write([]byte) (int, error) }, pages []pdfPage) error {
	if len(pages) == 0 {
		return errors.New("no pages")
	}
	var buf bytes.Buffer
	var offs []int
	obj := func(body string) int {
		offs = append(offs, buf.Len())
		id := len(offs)
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, body)
		return id
	}
	buf.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	// object ids: 1 catalog, 2 pages, then 3 objects per page (page, content, image)
	n := len(pages)
	kids := make([]string, n)
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 3+i*3)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", n, strings.Join(kids, " ")))
	for i, p := range pages {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(p.jpeg))
		if err != nil {
			return err
		}
		cs := "/DeviceRGB"
		if cfg.ColorModel == color.GrayModel {
			cs = "/DeviceGray"
		}
		pid := 3 + i*3
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>", p.wPt, p.hPt, pid+2, pid+1))
		content := fmt.Sprintf("q %.2f 0 0 %.2f 0 0 cm /Im0 Do Q", p.wPt, p.hPt)
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
		offs = append(offs, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", pid+2, cfg.Width, cfg.Height, cs, len(p.jpeg))
		buf.Write(p.jpeg)
		buf.WriteString("\nendstream\nendobj\n")
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&buf, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	_, err := w.Write(buf.Bytes())
	return err
}
