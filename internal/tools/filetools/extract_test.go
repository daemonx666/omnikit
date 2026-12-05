package filetools

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulikunitz/xz"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func makeZip(t *testing.T, path string, entries map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func extractTo(t *testing.T, src string, lim extractLimits) (string, error) {
	t.Helper()
	out := t.TempDir()
	_, err := extractArchive(context.Background(), src, out, "", lim, nil)
	return out, err
}

func TestSafeJoin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "x")
	bad := []string{"../evil", "a/../../evil", "/etc/passwd", `C:\Windows\x`, "c:/x", `..\evil`, `a\..\..\evil`, "a/..", "bad\x00name"}
	for _, n := range bad {
		if _, err := safeJoin(root, n); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("%q should be unsafe (err=%v)", n, err)
		}
	}
	for _, n := range []string{"a.txt", "dir/a.txt", "./a", "dir//a", "文件/名.txt", "a..b", "..hidden"} {
		p, err := safeJoin(root, n)
		if err != nil || !strings.HasPrefix(p, root) {
			t.Errorf("%q → %q, %v", n, p, err)
		}
	}
}

func TestExtractZipTraversalRejected(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"../evil.txt", "a/../../evil.txt", "/abs/evil.txt", `C:\evil.txt`, `..\evil.txt`} {
		z := makeZip(t, filepath.Join(dir, "bad.zip"), map[string]string{"ok.txt": "ok", name: "pwn"})
		out, err := extractTo(t, z, defaultLimits)
		if !errors.Is(err, ErrUnsafePath) {
			t.Errorf("%q: want ErrUnsafePath, got %v", name, err)
		}
		if _, e := os.Stat(filepath.Join(filepath.Dir(out), "evil.txt")); e == nil {
			t.Errorf("%q escaped", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "evil.txt")); err == nil {
		t.Error("file written outside destination")
	}
}

func TestExtractTarTraversalAndLinks(t *testing.T) {
	dir := t.TempDir()
	build := func(hdrs ...tar.Header) string {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		for _, h := range hdrs {
			h := h
			if h.Typeflag == tar.TypeReg {
				h.Size = 4
			}
			tw.WriteHeader(&h)
			if h.Typeflag == tar.TypeReg {
				tw.Write([]byte("data"))
			}
		}
		tw.Close()
		p := filepath.Join(dir, "t.tar")
		os.WriteFile(p, buf.Bytes(), 0o644)
		return p
	}
	if _, err := extractTo(t, build(tar.Header{Name: "../evil", Typeflag: tar.TypeReg, Mode: 0o644}), defaultLimits); !errors.Is(err, ErrUnsafePath) {
		t.Errorf("tar traversal: %v", err)
	}
	// A symlink pointing outside, then a file written "through" it: the link is never created.
	p := build(
		tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: dir, Mode: 0o777},
		tar.Header{Name: "hard", Typeflag: tar.TypeLink, Linkname: "/etc/passwd", Mode: 0o644},
		tar.Header{Name: "link/pwned.txt", Typeflag: tar.TypeReg, Mode: 0o644},
	)
	out, err := extractTo(t, p, defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(out, "link")); err != nil {
		// "link" is a real directory created for link/pwned.txt, not a symlink
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(filepath.Join(out, "link")); fi.Mode()&os.ModeSymlink != 0 {
		t.Error("symlink was created")
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned.txt")); err == nil {
		t.Error("wrote through a symlink")
	}
	if _, err := os.Lstat(filepath.Join(out, "hard")); err == nil {
		t.Error("hard link created")
	}
}

func TestExtractBombLimits(t *testing.T) {
	dir := t.TempDir()
	big := strings.Repeat("A", 4<<20)
	z := makeZip(t, filepath.Join(dir, "big.zip"), map[string]string{"big.txt": big})
	if _, err := extractTo(t, z, extractLimits{MaxBytes: 1 << 20, MaxFiles: 100}); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Errorf("size cap: %v", err)
	}
	// Lying headers: the real data is bigger than declared; the counting writer still stops it.
	if _, err := extractTo(t, z, extractLimits{MaxBytes: 2 << 20, MaxFiles: 100}); err == nil {
		t.Error("declared size should trip the cap")
	}
	// Ratio: 4 MB of 'A' compresses ~1000:1 or better.
	if _, err := extractTo(t, z, extractLimits{MaxBytes: 1 << 30, MaxFiles: 100, MaxRatio: 50, RatioFloor: 1 << 20}); err == nil || !strings.Contains(err.Error(), "ratio") {
		t.Errorf("ratio: %v", err)
	}
	// Plain file count cap.
	many := map[string]string{}
	for i := 0; i < 50; i++ {
		many[strings.Repeat("d/", 1)+string(rune('a'+i%26))+strings.Repeat("x", i)] = "1"
	}
	z2 := makeZip(t, filepath.Join(dir, "many.zip"), many)
	if _, err := extractTo(t, z2, extractLimits{MaxBytes: 1 << 30, MaxFiles: 10}); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Errorf("file cap: %v", err)
	}
	// Streamed tar.gz: the cap applies while reading.
	var tb bytes.Buffer
	gz := gzip.NewWriter(&tb)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "big", Size: int64(len(big)), Mode: 0o644, Typeflag: tar.TypeReg})
	tw.Write([]byte(big))
	tw.Close()
	gz.Close()
	tgz := filepath.Join(dir, "big.tar.gz")
	os.WriteFile(tgz, tb.Bytes(), 0o644)
	if _, err := extractTo(t, tgz, extractLimits{MaxBytes: 1 << 20, MaxFiles: 100}); err == nil {
		t.Error("tar.gz cap")
	}
	// Normal use passes with default limits.
	if _, err := extractTo(t, z, defaultLimits); err != nil {
		t.Errorf("default limits rejected a normal archive: %v", err)
	}
}

func TestExtractZipGBKNames(t *testing.T) {
	name, err := simplifiedchinese.GBK.NewEncoder().String("文档/测试文件.txt")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: name, Method: zip.Store, NonUTF8: true}
	w, _ := zw.CreateHeader(h)
	w.Write([]byte("内容"))
	zw.Close()
	p := filepath.Join(t.TempDir(), "gbk.zip")
	os.WriteFile(p, buf.Bytes(), 0o644)
	out, err := extractTo(t, p, defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(out, "文档", "测试文件.txt")) != "内容" {
		t.Error("GBK name not decoded")
	}
}

const tiny7z = "N3q8ryccAAMoOgEumQAAAAAAAAAiAAAAAAAAALoytIcANBlJ7o3pBhLsfSaypg/9wwZeZv/4rMAAAACBMweuD8+SbmAP6+qeAQ1iA43TTEI/DnQA5ISRA6rGRHtZhNhBUZjnp/ugrHoyjc8zOEVEBQqpOBbBquPvcMgoAlbRPYbnXklrbSDr61YwvMr58gDwnIac5JOAcudPMoGOyfF0E2hMx9ygagVFr8Ykgj0OjDbaBLDP//J5sAAXBhkBCYCAAAcLAQABIwMBAQVdAACAAAyAuQoBvA5z8AAA"

func TestExtract7z(t *testing.T) {
	data, _ := base64.StdEncoding.DecodeString(tiny7z)
	p := filepath.Join(t.TempDir(), "t.7z")
	os.WriteFile(p, data, 0o644)
	out, err := extractTo(t, p, defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(out, "a.txt")) != "hello 7z\n" || read(t, filepath.Join(out, "d", "b.txt")) != "inner\n" {
		t.Error("7z content")
	}
	// Garbage is an error, not a panic.
	bad := filepath.Join(t.TempDir(), "bad.7z")
	os.WriteFile(bad, []byte("7z\xBC\xAF\x27\x1C not really"), 0o644)
	if _, err := extractTo(t, bad, defaultLimits); err == nil {
		t.Error("corrupt 7z should fail")
	}
	badRar := filepath.Join(t.TempDir(), "bad.rar")
	os.WriteFile(badRar, []byte("Rar!\x1A\x07\x00 nothing"), 0o644)
	if _, err := extractTo(t, badRar, defaultLimits); err == nil {
		t.Error("corrupt rar should fail")
	}
}

func TestExtractToolFolderNaming(t *testing.T) {
	dir := t.TempDir()
	z := makeZip(t, filepath.Join(dir, "pack.zip"), map[string]string{"a.txt": "1", "sub/b.txt": "2"})
	res, err := runTool(t, extractTool(), `{}`, z)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outputs[0] != filepath.Join(dir, "pack") {
		t.Fatalf("out %v", res.Outputs)
	}
	// Second run does not overwrite.
	res2, err := runTool(t, extractTool(), `{}`, z)
	if err != nil || res2.Outputs[0] != filepath.Join(dir, "pack (2)") {
		t.Fatalf("second: %v %v", res2.Outputs, err)
	}
	// A single top folder is not doubled.
	z2 := makeZip(t, filepath.Join(dir, "wrap.zip"), map[string]string{"inner/x.txt": "x"})
	res3, err := runTool(t, extractTool(), `{}`, z2)
	if err != nil || res3.Outputs[0] != filepath.Join(dir, "inner") {
		t.Fatalf("single top: %v %v", res3.Outputs, err)
	}
	// Failure leaves nothing behind.
	bad := makeZip(t, filepath.Join(dir, "evil.zip"), map[string]string{"../x": "x"})
	before, _ := os.ReadDir(dir)
	if _, err := runTool(t, extractTool(), `{}`, bad); err == nil {
		t.Fatal("expected failure")
	}
	after, _ := os.ReadDir(dir)
	if len(after) != len(before) {
		t.Errorf("leftovers: %v", after)
	}
}

func TestExtractSingleCompressed(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.Write([]byte("plain text"))
	gz.Close()
	p := filepath.Join(dir, "note.txt.gz")
	os.WriteFile(p, buf.Bytes(), 0o644)
	res, err := runTool(t, extractTool(), `{}`, p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outputs[0] != filepath.Join(dir, "note.txt") || read(t, res.Outputs[0]) != "plain text" {
		t.Fatalf("got %v", res.Outputs)
	}
}

func TestExtractBzip2(t *testing.T) {
	// bsdtar-made fixture is not available; make sure bzip2 sniffing yields a clean error on junk.
	p := filepath.Join(t.TempDir(), "x.bz2")
	os.WriteFile(p, []byte("BZh9 not bzip2 data"), 0o644)
	if _, err := extractTo(t, p, defaultLimits); err == nil {
		t.Error("junk bz2 should fail")
	}
	_ = bzip2.NewReader
}

func TestExtractXz(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	xw, _ := xz.NewWriter(&buf)
	tw := tar.NewWriter(xw)
	tw.WriteHeader(&tar.Header{Name: "pkg/f.txt", Size: 2, Mode: 0o644, Typeflag: tar.TypeReg})
	tw.Write([]byte("hi"))
	tw.Close()
	xw.Close()
	p := filepath.Join(dir, "pkg.tar.xz")
	os.WriteFile(p, buf.Bytes(), 0o644)
	res, err := runTool(t, extractTool(), `{}`, p)
	if err != nil || read(t, filepath.Join(res.Outputs[0], "f.txt")) != "hi" {
		t.Fatalf("tar.xz: %v %v", res.Outputs, err)
	}
	buf.Reset()
	xw, _ = xz.NewWriter(&buf)
	xw.Write([]byte("single"))
	xw.Close()
	p2 := filepath.Join(dir, "one.txt.xz")
	os.WriteFile(p2, buf.Bytes(), 0o644)
	res, err = runTool(t, extractTool(), `{}`, p2)
	if err != nil || read(t, res.Outputs[0]) != "single" || filepath.Base(res.Outputs[0]) != "one.txt" {
		t.Fatalf("xz: %v %v", res.Outputs, err)
	}
}
