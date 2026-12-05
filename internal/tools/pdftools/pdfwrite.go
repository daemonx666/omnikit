package pdftools

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"os"
	"strings"

	"github.com/daemonx666/omnikit/internal/imageio"
)

// A tiny PDF writer for pages made of images and simple drawing operators.
// pdfcpu is used for everything that edits existing PDFs; this is only for
// building new image pages (images to PDF, redacted pages, invoice sources).

type pdfImage struct {
	W, H       int
	Filter     string // "DCTDecode" (Data is a JPEG file) or "FlateDecode" (Data is zlib of raw samples)
	ColorSpace string // DeviceRGB or DeviceGray
	Data       []byte
	Mask       []byte // optional zlib of 8-bit alpha, same size
}

type pdfPlace struct {
	Img        int
	X, Y, W, H float64 // points, origin bottom-left
}

type pdfPage struct {
	W, H   float64
	Images []pdfImage
	Place  []pdfPlace
	// Ops is extra content stream text drawn after the images.
	Ops string
}

type countW struct {
	w io.Writer
	n int64
	e error
}

func (c *countW) Write(p []byte) (int, error) {
	if c.e != nil {
		return 0, c.e
	}
	n, err := c.w.Write(p)
	c.n += int64(n)
	c.e = err
	return n, err
}

func (c *countW) printf(f string, a ...any) { fmt.Fprintf(c, f, a...) }

func fnum(f float64) string {
	s := fmt.Sprintf("%.3f", f)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

// writePDF writes a complete PDF with the given pages.
func writePDF(w io.Writer, pages []pdfPage) error {
	if len(pages) == 0 {
		return fmt.Errorf("no pages")
	}
	cw := &countW{w: w}
	var offsets []int64 // offsets[i] = object i+1
	begin := func() int {
		offsets = append(offsets, cw.n)
		n := len(offsets)
		cw.printf("%d 0 obj\n", n)
		return n
	}
	// Object numbering: 1 catalog, 2 pages, then per page: page, content, images (and masks).
	next := 3
	type pageObjs struct {
		page, content int
		imgs          []int
		masks         []int
	}
	var objs []pageObjs
	for _, p := range pages {
		po := pageObjs{page: next, content: next + 1}
		next += 2
		for _, im := range p.Images {
			po.imgs = append(po.imgs, next)
			next++
			if im.Mask != nil {
				po.masks = append(po.masks, next)
				next++
			} else {
				po.masks = append(po.masks, 0)
			}
		}
		objs = append(objs, po)
	}
	cw.printf("%%PDF-1.5\n%%\xe2\xe3\xcf\xd3\n")
	begin()
	cw.printf("<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	begin()
	cw.printf("<< /Type /Pages /Count %d /Kids [", len(pages))
	for _, po := range objs {
		cw.printf("%d 0 R ", po.page)
	}
	cw.printf("] >>\nendobj\n")
	for i, p := range pages {
		po := objs[i]
		var content bytes.Buffer
		for _, pl := range p.Place {
			fmt.Fprintf(&content, "q %s 0 0 %s %s %s cm /Im%d Do Q\n", fnum(pl.W), fnum(pl.H), fnum(pl.X), fnum(pl.Y), pl.Img)
		}
		content.WriteString(p.Ops)
		begin()
		cw.printf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Contents %d 0 R /Resources << ", fnum(p.W), fnum(p.H), po.content)
		if len(p.Images) > 0 {
			cw.printf("/XObject << ")
			for k := range p.Images {
				cw.printf("/Im%d %d 0 R ", k, po.imgs[k])
			}
			cw.printf(">> ")
		}
		cw.printf(">> >>\nendobj\n")
		begin()
		cw.printf("<< /Length %d >>\nstream\n", content.Len())
		cw.Write(content.Bytes())
		cw.printf("\nendstream\nendobj\n")
		for k, im := range p.Images {
			begin()
			cw.printf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /%s /BitsPerComponent 8 /Filter /%s /Length %d", im.W, im.H, im.ColorSpace, im.Filter, len(im.Data))
			if po.masks[k] != 0 {
				cw.printf(" /SMask %d 0 R", po.masks[k])
			}
			cw.printf(" >>\nstream\n")
			cw.Write(im.Data)
			cw.printf("\nendstream\nendobj\n")
			if im.Mask != nil {
				begin()
				cw.printf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n", im.W, im.H, len(im.Mask))
				cw.Write(im.Mask)
				cw.printf("\nendstream\nendobj\n")
			}
		}
	}
	xref := cw.n
	cw.printf("xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		cw.printf("%010d 00000 n \n", o)
	}
	cw.printf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return cw.e
}

func deflate(b []byte) []byte {
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, zlib.DefaultCompression)
	zw.Write(b)
	zw.Close()
	return buf.Bytes()
}

// flateImage encodes img as a Flate RGB (or Gray) image with an alpha mask when needed.
func flateImage(img image.Image) pdfImage {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := pdfImage{W: w, H: h, Filter: "FlateDecode", ColorSpace: "DeviceRGB"}
	if g, ok := img.(*image.Gray); ok {
		out.ColorSpace = "DeviceGray"
		buf := make([]byte, 0, w*h)
		for y := 0; y < h; y++ {
			buf = append(buf, g.Pix[y*g.Stride:y*g.Stride+w]...)
		}
		out.Data = deflate(buf)
		return out
	}
	rgba := toRGBA(img)
	rgb := make([]byte, 0, w*h*3)
	var alpha []byte
	hasAlpha := false
	for y := 0; y < h; y++ {
		row := rgba.Pix[y*rgba.Stride : y*rgba.Stride+w*4]
		for x := 0; x < w; x++ {
			if row[x*4+3] != 255 {
				hasAlpha = true
				break
			}
		}
		if hasAlpha {
			break
		}
	}
	if hasAlpha {
		alpha = make([]byte, 0, w*h)
	}
	for y := 0; y < h; y++ {
		row := rgba.Pix[y*rgba.Stride : y*rgba.Stride+w*4]
		for x := 0; x < w; x++ {
			a := row[x*4+3]
			r, g, bl := row[x*4], row[x*4+1], row[x*4+2]
			if a != 0 && a != 255 { // un-premultiply
				r = uint8(min(255, int(r)*255/int(a)))
				g = uint8(min(255, int(g)*255/int(a)))
				bl = uint8(min(255, int(bl)*255/int(a)))
			}
			rgb = append(rgb, r, g, bl)
			if hasAlpha {
				alpha = append(alpha, a)
			}
		}
	}
	out.Data = deflate(rgb)
	if hasAlpha {
		out.Mask = deflate(alpha)
	}
	return out
}

func toRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Rect.Min == (image.Point{}) {
		return r
	}
	b := img.Bounds()
	r := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(r, r.Bounds(), img, b.Min, draw.Src)
	return r
}

// jpegOrientation returns the EXIF orientation (1..8) of a JPEG, 1 if absent.
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 1
		}
		m := data[i+1]
		if m == 0xDA || m == 0xD9 {
			return 1
		}
		l := int(data[i+2])<<8 | int(data[i+3])
		if m == 0xE1 && i+4+l-2 <= len(data) && l > 14 {
			seg := data[i+4 : i+2+l]
			if bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
				t := seg[6:]
				if len(t) < 8 {
					return 1
				}
				var u16 func([]byte) int
				var u32 func([]byte) int
				if t[0] == 'I' {
					u16 = func(b []byte) int { return int(b[0]) | int(b[1])<<8 }
					u32 = func(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 | int(b[3])<<24 }
				} else {
					u16 = func(b []byte) int { return int(b[0])<<8 | int(b[1]) }
					u32 = func(b []byte) int { return int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3]) }
				}
				off := u32(t[4:8])
				if off < 0 || off+2 > len(t) {
					return 1
				}
				n := u16(t[off:])
				for k := 0; k < n; k++ {
					e := off + 2 + k*12
					if e+12 > len(t) {
						break
					}
					if u16(t[e:]) == 0x0112 {
						return u16(t[e+8:])
					}
				}
				return 1
			}
		}
		i += 2 + l
	}
	return 1
}

// loadImage reads an image file for embedding. JPEG files are passed through
// untouched when that is safe (baseline RGB/gray, no EXIF rotation, not CMYK).
func loadImage(path string) (pdfImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return pdfImage{}, err
	}
	if len(data) > 2 && data[0] == 0xFF && data[1] == 0xD8 && jpegOrientation(data) == 1 {
		if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil {
			switch cfg.ColorModel {
			case color.YCbCrModel:
				return pdfImage{W: cfg.Width, H: cfg.Height, Filter: "DCTDecode", ColorSpace: "DeviceRGB", Data: data}, nil
			case color.GrayModel:
				return pdfImage{W: cfg.Width, H: cfg.Height, Filter: "DCTDecode", ColorSpace: "DeviceGray", Data: data}, nil
			}
		}
	}
	img, _, err := imageio.Decode(path)
	if err != nil {
		return pdfImage{}, err
	}
	if img.Bounds().Dx() < 1 || img.Bounds().Dy() < 1 {
		return pdfImage{}, fmt.Errorf("empty image")
	}
	return flateImage(img), nil
}

// fitRect places a w×h box inside a (pw×ph) page with margin, centred, scaled to fit.
func fitRect(w, h, pw, ph, margin float64) (x, y, fw, fh float64) {
	aw, ah := pw-2*margin, ph-2*margin
	if aw < 1 {
		aw = pw
		margin = 0
	}
	if ah < 1 {
		ah = ph
		margin = 0
	}
	s := min(aw/w, ah/h)
	fw, fh = w*s, h*s
	return (pw - fw) / 2, (ph - fh) / 2, fw, fh
}
