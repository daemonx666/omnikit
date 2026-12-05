package imagetools

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/daemonx666/omnikit/internal/imageio"
	"github.com/gen2brain/webp"
)

// exifWithGPS builds a little-endian TIFF block: Orientation=6 and a GPS IFD pointer.
func exifWithGPS(orientation int) []byte {
	var b bytes.Buffer
	b.WriteString("II*\x00")
	binary.Write(&b, binary.LittleEndian, uint32(8))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	// Orientation
	binary.Write(&b, binary.LittleEndian, []uint16{0x0112, 3})
	binary.Write(&b, binary.LittleEndian, uint32(1))
	binary.Write(&b, binary.LittleEndian, []uint16{uint16(orientation), 0})
	// GPS pointer -> IFD at offset 38
	binary.Write(&b, binary.LittleEndian, []uint16{0x8825, 4})
	binary.Write(&b, binary.LittleEndian, uint32(1))
	binary.Write(&b, binary.LittleEndian, uint32(38))
	binary.Write(&b, binary.LittleEndian, uint32(0)) // next IFD
	// GPS IFD with zero entries
	binary.Write(&b, binary.LittleEndian, uint16(0))
	binary.Write(&b, binary.LittleEndian, uint32(0))
	return b.Bytes()
}

func jpegWithMeta(t *testing.T, orientation int) []byte {
	t.Helper()
	data := func() []byte {
		var buf bytes.Buffer
		img := gradient(64, 48)
		if err := jpegEncode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}()
	exif := append([]byte("Exif\x00\x00"), exifWithGPS(orientation)...)
	icc := append([]byte("ICC_PROFILE\x00\x01\x01"), bytes.Repeat([]byte{7}, 50)...)
	xmp := append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte("<x:xmpmeta/>")...)
	extra := [][]byte{
		jseg{marker: 0xE1, body: exif}.bytes(),
		jseg{marker: 0xE2, body: icc}.bytes(),
		jseg{marker: 0xE1, body: xmp}.bytes(),
		jseg{marker: 0xED, body: []byte("Photoshop 3.0\x00")}.bytes(),
		jseg{marker: 0xFE, body: []byte("comment")}.bytes(),
	}
	return jpegInsert(data, extra)
}

func TestStripJPEG(t *testing.T) {
	data := jpegWithMeta(t, 6)
	if imageio.OrientationFromJPEG(data) != 6 {
		t.Fatal("fixture orientation")
	}
	out, rep, err := StripJPEG(data, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.List() != "GPS, EXIF, XMP, IPTC, Comment" {
		t.Fatalf("report %q", rep.List())
	}
	segs, _, _ := splitJPEG(out)
	var icc bool
	for _, s := range segs {
		if s.isEXIF() || s.isXMP() || s.marker == 0xED || s.marker == 0xFE {
			t.Fatalf("segment %x survived", s.marker)
		}
		icc = icc || s.isICC()
	}
	if !icc {
		t.Fatal("ICC profile must stay")
	}
	if imageio.OrientationFromJPEG(out) != 1 {
		t.Fatal("orientation should be gone")
	}
	// Pixel data identical: everything from SOS on is byte-equal.
	_, restA, _ := splitJPEG(data)
	_, restB, _ := splitJPEG(out)
	if !bytes.Equal(restA, restB) {
		t.Fatal("scan data changed")
	}
	if _, _, err := image.Decode(bytes.NewReader(out)); err != nil {
		t.Fatal(err)
	}

	out2, _, err := StripJPEG(data, true)
	if err != nil {
		t.Fatal(err)
	}
	if imageio.OrientationFromJPEG(out2) != 6 {
		t.Fatal("orientation should be kept")
	}
	segs2, _, _ := splitJPEG(out2)
	for _, s := range segs2 {
		if s.isEXIF() && exifHasGPS(exifPayload(s.body)) {
			t.Fatal("GPS must not survive keepOrientation")
		}
	}
}

func TestStripJPEGNoMetadataAndGarbage(t *testing.T) {
	var buf bytes.Buffer
	jpegEncode(&buf, gradient(16, 16))
	_, rep, err := StripJPEG(buf.Bytes(), false)
	if err != nil || len(rep) != 0 {
		t.Fatal(rep, err)
	}
	if _, _, err := StripJPEG([]byte("nope"), false); err == nil {
		t.Fatal("expected error")
	}
	if _, _, err := StripJPEG(buf.Bytes()[:30], false); err == nil {
		t.Fatal("truncated header must fail")
	}
}

func TestStripPNG(t *testing.T) {
	var buf bytes.Buffer
	png.Encode(&buf, gradient(20, 20))
	raw := buf.Bytes()
	// Insert chunks after IHDR (8 sig + 25 IHDR).
	ins := append([]byte{}, pngChunk("tEXt", []byte("Author\x00me"))...)
	ins = append(ins, pngChunk("eXIf", exifWithGPS(8))...)
	ins = append(ins, pngChunk("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00<x/>"))...)
	ins = append(ins, pngChunk("iCCP", []byte("p\x00\x00abc"))...)
	ins = append(ins, pngChunk("tIME", make([]byte, 7))...)
	data := append(append(append([]byte{}, raw[:33]...), ins...), raw[33:]...)
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("fixture invalid: %v", err)
	}
	out, rep, err := StripPNG(data, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.List() != "GPS, EXIF, XMP, Text, Time" {
		t.Fatalf("report %q", rep.List())
	}
	if bytes.Contains(out, []byte("tEXt")) || bytes.Contains(out, []byte("eXIf")) || bytes.Contains(out, []byte("iTXt")) {
		t.Fatal("chunks survived")
	}
	if !bytes.Contains(out, []byte("iCCP")) {
		t.Fatal("iCCP must stay")
	}
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Fatal(err)
	}
	out2, _, _ := StripPNG(data, true)
	i := bytes.Index(out2, []byte("eXIf"))
	if i < 0 {
		t.Fatal("eXIf expected with keepOrientation")
	}
	if _, o, _ := imageio.TIFFOrientation(out2[i+4 : i+4+26]); o != 8 {
		t.Fatalf("orientation %d", o)
	}
	if _, err := png.Decode(bytes.NewReader(out2)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := StripPNG([]byte("x"), false); err == nil {
		t.Fatal("expected error")
	}
}

func riffChunk(typ string, payload []byte) []byte {
	b := append([]byte(typ), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(payload)))
	b = append(b, payload...)
	if len(payload)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func TestStripWebP(t *testing.T) {
	var buf bytes.Buffer
	if err := webp.Encode(&buf, gradient(32, 24), webp.Options{Quality: 70}); err != nil {
		t.Fatal(err)
	}
	enc := buf.Bytes()
	// Take the image chunk(s) from the simple file and rebuild as VP8X with metadata.
	imgChunks := enc[12:]
	vp8x := make([]byte, 10)
	vp8x[0] = 0x08 | 0x04 | 0x20 // EXIF | XMP | ICC flag (ICC flag must survive)
	vp8x[4], vp8x[7] = 31, 23
	body := append([]byte("WEBP"), riffChunk("VP8X", vp8x)...)
	body = append(body, imgChunks...)
	body = append(body, riffChunk("EXIF", exifWithGPS(3))...)
	body = append(body, riffChunk("XMP ", []byte("<x:xmpmeta/>"))...)
	data := append([]byte("RIFF\x00\x00\x00\x00"), body...)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(body)))
	if _, err := decodeBytes(data); err != nil {
		t.Fatalf("fixture invalid: %v", err)
	}
	out, rep, err := StripWebP(data, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.List() != "GPS, EXIF, XMP" {
		t.Fatalf("report %q", rep.List())
	}
	if bytes.Contains(out, []byte("EXIF")) || bytes.Contains(out, []byte("XMP ")) {
		t.Fatal("chunks survived")
	}
	if int(binary.LittleEndian.Uint32(out[4:]))+8 != len(out) {
		t.Fatal("RIFF size wrong")
	}
	i := bytes.Index(out, []byte("VP8X"))
	if out[i+8] != 0x20 {
		t.Fatalf("flags %#x", out[i+8])
	}
	if _, err := decodeBytes(out); err != nil {
		t.Fatal(err)
	}
	out2, _, _ := StripWebP(data, true)
	j := bytes.Index(out2, []byte("EXIF"))
	if j < 0 || out2[bytes.Index(out2, []byte("VP8X"))+8]&0x08 == 0 {
		t.Fatal("orientation EXIF/flag expected")
	}
	if int(binary.LittleEndian.Uint32(out2[4:]))+8 != len(out2) {
		t.Fatal("RIFF size wrong with orientation")
	}
	if _, o, _ := imageio.TIFFOrientation(out2[j+8:]); o != 3 {
		t.Fatalf("orientation %d", o)
	}
}

func TestStripExifTool(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "g.jpg")
	os.WriteFile(p, jpegWithMeta(t, 1), 0o644)
	res, err := stripExifTool().Run(context.Background(), task(t, p, dir, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Note != "GPS, EXIF, XMP, IPTC, Comment" {
		t.Fatal(res.Note)
	}
	if filepath.Base(res.Outputs[0]) != "g-clean.jpg" {
		t.Fatal(res.Outputs[0])
	}
	gif := filepath.Join(dir, "x.gif")
	os.WriteFile(gif, []byte("GIF89a"), 0o644)
	if _, err := stripExifTool().Run(context.Background(), task(t, gif, dir, nil)); err == nil {
		t.Fatal("unsupported type must fail")
	}
}

func TestReencodeKeepsICCAndOrientationBaked(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "o.jpg")
	os.WriteFile(p, jpegWithMeta(t, 6), 0o644)
	// 64×48 with orientation 6 decodes as 48×64.
	img, _, err := imageio.Decode(p)
	if err != nil || img.Bounds().Dx() != 48 || img.Bounds().Dy() != 64 {
		t.Fatalf("%v %v", img.Bounds(), err)
	}
	res, err := runCompress(context.Background(), task(t, p, dir, map[string]any{"quality": 50, "stripMetadata": true, "maxDim": 40}))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(res.Outputs[0])
	segs, _, _ := splitJPEG(out)
	var icc, exif bool
	for _, s := range segs {
		icc = icc || s.isICC()
		exif = exif || s.isEXIF()
	}
	if !icc || exif {
		t.Fatalf("icc=%v exif=%v", icc, exif)
	}
	res, err = runCompress(context.Background(), task(t, p, dir, map[string]any{"quality": 50, "stripMetadata": false, "maxDim": 40}))
	if err != nil {
		t.Fatal(err)
	}
	out, _ = os.ReadFile(res.Outputs[0])
	if imageio.OrientationFromJPEG(out) > 1 {
		t.Fatal("kept EXIF must have orientation reset to 1")
	}
	segs, _, _ = splitJPEG(out)
	var gotExif bool
	for _, s := range segs {
		gotExif = gotExif || s.isEXIF()
	}
	if !gotExif {
		t.Fatal("EXIF expected when not stripping")
	}
}

func decodeBytes(b []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(b))
	return img, err
}
