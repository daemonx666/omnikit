package imagetools

import (
	"bytes"
	"encoding/binary"
	"errors"

	"github.com/daemonx666/omnikit/internal/imageio"
)

type jseg struct {
	marker byte
	body   []byte // payload without the 2 length bytes
}

// splitJPEG parses the header segments up to (not including) the SOS marker.
// rest starts at the SOS marker (entropy data and EOI follow, copied verbatim).
func splitJPEG(data []byte) (segs []jseg, rest []byte, err error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, nil, errors.New("not a JPEG file")
	}
	i := 2
	for i+2 <= len(data) {
		if data[i] != 0xFF {
			return nil, nil, errors.New("damaged JPEG")
		}
		m := data[i+1]
		if m == 0xFF {
			i++
			continue
		}
		if m == 0xDA {
			return segs, data[i:], nil
		}
		if m == 0xD9 {
			return segs, data[i:], nil
		}
		if m == 0x01 || (m >= 0xD0 && m <= 0xD7) {
			segs = append(segs, jseg{marker: m})
			i += 2
			continue
		}
		if i+4 > len(data) {
			return nil, nil, errors.New("damaged JPEG")
		}
		n := int(binary.BigEndian.Uint16(data[i+2:]))
		if n < 2 || i+2+n > len(data) {
			return nil, nil, errors.New("damaged JPEG")
		}
		segs = append(segs, jseg{marker: m, body: data[i+4 : i+2+n]})
		i += 2 + n
	}
	return nil, nil, errors.New("damaged JPEG")
}

func (s jseg) bytes() []byte {
	if s.body == nil && (s.marker == 0x01 || (s.marker >= 0xD0 && s.marker <= 0xD7)) {
		return []byte{0xFF, s.marker}
	}
	out := make([]byte, 0, len(s.body)+4)
	out = append(out, 0xFF, s.marker, 0, 0)
	binary.BigEndian.PutUint16(out[2:], uint16(len(s.body)+2))
	return append(out, s.body...)
}

func (s jseg) isEXIF() bool {
	return s.marker == 0xE1 && bytes.HasPrefix(s.body, []byte("Exif\x00\x00"))
}
func (s jseg) isXMP() bool {
	return s.marker == 0xE1 && bytes.HasPrefix(s.body, []byte("http://ns.adobe.com/xap/1.0/\x00"))
}
func (s jseg) isICC() bool {
	return s.marker == 0xE2 && bytes.HasPrefix(s.body, []byte("ICC_PROFILE\x00"))
}

// jpegCarryOver returns the metadata segments to put in a re-encoded JPEG:
// the ICC profile always (colours would shift without it); with all=true also EXIF
// (Orientation reset to 1 because pixels are already rotated), XMP and IPTC.
func jpegCarryOver(data []byte, all bool) [][]byte {
	segs, _, err := splitJPEG(data)
	if err != nil {
		return nil
	}
	var out [][]byte
	for _, s := range segs {
		switch {
		case s.isICC():
			out = append(out, s.bytes())
		case all && s.isEXIF():
			body := append([]byte(nil), s.body...)
			if pos, o, bo := imageio.TIFFOrientation(body[6:]); o > 1 {
				bo.PutUint16(body[6+pos:], 1)
			}
			if len(body)+2 <= 0xFFFF {
				out = append(out, jseg{marker: s.marker, body: body}.bytes())
			}
		case all && (s.isXMP() || s.marker == 0xED):
			out = append(out, s.bytes())
		}
	}
	return out
}

// jpegInsert puts extra segments right after SOI (and after an APP0 JFIF header when present).
func jpegInsert(data []byte, extra [][]byte) []byte {
	if len(extra) == 0 || len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return data
	}
	pos := 2
	if data[2] == 0xFF && data[3] == 0xE0 && len(data) > 6 {
		pos = 2 + 2 + int(binary.BigEndian.Uint16(data[4:]))
		if pos > len(data) {
			return data
		}
	}
	var out bytes.Buffer
	out.Write(data[:pos])
	for _, e := range extra {
		out.Write(e)
	}
	out.Write(data[pos:])
	return out.Bytes()
}
