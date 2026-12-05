package imagetools

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"golang.org/x/image/draw"
)

type appIconOptions struct {
	Targets      []string `json:"targets"`      // icns ico apple android favicon (empty = all)
	Padding      float64  `json:"padding"`      // % of the canvas kept free on each side, 0..40
	Background   string   `json:"background"`   // "" = transparent
	CornerRadius float64  `json:"cornerRadius"` // % of the side, 0 = square (off); ~22 for iOS style
}

const masterSize = 1024

// iconMaster draws src onto a size×size canvas (contain, centred) with padding, background and rounded corners.
func iconMaster(src image.Image, size int, padPct float64, bg color.NRGBA, radiusPct float64) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	if bg.A > 0 {
		draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	}
	pad := math.Min(math.Max(padPct, 0), 40) / 100
	inner := float64(size) * (1 - 2*pad)
	b := src.Bounds()
	k := math.Min(inner/float64(b.Dx()), inner/float64(b.Dy()))
	w, h := max(1, int(float64(b.Dx())*k+0.5)), max(1, int(float64(b.Dy())*k+0.5))
	x, y := (size-w)/2, (size-h)/2
	var s draw.Scaler = draw.CatmullRom
	s.Scale(dst, image.Rect(x, y, x+w, y+h), src, b, draw.Over, nil)
	if radiusPct > 0 {
		roundCorners(dst, math.Min(radiusPct, 50)/100*float64(size))
	}
	return dst
}

// roundCorners clears the pixels outside a rounded square of corner radius r (anti-aliased).
func roundCorners(img *image.RGBA, r float64) {
	n := img.Rect.Dx()
	ri := int(math.Ceil(r))
	apply := func(x, y int, cx, cy float64) {
		d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
		a := math.Min(1, math.Max(0, r-d+0.5))
		if a >= 1 {
			return
		}
		i := img.PixOffset(x, y)
		for c := 0; c < 4; c++ {
			img.Pix[i+c] = uint8(float64(img.Pix[i+c])*a + 0.5)
		}
	}
	for y := 0; y < ri; y++ {
		for x := 0; x < ri; x++ {
			apply(x, y, r, r)
			apply(n-1-x, y, float64(n)-r, r)
			apply(x, n-1-y, r, float64(n)-r)
			apply(n-1-x, n-1-y, float64(n)-r, float64(n)-r)
		}
	}
}

type iconSet struct {
	ctx    context.Context
	master *image.RGBA // with background/radius, for most targets
	square *image.RGBA // opaque, square: iOS App Store rules
	cache  map[string][]byte
}

func (s *iconSet) png(m *image.RGBA, key string, size int) ([]byte, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	ck := fmt.Sprintf("%s%d", key, size)
	if d, ok := s.cache[ck]; ok {
		return d, nil
	}
	img := image.Image(m)
	if size != m.Rect.Dx() {
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), m, m.Rect, draw.Src, nil)
		img = dst
	}
	d, err := pngBytes(img)
	if err != nil {
		return nil, err
	}
	s.cache[ck] = d
	return d, nil
}

func (s *iconSet) std(size int) ([]byte, error) { return s.png(s.master, "m", size) }
func (s *iconSet) ios(size int) ([]byte, error) { return s.png(s.square, "s", size) }

// ICNS entry types: PNG-encoded.
var icnsTypes = []struct {
	typ  string
	size int
}{
	{"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024},
	{"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512},
}

func buildICNS(get func(int) ([]byte, error)) ([]byte, error) {
	var body bytes.Buffer
	for _, e := range icnsTypes {
		d, err := get(e.size)
		if err != nil {
			return nil, err
		}
		body.WriteString(e.typ)
		binary.Write(&body, binary.BigEndian, uint32(8+len(d)))
		body.Write(d)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

type appleImage struct {
	Filename string `json:"filename"`
	Idiom    string `json:"idiom"`
	Scale    string `json:"scale"`
	Size     string `json:"size"`
	Role     string `json:"role,omitempty"`
}

// appleSpecs: idiom, point size, scales.
var appleSpecs = []struct {
	idiom  string
	size   float64
	scales []int
}{
	{"iphone", 20, []int{2, 3}}, {"iphone", 29, []int{2, 3}}, {"iphone", 40, []int{2, 3}}, {"iphone", 60, []int{2, 3}},
	{"ipad", 20, []int{1, 2}}, {"ipad", 29, []int{1, 2}}, {"ipad", 40, []int{1, 2}}, {"ipad", 76, []int{1, 2}},
	{"ipad", 83.5, []int{2}},
	{"ios-marketing", 1024, []int{1}},
	{"mac", 16, []int{1, 2}}, {"mac", 32, []int{1, 2}}, {"mac", 128, []int{1, 2}}, {"mac", 256, []int{1, 2}}, {"mac", 512, []int{1, 2}},
}

func fmtPt(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%d", int(v))
	}
	return fmt.Sprintf("%g", v)
}

// writeAppleSet writes the PNGs and Contents.json into dir.
func writeAppleSet(dir string, s *iconSet) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var images []appleImage
	for _, sp := range appleSpecs {
		for _, sc := range sp.scales {
			px := int(math.Round(sp.size * float64(sc)))
			name := fmt.Sprintf("%s-%sx%s@%dx.png", sp.idiom, fmtPt(sp.size), fmtPt(sp.size), sc)
			var d []byte
			var err error
			if sp.idiom == "mac" {
				d, err = s.std(px)
			} else {
				d, err = s.ios(px)
			}
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, name), d, 0o644); err != nil {
				return err
			}
			images = append(images, appleImage{Filename: name, Idiom: sp.idiom, Scale: fmt.Sprintf("%dx", sc), Size: fmtPt(sp.size) + "x" + fmtPt(sp.size)})
		}
	}
	contents := map[string]any{"images": images, "info": map[string]any{"author": "omnikit", "version": 1}}
	j, err := json.MarshalIndent(contents, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "Contents.json"), append(j, '\n'), 0o644)
}

var androidDensities = []struct {
	name string
	px   int
}{{"mdpi", 48}, {"hdpi", 72}, {"xhdpi", 96}, {"xxhdpi", 144}, {"xxxhdpi", 192}}

var faviconSizes = []struct {
	name string
	px   int
}{{"favicon-16x16.png", 16}, {"favicon-32x32.png", 32}, {"apple-touch-icon.png", 180}, {"android-chrome-192x192.png", 192}, {"android-chrome-512x512.png", 512}}

var icoSizes = []int{16, 24, 32, 48, 64, 128, 256}

func appIconTool() jobs.Tool {
	return jobs.Tool{ID: "image.app-icon", Mode: jobs.Each, Run: runAppIcon}
}

func runAppIcon(ctx context.Context, t *jobs.Task) (res jobs.Result, err error) {
	var o appIconOptions
	if err := t.Decode(&o); err != nil {
		return jobs.Result{}, err
	}
	want := map[string]bool{}
	for _, tg := range o.Targets {
		want[tg] = true
	}
	if len(want) == 0 {
		for _, tg := range []string{"icns", "ico", "apple", "android", "favicon"} {
			want[tg] = true
		}
	}
	bg, err := parseColor(o.Background, color.NRGBA{})
	if err != nil {
		return jobs.Result{}, err
	}
	s, err := load(ctx, t.Input)
	if err != nil {
		return jobs.Result{}, err
	}
	small := min(s.w(), s.h()) < 512
	ratio := float64(s.w()) / float64(s.h())
	notSquare := ratio < 0.95 || ratio > 1.05

	set := &iconSet{ctx: ctx, cache: map[string][]byte{}}
	set.master = iconMaster(s.img, masterSize, o.Padding, bg, o.CornerRadius)
	sqBG := bg
	if sqBG.A == 0 {
		sqBG = white
	}
	sqBG.A = 255
	set.square = iconMaster(s.img, masterSize, o.Padding, sqBG, 0)
	t.Progress(0.2)

	base := filepath.Base(t.Input)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	dir := t.Out.Dir(t.Input)
	var final string
	for i := 1; ; i++ { // outpath.Free would split "my.logo-icons" at the dot, so pick the name here
		name := stem + "-icons"
		if i > 1 {
			name = fmt.Sprintf("%s-icons (%d)", stem, i)
		}
		p := filepath.Join(dir, name)
		got := outpath.Free(p)
		if got == p {
			final = p
			break
		}
		outpath.Release(got)
	}
	tmp, err := os.MkdirTemp(dir, ".omnikit-icons-*")
	if err != nil {
		outpath.Release(final)
		return jobs.Result{}, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(tmp)
			outpath.Release(final)
		}
	}()
	write := func(rel string, data []byte) error {
		p := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.WriteFile(p, data, 0o644)
	}

	add := func(rel string, data []byte) error {
		return write(rel, data)
	}
	if want["icns"] {
		d, e := buildICNS(set.std)
		if e != nil {
			return jobs.Result{}, e
		}
		if err = add("icon.icns", d); err != nil {
			return jobs.Result{}, err
		}
	}
	if want["ico"] {
		var entries []icoEntry
		for _, px := range icoSizes {
			d, e := set.std(px)
			if e != nil {
				return jobs.Result{}, e
			}
			entries = append(entries, icoEntry{w: px, h: px, png: d})
		}
		if err = add("icon.ico", buildICO(entries)); err != nil {
			return jobs.Result{}, err
		}
	}
	t.Progress(0.5)
	if want["apple"] {
		if err = writeAppleSet(filepath.Join(tmp, "AppIcon.appiconset"), set); err != nil {
			return jobs.Result{}, err
		}
	}
	if want["android"] {
		for _, d := range androidDensities {
			data, e := set.std(d.px)
			if e != nil {
				return jobs.Result{}, e
			}
			if err = add(filepath.Join("android", "mipmap-"+d.name, "ic_launcher.png"), data); err != nil {
				return jobs.Result{}, err
			}
		}
		data, e := set.std(512)
		if e != nil {
			return jobs.Result{}, e
		}
		if err = add(filepath.Join("android", "ic_launcher-playstore.png"), data); err != nil {
			return jobs.Result{}, err
		}
	}
	if want["favicon"] {
		for _, f := range faviconSizes {
			data, e := set.std(f.px)
			if e != nil {
				return jobs.Result{}, e
			}
			if err = add(filepath.Join("favicon", f.name), data); err != nil {
				return jobs.Result{}, err
			}
		}
	}
	if err = ctx.Err(); err != nil {
		return jobs.Result{}, err
	}
	if _, serr := os.Lstat(final); serr == nil {
		err = errors.New(filepath.Base(final) + " already exists")
		return jobs.Result{}, err
	}
	if err = os.Rename(tmp, final); err != nil {
		return jobs.Result{}, err
	}
	outpath.Release(final)
	return jobs.Result{Outputs: []string{final}, OutSize: dirSize(final), Note: fmt.Sprintf("%d×%d", s.w(), s.h()),
		Data: map[string]any{"small": small, "notSquare": notSquare}}, nil
}

func dirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, e := d.Info(); e == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}
