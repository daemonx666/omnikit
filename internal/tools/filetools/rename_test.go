package filetools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateFileName(t *testing.T) {
	bad := []string{"", ".", "..", "a/b", `a\b`, "a:b", "a?b", "a*b", `a"b`, "a<b", "a|b", "name.", "name ", "CON", "con.txt", "NUL", "com1.log", "lpt9", "a\x01b", strings.Repeat("x", 256)}
	for _, n := range bad {
		if ValidateFileName(n) == nil {
			t.Errorf("%q should be rejected", n)
		}
	}
	for _, n := range []string{"a.txt", "照片 1.jpg", "CONSOLE.txt", ".hidden", "a b", "COM10", "emoji😀.png"} {
		if err := ValidateFileName(n); err != nil {
			t.Errorf("%q rejected: %v", n, err)
		}
	}
}

func TestApplyRenameSwapAndUndo(t *testing.T) {
	dir := t.TempDir()
	data := t.TempDir()
	a := write(t, filepath.Join(dir, "a.txt"), "A")
	b := write(t, filepath.Join(dir, "b.txt"), "B")
	s := New(Deps{DataDir: data})
	rep, err := s.ApplyRename([]RenameOp{{a, b}, {b, a}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Count != 2 || read(t, a) != "B" || read(t, b) != "A" {
		t.Fatalf("swap failed: %v %q %q", rep, read(t, a), read(t, b))
	}
	if !s.LastRename().Available {
		t.Fatal("undo should be available")
	}
	// A fresh service (app restart) still finds the log on disk.
	s2 := New(Deps{DataDir: data})
	if info := s2.LastRename(); !info.Available || info.Count != 2 {
		t.Fatalf("persisted undo missing: %+v", info)
	}
	if _, err := s2.UndoRename(); err != nil {
		t.Fatal(err)
	}
	if read(t, a) != "A" || read(t, b) != "B" {
		t.Fatal("undo did not restore")
	}
	if s2.LastRename().Available {
		t.Fatal("log should be consumed")
	}
	if _, err := s2.UndoRename(); err == nil {
		t.Fatal("second undo should fail")
	}
}

func TestApplyRenameCaseOnly(t *testing.T) {
	dir := t.TempDir()
	a := write(t, filepath.Join(dir, "photo.jpg"), "x")
	s := New(Deps{DataDir: t.TempDir()})
	if _, err := s.ApplyRename([]RenameOp{{a, filepath.Join(dir, "PHOTO.jpg")}}); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 || ents[0].Name() != "PHOTO.jpg" {
		t.Fatalf("got %v", ents)
	}
}

func TestApplyRenameRejects(t *testing.T) {
	dir := t.TempDir()
	a := write(t, filepath.Join(dir, "a.txt"), "A")
	b := write(t, filepath.Join(dir, "b.txt"), "B")
	c := write(t, filepath.Join(dir, "c.txt"), "C")
	s := New(Deps{DataDir: t.TempDir()})
	cases := map[string][]RenameOp{
		"existing target":  {{a, filepath.Join(dir, "c.txt")}},
		"duplicate target": {{a, filepath.Join(dir, "z.txt")}, {b, filepath.Join(dir, "Z.txt")}},
		"illegal char":     {{a, filepath.Join(dir, "a?.txt")}},
		"reserved":         {{a, filepath.Join(dir, "aux.txt")}},
		"other folder":     {{a, filepath.Join(dir, "sub", "a.txt")}},
		"missing source":   {{filepath.Join(dir, "nope.txt"), filepath.Join(dir, "n.txt")}},
		"relative":         {{"a.txt", "b2.txt"}},
	}
	for name, ops := range cases {
		if _, err := s.ApplyRename(ops); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	// nothing changed
	for _, p := range []string{a, b, c} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s vanished", p)
		}
	}
	if s.LastRename().Available {
		t.Error("failed batches must not be logged")
	}
}

func TestRenameAllRollsBack(t *testing.T) {
	dir := t.TempDir()
	a := write(t, filepath.Join(dir, "a.txt"), "A")
	b := write(t, filepath.Join(dir, "b.txt"), "B")
	// Second op's target directory does not exist: phase 2 fails after the first succeeded.
	err := renameAll([]RenameOp{{a, filepath.Join(dir, "a2.txt")}, {b, filepath.Join(dir, "missing", "b2.txt")}})
	if err == nil {
		t.Fatal("expected failure")
	}
	if read(t, a) != "A" || read(t, b) != "B" {
		t.Fatal("rollback did not restore")
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 2 {
		t.Fatalf("leftover temp files: %v", ents)
	}
}
