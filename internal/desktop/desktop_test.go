package desktop

import (
	"bytes"
	"image/png"
	"testing"
)

func TestTemplateIcon(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(TemplateIcon(36)))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 36 {
		t.Fatal("size")
	}
	// Corner is transparent, ring edge and centre are opaque.
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatal("corner should be transparent")
	}
	if _, _, _, a := img.At(18, 18).RGBA(); a == 0 {
		t.Fatal("centre dot missing")
	}
	if _, _, _, a := img.At(5, 18).RGBA(); a == 0 {
		t.Fatal("ring missing")
	}
}

func TestScaledIcon(t *testing.T) {
	out := ScaledIcon(TemplateIcon(64), 32)
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil || img.Bounds().Dx() != 32 {
		t.Fatal(err)
	}
	if ScaledIcon([]byte("nope"), 32) != nil {
		t.Fatal("invalid input should give nil")
	}
}

func TestValidName(t *testing.T) {
	for _, ok := range []string{"palette", "clipboard-history", "overlay2"} {
		if !validName(ok) {
			t.Fatal(ok)
		}
	}
	for _, bad := range []string{"../x", "A", "a b", "x?y"} {
		if validName(bad) {
			t.Fatal(bad)
		}
	}
}
