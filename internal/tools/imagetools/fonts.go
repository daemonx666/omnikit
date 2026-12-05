package imagetools

import (
	"os"
	"runtime"
	"sync"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// systemFontFiles lists candidate font files by platform, best CJK coverage first.
func systemFontFiles() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/System/Library/Fonts/PingFang.ttc",
			"/System/Library/Fonts/STHeiti Medium.ttc",
			"/System/Library/Fonts/STHeiti Light.ttc",
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
			"/Library/Fonts/Arial Unicode.ttf",
			"/System/Library/Fonts/Supplemental/Arial.ttf",
		}
	case "windows":
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		var out []string
		for _, n := range []string{"msyh.ttc", "msyh.ttf", "simhei.ttf", "simsun.ttc", "arial.ttf"} {
			out = append(out, root+`\Fonts\`+n)
		}
		return out
	}
	return []string{
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	}
}

type fontEntry struct {
	fonts []*sfnt.Font
}

var (
	fontMu    sync.Mutex
	fontCache = map[string]*fontEntry{}
)

// parseFontFile parses a .ttf/.otf/.ttc, caching the result.
func parseFontFile(path string) []*sfnt.Font {
	fontMu.Lock()
	defer fontMu.Unlock()
	if e, ok := fontCache[path]; ok {
		return e.fonts
	}
	e := &fontEntry{}
	fontCache[path] = e
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if col, err := opentype.ParseCollection(data); err == nil {
		for i := 0; i < col.NumFonts(); i++ {
			if f, err := col.Font(i); err == nil {
				e.fonts = append(e.fonts, f)
			}
		}
	}
	return e.fonts
}

func covers(f *sfnt.Font, text string) bool {
	var b sfnt.Buffer
	for _, r := range text {
		if r == ' ' || r == '\n' || r == '\t' {
			continue
		}
		if g, err := f.GlyphIndex(&b, r); err != nil || g == 0 {
			return false
		}
	}
	return true
}

var (
	goFontOnce sync.Once
	goFont     *sfnt.Font
)

// pickFont returns a font that covers every character of text. latinOnly is true when it
// had to fall back to the built-in Latin font (Go Regular), which may not cover text.
func pickFont(text string) (f *sfnt.Font, latinOnly bool) {
	for _, p := range systemFontFiles() {
		for _, c := range parseFontFile(p) {
			if covers(c, text) {
				return c, false
			}
		}
	}
	goFontOnce.Do(func() { goFont, _ = opentype.Parse(goregular.TTF) })
	return goFont, true
}
