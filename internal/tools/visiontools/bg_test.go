package visiontools

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func solid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		copy(img.Pix[i*4:], []byte{c.R, c.G, c.B, c.A})
	}
	return img
}

func TestApplyMaskAndCrop(t *testing.T) {
	img := solid(10, 8, color.NRGBA{10, 20, 30, 255})
	mask := make([]byte, 80)
	for y := 2; y < 5; y++ {
		for x := 3; x < 7; x++ {
			mask[y*10+x] = 255
		}
	}
	mask[0] = 4 // faint pixel under the crop threshold
	out, err := applyMask(img, mask)
	if err != nil {
		t.Fatal(err)
	}
	if out.NRGBAAt(4, 3).A != 255 || out.NRGBAAt(9, 7).A != 0 || out.NRGBAAt(0, 0).A != 4 {
		t.Fatal("alpha not applied")
	}
	if r := alphaBounds(out, 8); r != image.Rect(3, 2, 7, 5) {
		t.Fatalf("bounds %v", r)
	}
	if _, err := applyMask(img, mask[:5]); err == nil {
		t.Fatal("size mismatch must fail")
	}
	if !alphaBounds(solid(4, 4, color.NRGBA{}), 8).Empty() {
		t.Fatal("empty image has no bounds")
	}
	// Half-transparent source keeps its own alpha.
	half, _ := applyMask(solid(1, 1, color.NRGBA{1, 2, 3, 128}), []byte{128})
	if a := half.NRGBAAt(0, 0).A; a < 63 || a > 65 {
		t.Fatalf("alpha product %d", a)
	}
}

func TestComposeOutput(t *testing.T) {
	img := solid(10, 8, color.NRGBA{255, 0, 0, 255})
	mask := make([]byte, 80)
	for y := 2; y < 5; y++ {
		for x := 3; x < 7; x++ {
			mask[y*10+x] = 255
		}
	}
	masked, _ := applyMask(img, mask)

	data, w, h, err := composeOutput(masked, RemoveBgOptions{Crop: true})
	if err != nil || w != 4 || h != 3 {
		t.Fatalf("crop: %v %d×%d", err, w, h)
	}
	dec, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := dec.At(0, 0).RGBA(); a == 0 {
		t.Fatal("cropped corner should be opaque")
	}

	data, w, h, err = composeOutput(masked, RemoveBgOptions{Background: "#00ff00"})
	if err != nil || w != 10 || h != 8 {
		t.Fatal(err)
	}
	dec, _ = png.Decode(bytes.NewReader(data))
	if r, g, _, a := dec.At(0, 0).RGBA(); a != 0xffff || g>>8 != 255 || r != 0 {
		t.Fatalf("background fill: %v %v %v", r, g, a)
	}

	data, _, _, err = composeOutput(masked, RemoveBgOptions{Format: "jpg"})
	if err != nil || len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		t.Fatalf("jpeg: %v", err)
	}
	// Bad color text falls back to transparent.
	if _, tr := (RemoveBgOptions{Background: "red"}).bgColor(); !tr {
		t.Fatal("invalid color must mean transparent")
	}
}

func TestWriteOutputNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cat.heic")
	os.WriteFile(in, []byte("x"), 0o644)
	s := New(Deps{})
	var buf bytes.Buffer
	png.Encode(&buf, solid(2, 2, color.NRGBA{A: 255}))
	b64 := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())

	p1, err := s.WriteOutput(in, "-nobg", ".png", b64, "")
	if err != nil || filepath.Base(p1) != "cat-nobg.png" {
		t.Fatalf("%v %s", err, p1)
	}
	p2, err := s.WriteOutput(in, "-nobg", ".png", b64, "")
	if err != nil || filepath.Base(p2) != "cat-nobg (2).png" {
		t.Fatalf("%v %s", err, p2)
	}
	out := t.TempDir()
	p3, err := s.WriteOutput(in, "-nobg", ".png", b64, out)
	if err != nil || filepath.Dir(p3) != out {
		t.Fatalf("folder: %v %s", err, p3)
	}
	for _, bad := range [][3]string{{"../x", ".png", b64}, {"-a", ".exe", b64}, {"-a", ".png", "!!!"}} {
		if _, err := s.WriteOutput(in, bad[0], bad[1], bad[2], ""); err == nil {
			t.Errorf("expected error for %v", bad[:2])
		}
	}
	// no stray temp files
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if filepath.Ext(e.Name()) == ".part" {
			t.Errorf("left %s", e.Name())
		}
	}
}

func TestOcrImageBytesRejectsGarbage(t *testing.T) {
	s := New(Deps{})
	if _, err := s.OcrImageBytes(base64.StdEncoding.EncodeToString([]byte("not an image")), OcrOptions{}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := s.OcrImageBytes("%%%", OcrOptions{}); err == nil {
		t.Fatal("expected error")
	}
}
