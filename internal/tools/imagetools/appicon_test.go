package imagetools

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func logo(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			img.Set(x, y, color.RGBA{30, 120, 220, 255})
		}
	}
	return img
}

func TestAppIconAll(t *testing.T) {
	dir := t.TempDir()
	in := writePNG(t, dir, "my.logo.png", logo(1024))
	res, err := runAppIcon(context.Background(), task(t, in, dir, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	out := res.Outputs[0]
	if filepath.Base(out) != "my.logo-icons" {
		t.Fatal(out)
	}
	for _, rel := range []string{
		"icon.icns", "icon.ico", "AppIcon.appiconset/Contents.json",
		"AppIcon.appiconset/ios-marketing-1024x1024@1x.png", "AppIcon.appiconset/mac-512x512@2x.png",
		"android/mipmap-xxxhdpi/ic_launcher.png", "android/mipmap-mdpi/ic_launcher.png",
		"favicon/favicon-16x16.png", "favicon/apple-touch-icon.png", "favicon/android-chrome-512x512.png",
	} {
		if _, err := os.Stat(filepath.Join(out, rel)); err != nil {
			t.Errorf("missing %s", rel)
		}
	}
	// ICNS structure
	d, _ := os.ReadFile(filepath.Join(out, "icon.icns"))
	if string(d[:4]) != "icns" || int(binary.BigEndian.Uint32(d[4:])) != len(d) {
		t.Fatal("bad icns header")
	}
	var types []string
	for i := 8; i < len(d); {
		n := int(binary.BigEndian.Uint32(d[i+4:]))
		types = append(types, string(d[i:i+4]))
		if _, err := png.Decode(bytes.NewReader(d[i+8 : i+n])); err != nil {
			t.Fatalf("icns entry %s: %v", d[i:i+4], err)
		}
		i += n
	}
	if len(types) != 8 || types[0] != "ic07" || types[7] != "ic14" {
		t.Fatal(types)
	}
	// ICO structure
	ico, _ := os.ReadFile(filepath.Join(out, "icon.ico"))
	cnt := int(binary.LittleEndian.Uint16(ico[4:]))
	if cnt != 7 {
		t.Fatal("ico entries", cnt)
	}
	last := ico[6+16*(cnt-1):]
	off := int(binary.LittleEndian.Uint32(last[12:]))
	pi, err := png.Decode(bytes.NewReader(ico[off:]))
	if err != nil || pi.Bounds().Dx() != 256 || last[0] != 0 {
		t.Fatal("last ico entry should be 256px", err)
	}
	// Contents.json
	cj, _ := os.ReadFile(filepath.Join(out, "AppIcon.appiconset/Contents.json"))
	var c struct {
		Images []struct{ Filename, Idiom, Scale, Size string }
	}
	if err := json.Unmarshal(cj, &c); err != nil || len(c.Images) != 28 {
		t.Fatalf("contents: %v (%d images)", err, len(c.Images))
	}
	for _, im := range c.Images {
		if _, err := os.Stat(filepath.Join(out, "AppIcon.appiconset", im.Filename)); err != nil {
			t.Errorf("missing %s", im.Filename)
		}
	}
	// iOS icons are opaque, android icons keep transparency when no background
	f, _ := os.Open(filepath.Join(out, "AppIcon.appiconset/ios-marketing-1024x1024@1x.png"))
	ios, _ := png.Decode(f)
	f.Close()
	if _, _, _, a := ios.At(0, 0).RGBA(); a != 0xffff {
		t.Fatal("iOS marketing icon must be opaque")
	}
	// no temp folders left
	left, _ := filepath.Glob(filepath.Join(dir, ".omnikit-icons-*"))
	if len(left) != 0 {
		t.Fatal("temp left", left)
	}
	// second run does not overwrite
	res2, err := runAppIcon(context.Background(), task(t, in, dir, map[string]any{"targets": []string{"ico"}}))
	if err != nil || filepath.Base(res2.Outputs[0]) != "my.logo-icons (2)" {
		t.Fatal(res2.Outputs, err)
	}
	if _, err := os.Stat(filepath.Join(res2.Outputs[0], "icon.icns")); err == nil {
		t.Fatal("icns not requested")
	}
}

func TestAppIconOptionsAndWarnings(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	in := writePNG(t, dir, "w.png", img)
	res, err := runAppIcon(context.Background(), task(t, in, dir, map[string]any{"targets": []string{"favicon"}, "padding": 20, "background": "#ff0000", "cornerRadius": 22}))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Data.(map[string]any)
	if m["small"] != true || m["notSquare"] != true {
		t.Fatal(m)
	}
	f, _ := os.Open(filepath.Join(res.Outputs[0], "favicon/android-chrome-512x512.png"))
	got, _ := png.Decode(f)
	f.Close()
	if _, _, _, a := got.At(0, 0).RGBA(); a != 0 {
		t.Fatal("rounded corner should be transparent")
	}
	if r, _, _, a := got.At(256, 40).RGBA(); a == 0 || r>>8 < 200 {
		t.Fatal("background colour expected in padding area")
	}
}

func TestAppIconCancelLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	in := writePNG(t, dir, "c.png", logo(256))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runAppIcon(ctx, task(t, in, dir, nil)); err == nil {
		t.Fatal("expected error")
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Fatal("leftovers:", ents)
	}
}
