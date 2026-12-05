package filetools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindDuplicates(t *testing.T) {
	root := t.TempDir()
	big := strings.Repeat("0123456789", 20000) // > 64 KB
	write(t, filepath.Join(root, "a.bin"), big)
	write(t, filepath.Join(root, "sub", "a copy.bin"), big)
	// Same size and same first 64 KB, different tail: must not match.
	write(t, filepath.Join(root, "tail.bin"), big[:len(big)-1]+"X")
	write(t, filepath.Join(root, "x1.txt"), "same")
	write(t, filepath.Join(root, "x2.txt"), "same")
	write(t, filepath.Join(root, "x3.txt"), "diff")
	write(t, filepath.Join(root, ".hidden", "h1.txt"), "same")
	write(t, filepath.Join(root, "empty1"), "")
	write(t, filepath.Join(root, "empty2"), "")
	if err := os.Link(filepath.Join(root, "x1.txt"), filepath.Join(root, "x1-link.txt")); err != nil {
		t.Log("hard links unsupported:", err)
	}

	res, err := findDuplicates(context.Background(), DupeOptions{Dirs: []string{root}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Groups) != 2 {
		t.Fatalf("want 2 groups, got %+v", res.Groups)
	}
	if res.Groups[0].Size != int64(len(big)) || len(res.Groups[0].Files) != 2 {
		t.Fatalf("largest group first: %+v", res.Groups[0])
	}
	want := int64(len(big)) + 4
	if res.Wasted != want {
		t.Fatalf("wasted %d want %d", res.Wasted, want)
	}

	// Options: hidden, min size, extensions.
	res, _ = findDuplicates(context.Background(), DupeOptions{Dirs: []string{root}, IncludeHidden: true, Exts: []string{"txt"}}, nil)
	if len(res.Groups) != 1 || len(res.Groups[0].Files) != 3 {
		t.Fatalf("hidden+ext: %+v", res.Groups)
	}
	res, _ = findDuplicates(context.Background(), DupeOptions{Dirs: []string{root}, MinSize: 1000}, nil)
	if len(res.Groups) != 1 || res.Groups[0].Size != int64(len(big)) {
		t.Fatalf("min size: %+v", res.Groups)
	}
	// Overlapping folders do not report a file as its own duplicate.
	res, _ = findDuplicates(context.Background(), DupeOptions{Dirs: []string{root, filepath.Join(root, "sub")}, Exts: []string{"bin"}}, nil)
	if len(res.Groups) != 1 || len(res.Groups[0].Files) != 2 {
		t.Fatalf("overlap: %+v", res.Groups)
	}
}

func TestFindDuplicatesCancel(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a"), "x")
	write(t, filepath.Join(root, "b"), "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := findDuplicates(ctx, DupeOptions{Dirs: []string{root}}, nil)
	if err != nil || !res.Cancelled {
		t.Fatalf("want cancelled, got %+v %v", res, err)
	}
}

func TestCheckTrashGroup(t *testing.T) {
	root := t.TempDir()
	a := write(t, filepath.Join(root, "a"), "x")
	b := write(t, filepath.Join(root, "b"), "x")
	if err := checkTrashGroup(DupeTrash{All: []string{a, b}, Delete: []string{a, b}}); err == nil {
		t.Error("deleting every copy must be refused")
	}
	if err := checkTrashGroup(DupeTrash{All: []string{a, b}, Delete: []string{a}}); err != nil {
		t.Error(err)
	}
	if err := checkTrashGroup(DupeTrash{All: []string{a, b}, Delete: []string{filepath.Join(root, "other")}}); err == nil {
		t.Error("file outside the group must be refused")
	}
	os.Remove(b) // the kept copy vanished: deleting a would lose the data
	if err := checkTrashGroup(DupeTrash{All: []string{a, b}, Delete: []string{a}}); err == nil {
		t.Error("kept copy missing must be refused")
	}
	s := New(Deps{})
	if _, err := s.TrashDuplicates([]DupeTrash{{All: []string{a}, Delete: []string{a}}}); err == nil {
		t.Error("service must refuse too")
	}
}
