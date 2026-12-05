package speechtools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/models"
)

// TestRealWhisper runs a real transcription. It needs whisper-cli and a ggml model on disk:
//
//	OMNIKIT_WHISPER_CLI=/path/to/whisper-cli OMNIKIT_WHISPER_MODEL=/path/to/ggml-tiny-q5_1.bin \
//	OMNIKIT_WHISPER_AUDIO=/path/to/speech.wav OMNIKIT_WHISPER_LANG=en go test -run Real -v ./internal/tools/speechtools/
//
// The model file name must be one of the registered models (whisper-*.bin names in modelslist.go).
func TestRealWhisper(t *testing.T) {
	cli, model, audio := os.Getenv("OMNIKIT_WHISPER_CLI"), os.Getenv("OMNIKIT_WHISPER_MODEL"), os.Getenv("OMNIKIT_WHISPER_AUDIO")
	if cli == "" || model == "" || audio == "" {
		t.Skip("set OMNIKIT_WHISPER_CLI, OMNIKIT_WHISPER_MODEL and OMNIKIT_WHISPER_AUDIO to run")
	}
	ensureRegistered()
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	var id string
	for _, m := range whisperModels {
		if m.file == filepath.Base(model) {
			id = m.id
		}
	}
	if id == "" {
		t.Fatalf("unknown model file %s", model)
	}
	dir := t.TempDir()
	mdir := filepath.Join(dir, "models")
	os.MkdirAll(mdir, 0o755)
	if err := os.Symlink(model, filepath.Join(mdir, filepath.Base(model))); err != nil {
		t.Fatal(err)
	}
	loc := &media.Locator{Overrides: func() map[string]string { return map[string]string{"whisper-cli": cli, "ffmpeg": ff} }}
	s := New(Deps{FF: &media.FFmpeg{Loc: loc}, Models: &models.Manager{Dir: mdir}})
	in := filepath.Join(dir, filepath.Base(audio))
	data, _ := os.ReadFile(audio)
	os.WriteFile(in, data, 0o644)
	lang := os.Getenv("OMNIKIT_WHISPER_LANG")
	if lang == "" {
		lang = "auto"
	}
	start := time.Now()
	res, err := s.speechToText(context.Background(), &jobs.Task{Input: in, Progress: func(float64) {},
		Options: opts(t, map[string]any{"model": id, "language": lang, "prompt": os.Getenv("OMNIKIT_WHISPER_PROMPT"), "formats": []string{"txt", "srt", "json"}})})
	if err != nil {
		t.Fatal(err)
	}
	probe, _ := s.deps.FF.Probe(context.Background(), in)
	d := res.Data.(map[string]any)
	t.Logf("language=%v segments=%v audio=%.1fs took=%s", d["language"], d["segments"], probe.Seconds, time.Since(start).Round(time.Millisecond))
	t.Logf("text: %v", d["text"])
	srt, _ := os.ReadFile(res.Outputs[1])
	t.Logf("srt:\n%s", srt)
	if strings.TrimSpace(d["text"].(string)) == "" {
		t.Error("empty transcript")
	}
}
