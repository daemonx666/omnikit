package devtools

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/outpath"
)

// HTTP client tool (dev.http-client). The WebView builds the request (query, auth, variables);
// Go only sends it, so there are no CORS limits.

const (
	httpToolID = "dev.http-client"
	// DefaultBodyLimit is how many response bytes are returned to the UI; the rest goes to a temp file for "save body".
	DefaultBodyLimit = 10 << 20
)

// Stable error messages the front end maps to localized text.
var (
	ErrNetworkDisabled = errors.New("network-disabled")
	ErrCancelled       = errors.New("cancelled")
	ErrTimeout         = errors.New("timeout")
)

// KV is one header, form field or similar name/value pair.
type KV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// HttpPart is one multipart field: a text value, or a local file when FilePath is set.
type HttpPart struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	FilePath    string `json:"filePath"`
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
}

// HttpBody is the request body. Kind: "none", "raw", "form", "multipart", "file".
type HttpBody struct {
	Kind     string     `json:"kind"`
	Text     string     `json:"text"`
	Form     []KV       `json:"form"`
	Parts    []HttpPart `json:"parts"`
	FilePath string     `json:"filePath"`
}

// HttpRequest is a fully built request.
type HttpRequest struct {
	ID              string   `json:"id"`
	Method          string   `json:"method"`
	URL             string   `json:"url"`
	Headers         []KV     `json:"headers"`
	Body            HttpBody `json:"body"`
	TimeoutSec      int      `json:"timeoutSec"`
	FollowRedirects bool     `json:"followRedirects"`
	InsecureTLS     bool     `json:"insecureTls"`
	// Proxy: "" = from environment (HTTP_PROXY, HTTPS_PROXY, NO_PROXY), "none" = direct, otherwise a proxy URL.
	Proxy string `json:"proxy"`
}

// HttpTiming is in milliseconds, for the final hop. Zero means "not applicable" (reused connection, IP address).
type HttpTiming struct {
	DNS       float64 `json:"dns"`
	Connect   float64 `json:"connect"`
	TLS       float64 `json:"tls"`
	FirstByte float64 `json:"firstByte"`
	Total     float64 `json:"total"`
}

// HttpCookie is one Set-Cookie of the response (display only; nothing is stored).
type HttpCookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Expires  string `json:"expires"`
	MaxAge   int    `json:"maxAge"`
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"httpOnly"`
	SameSite string `json:"sameSite"`
}

// HttpResponse is what the UI shows.
type HttpResponse struct {
	ID          string       `json:"id"`
	Status      int          `json:"status"`
	StatusText  string       `json:"statusText"`
	Proto       string       `json:"proto"`
	FinalURL    string       `json:"finalUrl"`
	Redirects   []string     `json:"redirects"`
	Headers     []KV         `json:"headers"`
	Cookies     []HttpCookie `json:"cookies"`
	ContentType string       `json:"contentType"`
	// BodyB64 holds at most the display limit of (decompressed) body bytes.
	BodyB64 string `json:"bodyB64"`
	// Size is the full decompressed body size; Truncated when more than BodyB64 was kept.
	Size       int64      `json:"size"`
	Truncated  bool       `json:"truncated"`
	Timing     HttpTiming `json:"timing"`
	RemoteAddr string     `json:"remoteAddr"`
	TLSVersion string     `json:"tlsVersion"`
}

type savedBody struct {
	id   string
	mem  []byte
	tmp  string // full body when truncated
	size int64
}

type httpState struct {
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	last    *savedBody
}

func (s *Service) network(toolID string) error {
	if s.deps.NetworkAllowed == nil || !s.deps.NetworkAllowed(toolID) {
		return ErrNetworkDisabled
	}
	return nil
}

// HttpDo sends the request and returns the response. Errors: ErrNetworkDisabled, ErrCancelled, ErrTimeout or the transport error.
func (s *Service) HttpDo(req HttpRequest) (*HttpResponse, error) {
	if err := s.network(httpToolID); err != nil {
		return nil, err
	}
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("invalid URL: %q (need http:// or https://)", req.URL)
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if req.TimeoutSec > 0 {
		var c2 context.CancelFunc
		ctx, c2 = context.WithTimeout(ctx, time.Duration(req.TimeoutSec)*time.Second)
		defer c2()
	}
	s.http.mu.Lock()
	if s.http.cancels == nil {
		s.http.cancels = map[string]context.CancelFunc{}
	}
	if req.ID != "" {
		s.http.cancels[req.ID] = cancel
	}
	s.http.mu.Unlock()
	defer func() {
		s.http.mu.Lock()
		delete(s.http.cancels, req.ID)
		s.http.mu.Unlock()
	}()

	body, cleanup, err := buildBody(req.Body)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	// Timing of the final hop.
	var tm timing
	start := time.Now()
	trace := &httptrace.ClientTrace{
		GetConn: func(string) { tm.reset(time.Now()) },
		GotConn: func(i httptrace.GotConnInfo) {
			if i.Conn != nil {
				tm.remote = i.Conn.RemoteAddr().String()
			}
		},
		DNSStart:             func(httptrace.DNSStartInfo) { tm.dnsStart = time.Now() },
		DNSDone:              func(httptrace.DNSDoneInfo) { tm.dnsDone = time.Now() },
		ConnectStart:         func(_, _ string) { tm.connStart = time.Now() },
		ConnectDone:          func(_, _ string, _ error) { tm.connDone = time.Now() },
		TLSHandshakeStart:    func() { tm.tlsStart = time.Now() },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { tm.tlsDone = time.Now() },
		WroteRequest:         func(httptrace.WroteRequestInfo) { tm.wrote = time.Now() },
		GotFirstResponseByte: func() { tm.first = time.Now() },
	}
	httpReq, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, u.String(), body.reader)
	if err != nil {
		return nil, err
	}
	if body.getBody != nil {
		httpReq.GetBody = body.getBody
		httpReq.ContentLength = body.length
		if body.length == 0 {
			httpReq.Body = http.NoBody
		}
	}
	for _, h := range req.Headers {
		name := strings.TrimSpace(h.Name)
		if name == "" {
			continue
		}
		if strings.EqualFold(name, "Host") {
			httpReq.Host = h.Value
			continue
		}
		httpReq.Header.Add(name, h.Value)
	}
	if body.contentType != "" && (body.forceContentType || httpReq.Header.Get("Content-Type") == "") {
		httpReq.Header.Set("Content-Type", body.contentType)
	}
	if httpReq.Header.Get("User-Agent") == "" {
		httpReq.Header.Set("User-Agent", "OmniKit")
	}

	var redirects []string
	client := &http.Client{
		Transport: newTransport(req),
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if !req.FollowRedirects {
				return http.ErrUseLastResponse
			}
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			redirects = append(redirects, r.URL.String())
			return nil
		},
	}
	defer client.CloseIdleConnections()

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, mapCtxErr(ctx, err)
	}
	defer resp.Body.Close()

	reader := io.Reader(resp.Body)
	if !resp.Uncompressed {
		switch strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))) {
		case "gzip", "x-gzip":
			zr, err := gzip.NewReader(resp.Body)
			if err != nil {
				return nil, fmt.Errorf("gzip: %w", err)
			}
			reader = zr
		case "deflate":
			reader = flate.NewReader(resp.Body)
		}
	}
	limit := s.bodyLimit
	if limit <= 0 {
		limit = DefaultBodyLimit
	}
	saved, err := readLimited(ctx, reader, limit)
	if err != nil {
		return nil, mapCtxErr(ctx, err)
	}
	saved.id = req.ID
	end := time.Now()

	out := &HttpResponse{
		ID:          req.ID,
		Status:      resp.StatusCode,
		StatusText:  strings.TrimSpace(strings.TrimPrefix(resp.Status, fmt.Sprint(resp.StatusCode))),
		Proto:       resp.Proto,
		FinalURL:    resp.Request.URL.String(),
		Redirects:   redirects,
		ContentType: resp.Header.Get("Content-Type"),
		BodyB64:     base64.StdEncoding.EncodeToString(saved.mem),
		Size:        saved.size,
		Truncated:   saved.size > int64(len(saved.mem)),
		Timing:      tm.result(start, end),
	}
	if out.Redirects == nil {
		out.Redirects = []string{}
	}
	for name, vals := range resp.Header {
		for _, v := range vals {
			out.Headers = append(out.Headers, KV{Name: name, Value: v})
		}
	}
	sortKV(out.Headers)
	out.Cookies = []HttpCookie{}
	for _, c := range resp.Cookies() {
		hc := HttpCookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, MaxAge: c.MaxAge, Secure: c.Secure, HTTPOnly: c.HttpOnly}
		if !c.Expires.IsZero() {
			hc.Expires = c.Expires.UTC().Format(time.RFC1123)
		}
		switch c.SameSite {
		case http.SameSiteLaxMode:
			hc.SameSite = "Lax"
		case http.SameSiteStrictMode:
			hc.SameSite = "Strict"
		case http.SameSiteNoneMode:
			hc.SameSite = "None"
		}
		out.Cookies = append(out.Cookies, hc)
	}
	if resp.TLS != nil {
		out.TLSVersion = tlsVersionName(resp.TLS.Version)
	}
	if tm.remote != "" {
		out.RemoteAddr = tm.remote
	}
	s.keepBody(saved)
	return out, nil
}

// HttpCancel aborts an in-flight request started with the same ID.
func (s *Service) HttpCancel(id string) {
	s.http.mu.Lock()
	c := s.http.cancels[id]
	s.http.mu.Unlock()
	if c != nil {
		c()
	}
}

// HttpSaveBody writes the full body of response id to path (picked with pickSavePath). Returns the final path.
func (s *Service) HttpSaveBody(id, path string) (string, error) {
	s.http.mu.Lock()
	b := s.http.last
	s.http.mu.Unlock()
	if b == nil || b.id != id {
		return "", errors.New("response body is no longer available; send the request again")
	}
	if path == "" {
		return "", errors.New("no path")
	}
	final := outpath.Free(path)
	f, err := outpath.Create(final)
	if err != nil {
		return "", err
	}
	var src io.Reader = bytes.NewReader(b.mem)
	if b.tmp != "" {
		tf, err := os.Open(b.tmp)
		if err != nil {
			f.Abort()
			return "", err
		}
		defer tf.Close()
		src = tf
	}
	if _, err := io.Copy(f, src); err != nil {
		f.Abort()
		return "", err
	}
	if err := f.Commit(); err != nil {
		return "", err
	}
	return final, nil
}

func (s *Service) keepBody(b *savedBody) {
	s.http.mu.Lock()
	old := s.http.last
	s.http.last = b
	s.http.mu.Unlock()
	if old != nil && old.tmp != "" {
		_ = os.Remove(old.tmp)
	}
}

func (s *Service) closeHTTP() {
	s.keepBody(nil)
}

// readLimited keeps the first limit bytes in memory and spills the whole body to a temp file when it is larger.
func readLimited(ctx context.Context, r io.Reader, limit int64) (*savedBody, error) {
	var mem bytes.Buffer
	n, err := io.CopyN(&mem, r, limit)
	if err == io.EOF {
		return &savedBody{mem: mem.Bytes(), size: n}, nil
	}
	if err != nil {
		return nil, err
	}
	// More may follow: probe one byte.
	probe := make([]byte, 1)
	k, perr := io.ReadFull(r, probe)
	if k == 0 {
		if perr == io.EOF || perr == io.ErrUnexpectedEOF {
			return &savedBody{mem: mem.Bytes(), size: n}, nil
		}
		return nil, perr
	}
	tf, err := os.CreateTemp("", "omnikit-http-*.body")
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*savedBody, error) {
		tf.Close()
		_ = os.Remove(tf.Name())
		return nil, err
	}
	if _, err := tf.Write(mem.Bytes()); err != nil {
		return fail(err)
	}
	if _, err := tf.Write(probe); err != nil {
		return fail(err)
	}
	rest, err := io.Copy(tf, &ctxReader{ctx, r})
	if err != nil {
		return fail(err)
	}
	if err := tf.Close(); err != nil {
		return fail(err)
	}
	return &savedBody{mem: mem.Bytes(), tmp: tf.Name(), size: n + 1 + rest}, nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func mapCtxErr(ctx context.Context, err error) error {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
		return ErrTimeout
	case errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled):
		return ErrCancelled
	}
	return err
}

func newTransport(req HttpRequest) *http.Transport {
	tr := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   30 * time.Second,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
		ResponseHeaderTimeout: 0,
	}
	switch p := strings.TrimSpace(req.Proxy); {
	case p == "":
		tr.Proxy = http.ProxyFromEnvironment
	case strings.EqualFold(p, "none"):
		tr.Proxy = nil
	default:
		if pu, err := url.Parse(p); err == nil {
			tr.Proxy = http.ProxyURL(pu)
		} else {
			tr.Proxy = http.ProxyFromEnvironment
		}
	}
	if req.InsecureTLS {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit user opt-in, warned in the UI
	}
	return tr
}

type timing struct {
	dnsStart, dnsDone, connStart, connDone, tlsStart, tlsDone, hop, wrote, first time.Time
	remote                                                                       string
}

func (t *timing) reset(now time.Time) { *t = timing{hop: now} }

func ms(a, b time.Time) float64 {
	if a.IsZero() || b.IsZero() || b.Before(a) {
		return 0
	}
	return float64(b.Sub(a).Microseconds()) / 1000
}

func (t *timing) result(start, end time.Time) HttpTiming {
	r := HttpTiming{
		DNS:     ms(t.dnsStart, t.dnsDone),
		Connect: ms(t.connStart, t.connDone),
		TLS:     ms(t.tlsStart, t.tlsDone),
		Total:   ms(start, end),
	}
	r.FirstByte = ms(t.wrote, t.first)
	return r
}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS10:
		return "TLS 1.0"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	}
	return ""
}

type builtBody struct {
	reader           io.Reader
	getBody          func() (io.ReadCloser, error)
	length           int64
	contentType      string
	forceContentType bool
}

func buildBody(b HttpBody) (builtBody, func(), error) {
	noop := func() {}
	switch b.Kind {
	case "", "none":
		return builtBody{}, noop, nil
	case "raw":
		data := []byte(b.Text)
		return bytesBody(data, ""), noop, nil
	case "form":
		var parts []string
		for _, kv := range b.Form {
			if kv.Name == "" {
				continue
			}
			parts = append(parts, url.QueryEscape(kv.Name)+"="+url.QueryEscape(kv.Value))
		}
		return bytesBody([]byte(strings.Join(parts, "&")), "application/x-www-form-urlencoded"), noop, nil
	case "file":
		if b.FilePath == "" {
			return builtBody{}, noop, errors.New("no file selected for the request body")
		}
		return fileBody(b.FilePath, "")
	case "multipart":
		tmp, ctype, err := writeMultipart(b.Parts)
		if err != nil {
			return builtBody{}, noop, err
		}
		bb, cleanup, err := fileBody(tmp, ctype)
		if err != nil {
			_ = os.Remove(tmp)
			return builtBody{}, noop, err
		}
		bb.forceContentType = true
		return bb, func() { cleanup(); _ = os.Remove(tmp) }, nil
	}
	return builtBody{}, noop, fmt.Errorf("unknown body kind %q", b.Kind)
}

func bytesBody(data []byte, ctype string) builtBody {
	return builtBody{
		reader:      bytes.NewReader(data),
		getBody:     func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil },
		length:      int64(len(data)),
		contentType: ctype,
	}
}

func fileBody(path, ctype string) (builtBody, func(), error) {
	st, err := os.Stat(path)
	if err != nil {
		return builtBody{}, func() {}, err
	}
	if st.IsDir() {
		return builtBody{}, func() {}, fmt.Errorf("%s is a folder", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return builtBody{}, func() {}, err
	}
	return builtBody{
		reader: f,
		getBody: func() (io.ReadCloser, error) {
			return os.Open(path)
		},
		length:      st.Size(),
		contentType: ctype,
	}, func() { f.Close() }, nil
}

var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\r", "%0D", "\n", "%0A")

// writeMultipart writes the parts to a temp file (so Content-Length is known) and returns its path and content type.
func writeMultipart(parts []HttpPart) (string, string, error) {
	tf, err := os.CreateTemp("", "omnikit-http-*.multipart")
	if err != nil {
		return "", "", err
	}
	mw := multipart.NewWriter(tf)
	fail := func(err error) (string, string, error) {
		tf.Close()
		_ = os.Remove(tf.Name())
		return "", "", err
	}
	for _, p := range parts {
		if p.Name == "" {
			continue
		}
		if p.FilePath == "" {
			if err := mw.WriteField(p.Name, p.Value); err != nil {
				return fail(err)
			}
			continue
		}
		name := p.FileName
		if name == "" {
			name = filepath.Base(p.FilePath)
		}
		ct := p.ContentType
		if ct == "" {
			ct = mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
		}
		if ct == "" {
			ct = "application/octet-stream"
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, quoteEscaper.Replace(p.Name), quoteEscaper.Replace(name)))
		h.Set("Content-Type", ct)
		w, err := mw.CreatePart(h)
		if err != nil {
			return fail(err)
		}
		src, err := os.Open(p.FilePath)
		if err != nil {
			return fail(err)
		}
		_, err = io.Copy(w, src)
		src.Close()
		if err != nil {
			return fail(err)
		}
	}
	if err := mw.Close(); err != nil {
		return fail(err)
	}
	if err := tf.Close(); err != nil {
		_ = os.Remove(tf.Name())
		return "", "", err
	}
	return tf.Name(), mw.FormDataContentType(), nil
}

func sortKV(h []KV) {
	// Stable, case-insensitive by name; keeps multi-value order.
	for i := 1; i < len(h); i++ {
		for j := i; j > 0 && strings.ToLower(h[j].Name) < strings.ToLower(h[j-1].Name); j-- {
			h[j], h[j-1] = h[j-1], h[j]
		}
	}
}
