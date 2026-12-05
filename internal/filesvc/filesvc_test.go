package filesvc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExpand(t *testing.T) {
	dir := t.TempDir()
	mk := func(rel string) string {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
		return p
	}
	a := mk("a.JPG")
	mk("b.txt")
	mk("sub/c.png")
	mk(".hidden.png")
	mk(".git/d.png")

	got, _ := Expand([]string{dir, a}, []string{"jpg", ".png"}, false, false)
	if len(got) != 1 || got[0].Path != a || got[0].Ext != "jpg" {
		t.Fatalf("non-recursive: %+v", got)
	}
	got, _ = Expand([]string{dir}, []string{"jpg", "png"}, true, false)
	if len(got) != 2 {
		t.Fatalf("recursive: %+v", got)
	}
	got, _ = Expand([]string{dir, filepath.Join(dir, "missing")}, nil, false, true)
	if len(got) != 1 || !got[0].IsDir {
		t.Fatalf("keepDirs: %+v", got)
	}
}
