//go:build darwin || windows

package cliptools

import (
	"os"
	"path/filepath"
	"testing"
)

// Touches the real system clipboard, so it only runs with OMNIKIT_CLIP_TEST=1.
// It saves the current text clipboard and restores it afterwards; it skips if
// the clipboard holds something it cannot restore (an image, files).
func TestNativeClipboardRoundTrip(t *testing.T) {
	if os.Getenv("OMNIKIT_CLIP_TEST") != "1" {
		t.Skip("set OMNIKIT_CLIP_TEST=1 to use the real clipboard")
	}
	c := NewNativeClipboard()
	orig, err := c.Read(true)
	if err != nil {
		t.Fatal(err)
	}
	if orig != nil && orig.Kind != KindText {
		t.Skip("clipboard holds " + orig.Kind + "; not touching it")
	}
	defer func() {
		if orig != nil {
			_ = c.WriteText(orig.Text)
		}
	}()

	before := c.Seq()
	const msg = "OmniKit clipboard test 你好 🙂"
	if err := c.WriteText(msg); err != nil {
		t.Fatal(err)
	}
	if c.Seq() == before {
		t.Fatal("sequence number did not change")
	}
	got, err := c.Read(true)
	if err != nil || got == nil || got.Kind != KindText || got.Text != msg {
		t.Fatalf("text: %+v %v", got, err)
	}

	img := testPNG(t, 32, 24)
	if err := c.WriteImage(img); err != nil {
		t.Fatal(err)
	}
	got, err = c.Read(true)
	if err != nil || got == nil || got.Kind != KindImage {
		t.Fatalf("image: %+v %v", got, err)
	}
	if _, w, h, err := makeThumb(got.Image); err != nil || w != 32 || h != 24 {
		t.Fatalf("image size %dx%d %v", w, h, err)
	}
	if got, _ := c.Read(false); got != nil {
		t.Fatalf("image returned although images=false: %+v", got)
	}

	f := filepath.Join(t.TempDir(), "a file.txt")
	os.WriteFile(f, []byte("x"), 0o600)
	if err := c.WriteFiles([]string{f}); err != nil {
		t.Fatal(err)
	}
	got, err = c.Read(true)
	if err != nil || got == nil || got.Kind != KindFiles || len(got.Files) != 1 {
		t.Fatalf("files: %+v %v", got, err)
	}
	if real, _ := filepath.EvalSymlinks(f); got.Files[0] != f && got.Files[0] != real {
		t.Fatalf("file path %q", got.Files[0])
	}
}
