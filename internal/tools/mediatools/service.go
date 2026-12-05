package mediatools

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// Service holds methods the front end calls directly (the two recorders).
type Service struct {
	deps Deps

	mu     sync.Mutex
	screen *screenSession
	seq    int
}

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d} }

// ServiceShutdown stops a running screen recording when the app quits.
func (s *Service) ServiceShutdown() error {
	s.mu.Lock()
	sess := s.screen
	s.mu.Unlock()
	if sess != nil {
		sess.stop(8 * time.Second)
	}
	return nil
}

// ---- audio recorder ----

// RecorderFormats lists the save formats this FFmpeg build can produce
// ("m4a", "mp3", "wav", "opus", "flac"). It returns an error (FFMPEG_NOT_FOUND)
// when FFmpeg is missing; the page then saves the raw recording.
func (s *Service) RecorderFormats() ([]string, error) {
	info, err := s.deps.ffInfo(context.Background())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range []struct{ id, format string }{{"m4a", "aac"}, {"mp3", "mp3"}, {"wav", "wav"}, {"opus", "opus"}, {"flac", "flac"}} {
		if _, _, _, _, err := codecPlan(info, audioReq{Format: f.format}); err == nil {
			out = append(out, f.id)
		}
	}
	return out, nil
}

// RecordingSave describes a recording sent from the page.
type RecordingSave struct {
	Data   string `json:"data"`   // base64 of the recorded blob
	Mime   string `json:"mime"`   // "audio/webm;codecs=opus", "audio/mp4"…
	Format string `json:"format"` // m4a | mp3 | wav | opus | flac
	Path   string `json:"path"`   // chosen with pickSavePath
}

var recFormat = map[string]string{"m4a": "aac", "mp3": "mp3", "wav": "wav", "opus": "opus", "flac": "flac"}

// RecorderSave converts a recording made in the WebView into the chosen format
// and writes it to Path (the user confirmed replacing it in the Save dialog).
func (s *Service) RecorderSave(req RecordingSave) (string, error) {
	return s.recorderSave(context.Background(), req)
}

func (s *Service) recorderSave(ctx context.Context, req RecordingSave) (string, error) {
	format, ok := recFormat[req.Format]
	if !ok {
		return "", fmt.Errorf("unknown format %q", req.Format)
	}
	if req.Path == "" {
		return "", errors.New("no save location")
	}
	info, err := s.deps.ffInfo(ctx)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil || len(raw) == 0 {
		return "", errors.New("the recording is empty")
	}
	src, err := os.CreateTemp("", "omnikit-rec-*"+mimeExt(req.Mime))
	if err != nil {
		return "", err
	}
	defer os.Remove(src.Name())
	_, werr := src.Write(raw)
	if cerr := src.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return "", werr
	}
	p, err := s.deps.FF.Probe(ctx, src.Name())
	if err != nil {
		return "", err
	}
	plan, err := planAudio(src.Name(), audioReq{Format: format}, info, p)
	if err != nil {
		return "", err
	}
	dst := req.Path
	if !strings.EqualFold(filepath.Ext(dst), plan.Ext) {
		dst = strings.TrimSuffix(dst, filepath.Ext(dst)) + plan.Ext
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".omnikit-*.part")
	if err != nil {
		return "", err
	}
	tmp.Close()
	defer os.Remove(tmp.Name()) // no-op after the rename
	args := append(append([]string{}, plan.Args...), "-f", plan.Muxer, "-y", tmp.Name())
	if err := s.deps.FF.Run(ctx, args, media.RunOptions{Duration: p.Duration}); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return "", err
	}
	return dst, nil
}

func mimeExt(mime string) string {
	m := strings.ToLower(mime)
	switch {
	case strings.Contains(m, "mp4"), strings.Contains(m, "aac"):
		return ".m4a"
	case strings.Contains(m, "ogg"):
		return ".ogg"
	case strings.Contains(m, "wav"):
		return ".wav"
	}
	return ".webm"
}

// ---- screen recorder ----

// ScreenDevices describes what the screen recorder can capture on this machine.
type ScreenDevices struct {
	Platform      string   `json:"platform"` // darwin | windows | other
	Supported     bool     `json:"supported"`
	Screens       []Device `json:"screens"`
	Audio         []Device `json:"audio"`
	Encoder       string   `json:"encoder"`
	Hardware      bool     `json:"hardware"` // the encoder is a hardware encoder
	DefaultFolder string   `json:"defaultFolder"`
}

func defaultCaptureFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Movies")
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(home, "Videos")
	}
	return home
}

// listOutput runs ffmpeg with args and returns its stderr+stdout (these commands exit non-zero by design).
func (s *Service) listOutput(ctx context.Context, args ...string) (string, error) {
	path, err := s.deps.FF.Path()
	if err != nil {
		return "", err
	}
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, path, append([]string{"-hide_banner", "-nostdin"}, args...)...)
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput()
	return string(out), nil
}

// ScreenRecorderDevices lists screens and microphones.
func (s *Service) ScreenRecorderDevices() (ScreenDevices, error) {
	ctx := context.Background()
	info, err := s.deps.ffInfo(ctx)
	if err != nil {
		return ScreenDevices{}, err
	}
	d := ScreenDevices{Platform: runtime.GOOS, DefaultFolder: defaultCaptureFolder()}
	switch runtime.GOOS {
	case "darwin":
		out, err := s.listOutput(ctx, "-f", "avfoundation", "-list_devices", "true", "-i", "")
		if err != nil {
			return d, err
		}
		d.Screens, d.Audio = parseAVFoundationDevices(out)
		d.Supported = len(d.Screens) > 0
	case "windows":
		out, err := s.listOutput(ctx, "-list_devices", "true", "-f", "dshow", "-i", "dummy")
		if err != nil {
			return d, err
		}
		_, d.Audio = parseDshowDevices(out)
		d.Screens = []Device{{Index: 0, Name: "Display 1"}}
		d.Supported = true
	default:
		d.Platform = "other"
	}
	if enc, err := pickVideoEncoder(info, "h264"); err == nil {
		d.Encoder, d.Hardware = enc, isHardwareEncoder(enc)
	}
	return d, nil
}

// ScreenStatus is polled by the page while recording.
type ScreenStatus struct {
	ID       string `json:"id"`
	Running  bool   `json:"running"`
	Elapsed  int64  `json:"elapsedMs"`
	Error    string `json:"error,omitempty"`
	NeedPerm bool   `json:"needPermission,omitempty"` // macOS: probably Screen Recording permission
	// Stalled: ffmpeg runs but no frame has been written after a few seconds. On macOS
	// that is what a missing Screen Recording permission looks like.
	Stalled bool `json:"stalled,omitempty"`
}

// ErrNoFrames is the error text of a recording that never received a frame.
const ErrNoFrames = "NO_FRAMES"

// ScreenRecording is a finished recording.
type ScreenRecording struct {
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	DurationMs int64  `json:"durationMs"`
}

type screenSession struct {
	id      string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stderr  fmt.Stringer
	tmp     *outpath.File
	final   string
	started time.Time
	done    chan struct{}

	mu       sync.Mutex
	exitErr  error
	stopping bool
	killed   bool
	mediaMs  int64
}

// ScreenRecorderStart begins recording and returns the session id.
func (s *Service) ScreenRecorderStart(o ScreenOptions) (string, error) {
	ctx := context.Background()
	info, err := s.deps.ffInfo(ctx)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.screen != nil && s.screen.running() {
		return "", errors.New("a recording is already running")
	}
	sess, err := s.launchScreen(o, info)
	if err != nil {
		return "", err
	}
	// Some Macs only offer uyvy422: when nv12 is refused straight away, retry once.
	if runtime.GOOS == "darwin" && o.PixelFormat == "" {
		select {
		case <-sess.done:
			if strings.Contains(sess.stderr.String(), "pixel format") {
				sess.tmp.Abort()
				o.PixelFormat = "uyvy422"
				if sess, err = s.launchScreen(o, info); err != nil {
					return "", err
				}
			}
		case <-time.After(1200 * time.Millisecond):
		}
	}
	s.seq++
	sess.id = fmt.Sprintf("rec%d", s.seq)
	s.screen = sess
	return sess.id, nil
}

// launchScreen starts one ffmpeg capture process writing to a fresh temporary file.
func (s *Service) launchScreen(o ScreenOptions, info *media.Info) (*screenSession, error) {
	folder := o.Folder
	if folder == "" {
		folder = defaultCaptureFolder()
	}
	name := "OmniKit Screen " + time.Now().Format("2006-01-02 15.04.05") + ".mp4"
	final := outpath.Free(filepath.Join(folder, name))
	tmp, err := outpath.Create(final)
	if err != nil {
		return nil, err
	}
	args, _, err := buildScreenArgs(runtime.GOOS, o, info, tmp.Name())
	if err != nil {
		tmp.Abort()
		return nil, err
	}
	sess := &screenSession{tmp: tmp, final: final, started: time.Now(), done: make(chan struct{})}
	cmd, stdin, tail, err := s.deps.FF.Start(context.Background(), args, media.RunOptions{
		OnProgress: func(p media.Progress) {
			sess.mu.Lock()
			sess.mediaMs = p.Elapsed.Milliseconds()
			sess.mu.Unlock()
		},
	})
	if err != nil {
		tmp.Abort()
		return nil, err
	}
	sess.cmd, sess.stdin, sess.stderr = cmd, stdin, tail
	go func() {
		err := cmd.Wait()
		sess.mu.Lock()
		sess.exitErr = err
		sess.mu.Unlock()
		close(sess.done)
	}()
	return sess, nil
}

func (r *screenSession) running() bool {
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

// stop asks ffmpeg to finish ("q" on stdin writes the MP4 trailer) and waits;
// after the grace period it kills the process.
func (r *screenSession) stop(grace time.Duration) {
	r.mu.Lock()
	r.stopping = true
	r.mu.Unlock()
	if r.running() {
		io.WriteString(r.stdin, "q\n")
		r.stdin.Close()
		select {
		case <-r.done:
		case <-time.After(grace):
			r.mu.Lock()
			r.killed = true
			r.mu.Unlock()
			r.cmd.Process.Kill()
			<-r.done
		}
	}
}

func (s *Service) session(id string) (*screenSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.screen == nil || s.screen.id != id {
		return nil, errors.New("no such recording")
	}
	return s.screen, nil
}

// failure text for a session that ended without being stopped.
func (r *screenSession) failure() string {
	msg := strings.TrimSpace(r.stderr.String())
	if msg == "" {
		msg = "ffmpeg stopped unexpectedly"
		if r.exitErr != nil {
			msg = r.exitErr.Error()
		}
	}
	return msg
}

// ScreenRecorderStatus reports progress of a recording.
func (s *Service) ScreenRecorderStatus(id string) (ScreenStatus, error) {
	r, err := s.session(id)
	if err != nil {
		return ScreenStatus{}, err
	}
	st := ScreenStatus{ID: id, Running: r.running()}
	r.mu.Lock()
	defer r.mu.Unlock()
	st.Elapsed = time.Since(r.started).Milliseconds()
	st.Stalled = st.Running && st.Elapsed > 4000 && r.mediaMs == 0
	if !st.Running && !r.stopping {
		st.Error = r.failure()
		st.NeedPerm = runtime.GOOS == "darwin"
	}
	return st, nil
}

// ScreenRecorderStop finishes the recording and returns the file.
func (s *Service) ScreenRecorderStop(id string) (ScreenRecording, error) {
	r, err := s.session(id)
	if err != nil {
		return ScreenRecording{}, err
	}
	r.mu.Lock()
	diedEarly := !r.stopping && !r.running()
	r.mu.Unlock()
	if !diedEarly {
		r.stop(15 * time.Second)
	}
	s.mu.Lock()
	if s.screen == r {
		s.screen = nil
	}
	s.mu.Unlock()

	r.mu.Lock()
	killed, exitErr := r.killed, r.exitErr
	r.mu.Unlock()
	fi, statErr := os.Stat(r.tmp.Name())
	if diedEarly || killed || statErr != nil || fi.Size() == 0 {
		msg := r.failure()
		r.mu.Lock()
		noFrames := r.mediaMs == 0 && (killed || !diedEarly)
		r.mu.Unlock()
		r.tmp.Abort()
		if noFrames {
			return ScreenRecording{}, errors.New(ErrNoFrames)
		}
		if diedEarly || exitErr != nil || killed {
			return ScreenRecording{}, errors.New(msg)
		}
		return ScreenRecording{}, errors.New("nothing was recorded")
	}
	if err := r.tmp.Commit(); err != nil {
		return ScreenRecording{}, err
	}
	res := ScreenRecording{Path: r.final, Size: fi.Size()}
	if p, err := s.deps.FF.Probe(context.Background(), r.final); err == nil {
		res.DurationMs = p.Duration.Milliseconds()
	}
	if res.DurationMs == 0 {
		res.DurationMs = time.Since(r.started).Milliseconds()
	}
	return res, nil
}
