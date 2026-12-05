package pdftools

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"strconv"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/image/draw"
)

type compressOptions struct {
	// Level: "lossless" (optimize structure and streams only) or "images"
	// (also recompress and downsample embedded JPEG images).
	Level    string `json:"level"`
	Quality  int    `json:"quality"` // JPEG quality 1..100 for Level "images"
	MaxDPI   int    `json:"maxDpi"`  // images displayed above this resolution are downsampled; 0 = keep size
	Password string `json:"password"`
}

// CompressStats says what compression did; it is sent to the front end as Result.Data.
type CompressStats struct {
	Images    int  `json:"images"`    // JPEG images found
	Recoded   int  `json:"recoded"`   // images replaced by a smaller version
	Resized   int  `json:"resized"`   // of those, how many were downsampled
	KeptInput bool `json:"keptInput"` // the result was not smaller, so the original was copied
}

// CompressPDF returns the compressed file, or the input when nothing got smaller.
func CompressPDF(ctx context.Context, data []byte, o compressOptions, progress func(float64)) ([]byte, CompressStats, error) {
	var st CompressStats
	if progress == nil {
		progress = func(float64) {}
	}
	c, err := readContext(ctx, data, o.Password, model.OPTIMIZE)
	if err != nil {
		return nil, st, err
	}
	progress(0.2)
	if o.Level == "images" {
		if err := recompressImages(ctx, c, o, &st, func(f float64) { progress(0.2 + 0.6*f) }); err != nil {
			return nil, st, err
		}
	}
	var buf bytes.Buffer
	if err := api.WriteContext(ctx, c, &buf); err != nil {
		return nil, st, err
	}
	progress(1)
	if buf.Len() >= len(data) {
		st.KeptInput = true
		return data, st, nil
	}
	return buf.Bytes(), st, nil
}

type imgUse struct {
	w, h  float64 // largest displayed size in points
	known bool
}

func recompressImages(ctx context.Context, c *model.Context, o compressOptions, st *CompressStats, progress func(float64)) error {
	q := o.Quality
	if q < 1 || q > 100 {
		q = 75
	}
	uses := map[int]*imgUse{}
	for p := 1; p <= c.PageCount; p++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		scanPageImages(ctx, c, p, uses)
	}
	nr := make([]int, 0, len(c.Table))
	for n := range c.Table {
		nr = append(nr, n)
	}
	for i, n := range nr {
		if err := ctx.Err(); err != nil {
			return err
		}
		progress(float64(i) / float64(len(nr)))
		e := c.Table[n]
		if e == nil || e.Free {
			continue
		}
		sd, ok := e.Object.(types.StreamDict)
		if !ok || !isDCTImage(c, sd) {
			continue
		}
		st.Images++
		newRaw, nw, nh, resized, ok := recodeJPEG(sd, uses[n], q, o.MaxDPI)
		if !ok || len(newRaw) >= len(sd.Raw) {
			continue
		}
		sd.Raw = newRaw
		sd.Content = nil
		l := int64(len(newRaw))
		sd.StreamLength = &l
		sd.Dict.Update("Length", types.Integer(l))
		sd.Dict.Update("Width", types.Integer(nw))
		sd.Dict.Update("Height", types.Integer(nh))
		e.Object = sd
		st.Recoded++
		if resized {
			st.Resized++
		}
	}
	return nil
}

// isDCTImage reports images this tool can safely re-encode: plain DCT, 8 bit,
// device or ICC colour, no colour-key mask, no Decode array.
func isDCTImage(c *model.Context, sd types.StreamDict) bool {
	if sd.Dict.NameEntry("Subtype") == nil || *sd.Dict.NameEntry("Subtype") != "Image" {
		return false
	}
	if len(sd.FilterPipeline) != 1 || sd.FilterPipeline[0].Name != "DCTDecode" || sd.FilterPipeline[0].DecodeParms != nil {
		return false
	}
	if len(sd.Raw) == 0 {
		return false
	}
	if bpc := sd.Dict.IntEntry("BitsPerComponent"); bpc == nil || *bpc != 8 {
		return false
	}
	if _, ok := sd.Dict["Mask"]; ok {
		return false
	}
	if _, ok := sd.Dict["Decode"]; ok {
		return false
	}
	if im, ok := sd.Dict["ImageMask"].(types.Boolean); ok && bool(im) {
		return false
	}
	cs, err := c.Dereference(sd.Dict["ColorSpace"])
	if err != nil {
		return false
	}
	switch v := cs.(type) {
	case types.Name:
		return v == "DeviceRGB" || v == "DeviceGray"
	case types.Array:
		if len(v) == 2 {
			if n, ok := v[0].(types.Name); ok && n == "ICCBased" {
				return true
			}
		}
	}
	return false
}

// recodeJPEG decodes, optionally downsamples and re-encodes a JPEG stream.
func recodeJPEG(sd types.StreamDict, use *imgUse, quality, maxDPI int) (out []byte, w, h int, resized, ok bool) {
	img, err := jpeg.Decode(bytes.NewReader(sd.Raw))
	if err != nil {
		return nil, 0, 0, false, false
	}
	switch img.(type) {
	case *image.YCbCr, *image.Gray:
	default:
		return nil, 0, 0, false, false // CMYK and others: leave alone
	}
	b := img.Bounds()
	w, h = b.Dx(), b.Dy()
	if iw := sd.Dict.IntEntry("Width"); iw == nil || *iw != w {
		return nil, 0, 0, false, false
	}
	if ih := sd.Dict.IntEntry("Height"); ih == nil || *ih != h {
		return nil, 0, 0, false, false
	}
	tw, th := w, h
	if maxDPI > 0 && use != nil && use.known && use.w > 1 && use.h > 1 {
		// Pixels needed to show the largest use at maxDPI.
		needW := int(math.Ceil(use.w / 72 * float64(maxDPI)))
		needH := int(math.Ceil(use.h / 72 * float64(maxDPI)))
		if needW < w && needH < h {
			tw, th = needW, needH
			resized = true
		}
	}
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	var src image.Image = img
	if resized {
		switch img.(type) {
		case *image.Gray:
			dst := image.NewGray(image.Rect(0, 0, tw, th))
			draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
			src = dst
		default:
			dst := image.NewRGBA(image.Rect(0, 0, tw, th))
			draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
			src = dst
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: quality}); err != nil {
		return nil, 0, 0, false, false
	}
	return buf.Bytes(), tw, th, resized, true
}

// scanPageImages records the largest size every image XObject is drawn at on page p.
func scanPageImages(ctx context.Context, c *model.Context, p int, uses map[int]*imgUse) {
	pd, _, inh, err := c.PageDict(ctx, p, true)
	if err != nil {
		return
	}
	res := types.Dict(nil)
	if r, ok := pd["Resources"]; ok {
		res, _ = c.DereferenceDict(r)
	}
	if res == nil && inh != nil {
		res = inh.Resources
	}
	if res == nil {
		return
	}
	xo, err := c.DereferenceDict(res["XObject"])
	if err != nil || xo == nil {
		return
	}
	names := map[string]int{}
	for name, o := range xo {
		if ir, ok := o.(types.IndirectRef); ok {
			names[name] = ir.ObjectNumber.Value()
		}
	}
	content, err := c.PageContent(pd, p)
	if err != nil {
		return
	}
	for name, size := range scanDo(content) {
		if n, ok := names[name]; ok {
			u := uses[n]
			if u == nil {
				u = &imgUse{}
				uses[n] = u
			}
			u.known = true
			u.w = max(u.w, size[0])
			u.h = max(u.h, size[1])
		}
	}
}

type matrix [6]float64

func (m matrix) mul(n matrix) matrix { // m × n (m applied first)
	return matrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

// scanDo walks a content stream tracking the CTM and returns, for every XObject
// name drawn with Do, the largest width and height in points. Images drawn inside
// other XObjects are not seen here (they stay at their size).
func scanDo(s []byte) map[string][2]float64 {
	out := map[string][2]float64{}
	ctm := matrix{1, 0, 0, 1, 0, 0}
	var stack []matrix
	var operands []string
	i := 0
	isSpace := func(b byte) bool { return b == ' ' || b == '\n' || b == '\r' || b == '\t' || b == 0 || b == '\f' }
	isDelim := func(b byte) bool { return bytes.IndexByte([]byte("()<>[]{}/%"), b) >= 0 }
	for i < len(s) {
		b := s[i]
		switch {
		case isSpace(b):
			i++
		case b == '%':
			for i < len(s) && s[i] != '\n' && s[i] != '\r' {
				i++
			}
		case b == '(':
			depth := 0
			for i < len(s) {
				if s[i] == '\\' {
					i += 2
					continue
				}
				if s[i] == '(' {
					depth++
				} else if s[i] == ')' {
					depth--
					if depth == 0 {
						i++
						break
					}
				}
				i++
			}
			operands = append(operands, "(")
		case b == '<' || b == '>' || b == '[' || b == ']' || b == '{' || b == '}':
			if b == '<' && i+1 < len(s) && s[i+1] != '<' {
				for i < len(s) && s[i] != '>' {
					i++
				}
			}
			i++
			operands = append(operands, "x")
			if len(operands) > 64 {
				operands = operands[len(operands)-32:]
			}
		case b == '/':
			j := i + 1
			for j < len(s) && !isSpace(s[j]) && !isDelim(s[j]) {
				j++
			}
			operands = append(operands, string(s[i:j]))
			i = j
		default:
			j := i
			for j < len(s) && !isSpace(s[j]) && !isDelim(s[j]) {
				j++
			}
			tok := string(s[i:j])
			i = j
			if f, err := strconv.ParseFloat(tok, 64); err == nil {
				operands = append(operands, "#"+strconv.FormatFloat(f, 'g', -1, 64))
				continue
			}
			switch tok {
			case "q":
				stack = append(stack, ctm)
			case "Q":
				if n := len(stack); n > 0 {
					ctm = stack[n-1]
					stack = stack[:n-1]
				}
			case "cm":
				if len(operands) >= 6 {
					var m matrix
					okAll := true
					for k := 0; k < 6; k++ {
						o := operands[len(operands)-6+k]
						if len(o) < 2 || o[0] != '#' {
							okAll = false
							break
						}
						m[k], _ = strconv.ParseFloat(o[1:], 64)
					}
					if okAll {
						ctm = m.mul(ctm)
					}
				}
			case "Do":
				if n := len(operands); n > 0 && len(operands[n-1]) > 1 && operands[n-1][0] == '/' {
					name := decodeName(operands[n-1][1:])
					w := math.Hypot(ctm[0], ctm[1])
					h := math.Hypot(ctm[2], ctm[3])
					cur := out[name]
					out[name] = [2]float64{max(cur[0], w), max(cur[1], h)}
				}
			case "BI":
				// Inline image: skip to EI.
				for i < len(s) {
					k := bytes.Index(s[i:], []byte("EI"))
					if k < 0 {
						i = len(s)
						break
					}
					i += k + 2
					if i >= len(s) || isSpace(s[i]) {
						break
					}
				}
			}
			operands = operands[:0]
		}
		if len(operands) > 64 {
			operands = operands[len(operands)-32:]
		}
	}
	return out
}

// decodeName resolves #xx escapes in a PDF name.
func decodeName(s string) string {
	if !bytes.Contains([]byte(s), []byte("#")) {
		return s
	}
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				out = append(out, byte(v))
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

func compressTool() jobs.Tool {
	return jobs.Tool{
		ID:    "pdf.compress",
		Mode:  jobs.Each,
		Heavy: true,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o compressOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			data, err := readPDFFile(t.Input)
			if err != nil {
				return jobs.Result{}, err
			}
			out, st, err := CompressPDF(ctx, data, o, t.Progress)
			if err != nil {
				return jobs.Result{}, err
			}
			path := t.Out.For(t.Input, "-compressed", ".pdf")
			if err := outpath.Write(path, out); err != nil {
				return jobs.Result{}, err
			}
			note := ""
			if st.KeptInput {
				note = "="
			} else if st.Images > 0 {
				note = fmt.Sprintf("%d/%d img", st.Recoded, st.Images)
			}
			return jobs.Result{Outputs: []string{path}, Note: note, Data: st}, nil
		},
	}
}
