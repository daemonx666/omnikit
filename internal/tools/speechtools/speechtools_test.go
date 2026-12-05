package speechtools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/models"
	"github.com/daemonx666/omnikit/internal/outpath"
)

var registerOnce sync.Once

// ensureRegistered declares the models once per test binary (models.Register panics on duplicates).
func ensureRegistered() { registerOnce.Do(func() { Register(jobs.NewRegistry(), Deps{}) }) }

func TestModelsRegister(t *testing.T) {
	ensureRegistered()
	rec := 0
	for _, m := range whisperModels {
		got, ok := models.Get(m.id)
		if !ok || got.Group != "whisper" || len(got.Tools) != 2 || !strings.HasSuffix(got.URL, m.file) {
			t.Errorf("%s not registered properly", m.id)
		}
		if m.recommended {
			rec++
		}
	}
	if rec != 1 {
		t.Errorf("want one recommended model, got %d", rec)
	}
}

func TestWhisperArgs(t *testing.T) {
	a := strings.Join(whisperArgs("/m.bin", "/in.wav", "/o", recogOptions{Language: "zh", Translate: true, Prompt: "你好"}), " ")
	for _, want := range []string{"-m /m.bin", "-f /in.wav", "-l zh", "-oj", "-of /o", "-pp", "-tr", "--prompt 你好"} {
		if !strings.Contains(a, want) {
			t.Errorf("missing %q in %s", want, a)
		}
	}
	if b := strings.Join(whisperArgs("m", "w", "o", recogOptions{Language: "auto"}), " "); strings.Contains(b, "-tr") || strings.Contains(b, "--prompt") {
		t.Errorf("unexpected flags: %s", b)
	}
}

func TestRecogOptionsNormalize(t *testing.T) {
	o := recogOptions{Model: "m"}
	if err := o.normalize(); err != nil || o.Language != "auto" {
		t.Errorf("%v %+v", err, o)
	}
	for _, l := range []string{"zh; rm -rf", "-l", "toolong1"} {
		if (&recogOptions{Model: "m", Language: l}).normalize() == nil {
			t.Errorf("language %q accepted", l)
		}
	}
	if (&recogOptions{}).normalize() == nil {
		t.Error("empty model accepted")
	}
}

func TestEscapeFilterPath(t *testing.T) {
	if got := escapeFilterPath(`C:\Temp\subs.srt`); got != `'C\\:/Temp/subs.srt'` {
		t.Errorf("%s", got)
	}
	if got := escapeFilterPath(`/tmp/it's.srt`); got != `'/tmp/it'\\\''s.srt'` {
		t.Errorf("%s", got)
	}
}

func TestBurnAndMuxArgs(t *testing.T) {
	b := strings.Join(burnArgs("/v.mp4", "/s.srt", "libx264", "mp4", 0), " ")
	for _, w := range []string{"-vf subtitles=filename='/s.srt'", "-c:v libx264", "-crf 20", "-c:a copy"} {
		if !strings.Contains(b, w) {
			t.Errorf("burn missing %q: %s", w, b)
		}
	}
	if !strings.Contains(strings.Join(burnArgs("/v", "/s", "h264_videotoolbox", "mp4", 0), " "), "-q:v 65") ||
		!strings.Contains(strings.Join(burnArgs("/v", "/s", "libopenh264", "mp4", 0), " "), "-b:v 5000k") {
		t.Error("encoder-specific rate control")
	}
	m := strings.Join(muxArgs("/v.mkv", "/s.srt", "mkv", "zh"), " ")
	if !strings.Contains(m, "-c:s srt") || !strings.Contains(m, "language=zho") || !strings.Contains(m, "-f matroska") {
		t.Errorf("mkv: %s", m)
	}
	if !strings.Contains(strings.Join(muxArgs("/v", "/s", "mp4", ""), " "), "-c:s mov_text") {
		t.Error("mp4 uses mov_text")
	}
}

// fakeEnv builds a Service whose whisper-cli is a shell script that writes the sample JSON.
func fakeEnv(t *testing.T, withModel bool) (*Service, string) {
	t.Helper()
	ensureRegistered()
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	ffPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	sample, _ := filepath.Abs("testdata/whisper-sample.json")
	script := filepath.Join(dir, "whisper-cli")
	body := `#!/bin/sh
out=""; prev=""
for a in "$@"; do
  if [ "$prev" = "-of" ]; then out="$a"; fi
  if [ "$prev" = "-f" ] && [ ! -s "$a" ]; then echo "empty wav" >&2; exit 3; fi
  prev="$a"
done
printf 'whisper_print_progress_callback: progress =  10%%\r' >&2
printf 'whisper_print_progress_callback: progress =  70%%\r' >&2
printf 'whisper_print_progress_callback: progress = 100%%\n' >&2
cp '` + sample + `' "$out.json"
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	loc := &media.Locator{Overrides: func() map[string]string { return map[string]string{"whisper-cli": script, "ffmpeg": ffPath} }}
	mdir := filepath.Join(dir, "models")
	os.MkdirAll(mdir, 0o755)
	if withModel {
		m, _ := models.Get("whisper-tiny-q5_1")
		f, _ := os.Create(filepath.Join(mdir, m.File))
		f.Truncate(m.Size) // sparse file of the right size
		f.Close()
	}
	s := New(Deps{FF: &media.FFmpeg{Loc: loc}, Models: &models.Manager{Dir: mdir}})
	return s, dir
}

// tone makes a 2 second sine wave file.
func tone(t *testing.T, s *Service, path string, video bool) {
	t.Helper()
	args := []string{"-f", "lavfi", "-i", "sine=frequency=440:duration=2"}
	if video {
		args = append(args, "-f", "lavfi", "-i", "color=c=blue:s=320x240:d=2:r=10", "-pix_fmt", "yuv420p")
	}
	if err := s.deps.FF.Run(context.Background(), append(args, "-y", path), media.RunOptions{}); err != nil {
		t.Fatal(err)
	}
}

func opts(t *testing.T, v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSpeechToTextWithFakeWhisper(t *testing.T) {
	s, dir := fakeEnv(t, true)
	in := filepath.Join(dir, "talk.wav")
	tone(t, s, in, false)
	var prog []float64
	task := &jobs.Task{Input: in, Out: outpath.Policy{}, Progress: func(f float64) { prog = append(prog, f) },
		Options: opts(t, map[string]any{"model": "whisper-tiny-q5_1", "language": "auto", "formats": []string{"txt", "srt", "vtt", "json", "md"}})}
	res, err := s.speechToText(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outputs) != 5 || res.Note != "zh" {
		t.Fatalf("%+v", res)
	}
	for i, ext := range []string{".txt", ".srt", ".vtt", ".json", ".md"} {
		if filepath.Base(res.Outputs[i]) != "talk"+ext {
			t.Errorf("output %d: %s", i, res.Outputs[i])
		}
	}
	txt, _ := os.ReadFile(res.Outputs[0])
	if !strings.HasPrefix(string(txt), "大家好，欢迎收听本期节目。\n今天我们聊一聊") {
		t.Errorf("txt: %q", txt)
	}
	srt, _ := os.ReadFile(res.Outputs[1])
	if !strings.Contains(string(srt), "00:00:04,000 --> ") {
		t.Errorf("srt: %q", srt)
	}
	if len(prog) == 0 || prog[len(prog)-1] != 1 {
		t.Errorf("progress %v", prog)
	}
	// Running again never overwrites.
	res2, err := s.speechToText(context.Background(), &jobs.Task{Input: in, Options: opts(t, map[string]any{"model": "whisper-tiny-q5_1"})})
	if err != nil || filepath.Base(res2.Outputs[0]) != "talk (2).txt" {
		t.Errorf("%v %+v", err, res2)
	}
}

func TestSpeechErrors(t *testing.T) {
	s, dir := fakeEnv(t, false)
	in := filepath.Join(dir, "a.wav")
	tone(t, s, in, false)
	run := func(o map[string]any) error {
		_, err := s.speechToText(context.Background(), &jobs.Task{Input: in, Options: opts(t, o)})
		return err
	}
	if err := run(map[string]any{"model": "whisper-tiny-q5_1"}); !errors.Is(err, models.ErrNotInstalled) {
		t.Errorf("want MODEL_NOT_INSTALLED, got %v", err)
	}
	// A video without audio.
	silent := filepath.Join(dir, "v.mp4")
	if err := s.deps.FF.Run(context.Background(), []string{"-f", "lavfi", "-i", "color=c=red:s=64x64:d=1:r=5", "-pix_fmt", "yuv420p", "-y", silent}, media.RunOptions{}); err != nil {
		t.Fatal(err)
	}
	s2, _ := fakeEnv(t, true)
	_, err := s2.speechToText(context.Background(), &jobs.Task{Input: silent, Options: opts(t, map[string]any{"model": "whisper-tiny-q5_1"})})
	if !errors.Is(err, ErrNoAudio) {
		t.Errorf("want NO_AUDIO, got %v", err)
	}
	// whisper-cli missing.
	s3 := New(Deps{FF: &media.FFmpeg{Loc: &media.Locator{Overrides: func() map[string]string { return map[string]string{"whisper-cli": "/nonexistent/x"} }}}, Models: s.deps.Models})
	s3.deps.FF.Loc.Forget("whisper-cli")
	if _, err := s3.speechToText(context.Background(), &jobs.Task{Input: in, Options: opts(t, map[string]any{"model": "x"})}); err == nil {
		t.Error("expected an error without whisper-cli")
	}
	if err := run(map[string]any{"model": "whisper-tiny-q5_1", "formats": []string{"exe"}}); err == nil {
		t.Error("unknown format accepted")
	}
}

func TestSubtitlesWithFakeWhisper(t *testing.T) {
	s, dir := fakeEnv(t, true)
	in := filepath.Join(dir, "clip.mp4")
	tone(t, s, in, true)
	res, err := s.subtitles(context.Background(), &jobs.Task{Input: in, Progress: func(float64) {},
		Options: opts(t, map[string]any{"model": "whisper-tiny-q5_1", "formats": []string{"srt", "vtt"}, "maxChars": 8, "mux": "mkv"})})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outputs) != 3 || filepath.Base(res.Outputs[0]) != "clip.srt" || filepath.Base(res.Outputs[2]) != "clip-subbed.mkv" {
		t.Fatalf("%+v", res.Outputs)
	}
	p, err := s.deps.FF.Probe(context.Background(), res.Outputs[2])
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, st := range p.Streams {
		found = found || st.Kind == "subtitle"
	}
	if !found {
		t.Errorf("no subtitle stream in mux output: %+v", p.Streams)
	}
	// Burn-in, when this ffmpeg has the filter and an encoder.
	if info, err := s.deps.FF.Info(context.Background()); err == nil && info.PickEncoder(media.H264Encoders...) != "" {
		res, err := s.subtitles(context.Background(), &jobs.Task{Input: in,
			Options: opts(t, map[string]any{"model": "whisper-tiny-q5_1", "burn": true})})
		if sliceHas(info.Filters, "subtitles") {
			if err != nil || filepath.Base(res.Outputs[len(res.Outputs)-1]) != "clip-hardsub.mp4" {
				t.Errorf("burn: %v %+v", err, res)
			}
		} else if !errors.Is(err, ErrNoSubtitlesFilter) {
			t.Errorf("want SUBTITLES_FILTER_MISSING, got %v", err)
		}
	}
}

func sliceHas(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestRunWhisperCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	script := filepath.Join(t.TempDir(), "slow")
	os.WriteFile(script, []byte("#!/bin/sh\nsleep 30\n"), 0o755)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runWhisper(ctx, script, nil, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
