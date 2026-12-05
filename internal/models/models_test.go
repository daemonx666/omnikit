package models

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var testTime = time.Time{}

func serve(t *testing.T, data []byte) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "m.bin", testTime, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	return srv
}

var regOnce sync.Map

func reg(t *testing.T, id string, data []byte, url string, tools ...string) {
	if _, loaded := regOnce.LoadOrStore(id, true); loaded {
		return
	}
	sum := sha256.Sum256(data)
	Register(Model{ID: id, Group: "test", Tools: tools, URL: url, SHA256: hex.EncodeToString(sum[:]),
		Size: int64(len(data)), File: id + ".bin", License: "MIT"})
}

func TestDownloadVerifyResumeDelete(t *testing.T) {
	data := bytes.Repeat([]byte("omnikit-model-"), 50000)
	srv := serve(t, data)
	reg(t, "t-ok", data, srv.URL, "x.tool")
	dir := t.TempDir()
	var events []ProgressEvent
	var mu sync.Mutex
	m := &Manager{Dir: dir, Emit: func(e ProgressEvent) { mu.Lock(); events = append(events, e); mu.Unlock() },
		NetworkAllowed: func(id string) bool { return id == "x.tool" }}

	// Pretend half was downloaded before.
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "t-ok.bin.part"), data[:len(data)/2], 0o644)

	if _, err := m.Path("t-ok"); !errors.Is(err, ErrNotInstalled) {
		t.Fatal(err)
	}
	if err := m.Download("t-ok"); err != nil {
		t.Fatal(err)
	}
	if err := m.Wait(context.Background(), "t-ok"); err != nil {
		t.Fatal(err)
	}
	p, err := m.Path("t-ok")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if !bytes.Equal(got, data) {
		t.Fatal("content differs")
	}
	mu.Lock()
	lastState := events[len(events)-1].State
	mu.Unlock()
	if lastState != "done" {
		t.Fatalf("last event %s", lastState)
	}
	if l := m.List("test"); len(l) == 0 || !l[0].Installed && l[len(l)-1].ID == "t-ok" {
		t.Fatalf("list %+v", l)
	}
	if err := m.Delete("t-ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Path("t-ok"); !errors.Is(err, ErrNotInstalled) {
		t.Fatal("still installed")
	}
}

func TestChecksumMismatchAndNetworkOff(t *testing.T) {
	good := []byte(strings.Repeat("a", 1000))
	evil := []byte(strings.Repeat("b", 1000))
	srv := serve(t, evil)
	reg(t, "t-bad", good, srv.URL, "y.tool")
	m := &Manager{Dir: t.TempDir(), NetworkAllowed: func(string) bool { return false }}
	if err := m.Download("t-bad"); !errors.Is(err, ErrNetworkDisabled) {
		t.Fatalf("want network disabled, got %v", err)
	}
	m.NetworkAllowed = nil
	m.Download("t-bad")
	err := m.Wait(context.Background(), "t-bad")
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("want checksum error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "t-bad.bin")); err == nil {
		t.Fatal("bad file installed")
	}
}

func TestRegisterValidates(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("want panic")
		}
	}()
	Register(Model{ID: "Bad ID", SHA256: "x", Size: 1, URL: "u", File: "f", License: "MIT"})
}

func TestTooLargeIsRejected(t *testing.T) {
	data := []byte(strings.Repeat("z", 5000))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data)
	}))
	defer srv.Close()
	reg(t, "t-big", data[:100], srv.URL)
	m := &Manager{Dir: t.TempDir()}
	m.Download("t-big")
	if err := m.Wait(context.Background(), "t-big"); err == nil {
		t.Fatal("want error")
	}
}
