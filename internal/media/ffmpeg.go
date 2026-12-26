package media

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/logx"
)

// FFmpeg runs the ffmpeg executable.
type FFmpeg struct {
	Loc *Locator

	mu       sync.Mutex
	infoPath string
	info     *Info
}

// Info describes the FFmpeg build that was found.
type Info struct {
	Path     string   `json:"path"`
	Version  string   `json:"version"`
	GPL      bool     `json:"gpl"`     // built with --enable-gpl (a user's own install; we never ship this)
	Nonfree  bool     `json:"nonfree"` // built with --enable-nonfree
	Encoders []string `json:"encoders"`
	Decoders int      `json:"decoders"`
	Devices  []string `json:"devices"` // input devices: avfoundation, gdigrab, dshow…
	Filters  []string `json:"filters"` // only the ones tools care about (ddagrab, crop…)
}

// ErrNoFFmpeg is returned when FFmpeg is not installed.
var ErrNoFFmpeg = errors.New("FFMPEG_NOT_FOUND")

// Path returns the ffmpeg executable or ErrNoFFmpeg.
func (f *FFmpeg) Path() (string, error) {
	p, err := f.Loc.Find("ffmpeg")
	if err != nil {
		return "", ErrNoFFmpeg
	}
	return p, nil
}

var interestingFilters = []string{"ddagrab", "hwdownload", "crop", "scale", "loudnorm", "silencedetect", "subtitles", "zscale"}

// Info inspects the FFmpeg build (cached per path).
func (f *FFmpeg) Info(ctx context.Context) (*Info, error) {
	path, err := f.Path()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	if f.info != nil && f.infoPath == path {
		i := f.info
		f.mu.Unlock()
		return i, nil
	}
	f.mu.Unlock()

	run := func(args ...string) string {
		c, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		out, _ := exec.CommandContext(c, path, append([]string{"-hide_banner"}, args...)...).CombinedOutput()
		return string(out)
	}
	info := &Info{Path: path}
	ver := run("-version")
	if m := regexp.MustCompile(`ffmpeg version (\S+)`).FindStringSubmatch(ver); m != nil {
		info.Version = m[1]
	}
	info.GPL = strings.Contains(ver, "--enable-gpl")
	info.Nonfree = strings.Contains(ver, "--enable-nonfree")
	info.Encoders = parseCodecList(run("-encoders"))
	info.Decoders = len(parseCodecList(run("-decoders")))
	info.Devices = parseDevices(run("-devices"))
	filters := run("-filters")
	for _, name := range interestingFilters {
		if regexp.MustCompile(`(?m)^\s*\S+\s+` + regexp.QuoteMeta(name) + `\s`).MatchString(filters) {
			info.Filters = append(info.Filters, name)
		}
	}
	if info.Version == "" {
		return nil, fmt.Errorf("%s does not look like ffmpeg", path)
	}
	f.mu.Lock()
	f.info, f.infoPath = info, path
	f.mu.Unlock()
	return info, nil
}

// Forget drops cached build info (after the user picks another ffmpeg).
func (f *FFmpeg) Forget() {
	f.mu.Lock()
	f.info = nil
	f.mu.Unlock()
	f.Loc.Forget("ffmpeg")
}

// parseCodecList reads the names from `ffmpeg -encoders` / `-decoders` output.
func parseCodecList(out string) []string {
	var names []string
	started := false
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "------") {
			started = true
			continue
		}
		if !started {
			continue
		}
		f := strings.Fields(line)
		if len(f) >= 2 && len(f[0]) == 6 {
			names = append(names, f[1])
		}
	}
	return names
}

func parseDevices(out string) []string {
	var names []string
	started := false
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "---" {
			started = true
			continue
		}
		if !started {
			continue
		}
		f := strings.Fields(line)
		if len(f) >= 2 && strings.Contains(f[0], "D") {
			names = append(names, f[1])
		}
	}
	return names
}

// HasEncoder reports whether the build has the named encoder.
func (i *Info) HasEncoder(name string) bool { return slices.Contains(i.Encoders, name) }

// PickEncoder returns the first available encoder from prefs, or "".
func (i *Info) PickEncoder(prefs ...string) string {
	for _, p := range prefs {
		if i.HasEncoder(p) {
			return p
		}
	}
	return ""
}

// H264Encoders / HEVCEncoders are tried in order: hardware first, then the
// LGPL-safe software encoder, then x264/x265 (only present in a user's own GPL build).
var (
	H264Encoders = []string{"h264_videotoolbox", "h264_nvenc", "h264_qsv", "h264_amf", "h264_mf", "libopenh264", "libx264"}
	HEVCEncoders = []string{"hevc_videotoolbox", "hevc_nvenc", "hevc_qsv", "hevc_amf", "hevc_mf", "libx265"}
)

// Progress is reported while ffmpeg runs.
type Progress struct {
	Fraction float64       // 0..1, or -1 when the duration is unknown
	Elapsed  time.Duration // media time processed
	Speed    string        // "2.3x"
}

// RunOptions configures Run.
type RunOptions struct {
	// Duration of the input media, for progress. 0 = unknown.
	Duration time.Duration
	// OnProgress is called about twice a second.
	OnProgress func(Progress)
	// Stdin, optional.
	Stdin io.Reader
}

// Error carries ffmpeg's last stderr lines, which say what went wrong.
type Error struct {
	Err  error
	Tail string
}

func (e *Error) Error() string {
	if e.Tail == "" {
		return e.Err.Error()
	}
	return e.Tail
}
func (e *Error) Unwrap() error { return e.Err }

// Run executes ffmpeg with args (do not include "ffmpeg"; -progress and
// -nostats are added). It stops ffmpeg when ctx is cancelled.
func (f *FFmpeg) Run(ctx context.Context, args []string, o RunOptions) error {
	path, err := f.Path()
	if err != nil {
		return err
	}
	full := append([]string{"-hide_banner", "-nostdin", "-nostats", "-loglevel", "error", "-progress", "pipe:1"}, args...)
	if o.Stdin != nil {
		full = slices.DeleteFunc(full, func(s string) bool { return s == "-nostdin" })
	}
	cmd := exec.CommandContext(ctx, path, full...)
	hideWindow(cmd)
	// Cancelling kills ffmpeg; callers remove partial outputs (outpath.File.Abort).
	cmd.Cancel = func() error { return cmd.Process.Kill() }
	cmd.WaitDelay = 3 * time.Second
	var stderr tailBuffer
	cmd.Stderr = &stderr
	if o.Stdin != nil {
		cmd.Stdin = o.Stdin
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	parseProgress(stdout, o)
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		e := &Error{Err: err, Tail: strings.TrimSpace(stderr.String())}
		LogFailure("ffmpeg", err, e.Tail, args)
		return e
	}
	return nil
}

// LogFailure records an external program's exit and the last 20 lines of its
// stderr, with every absolute path from args replaced (see logx).
func LogFailure(program string, err error, stderr string, args []string) {
	var paths []string
	for _, a := range args {
		if filepath.IsAbs(a) {
			paths = append(paths, a)
		}
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if len(lines) > 20 {
		lines = lines[len(lines)-20:]
	}
	code := -1
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	}
	slog.Warn("program failed", "program", program, "exit", code,
		"err", logx.Scrub(err.Error(), paths...), "stderr", logx.Scrub(strings.Join(lines, "\n"), paths...))
}

// Start launches ffmpeg for long-running jobs the caller stops itself (recording).
// Stop it by writing "q" to the returned stdin, or cancel ctx to kill it.
func (f *FFmpeg) Start(ctx context.Context, args []string, o RunOptions) (*exec.Cmd, io.WriteCloser, *tailBuffer, error) {
	path, err := f.Path()
	if err != nil {
		return nil, nil, nil, err
	}
	full := append([]string{"-hide_banner", "-nostats", "-loglevel", "error", "-progress", "pipe:1"}, args...)
	cmd := exec.CommandContext(ctx, path, full...)
	hideWindow(cmd)
	cmd.WaitDelay = 5 * time.Second
	stderr := &tailBuffer{}
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	go parseProgress(stdout, o)
	return cmd, stdin, stderr, nil
}

func parseProgress(r io.Reader, o RunOptions) {
	sc := bufio.NewScanner(r)
	var p Progress
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "out_time_us", "out_time_ms": // both are microseconds in ffmpeg
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
				p.Elapsed = time.Duration(n) * time.Microsecond
			}
		case "speed":
			p.Speed = strings.TrimSpace(v)
		case "progress":
			p.Fraction = -1
			if o.Duration > 0 {
				p.Fraction = min(1, float64(p.Elapsed)/float64(o.Duration))
			}
			if v == "end" && o.Duration > 0 {
				p.Fraction = 1
			}
			if o.OnProgress != nil {
				o.OnProgress(p)
			}
		}
	}
	io.Copy(io.Discard, r)
}

// tailBuffer keeps the last 4 KB written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(p)
	if t.buf.Len() > 4096 {
		b := t.buf.Bytes()
		keep := append([]byte(nil), b[len(b)-4096:]...)
		t.buf.Reset()
		t.buf.Write(keep)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}
