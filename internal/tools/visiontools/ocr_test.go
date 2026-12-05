package visiontools

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func TestPixelBox(t *testing.T) {
	// Vision: origin bottom-left. A box at the very top-left quarter of a 200x100 image.
	got := pixelBox(0, 0.5, 0.5, 0.5, 200, 100)
	want := Box{X: 0, Y: 0, W: 100, H: 50}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	// Bottom-right quarter.
	if got := pixelBox(0.5, 0, 0.5, 0.5, 200, 100); got != (Box{X: 100, Y: 50, W: 100, H: 50}) {
		t.Fatalf("bottom-right: %+v", got)
	}
	// Out-of-range values are clamped.
	if got := pixelBox(-0.1, -0.1, 1.5, 1.5, 100, 100); got.X != 0 || got.Y != 0 || got.W > 100 || got.H > 100 {
		t.Fatalf("clamp: %+v", got)
	}
}

func TestLinesFromRawOrderAndEmpty(t *testing.T) {
	raw := []rawLine{
		{Text: "second", X: 0.1, Y: 0.4, W: 0.5, H: 0.1},
		{Text: "  ", X: 0, Y: 0, W: 1, H: 1},
		{Text: "first right", X: 0.6, Y: 0.8, W: 0.3, H: 0.1},
		{Text: "first left", X: 0.1, Y: 0.805, W: 0.4, H: 0.1},
	}
	ls := linesFromRaw(raw, 1000, 1000)
	var got []string
	for _, l := range ls {
		got = append(got, l.Text)
	}
	want := []string{"first left", "first right", "second"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("order: %v", got)
	}
}

func mk(text string, y, h int) Line { return Line{Text: text, Box: Box{Y: y, H: h, W: 100}} }

func TestJoinParagraphs(t *testing.T) {
	cases := []struct {
		name string
		in   []Line
		want string
	}{
		{"empty", nil, ""},
		{"english joins with space", []Line{mk("Hello", 0, 20), mk("world", 22, 20)}, "Hello world"},
		{"cjk joins without space", []Line{mk("今天天气", 0, 20), mk("很好。", 22, 20)}, "今天天气很好。"},
		{"cjk to latin", []Line{mk("使用", 0, 20), mk("OmniKit", 22, 20)}, "使用OmniKit"},
		{"gap starts paragraph", []Line{mk("one", 0, 20), mk("two", 60, 20)}, "one\n\ntwo"},
		{"hyphen break keeps hyphen", []Line{mk("inter-", 0, 20), mk("national", 22, 20)}, "inter-national"},
		{"lone dash keeps space", []Line{mk("a -", 0, 20), mk("b", 22, 20)}, "a - b"},
		{"emoji ok", []Line{mk("hi 😀", 0, 20), mk("there", 22, 20)}, "hi 😀 there"},
	}
	for _, c := range cases {
		if got := JoinParagraphs(c.in); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
	if got := JoinLines([]Line{mk("a", 0, 1), mk("b", 2, 1)}); got != "a\nb" {
		t.Errorf("JoinLines: %q", got)
	}
}

func TestOptionsNormalize(t *testing.T) {
	o := OcrOptions{Level: "weird", Join: "x", Languages: []string{"en-US", " ", "bad,tag", "zh-Hans"}}
	o.normalize()
	if o.Level != "accurate" || o.Join != "lines" || len(o.Languages) != 2 {
		t.Fatalf("%+v", o)
	}
}

// drawText renders black text on white using the Go font.
func drawText(t testing.TB, text string, size float64, w, h int) *image.RGBA {
	t.Helper()
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	d := font.Drawer{Dst: img, Src: image.NewUniform(color.Black), Face: face, Dot: fixed.P(20, h/2+int(size/3))}
	d.DrawString(text)
	return img
}
