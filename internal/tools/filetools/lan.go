package filetools

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/grandcat/zeroconf"
	"github.com/skip2/go-qrcode"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/daemonx666/omnikit/internal/outpath"
)

// LanEventName carries transfer events to the front end.
const LanEventName = "filetools:lan"

// ErrNetworkDisabled is returned when the user has not allowed file.lan-transfer in Settings → Privacy.
var ErrNetworkDisabled = errors.New("network-disabled")

//go:embed lan_page.html
var lanPage string

// LanOptions are the settings for a sharing session.
type LanOptions struct {
	Shared      []string `json:"shared"`      // files others can download
	ReceiveDir  string   `json:"receiveDir"`  // where uploads go ("" = ~/Downloads)
	MaxUploadMB int      `json:"maxUploadMB"` // 0 = 4096
	Mdns        bool     `json:"mdns"`        // advertise _omnikit._tcp
}

// LanURL is one address the session can be reached on.
type LanURL struct {
	IP  string `json:"ip"`
	URL string `json:"url"`
	QR  string `json:"qr"` // PNG data URL
}

// LanShared is a file offered for download.
type LanShared struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// LanStatus describes the running (or stopped) session.
type LanStatus struct {
	Running     bool        `json:"running"`
	Port        int         `json:"port"`
	URLs        []LanURL    `json:"urls"`
	Shared      []LanShared `json:"shared"`
	ReceiveDir  string      `json:"receiveDir"`
	MaxUploadMB int         `json:"maxUploadMB"`
	Mdns        bool        `json:"mdns"`
	IdleMinutes int         `json:"idleMinutes"`
}

// LanEvent is emitted while the session runs.
type LanEvent struct {
	Type   string `json:"type"` // upload-start | upload-progress | upload-done | upload-failed | download | stopped
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Path   string `json:"path,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Total  int64  `json:"total,omitempty"`
	Error  string `json:"error,omitempty"`
	Reason string `json:"reason,omitempty"` // for stopped: user | idle
}

type lanServer struct {
	token      string
	srv        *http.Server
	ln         net.Listener
	mdns       *zeroconf.Server
	receiveDir string
	maxUpload  int64
	idle       time.Duration
	emit       func(LanEvent)
	onStop     func()

	mu     sync.Mutex
	shared []LanShared

	last    atomic.Int64 // unix nano of the last request
	seq     atomic.Int64
	stopped chan struct{}
	once    sync.Once
}

func newToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func lanIPv4s() []string {
	var out []string
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip.IsLinkLocalUnicast() || ip.IsLoopback() {
				continue
			}
			out = append(out, ip.String())
		}
	}
	return out
}

func defaultReceiveDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, "Downloads")
	}
	return "."
}

// startLanServer listens on bind (use "0.0.0.0:0" for the LAN) and serves until stop.
func startLanServer(bind string, o LanOptions, idle time.Duration, emit func(LanEvent)) (*lanServer, error) {
	dir := o.ReceiveDir
	if dir == "" {
		dir = defaultReceiveDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	maxMB := o.MaxUploadMB
	if maxMB <= 0 {
		maxMB = 4096
	}
	l := &lanServer{
		token:      newToken(),
		receiveDir: dir,
		maxUpload:  int64(maxMB) << 20,
		idle:       idle,
		emit:       emit,
		stopped:    make(chan struct{}),
	}
	if err := l.setShared(o.Shared); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", bind)
	if err != nil {
		return nil, err
	}
	l.ln = ln
	l.last.Store(time.Now().UnixNano())
	l.srv = &http.Server{Handler: http.HandlerFunc(l.handle), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute}
	go l.srv.Serve(ln)
	go l.watchIdle()
	return l, nil
}

func (l *lanServer) port() int { return l.ln.Addr().(*net.TCPAddr).Port }

func (l *lanServer) setShared(paths []string) error {
	var list []LanShared
	for i, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			return err
		}
		if fi.IsDir() {
			return fmt.Errorf("%s is a folder; only files can be shared", fi.Name())
		}
		list = append(list, LanShared{ID: i, Name: fi.Name(), Path: p, Size: fi.Size()})
	}
	l.mu.Lock()
	l.shared = list
	l.mu.Unlock()
	return nil
}

func (l *lanServer) sharedList() []LanShared {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LanShared(nil), l.shared...)
}

func (l *lanServer) watchIdle() {
	tick := l.idle / 10
	if tick > 15*time.Second {
		tick = 15 * time.Second
	}
	if tick < 5*time.Millisecond {
		tick = 5 * time.Millisecond
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-l.stopped:
			return
		case <-t.C:
			if time.Since(time.Unix(0, l.last.Load())) > l.idle {
				l.stop("idle")
				return
			}
		}
	}
}

// stop shuts the server down (once) and reports why.
func (l *lanServer) stop(reason string) {
	l.once.Do(func() {
		close(l.stopped)
		if l.mdns != nil {
			l.mdns.Shutdown()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := l.srv.Shutdown(ctx); err != nil {
			l.srv.Close()
		}
		if l.onStop != nil {
			l.onStop()
		}
		l.emit(LanEvent{Type: "stopped", Reason: reason})
	})
}

func (l *lanServer) urls(host string) string {
	return fmt.Sprintf("http://%s:%d/%s/", host, l.port(), l.token)
}

func lanLang(r *http.Request) string {
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		if strings.HasPrefix(tag, "zh") {
			return "zh-CN"
		}
		if strings.HasPrefix(tag, "en") {
			return "en"
		}
	}
	return "en"
}

var lanStrings = map[string]map[string]string{
	"zh-CN": {"download": "可下载的文件", "upload": "发送文件到这台电脑", "choose": "选择要发送的文件", "none": "没有共享的文件", "save": "下载", "done": "已完成", "failed": "失败", "tooBig": "文件太大"},
	"en":    {"download": "Files to download", "upload": "Send files to this computer", "choose": "Choose files to send", "none": "No files are shared", "save": "Download", "done": "Done", "failed": "Failed", "tooBig": "Too large"},
}

func notFound(w http.ResponseWriter) { http.Error(w, "not found", http.StatusNotFound) }

func (l *lanServer) handle(w http.ResponseWriter, r *http.Request) {
	l.last.Store(time.Now().UnixNano())
	// Path is /<token>/<rest>. The token is compared in constant time; every other
	// request, whatever its path, gets the same 404.
	p := strings.TrimPrefix(r.URL.Path, "/")
	tok, rest, _ := strings.Cut(p, "/")
	if subtle.ConstantTimeCompare([]byte(tok), []byte(l.token)) != 1 {
		notFound(w)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	switch {
	case rest == "" && !strings.HasSuffix(r.URL.Path, "/"):
		http.Redirect(w, r, "/"+l.token+"/", http.StatusFound)
	case rest == "" && r.Method == http.MethodGet:
		l.servePage(w, r)
	case rest == "api/files" && r.Method == http.MethodGet:
		type item struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Size int64  `json:"size"`
		}
		out := []item{}
		for _, s := range l.sharedList() {
			if fi, err := os.Stat(s.Path); err == nil && fi.Mode().IsRegular() {
				out = append(out, item{s.ID, s.Name, fi.Size()})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	case strings.HasPrefix(rest, "dl/") && r.Method == http.MethodGet:
		l.serveDownload(w, r, strings.TrimPrefix(rest, "dl/"))
	case rest == "up" && r.Method == http.MethodPost:
		l.receive(w, r)
	default:
		notFound(w)
	}
}

func (l *lanServer) servePage(w http.ResponseWriter, r *http.Request) {
	lang := lanLang(r)
	i18n, _ := json.Marshal(lanStrings[lang])
	page := strings.NewReplacer("__LANG__", lang, "__I18N__", string(i18n)).Replace(lanPage)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'")
	io.WriteString(w, page)
}

func (l *lanServer) serveDownload(w http.ResponseWriter, r *http.Request, idStr string) {
	id, err := strconv.Atoi(idStr)
	if err != nil {
		notFound(w)
		return
	}
	var sf *LanShared
	for _, s := range l.sharedList() {
		if s.ID == id {
			s := s
			sf = &s
			break
		}
	}
	if sf == nil {
		notFound(w)
		return
	}
	f, err := os.Open(sf.Path)
	if err != nil {
		notFound(w)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		notFound(w)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(sf.Name))
	if r.Header.Get("Range") == "" {
		l.emit(LanEvent{Type: "download", Name: sf.Name, Size: fi.Size()})
	}
	http.ServeContent(w, r, sf.Name, fi.ModTime(), &activityReader{f, &l.last})
}

type activityReader struct {
	*os.File
	last *atomic.Int64
}

func (a *activityReader) Read(p []byte) (int, error) {
	a.last.Store(time.Now().UnixNano())
	return a.File.Read(p)
}

// sanitizeUploadName makes a safe single-component file name from what the client sent.
func sanitizeUploadName(raw string) string {
	name := raw
	if i := strings.LastIndexAny(name, "/\\"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune("<>:\"|?*", r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if len(name) > 200 {
		name = name[:200]
		for len(name) > 0 && !utf8.ValidString(name) { // do not leave half a character
			name = name[:len(name)-1]
		}
	}
	if name == "" {
		name = "upload"
	}
	if ValidateFileName(name) != nil {
		name = "_" + name
	}
	return name
}

type uploadWriter struct {
	w        io.Writer
	l        *lanServer
	id, name string
	total    int64
	done     int64
	lastEmit time.Time
}

func (u *uploadWriter) Write(p []byte) (int, error) {
	n, err := u.w.Write(p)
	u.done += int64(n)
	now := time.Now()
	u.l.last.Store(now.UnixNano())
	if now.Sub(u.lastEmit) > 150*time.Millisecond {
		u.lastEmit = now
		u.l.emit(LanEvent{Type: "upload-progress", ID: u.id, Name: u.name, Size: u.done, Total: u.total})
	}
	return n, err
}

func (l *lanServer) receive(w http.ResponseWriter, r *http.Request) {
	raw := r.Header.Get("X-Filename")
	if dec, err := url.PathUnescape(raw); err == nil {
		raw = dec
	}
	name := sanitizeUploadName(raw)
	if r.ContentLength > l.maxUpload {
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		return
	}
	total := r.ContentLength
	id := fmt.Sprintf("u%d", l.seq.Add(1))
	dest := outpath.Free(filepath.Join(l.receiveDir, name))
	f, err := outpath.Create(dest)
	if err != nil {
		http.Error(w, "cannot write", http.StatusInternalServerError)
		return
	}
	l.emit(LanEvent{Type: "upload-start", ID: id, Name: filepath.Base(dest), Total: total})
	body := http.MaxBytesReader(w, r.Body, l.maxUpload)
	uw := &uploadWriter{w: f, l: l, id: id, name: filepath.Base(dest), total: total}
	_, err = io.Copy(uw, body)
	if err != nil {
		f.Abort()
		l.emit(LanEvent{Type: "upload-failed", ID: id, Name: filepath.Base(dest), Error: err.Error()})
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "upload failed", http.StatusBadRequest)
		}
		return
	}
	if err := f.Commit(); err != nil {
		l.emit(LanEvent{Type: "upload-failed", ID: id, Name: filepath.Base(dest), Error: err.Error()})
		http.Error(w, "cannot write", http.StatusInternalServerError)
		return
	}
	l.emit(LanEvent{Type: "upload-done", ID: id, Name: filepath.Base(dest), Path: dest, Size: uw.done, Total: uw.done})
	w.WriteHeader(http.StatusOK)
}

func (l *lanServer) status() LanStatus {
	st := LanStatus{
		Running:     true,
		Port:        l.port(),
		Shared:      l.sharedList(),
		ReceiveDir:  l.receiveDir,
		MaxUploadMB: int(l.maxUpload >> 20),
		Mdns:        l.mdns != nil,
		IdleMinutes: int(l.idle / time.Minute),
		URLs:        []LanURL{},
	}
	for _, ip := range lanIPv4s() {
		u := l.urls(ip)
		qr := ""
		if png, err := qrcode.Encode(u, qrcode.Medium, 220); err == nil {
			qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		}
		st.URLs = append(st.URLs, LanURL{IP: ip, URL: u, QR: qr})
	}
	return st
}

func emitLan(e LanEvent) {
	if app := application.Get(); app != nil {
		app.Event.Emit(LanEventName, e)
	}
}

// LanStart opens the sharing server on the local network. It refuses unless the user
// allowed file.lan-transfer in Settings → Privacy (error "network-disabled").
func (s *Service) LanStart(o LanOptions) (LanStatus, error) {
	if s.deps.NetworkAllowed == nil || !s.deps.NetworkAllowed("file.lan-transfer") {
		return LanStatus{}, ErrNetworkDisabled
	}
	s.lanMu.Lock()
	defer s.lanMu.Unlock()
	if s.lan != nil {
		return s.lan.status(), nil
	}
	l, err := startLanServer("0.0.0.0:0", o, 30*time.Minute, emitLan)
	if err != nil {
		return LanStatus{}, err
	}
	l.onStop = func() {
		s.lanMu.Lock()
		if s.lan == l {
			s.lan = nil
		}
		s.lanMu.Unlock()
	}
	if o.Mdns {
		host, _ := os.Hostname()
		if srv, err := zeroconf.Register("OmniKit "+host, "_omnikit._tcp", "local.", l.port(), []string{"v=1"}, nil); err == nil {
			l.mdns = srv
		}
	}
	s.lan = l
	return l.status(), nil
}

// LanStop closes the server.
func (s *Service) LanStop() {
	s.lanMu.Lock()
	l := s.lan
	s.lanMu.Unlock()
	if l != nil {
		l.stop("user")
	}
}

// LanState returns the current session (Running false when stopped).
func (s *Service) LanState() LanStatus {
	s.lanMu.Lock()
	defer s.lanMu.Unlock()
	if s.lan == nil {
		return LanStatus{URLs: []LanURL{}, Shared: []LanShared{}}
	}
	return s.lan.status()
}

// LanSetShared replaces the list of downloadable files while the server runs.
func (s *Service) LanSetShared(paths []string) (LanStatus, error) {
	s.lanMu.Lock()
	defer s.lanMu.Unlock()
	if s.lan == nil {
		return LanStatus{URLs: []LanURL{}, Shared: []LanShared{}}, errors.New("not running")
	}
	if err := s.lan.setShared(paths); err != nil {
		return LanStatus{}, err
	}
	return s.lan.status(), nil
}
