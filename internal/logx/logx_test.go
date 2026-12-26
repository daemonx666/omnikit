package logx

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatorRotatesAndKeeps(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, FileName)
	r, err := NewRotator(p, 100, 2)
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(strings.Repeat("x", 39) + "\n") // 40 bytes
	for i := 0; i < 12; i++ {
		if _, err := r.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	r.Close()
	for _, name := range []string{FileName, FileName + ".1", FileName + ".2"} {
		fi, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if fi.Size() > 100 {
			t.Fatalf("%s is %d bytes, over the limit", name, fi.Size())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, FileName+".3")); err == nil {
		t.Fatal("kept more than 2 rotated files")
	}
}

func TestRotatorScrubsHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home")
	}
	dir := t.TempDir()
	r, _ := NewRotator(filepath.Join(dir, FileName), 1<<20, 1)
	r.Write([]byte("open " + filepath.Join(home, "Documents", "a.txt") + "\n"))
	r.Close()
	b, _ := os.ReadFile(filepath.Join(dir, FileName))
	if bytes.Contains(b, []byte(home)) || !bytes.Contains(b, []byte("~")) {
		t.Fatalf("home not scrubbed: %q", b)
	}
}

func TestFileRecordsOnlyExtAndSize(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "合同-张三.PNG")
	os.WriteFile(p, make([]byte, 1234), 0o644)
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("job", File(p))
	out := buf.String()
	if strings.Contains(out, "合同") || strings.Contains(out, "张三") || strings.Contains(out, dir) {
		t.Fatalf("leaked the name: %s", out)
	}
	if !strings.Contains(out, "file.ext=.png") || !strings.Contains(out, "file.size=1234") {
		t.Fatalf("missing ext/size: %s", out)
	}
}

func TestScrub(t *testing.T) {
	p := filepath.Join(string(filepath.Separator)+"data", "合同-张三.pdf")
	got := Scrub("open "+p+": permission denied; also 合同-张三.pdf", p)
	if strings.Contains(got, "张三") || strings.Count(got, "<file.pdf>") != 2 {
		t.Fatalf("got %q", got)
	}
}

func TestSetupFallsBackToStderr(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o644)
	closeFn, err := Setup(filepath.Join(f, "logs")) // parent is a file
	defer closeFn()
	defer slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err == nil {
		t.Fatal("expected an error")
	}
}
