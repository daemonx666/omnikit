package outpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestForAddsSuffixAndAvoidsExisting(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "photo.png")
	os.WriteFile(in, []byte("x"), 0o644)

	p := Policy{}
	got := p.For(in, "-small", ".webp")
	if want := filepath.Join(dir, "photo-small.webp"); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	// Reserved but not written: the next call must pick another name.
	got2 := p.For(in, "-small", ".webp")
	if want := filepath.Join(dir, "photo-small (2).webp"); got2 != want {
		t.Fatalf("got %s want %s", got2, want)
	}
	if err := Write(got, []byte("a")); err != nil {
		t.Fatal(err)
	}
	Release(got2)
	got3 := p.For(in, "-small", ".webp")
	if want := filepath.Join(dir, "photo-small (2).webp"); got3 != want {
		t.Fatalf("got %s want %s", got3, want)
	}
	Release(got3)
}

func TestSameNameNeverOverwritesSource(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "a.jpg")
	os.WriteFile(in, []byte("orig"), 0o644)
	out := Policy{}.For(in, "", "")
	if out == in {
		t.Fatal("output equals input")
	}
	if filepath.Base(out) != "a (2).jpg" {
		t.Fatalf("got %s", out)
	}
	Release(out)
}

func TestFolderPolicyAndTarGz(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	p := Policy{Folder: outDir}
	path := p.Named("/elsewhere/x.txt", "pack.tar.gz")
	if err := Write(path, []byte("1")); err != nil {
		t.Fatal(err)
	}
	next := p.Named("/elsewhere/x.txt", "pack.tar.gz")
	if filepath.Base(next) != "pack (2).tar.gz" {
		t.Fatalf("got %s", next)
	}
	Release(next)
}

func TestAbortLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	path := Free(filepath.Join(dir, "o.bin"))
	f, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("partial"))
	f.Abort()
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("left files: %v", entries)
	}
}
