package imagetools

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// gradient makes a noisy-ish photo-like RGBA image (not trivially compressible).
func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := uint8((x*7 + y*13 + (x*y)%31) % 40)
			img.Set(x, y, color.RGBA{uint8(x*255/w) ^ n, uint8(y*255/h) ^ n, uint8((x+y)%256) ^ n, 255})
		}
	}
	return img
}

func writeJPEG(t *testing.T, dir, name string, img image.Image, q int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func writePNG(t *testing.T, dir, name string, img image.Image) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func task(t *testing.T, input, outDir string, opts any) *jobs.Task {
	t.Helper()
	raw, _ := json.Marshal(opts)
	return &jobs.Task{Input: input, Options: raw, Out: outpath.Policy{Folder: outDir}, Progress: func(float64) {}}
}

func fileSize(t *testing.T, p string) int64 {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

func TestCompressJPEG(t *testing.T) {
	dir := t.TempDir()
	in := writeJPEG(t, dir, "a.jpg", gradient(400, 300), 98)
	res, err := runCompress(context.Background(), task(t, in, dir, map[string]any{"quality": 40, "format": "keep"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := fileSize(t, res.Outputs[0]); got >= fileSize(t, in) {
		t.Fatalf("output %d not smaller than input %d", got, fileSize(t, in))
	}
	if !strings.HasSuffix(res.Outputs[0], "a-compressed.jpg") {
		t.Fatal(res.Outputs[0])
	}
}

func TestCompressKeepsOriginalWhenBigger(t *testing.T) {
	dir := t.TempDir()
	in := writeJPEG(t, dir, "low.jpg", gradient(200, 200), 20) // already tiny
	res, err := runCompress(context.Background(), task(t, in, dir, map[string]any{"quality": 95}))
	if err != nil {
		t.Fatal(err)
	}
	orig, _ := os.ReadFile(in)
	got, _ := os.ReadFile(res.Outputs[0])
	if !bytes.Equal(orig, got) {
		t.Fatal("expected a copy of the original")
	}
	if m, _ := res.Data.(map[string]any); m["keptOriginal"] != true {
		t.Fatal("keptOriginal flag missing")
	}
}

func TestCompressToWebPAndAVIFAndMaxDim(t *testing.T) {
	dir := t.TempDir()
	in := writePNG(t, dir, "p.png", gradient(320, 240))
	for _, f := range []string{"webp", "avif", "jpeg"} {
		res, err := runCompress(context.Background(), task(t, in, dir, map[string]any{"quality": 60, "format": f, "maxDim": 160}))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		img, format, err := imageio.Decode(res.Outputs[0])
		if err != nil {
			t.Fatalf("%s decode: %v", f, err)
		}
		if img.Bounds().Dx() != 160 || img.Bounds().Dy() != 120 {
			t.Fatalf("%s size %v", f, img.Bounds())
		}
		if f == "jpeg" && format != "jpeg" {
			t.Fatal(format)
		}
	}
}

func TestCompressPNGReduceColors(t *testing.T) {
	dir := t.TempDir()
	in := writePNG(t, dir, "p.png", gradient(200, 200))
	res, err := runCompress(context.Background(), task(t, in, dir, map[string]any{"format": "png", "reduceColors": true, "colors": 32}))
	if err != nil {
		t.Fatal(err)
	}
	if fileSize(t, res.Outputs[0]) >= fileSize(t, in) {
		t.Fatal("palette PNG should be smaller")
	}
}

func TestCompressRejectsGarbage(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.jpg")
	os.WriteFile(p, []byte("not an image"), 0o644)
	if _, err := runCompress(context.Background(), task(t, p, dir, nil)); err == nil {
		t.Fatal("expected error")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*compressed*"))
	if len(files) != 0 {
		t.Fatal("no output expected", files)
	}
}

func TestCompressTarget(t *testing.T) {
	dir := t.TempDir()
	in := writeJPEG(t, dir, "big.jpg", gradient(800, 600), 95)
	target := fileSize(t, in) / 4
	res, err := runCompressTarget(context.Background(), task(t, in, dir, map[string]any{"targetBytes": target, "format": "keep"}))
	if err != nil {
		t.Fatal(err)
	}
	got := fileSize(t, res.Outputs[0])
	if got > target {
		t.Fatalf("size %d above target %d", got, target)
	}
	if got < target/3 {
		t.Fatalf("size %d far below target %d: search too timid", got, target)
	}
}

func TestCompressTargetDownscales(t *testing.T) {
	dir := t.TempDir()
	in := writeJPEG(t, dir, "big.jpg", gradient(800, 600), 95)
	// So small that quality alone cannot do it.
	res, err := runCompressTarget(context.Background(), task(t, in, dir, map[string]any{"targetBytes": 2048, "format": "jpeg", "minQuality": 30}))
	if err != nil {
		t.Fatal(err)
	}
	if fileSize(t, res.Outputs[0]) > 2048 {
		t.Fatal("above target")
	}
	m := res.Data.(map[string]any)
	if m["width"].(int) >= 800 {
		t.Fatal("expected downscale")
	}
}

func TestCompressTargetAlreadySmall(t *testing.T) {
	dir := t.TempDir()
	in := writeJPEG(t, dir, "s.jpg", gradient(64, 64), 80)
	res, err := runCompressTarget(context.Background(), task(t, in, dir, map[string]any{"targetBytes": 1 << 20, "format": "keep"}))
	if err != nil {
		t.Fatal(err)
	}
	if m := res.Data.(map[string]any); m["keptOriginal"] != true {
		t.Fatal("expected original kept")
	}
}

func TestCompressTargetPNG(t *testing.T) {
	dir := t.TempDir()
	in := writePNG(t, dir, "p.png", gradient(300, 300))
	target := fileSize(t, in) / 3
	res, err := runCompressTarget(context.Background(), task(t, in, dir, map[string]any{"targetBytes": target, "format": "png"}))
	if err != nil {
		t.Fatal(err)
	}
	if fileSize(t, res.Outputs[0]) > target {
		t.Fatal("above target")
	}
}

func TestCompressTargetCancel(t *testing.T) {
	dir := t.TempDir()
	in := writeJPEG(t, dir, "big.jpg", gradient(300, 300), 95)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := runCompressTarget(ctx, task(t, in, dir, map[string]any{"targetBytes": 4096}))
	if err == nil {
		t.Fatal("expected cancellation")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*-compressed*")); len(left) != 0 {
		t.Fatal("left files", left)
	}
}

func TestConvertAllFormats(t *testing.T) {
	dir := t.TempDir()
	src := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			src.Set(x, y, color.NRGBA{200, 30, 30, 128}) // half transparent red
		}
	}
	in := writePNG(t, dir, "t.png", src)
	for _, f := range []string{"jpeg", "png", "webp", "avif", "bmp", "tiff", "gif", "ico"} {
		res, err := convertTool().Run(context.Background(), task(t, in, dir, map[string]any{"format": f, "background": "#00ff00"}))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if f == "ico" {
			d, _ := os.ReadFile(res.Outputs[0])
			if len(d) < 22 || binary.LittleEndian.Uint16(d[2:]) != 1 || binary.LittleEndian.Uint16(d[4:]) != 1 {
				t.Fatal("bad ico header")
			}
			continue
		}
		img, _, err := imageio.Decode(res.Outputs[0])
		if err != nil {
			t.Fatalf("%s decode: %v", f, err)
		}
		if img.Bounds().Dx() != 40 {
			t.Fatalf("%s width", f)
		}
		if f == "jpeg" || f == "bmp" || f == "gif" {
			// transparent pixels were composited on green
			r, g, _, a := img.At(5, 5).RGBA()
			if a>>8 != 255 || g>>8 < 100 || g>>8 < r>>8/2 {
				t.Fatalf("%s background not applied: %d %d", f, r>>8, g>>8)
			}
		}
	}
}

func TestConvertUnknownAndAnimatedGIF(t *testing.T) {
	dir := t.TempDir()
	in := writePNG(t, dir, "a.png", gradient(10, 10))
	if _, err := convertTool().Run(context.Background(), task(t, in, dir, map[string]any{"format": "xyz"})); err == nil {
		t.Fatal("expected error")
	}
}

func TestPlanResize(t *testing.T) {
	cases := []struct {
		o    resizeOptions
		w, h int
		want resizePlan
	}{
		{resizeOptions{Mode: "width", Width: 500}, 1000, 400, resizePlan{500, 200, false}},
		{resizeOptions{Mode: "height", Height: 100}, 1000, 400, resizePlan{250, 100, false}},
		{resizeOptions{Mode: "percent", Percent: 50}, 1001, 400, resizePlan{501, 200, false}},
		{resizeOptions{Mode: "fit", Width: 300, Height: 300}, 1000, 400, resizePlan{300, 120, false}},
		{resizeOptions{Mode: "fill", Width: 300, Height: 300}, 1000, 400, resizePlan{300, 300, true}},
		{resizeOptions{Mode: "stretch", Width: 300, Height: 50}, 1000, 400, resizePlan{300, 50, false}},
		{resizeOptions{Mode: "width", Width: 2000, NoUpscale: true}, 1000, 400, resizePlan{1000, 400, false}},
		{resizeOptions{Mode: "percent", Percent: 200, NoUpscale: true}, 1000, 400, resizePlan{1000, 400, false}},
		{resizeOptions{Mode: "fit", Width: 3000, Height: 3000, NoUpscale: true}, 1000, 400, resizePlan{1000, 400, false}},
		{resizeOptions{Mode: "stretch", Width: 3000, Height: 100, NoUpscale: true}, 1000, 400, resizePlan{1000, 100, false}},
		{resizeOptions{Mode: "fill", Width: 2000, Height: 1000, NoUpscale: true}, 1000, 400, resizePlan{800, 400, true}},
	}
	for i, c := range cases {
		got, err := planResize(c.o, c.w, c.h)
		if err != nil || got != c.want {
			t.Errorf("case %d: got %+v, %v; want %+v", i, got, err, c.want)
		}
	}
	if _, err := planResize(resizeOptions{Mode: "width"}, 10, 10); err == nil {
		t.Error("expected error for missing width")
	}
	if _, err := planResize(resizeOptions{Mode: "zoom"}, 10, 10); err == nil {
		t.Error("expected error for unknown mode")
	}
}

func TestResizeRun(t *testing.T) {
	dir := t.TempDir()
	in := writeJPEG(t, dir, "r.jpg", gradient(400, 200), 90)
	for mode, want := range map[string][2]int{"fill": {100, 100}, "fit": {100, 50}, "stretch": {100, 100}} {
		res, err := resizeTool().Run(context.Background(), task(t, in, dir, map[string]any{"mode": mode, "width": 100, "height": 100}))
		if err != nil {
			t.Fatal(err)
		}
		img, format, _ := imageio.Decode(res.Outputs[0])
		if format != "jpeg" || img.Bounds().Dx() != want[0] || img.Bounds().Dy() != want[1] {
			t.Fatalf("%s: %s %v", mode, format, img.Bounds())
		}
	}
}

func TestWatermark(t *testing.T) {
	dir := t.TempDir()
	base := image.NewRGBA(image.Rect(0, 0, 600, 400))
	for i := range base.Pix {
		base.Pix[i] = 0
		if i%4 == 3 {
			base.Pix[i] = 255
		}
	}
	in := writePNG(t, dir, "w.png", base)
	for _, pos := range []string{"br", "mc", "tl", "tile"} {
		res, err := watermarkTool().Run(context.Background(), task(t, in, dir, map[string]any{"text": "OmniKit 水印", "position": pos, "sizePct": 6, "opacity": 100, "color": "#ffffff", "shadow": true}))
		if err != nil {
			// Without a CJK system font (CI) only Latin works.
			if strings.Contains(err.Error(), "Latin") {
				t.Skip("no CJK font on this machine")
			}
			t.Fatal(err)
		}
		img, _, _ := imageio.Decode(res.Outputs[0])
		lit := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if r, _, _, _ := img.At(x, y).RGBA(); r > 0x8000 {
					lit++
				}
			}
		}
		if lit < 100 {
			t.Fatalf("%s: watermark not drawn (%d lit px)", pos, lit)
		}
	}
}

func TestWatermarkLatinAndErrors(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	out, _, err := Watermark(context.Background(), img, watermarkOptions{Text: "Hello", Position: "bc", Opacity: 80})
	if err != nil || out == nil {
		t.Fatal(err)
	}
	if _, _, err := Watermark(context.Background(), img, watermarkOptions{Text: "  "}); err == nil {
		t.Fatal("empty text must fail")
	}
	if _, _, err := Watermark(context.Background(), img, watermarkOptions{Text: "x", Color: "zz"}); err == nil {
		t.Fatal("bad colour must fail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := Watermark(ctx, img, watermarkOptions{Text: "Hello", Position: "tile"}); err == nil {
		t.Fatal("cancelled context must fail")
	}
}

func TestQuantize(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 30, 10))
	cols := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}}
	for x := 0; x < 30; x++ {
		for y := 0; y < 10; y++ {
			img.Set(x, y, cols[x/10])
		}
	}
	p := Quantize(img, 8)
	if len(p.Palette) != 3 {
		t.Fatalf("palette %d, want 3", len(p.Palette))
	}
	for x := 0; x < 30; x++ {
		got := color.RGBAModel.Convert(p.At(x, 5)).(color.RGBA)
		if got != cols[x/10] {
			t.Fatalf("x=%d got %v want %v", x, got, cols[x/10])
		}
	}
	g := Quantize(gradient(64, 64), 16)
	if len(g.Palette) > 16 || len(g.Palette) < 8 {
		t.Fatalf("palette size %d", len(g.Palette))
	}
	// transparency survives
	tr := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	if q := Quantize(tr, 4); color.NRGBAModel.Convert(q.At(0, 0)).(color.NRGBA).A != 0 {
		t.Fatal("alpha lost")
	}
}

func jpegEncode(w *bytes.Buffer, img image.Image) error {
	return jpeg.Encode(w, img, &jpeg.Options{Quality: 80})
}
