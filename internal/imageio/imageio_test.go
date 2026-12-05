package imageio

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/gen2brain/avif"
)

// jpegWithOrientation encodes a w×h JPEG whose left half is red and right half blue,
// with an EXIF Orientation tag.
func jpegWithOrientation(t *testing.T, w, h, orientation int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.Set(x, y, color.RGBA{255, 0, 0, 255})
			} else {
				img.Set(x, y, color.RGBA{0, 0, 255, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	var tiff bytes.Buffer
	tiff.WriteString("MM\x00\x2A\x00\x00\x00\x08")
	binary.Write(&tiff, binary.BigEndian, uint16(1))
	binary.Write(&tiff, binary.BigEndian, []uint16{0x0112, 3})
	binary.Write(&tiff, binary.BigEndian, uint32(1))
	binary.Write(&tiff, binary.BigEndian, []uint16{uint16(orientation), 0})
	binary.Write(&tiff, binary.BigEndian, uint32(0))
	body := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(body)+2))
	seg = append(seg, body...)
	data := buf.Bytes()
	return append(append(append([]byte{}, data[:2]...), seg...), data[2:]...)
}

func isRed(c color.Color) bool  { r, _, b, _ := c.RGBA(); return r>>8 > 200 && b>>8 < 60 }
func isBlue(c color.Color) bool { r, _, b, _ := c.RGBA(); return b>>8 > 200 && r>>8 < 60 }

func TestJPEGOrientation(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		o          int
		w, h       int
		leftIsRed  bool // after correction: is the left edge red?
		topIsRedFn func(img image.Image) bool
	}{
		{1, 40, 20, true, nil},
		{2, 40, 20, false, nil}, // mirrored: red moves to the right
		{3, 40, 20, false, nil}, // rotated 180
		{6, 20, 40, false, func(img image.Image) bool { return isRed(img.At(10, 5)) }},  // rotate 90 CW: left half becomes top
		{8, 20, 40, false, func(img image.Image) bool { return isRed(img.At(10, 35)) }}, // rotate 90 CCW: left half becomes bottom
	}
	for _, c := range cases {
		p := filepath.Join(dir, "o.jpg")
		if err := os.WriteFile(p, jpegWithOrientation(t, 40, 20, c.o), 0o644); err != nil {
			t.Fatal(err)
		}
		img, format, err := Decode(p)
		if err != nil || format != "jpeg" {
			t.Fatal(err, format)
		}
		if img.Bounds().Dx() != c.w || img.Bounds().Dy() != c.h {
			t.Fatalf("o=%d size %v", c.o, img.Bounds())
		}
		if c.topIsRedFn != nil {
			if !c.topIsRedFn(img) {
				t.Errorf("o=%d: wrong half on red side", c.o)
			}
			continue
		}
		if got := isRed(img.At(5, 10)); got != c.leftIsRed {
			t.Errorf("o=%d: left red=%v want %v", c.o, got, c.leftIsRed)
		}
	}
}

func TestOrientationEdgeCases(t *testing.T) {
	if jpegOrientation(nil) != 1 || jpegOrientation([]byte("junk")) != 1 {
		t.Fatal("bad input must give 1")
	}
	d := jpegWithOrientation(t, 8, 8, 6)
	for n := 0; n < 40; n++ { // truncated files never panic
		jpegOrientation(d[:n])
	}
	if jpegOrientation(d) != 6 {
		t.Fatal("want 6")
	}
}

func TestAVIFRoundTrip(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	var buf bytes.Buffer
	if err := avif.Encode(&buf, img, avif.Options{Quality: 60, Speed: 10}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "a.avif")
	os.WriteFile(p, buf.Bytes(), 0o644)
	got, format, err := Decode(p)
	if err != nil || format != "avif" || got.Bounds().Dx() != 32 {
		t.Fatalf("%v %s %v", err, format, got)
	}
}

func TestDecodeErrors(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.png")
	os.WriteFile(p, []byte("hello"), 0o644)
	if _, _, err := Decode(p); err == nil {
		t.Fatal("garbage must fail")
	}
	if _, _, err := Decode(filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("missing must fail")
	}
	// HEIC-looking header that is not decodable gives an error rather than a panic.
	h := append([]byte{0, 0, 0, 24}, []byte("ftypheic")...)
	h = append(h, make([]byte, 20)...)
	hp := filepath.Join(dir, "x.heic")
	os.WriteFile(hp, h, 0o644)
	if _, _, err := Decode(hp); err == nil {
		t.Fatal("fake HEIC must fail")
	}
}

func TestHugeImageRefused(t *testing.T) {
	// A PNG header that claims 20000×20000 (400 MP) must be refused before allocating.
	dir := t.TempDir()
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, 20000)
	binary.BigEndian.PutUint32(ihdr[4:], 20000)
	ihdr[8], ihdr[9] = 8, 2
	chunk := append([]byte{0, 0, 0, 13}, []byte("IHDR")...)
	chunk = append(chunk, ihdr...)
	chunk = append(chunk, 0, 0, 0, 0)
	b.Write(chunk)
	p := filepath.Join(dir, "huge.png")
	os.WriteFile(p, b.Bytes(), 0o644)
	if _, _, err := Decode(p); err == nil {
		t.Fatal("expected refusal")
	}
}

func TestThumbnailAndFit(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "o.jpg")
	os.WriteFile(p, jpegWithOrientation(t, 200, 100, 6), 0o644)
	s, err := Thumbnail(p, 50)
	if err != nil || len(s) < 30 {
		t.Fatal(err)
	}
	img := Fit(image.NewRGBA(image.Rect(0, 0, 100, 50)), 20, 20)
	if img.Bounds().Dx() != 20 || img.Bounds().Dy() != 10 {
		t.Fatal(img.Bounds())
	}
}

func TestHEICViaSips(t *testing.T) {
	if _, err := exec.LookPath("sips"); err != nil {
		t.Skip("sips not available")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "s.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for i := range img.Pix {
		img.Pix[i] = 180
	}
	f, _ := os.Create(src)
	png.Encode(f, img)
	f.Close()
	heic := filepath.Join(dir, "s.heic")
	if out, err := exec.Command("sips", "-s", "format", "heic", src, "--out", heic).CombinedOutput(); err != nil {
		t.Skipf("cannot create HEIC: %s", out)
	}
	got, format, err := Decode(heic)
	if err != nil || format != "heic" || got.Bounds().Dx() != 64 || got.Bounds().Dy() != 48 {
		t.Fatalf("%v %s %v", err, format, got)
	}
}
