package imagetools

import (
	"image"
	"image/color"
	"sort"

	"golang.org/x/image/draw"
)

type qEntry struct {
	key        uint32
	n          uint64
	r, g, b, a uint64 // sums of the real channel values (non-premultiplied)
}

type qBox struct {
	e []qEntry
}

func (b qBox) count() uint64 {
	var n uint64
	for _, e := range b.e {
		n += e.n
	}
	return n
}

func (e qEntry) ch(c int) float64 {
	n := float64(e.n)
	switch c {
	case 0:
		return float64(e.r) / n
	case 1:
		return float64(e.g) / n
	case 2:
		return float64(e.b) / n
	}
	return float64(e.a) / n
}

// widest returns the channel with the largest range and that range.
func (b qBox) widest() (int, float64) {
	best, bestRange := 0, -1.0
	for c := 0; c < 4; c++ {
		lo, hi := 1e9, -1.0
		for _, e := range b.e {
			v := e.ch(c)
			lo, hi = min(lo, v), max(hi, v)
		}
		if hi-lo > bestRange {
			best, bestRange = c, hi-lo
		}
	}
	return best, bestRange
}

// Quantize reduces img to at most n colours (n in 2..256) with median cut and
// Floyd–Steinberg dithering. Transparency is kept as palette alpha.
func Quantize(img image.Image, n int) *image.Paletted {
	if n < 2 {
		n = 2
	}
	if n > 256 {
		n = 256
	}
	b := img.Bounds()
	hist := map[uint32]*qEntry{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			key := uint32(c.A>>4)<<15 | uint32(c.R>>3)<<10 | uint32(c.G>>3)<<5 | uint32(c.B>>3)
			e := hist[key]
			if e == nil {
				e = &qEntry{key: key}
				hist[key] = e
			}
			e.n++
			e.r += uint64(c.R)
			e.g += uint64(c.G)
			e.b += uint64(c.B)
			e.a += uint64(c.A)
		}
	}
	entries := make([]qEntry, 0, len(hist))
	for _, e := range hist {
		entries = append(entries, *e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].key < entries[j].key }) // deterministic

	boxes := []qBox{{e: entries}}
	for len(boxes) < n {
		// Split the box with the most pixels among those that can still be split.
		bi, bestN := -1, uint64(0)
		for i, bx := range boxes {
			if len(bx.e) < 2 {
				continue
			}
			if c := bx.count(); c > bestN {
				bi, bestN = i, c
			}
		}
		if bi < 0 {
			break
		}
		bx := boxes[bi]
		ch, _ := bx.widest()
		sort.Slice(bx.e, func(i, j int) bool { return bx.e[i].ch(ch) < bx.e[j].ch(ch) })
		half := bx.count() / 2
		var acc uint64
		cut := 1
		for i, e := range bx.e {
			acc += e.n
			if acc >= half {
				cut = i + 1
				break
			}
		}
		if cut >= len(bx.e) {
			cut = len(bx.e) - 1
		}
		boxes[bi] = qBox{e: bx.e[:cut]}
		boxes = append(boxes, qBox{e: bx.e[cut:]})
	}

	pal := make(color.Palette, 0, len(boxes))
	for _, bx := range boxes {
		var r, g, bl, a, cnt uint64
		for _, e := range bx.e {
			r += e.r
			g += e.g
			bl += e.b
			a += e.a
			cnt += e.n
		}
		pal = append(pal, color.NRGBA{uint8((r + cnt/2) / cnt), uint8((g + cnt/2) / cnt), uint8((bl + cnt/2) / cnt), uint8((a + cnt/2) / cnt)})
	}
	dst := image.NewPaletted(b, pal)
	draw.FloydSteinberg.Draw(dst, b, img, b.Min)
	return dst
}

// medianQuantizer adapts Quantize for image/gif.
type medianQuantizer struct{}

func (medianQuantizer) Quantize(p color.Palette, m image.Image) color.Palette {
	n := cap(p) - len(p)
	if n < 2 {
		n = 256
	}
	return Quantize(m, n).Palette
}
