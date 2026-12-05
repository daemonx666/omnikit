package devtools

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	s := New(Deps{DataDir: t.TempDir(), NetworkAllowed: func(string) bool { return true }})
	s.emit = func(string, any) {}
	return s
}

func body(t *testing.T, r *HttpResponse) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(r.BodyB64)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func header(r *HttpResponse, name string) string {
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

func TestHttpMethodsHeadersBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Echo", r.Header.Get("X-Test"))
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(map[string]string{"method": r.Method, "query": r.URL.RawQuery, "body": string(b), "ct": r.Header.Get("Content-Type"), "host": r.Host})
	}))
	defer srv.Close()
	s := newTestService(t)
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		req := HttpRequest{ID: "1", Method: m, URL: srv.URL + "/p?a=1&b=%E4%B8%AD", Headers: []KV{{"X-Test", "yes"}, {"Content-Type", "application/json"}}}
		if m != "GET" {
			req.Body = HttpBody{Kind: "raw", Text: `{"k":"中文"}`}
		}
		resp, err := s.HttpDo(req)
		if err != nil {
			t.Fatal(m, err)
		}
		if resp.Status != 201 || header(resp, "X-Echo") != "yes" {
			t.Fatalf("%s: status %d headers %v", m, resp.Status, resp.Headers)
		}
		var got map[string]string
		if err := json.Unmarshal([]byte(body(t, resp)), &got); err != nil {
			t.Fatal(err)
		}
		if got["method"] != m || got["query"] != "a=1&b=%E4%B8%AD" {
			t.Fatalf("%s: %v", m, got)
		}
		if m != "GET" && (got["body"] != `{"k":"中文"}` || got["ct"] != "application/json") {
			t.Fatalf("%s: %v", m, got)
		}
		if len(resp.Cookies) != 1 || resp.Cookies[0].Name != "sid" || !resp.Cookies[0].HTTPOnly || resp.Cookies[0].SameSite != "Lax" {
			t.Fatalf("cookies %+v", resp.Cookies)
		}
		if resp.Timing.Total <= 0 || resp.Size == 0 {
			t.Fatalf("timing/size %+v %d", resp.Timing, resp.Size)
		}
	}
}

func TestHttpFormAndHostHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		io.WriteString(w, r.Header.Get("Content-Type")+"|"+r.PostForm.Get("a b")+"|"+r.PostForm.Get("c")+"|"+r.Host)
	}))
	defer srv.Close()
	s := newTestService(t)
	resp, err := s.HttpDo(HttpRequest{Method: "POST", URL: srv.URL, Headers: []KV{{"Host", "example.test"}}, Body: HttpBody{Kind: "form", Form: []KV{{"a b", "1&2"}, {"c", "中"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := body(t, resp); got != "application/x-www-form-urlencoded|1&2|中|example.test" {
		t.Fatal(got)
	}
}

func TestHttpRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/b", 302) })
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "final") })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := newTestService(t)

	resp, err := s.HttpDo(HttpRequest{Method: "GET", URL: srv.URL + "/a", FollowRedirects: true})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 200 || body(t, resp) != "final" || len(resp.Redirects) != 1 || !strings.HasSuffix(resp.FinalURL, "/b") {
		t.Fatalf("%+v", resp)
	}
	resp, err = s.HttpDo(HttpRequest{Method: "GET", URL: srv.URL + "/a", FollowRedirects: false})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 302 || header(resp, "Location") != "/b" || len(resp.Redirects) != 0 {
		t.Fatalf("%+v", resp)
	}
}

func TestHttpRedirectLoop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", 302) }))
	defer srv.Close()
	_, err := newTestService(t).HttpDo(HttpRequest{Method: "GET", URL: srv.URL, FollowRedirects: true})
	if err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Fatal(err)
	}
}

func TestHttpTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	start := time.Now()
	_, err := newTestService(t).HttpDo(HttpRequest{Method: "GET", URL: srv.URL, TimeoutSec: 1})
	if !errors.Is(err, ErrTimeout) {
		t.Fatal(err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("too slow")
	}
}

func TestHttpCancel(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	s := newTestService(t)
	var wg sync.WaitGroup
	var err error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err = s.HttpDo(HttpRequest{ID: "x", Method: "GET", URL: srv.URL})
	}()
	<-started
	s.HttpCancel("x")
	wg.Wait()
	if !errors.Is(err, ErrCancelled) {
		t.Fatal(err)
	}
}

func TestHttpMultipart(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	os.WriteFile(file, []byte("file-content"), 0o644)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		f, fh, err := r.FormFile("upload")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		data, _ := io.ReadAll(f)
		chunked := "len"
		if r.ContentLength < 0 {
			chunked = "chunked"
		}
		io.WriteString(w, r.FormValue("name")+"|"+fh.Filename+"|"+string(data)+"|"+fh.Header.Get("Content-Type")+"|"+chunked)
	}))
	defer srv.Close()
	resp, err := newTestService(t).HttpDo(HttpRequest{Method: "POST", URL: srv.URL, Headers: []KV{{"Content-Type", "multipart/form-data"}}, Body: HttpBody{Kind: "multipart", Parts: []HttpPart{
		{Name: "name", Value: "中文"}, {Name: "upload", FilePath: file},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := body(t, resp); got != "中文|note.txt|file-content|text/plain; charset=utf-8|len" {
		t.Fatal(got, resp.Status)
	}
}

func TestHttpFileBody(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bin")
	os.WriteFile(file, []byte{0, 1, 2, 3, 255}, 0o644)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Write(b)
	}))
	defer srv.Close()
	resp, err := newTestService(t).HttpDo(HttpRequest{Method: "PUT", URL: srv.URL, Body: HttpBody{Kind: "file", FilePath: file}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal([]byte(body(t, resp)), []byte{0, 1, 2, 3, 255}) {
		t.Fatal("body mismatch")
	}
	if _, err := newTestService(t).HttpDo(HttpRequest{Method: "PUT", URL: srv.URL, Body: HttpBody{Kind: "file", FilePath: file + ".missing"}}); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func gz(s string) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write([]byte(s))
	w.Close()
	return b.Bytes()
}

func TestHttpGzip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(gz("hello gzip 你好"))
	}))
	defer srv.Close()
	s := newTestService(t)
	// Transport-negotiated gzip.
	resp, err := s.HttpDo(HttpRequest{Method: "GET", URL: srv.URL})
	if err != nil || body(t, resp) != "hello gzip 你好" {
		t.Fatal(err)
	}
	// Accept-Encoding set by the user: Go does not decode, we do.
	resp, err = s.HttpDo(HttpRequest{Method: "GET", URL: srv.URL, Headers: []KV{{"Accept-Encoding", "gzip, deflate"}}})
	if err != nil || body(t, resp) != "hello gzip 你好" {
		t.Fatal(err, body(t, resp))
	}
}

func TestHttpBodyLimitAndSave(t *testing.T) {
	payload := strings.Repeat("0123456789", 1000) // 10 000 bytes
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, payload) }))
	defer srv.Close()
	s := newTestService(t)
	s.bodyLimit = 1000
	resp, err := s.HttpDo(HttpRequest{ID: "big", Method: "GET", URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Truncated || resp.Size != 10000 || len(body(t, resp)) != 1000 {
		t.Fatalf("truncated=%v size=%d shown=%d", resp.Truncated, resp.Size, len(body(t, resp)))
	}
	out := filepath.Join(t.TempDir(), "out.bin")
	final, err := s.HttpSaveBody("big", out)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(final); string(data) != payload {
		t.Fatalf("saved %d bytes", len(data))
	}
	// Existing files are not overwritten.
	final2, err := s.HttpSaveBody("big", out)
	if err != nil || final2 == final {
		t.Fatal(final2, err)
	}
	if _, err := s.HttpSaveBody("other", out); err == nil {
		t.Fatal("expected error for unknown id")
	}
	// Exactly at the limit is not truncated.
	s.bodyLimit = 10000
	resp, err = s.HttpDo(HttpRequest{ID: "exact", Method: "GET", URL: srv.URL})
	if err != nil || resp.Truncated || resp.Size != 10000 {
		t.Fatalf("%v %+v", err, resp.Truncated)
	}
	if final, err := s.HttpSaveBody("exact", filepath.Join(t.TempDir(), "e.bin")); err != nil {
		t.Fatal(err)
	} else if data, _ := os.ReadFile(final); string(data) != payload {
		t.Fatal("exact save mismatch")
	}
}

func TestHttpTLSVerify(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "secure") }))
	defer srv.Close()
	s := newTestService(t)
	if _, err := s.HttpDo(HttpRequest{Method: "GET", URL: srv.URL}); err == nil {
		t.Fatal("expected certificate error")
	}
	resp, err := s.HttpDo(HttpRequest{Method: "GET", URL: srv.URL, InsecureTLS: true})
	if err != nil || body(t, resp) != "secure" || resp.TLSVersion == "" || resp.Timing.TLS <= 0 {
		t.Fatalf("%v %+v", err, resp)
	}
}

func TestHttpNetworkOffAndBadURL(t *testing.T) {
	s := New(Deps{DataDir: t.TempDir(), NetworkAllowed: func(string) bool { return false }})
	if _, err := s.HttpDo(HttpRequest{Method: "GET", URL: "http://127.0.0.1:1"}); !errors.Is(err, ErrNetworkDisabled) {
		t.Fatal(err)
	}
	s = newTestService(t)
	for _, u := range []string{"", "not a url", "ftp://x.test/", "http://"} {
		if _, err := s.HttpDo(HttpRequest{Method: "GET", URL: u}); err == nil {
			t.Fatalf("expected error for %q", u)
		}
	}
	// Connection refused is an error, not a panic.
	if _, err := s.HttpDo(HttpRequest{Method: "GET", URL: "http://127.0.0.1:1/"}); err == nil {
		t.Fatal("expected connection error")
	}
}

func TestHttpProxyOption(t *testing.T) {
	proxied := make(chan string, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied <- r.URL.String()
		io.WriteString(w, "via proxy")
	}))
	defer proxy.Close()
	s := newTestService(t)
	resp, err := s.HttpDo(HttpRequest{Method: "GET", URL: "http://upstream.test/x", Proxy: proxy.URL})
	if err != nil || body(t, resp) != "via proxy" {
		t.Fatal(err)
	}
	if got := <-proxied; got != "http://upstream.test/x" {
		t.Fatal(got)
	}
}
