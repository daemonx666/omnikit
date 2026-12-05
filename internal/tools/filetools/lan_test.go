package filetools

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type lanEvents struct {
	mu sync.Mutex
	ev []LanEvent
}

func (e *lanEvents) add(x LanEvent) { e.mu.Lock(); e.ev = append(e.ev, x); e.mu.Unlock() }
func (e *lanEvents) has(typ string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, x := range e.ev {
		if x.Type == typ {
			return true
		}
	}
	return false
}

func get(t *testing.T, url string, hdr map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestLanServer(t *testing.T) {
	share := write(t, filepath.Join(t.TempDir(), "共享 file.txt"), "shared content")
	secret := write(t, filepath.Join(t.TempDir(), "private.txt"), "private")
	recv := t.TempDir()
	evs := &lanEvents{}
	l, err := startLanServer("127.0.0.1:0", LanOptions{Shared: []string{share}, ReceiveDir: recv, MaxUploadMB: 1}, time.Minute, evs.add)
	if err != nil {
		t.Fatal(err)
	}
	defer l.stop("user")
	base := "http://" + l.ln.Addr().String()
	root := base + "/" + l.token + "/"

	// Token required everywhere; all failures look the same.
	for _, u := range []string{base + "/", base + "/wrong/", base + "/wrong/api/files", base + "/" + l.token[:10] + "/", base + "/" + l.token + "x/", base + "/api/files"} {
		if code, _ := get(t, u, nil); code != 404 {
			t.Errorf("%s → %d", u, code)
		}
	}
	// Page language by Accept-Language.
	code, page := get(t, root, map[string]string{"Accept-Language": "zh-CN,zh;q=0.9"})
	if code != 200 || !strings.Contains(page, `lang="zh-CN"`) || !strings.Contains(page, "可下载的文件") {
		t.Errorf("zh page: %d", code)
	}
	_, page = get(t, root, map[string]string{"Accept-Language": "en-US"})
	if !strings.Contains(page, `lang="en"`) || !strings.Contains(page, "Files to download") {
		t.Error("en page")
	}
	// No directory listing: only the shared list and shared ids.
	_, list := get(t, root+"api/files", nil)
	if !strings.Contains(list, "共享 file.txt") || strings.Contains(list, "private") {
		t.Errorf("list %s", list)
	}
	if code, body := get(t, root+"dl/0", nil); code != 200 || body != "shared content" {
		t.Errorf("download %d %q", code, body)
	}
	for _, p := range []string{"dl/1", "dl/-1", "dl/abc", "dl/", "dl/../../etc/passwd", "dl/0/../1"} {
		if code, _ := get(t, root+p, nil); code == 200 {
			t.Errorf("%s served", p)
		}
	}
	if code, _ := get(t, root+"up", nil); code == 200 {
		t.Error("GET on upload")
	}
	_ = secret

	// Upload streams to the receive dir without overwriting; names are sanitized.
	post := func(name string, body []byte) int {
		req, _ := http.NewRequest("POST", root+"up", bytes.NewReader(body))
		req.Header.Set("X-Filename", name)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if post("photo.jpg", []byte("one")) != 200 || post("photo.jpg", []byte("two")) != 200 {
		t.Fatal("upload failed")
	}
	if read(t, filepath.Join(recv, "photo.jpg")) != "one" || read(t, filepath.Join(recv, "photo (2).jpg")) != "two" {
		t.Error("overwrite protection")
	}
	if post("..%2F..%2Fevil.txt", []byte("x")) != 200 {
		t.Fatal("traversal name upload")
	}
	if _, err := os.Stat(filepath.Join(recv, "evil.txt")); err != nil {
		t.Errorf("sanitized name missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(recv), "evil.txt")); err == nil {
		t.Error("escaped receive dir")
	}
	// Max upload size.
	if code := post("big.bin", make([]byte, 2<<20)); code != http.StatusRequestEntityTooLarge {
		t.Errorf("too big → %d", code)
	}
	if _, err := os.Stat(filepath.Join(recv, "big.bin")); err == nil {
		t.Error("oversized file kept")
	}
	ents, _ := os.ReadDir(recv)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Errorf("temp file left: %s", e.Name())
		}
	}
	if !evs.has("upload-done") || !evs.has("download") {
		t.Error("events missing")
	}
}

func TestLanIdleStopAndStatus(t *testing.T) {
	evs := &lanEvents{}
	l, err := startLanServer("127.0.0.1:0", LanOptions{ReceiveDir: t.TempDir()}, 80*time.Millisecond, evs.add)
	if err != nil {
		t.Fatal(err)
	}
	st := l.status()
	if !st.Running || st.Port == 0 || st.MaxUploadMB != 4096 {
		t.Errorf("status %+v", st)
	}
	deadline := time.Now().Add(3 * time.Second)
	for !evs.has("stopped") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !evs.has("stopped") {
		t.Fatal("idle timeout did not stop the server")
	}
	if _, err := http.Get("http://" + l.ln.Addr().String() + "/"); err == nil {
		t.Error("server still answering")
	}
}

func TestLanStartRefusedWithoutPermission(t *testing.T) {
	s := New(Deps{NetworkAllowed: func(string) bool { return false }})
	if _, err := s.LanStart(LanOptions{}); err != ErrNetworkDisabled {
		t.Errorf("got %v", err)
	}
	s = New(Deps{})
	if _, err := s.LanStart(LanOptions{}); err != ErrNetworkDisabled {
		t.Errorf("nil NetworkAllowed: %v", err)
	}
	if s.LanState().Running {
		t.Error("must not run")
	}
}

func TestSanitizeUploadName(t *testing.T) {
	cases := map[string]string{
		"a.txt":            "a.txt",
		"../../x.txt":      "x.txt",
		`C:\dir\y.txt`:     "y.txt",
		"we<ir>d:na|me?.t": "we_ir_d_na_me_.t",
		"":                 "upload",
		"...":              "upload",
		"CON":              "_CON",
		"trailing. ":       "trailing",
	}
	for in, want := range cases {
		if got := sanitizeUploadName(in); got != want {
			t.Errorf("%q → %q want %q", in, got, want)
		}
	}
	long := strings.Repeat("好", 100) + ".txt"
	if got := sanitizeUploadName(long); len(got) > 200 || !strings.HasPrefix(got, "好") {
		t.Errorf("long name %d", len(got))
	}
}
