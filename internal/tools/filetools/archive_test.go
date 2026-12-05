package filetools

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func zipNames(t *testing.T, path string) (names []string, utf8Flag map[string]bool) {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	utf8Flag = map[string]bool{}
	for _, f := range zr.File {
		names = append(names, f.Name)
		utf8Flag[f.Name] = f.Flags&0x800 != 0
	}
	sort.Strings(names)
	return
}

func TestArchiveZip(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "项目")
	write(t, filepath.Join(src, "readme.txt"), "hello")
	write(t, filepath.Join(src, "子目录", "文件.txt"), "世界")
	write(t, filepath.Join(src, ".DS_Store"), "junk")
	write(t, filepath.Join(src, "sub", "Thumbs.db"), "junk")
	if err := os.MkdirAll(filepath.Join(src, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	loose := write(t, filepath.Join(root, "loose.txt"), "x")
	if err := os.Symlink(loose, filepath.Join(src, "link")); err != nil {
		t.Log("symlink:", err)
	}

	res, err := runTool(t, archiveTool(), `{"format":"zip","level":6,"exclude":[".DS_Store","Thumbs.db"]}`, src, loose)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(res.Outputs[0]) != "Archive.zip" {
		t.Fatalf("name %v", res.Outputs)
	}
	names, flags := zipNames(t, res.Outputs[0])
	want := []string{"loose.txt", "项目/", "项目/empty/", "项目/readme.txt", "项目/sub/", "项目/子目录/", "项目/子目录/文件.txt"}
	sort.Strings(want)
	if len(names) != len(want) {
		t.Fatalf("names %v want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names %v want %v", names, want)
		}
	}
	if !flags["项目/子目录/文件.txt"] {
		t.Error("UTF-8 flag missing for Chinese name")
	}

	// Round trip through the extractor.
	out := t.TempDir()
	if _, err := extractArchive(context.Background(), res.Outputs[0], out, "", defaultLimits, nil); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(out, "项目", "子目录", "文件.txt")) != "世界" {
		t.Error("round trip content")
	}
	if _, err := os.Stat(filepath.Join(out, "项目", ".DS_Store")); err == nil {
		t.Error("excluded file present")
	}
}

func TestArchiveTarGzAndStore(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "data")
	write(t, filepath.Join(src, "a.txt"), "aaaa")
	write(t, filepath.Join(src, "d", "b.txt"), "bbbb")
	res, err := runTool(t, archiveTool(), `{"format":"targz","level":9}`, src)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(res.Outputs[0]) != "data.tar.gz" {
		t.Fatalf("name %v", res.Outputs)
	}
	out := t.TempDir()
	if _, err := extractArchive(context.Background(), res.Outputs[0], out, "", defaultLimits, nil); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(out, "data", "d", "b.txt")) != "bbbb" {
		t.Error("tar.gz round trip")
	}
	// Level 0 stores; a second run must not overwrite or include the first archive.
	res2, err := runTool(t, archiveTool(), `{"format":"zip","level":0}`, src)
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.OpenReader(res2.Outputs[0])
	defer zr.Close()
	for _, f := range zr.File {
		if f.Method != zip.Store && !f.FileInfo().IsDir() {
			t.Errorf("%s not stored", f.Name)
		}
	}
	if _, err := runTool(t, archiveTool(), `{"format":"rar"}`, src); err == nil {
		t.Error("unknown format must fail")
	}
}

func TestArchiveSelfExclusion(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "a.txt"), "a")
	// Output lands beside the input (inside src's parent), so archive the folder twice.
	for i := 0; i < 2; i++ {
		if _, err := runTool(t, archiveTool(), `{"format":"zip"}`, src); err != nil {
			t.Fatal(err)
		}
	}
	// Archive the parent folder that now contains archives and make sure no .part files leak in.
	parent := filepath.Dir(src)
	res, err := runTool(t, archiveTool(), `{"format":"zip","name":"all"}`, parent)
	if err != nil {
		t.Fatal(err)
	}
	names, _ := zipNames(t, res.Outputs[0])
	for _, n := range names {
		if filepath.Ext(n) == ".part" {
			t.Errorf("temp file archived: %s", n)
		}
	}
	_ = res
}
