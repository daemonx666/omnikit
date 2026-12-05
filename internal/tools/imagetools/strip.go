package imagetools

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"sort"
	"strings"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/daemonx666/omnikit/internal/jobs"
)

// Orientation policy: by default every orientation hint is removed together with the rest of
// EXIF (the pixels are not touched, so the picture may then show sideways in some viewers).
// With "keepOrientation" a minimal EXIF block that holds only the Orientation tag is written
// back. This is lossless: no pixel is ever re-encoded.

type stripOptions struct {
	KeepOrientation bool `json:"keepOrientation"`
}

// StripReport lists what was removed, e.g. {"GPS","EXIF","XMP"}.
type StripReport map[string]bool

func (r StripReport) List() string {
	order := []string{"GPS", "EXIF", "XMP", "IPTC", "Comment", "Text", "Time", "Other"}
	var out []string
	for _, k := range order {
		if r[k] {
			out = append(out, k)
		}
	}
	return strings.Join(out, ", ")
}

// minimalExif builds a TIFF block holding only Orientation (big endian). withHeader adds "Exif\0\0".
func minimalExif(orientation int, withHeader bool) []byte {
	var b bytes.Buffer
	if withHeader {
		b.WriteString("Exif\x00\x00")
	}
	b.WriteString("MM\x00\x2A\x00\x00\x00\x08") // header, IFD0 at offset 8
	binary.Write(&b, binary.BigEndian, uint16(1))
	binary.Write(&b, binary.BigEndian, uint16(0x0112))
	binary.Write(&b, binary.BigEndian, uint16(3)) // SHORT
	binary.Write(&b, binary.BigEndian, uint32(1))
	binary.Write(&b, binary.BigEndian, uint16(orientation))
	b.Write([]byte{0, 0})
	binary.Write(&b, binary.BigEndian, uint32(0)) // no next IFD
	return b.Bytes()
}

// exifHasGPS reports whether the TIFF block's IFD0 has a GPS pointer (tag 0x8825).
func exifHasGPS(t []byte) bool {
	if len(t) < 8 {
		return false
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return false
	}
	off := int(bo.Uint32(t[4:]))
	if off < 8 || off+2 > len(t) {
		return false
	}
	n := int(bo.Uint16(t[off:]))
	for k := 0; k < n; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return false
		}
		if bo.Uint16(t[e:]) == 0x8825 {
			return true
		}
	}
	return false
}

func exifPayload(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte("Exif\x00\x00"))
}

// StripJPEG removes metadata from a JPEG without re-encoding.
func StripJPEG(data []byte, keepOrientation bool) ([]byte, StripReport, error) {
	segs, rest, err := splitJPEG(data)
	if err != nil {
		return nil, nil, err
	}
	rep := StripReport{}
	orientation := 1
	var out bytes.Buffer
	out.Write([]byte{0xFF, 0xD8})
	var kept []jseg
	for _, s := range segs {
		switch {
		case s.isEXIF():
			rep["EXIF"] = true
			t := exifPayload(s.body)
			if exifHasGPS(t) {
				rep["GPS"] = true
			}
			if _, o, _ := imageio.TIFFOrientation(t); o > 1 {
				orientation = o
			}
		case s.isXMP():
			rep["XMP"] = true
		case s.marker == 0xE1:
			rep["XMP"] = true // extended XMP and other APP1 payloads
		case s.marker == 0xED:
			rep["IPTC"] = true
		case s.marker == 0xFE:
			rep["Comment"] = true
		case s.marker == 0xE2 && !s.isICC():
			rep["Other"] = true
		case s.marker == 0xE3 || (s.marker >= 0xE4 && s.marker <= 0xEC) || s.marker == 0xEF:
			rep["Other"] = true
		default:
			kept = append(kept, s)
		}
	}
	// APP0 (JFIF) must stay first; the orientation block follows it.
	i := 0
	for i < len(kept) && kept[i].marker == 0xE0 {
		out.Write(kept[i].bytes())
		i++
	}
	if keepOrientation && orientation > 1 {
		out.Write(jseg{marker: 0xE1, body: minimalExif(orientation, true)}.bytes())
	}
	for ; i < len(kept); i++ {
		out.Write(kept[i].bytes())
	}
	out.Write(rest)
	return out.Bytes(), rep, nil
}

var pngSig = []byte("\x89PNG\r\n\x1a\n")

func pngChunk(typ string, body []byte) []byte {
	out := make([]byte, 8, 12+len(body))
	binary.BigEndian.PutUint32(out, uint32(len(body)))
	copy(out[4:], typ)
	out = append(out, body...)
	crc := crc32.ChecksumIEEE(out[4:])
	return binary.BigEndian.AppendUint32(out, crc)
}

// StripPNG removes eXIf and text chunks (tEXt, iTXt, zTXt) and tIME; iCCP and everything else stays.
func StripPNG(data []byte, keepOrientation bool) ([]byte, StripReport, error) {
	if !bytes.HasPrefix(data, pngSig) {
		return nil, nil, errors.New("not a PNG file")
	}
	rep := StripReport{}
	orientation := 1
	var out bytes.Buffer
	out.Write(pngSig)
	i := len(pngSig)
	sawIEND := false
	var ihdr []byte
	var rest bytes.Buffer
	for i+12 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[i:]))
		if n < 0 || i+12+n > len(data) {
			return nil, nil, errors.New("damaged PNG")
		}
		typ := string(data[i+4 : i+8])
		chunk := data[i : i+12+n]
		body := data[i+8 : i+8+n]
		i += 12 + n
		switch typ {
		case "eXIf":
			rep["EXIF"] = true
			if exifHasGPS(body) {
				rep["GPS"] = true
			}
			if _, o, _ := imageio.TIFFOrientation(body); o > 1 {
				orientation = o
			}
		case "iTXt":
			if bytes.HasPrefix(body, []byte("XML:com.adobe.xmp")) {
				rep["XMP"] = true
			} else {
				rep["Text"] = true
			}
		case "tEXt", "zTXt":
			rep["Text"] = true
		case "tIME":
			rep["Time"] = true
		case "IHDR":
			ihdr = chunk
		default:
			rest.Write(chunk)
		}
		if typ == "IEND" {
			sawIEND = true
			break
		}
	}
	if !sawIEND || ihdr == nil {
		return nil, nil, errors.New("damaged PNG")
	}
	out.Write(ihdr)
	if keepOrientation && orientation > 1 {
		out.Write(pngChunk("eXIf", minimalExif(orientation, false)))
	}
	out.Write(rest.Bytes())
	return out.Bytes(), rep, nil
}

// StripWebP removes EXIF and XMP chunks, fixes the RIFF size and the VP8X flags.
func StripWebP(data []byte, keepOrientation bool) ([]byte, StripReport, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, nil, errors.New("not a WebP file")
	}
	end := 8 + int(binary.LittleEndian.Uint32(data[4:]))
	if end > len(data) || end < 12 {
		end = len(data)
	}
	rep := StripReport{}
	orientation := 1
	var body bytes.Buffer
	vp8xAt := -1
	i := 12
	for i+8 <= end {
		typ := string(data[i : i+4])
		n := int(binary.LittleEndian.Uint32(data[i+4:]))
		if i+8+n > end {
			return nil, nil, errors.New("damaged WebP")
		}
		payload := data[i+8 : i+8+n]
		padded := n + n%2
		next := min(i+8+padded, end)
		switch typ {
		case "EXIF":
			rep["EXIF"] = true
			t := exifPayload(payload)
			if exifHasGPS(t) {
				rep["GPS"] = true
			}
			if _, o, _ := imageio.TIFFOrientation(t); o > 1 {
				orientation = o
			}
		case "XMP ":
			rep["XMP"] = true
		default:
			if typ == "VP8X" {
				vp8xAt = body.Len()
			}
			body.Write(data[i:next])
			if n%2 == 1 && next == i+8+n { // chunk ended the file without pad byte
				body.WriteByte(0)
			}
		}
		i = next
	}
	b := body.Bytes()
	if vp8xAt >= 0 && vp8xAt+9 <= len(b) {
		b[vp8xAt+8] &^= 0x0C // clear EXIF (0x08) and XMP (0x04) flags
		if keepOrientation && orientation > 1 {
			ex := minimalExif(orientation, false)
			b = append(b, "EXIF"...)
			b = binary.LittleEndian.AppendUint32(b, uint32(len(ex)))
			b = append(b, ex...)
			b[vp8xAt+8] |= 0x08
		}
	}
	out := make([]byte, 0, 12+len(b))
	out = append(out, "RIFF"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(4+len(b)))
	out = append(out, "WEBP"...)
	out = append(out, b...)
	return out, rep, nil
}

// stripFile picks the stripper from the file's magic bytes.
func stripFile(data []byte, keepOrientation bool) (out []byte, rep StripReport, ext string, err error) {
	switch {
	case len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8:
		out, rep, err = StripJPEG(data, keepOrientation)
	case bytes.HasPrefix(data, pngSig):
		out, rep, err = StripPNG(data, keepOrientation)
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		out, rep, err = StripWebP(data, keepOrientation)
	default:
		err = errors.New("only JPEG, PNG and WebP are supported")
	}
	return
}

func stripExifTool() jobs.Tool {
	return jobs.Tool{ID: "image.strip-exif", Mode: jobs.Each, Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
		var o stripOptions
		if err := t.Decode(&o); err != nil {
			return jobs.Result{}, err
		}
		fi, err := os.Stat(t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		if fi.Size() > 1<<30 {
			return jobs.Result{}, errors.New("file is too large")
		}
		data, err := os.ReadFile(t.Input)
		if err != nil {
			return jobs.Result{}, err
		}
		out, rep, _, err := stripFile(data, o.KeepOrientation)
		if err != nil {
			return jobs.Result{}, err
		}
		if err := ctx.Err(); err != nil {
			return jobs.Result{}, err
		}
		dst := t.Out.For(t.Input, "-clean", "")
		if err := writeOut(dst, out); err != nil {
			return jobs.Result{}, err
		}
		removed := rep.List()
		keys := make([]string, 0, len(rep))
		for k := range rep {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return jobs.Result{Outputs: []string{dst}, Note: removed, Data: map[string]any{"removed": keys, "none": len(rep) == 0}}, nil
	}}
}
