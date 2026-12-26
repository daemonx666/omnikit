package speechtools

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/models"
)

// Errors the front end recognises by their text.
var (
	ErrWhisperNotFound = errors.New("WHISPER_NOT_FOUND")
	ErrNoAudio         = errors.New("NO_AUDIO")
)

// recogOptions are the options both tools share.
type recogOptions struct {
	Model     string `json:"model"`
	Language  string `json:"language"` // "auto" or an ISO code
	Translate bool   `json:"translate"`
	Prompt    string `json:"prompt"`
}

var langRe = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2,4})?$`)

func (o *recogOptions) normalize() error {
	if o.Language == "" {
		o.Language = "auto"
	}
	if o.Language != "auto" && !langRe.MatchString(o.Language) {
		return fmt.Errorf("invalid language %q", o.Language)
	}
	if o.Model == "" {
		return errors.New("MODEL_NOT_INSTALLED")
	}
	o.Prompt = strings.TrimSpace(o.Prompt)
	if len(o.Prompt) > 2000 {
		return errors.New("prompt too long")
	}
	return nil
}

func threads() int { return max(1, min(runtime.NumCPU(), 8)) }

// whisperArgs builds the whisper-cli command line.
func whisperArgs(model, wav, outBase string, o recogOptions) []string {
	args := []string{"-m", model, "-f", wav, "-l", o.Language, "-oj", "-of", outBase, "-pp", "-t", strconv.Itoa(threads())}
	if o.Translate {
		args = append(args, "-tr")
	}
	if o.Prompt != "" {
		args = append(args, "--prompt", o.Prompt)
	}
	return args
}

var progressRe = regexp.MustCompile(`progress\s*=\s*(\d+)\s*%`)

// scanLines splits on \n or \r (whisper-cli redraws progress lines).
func scanLines(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// runWhisper runs whisper-cli and reports progress 0..1. It kills the process when ctx ends.
func runWhisper(ctx context.Context, bin string, args []string, onProgress func(float64)) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	cmd.Cancel = func() error { return cmd.Process.Kill() }
	cmd.WaitDelay = 3 * time.Second
	cmd.Stdout = io.Discard
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var tail []string
	sc := bufio.NewScanner(stderr)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	sc.Split(scanLines)
	for sc.Scan() {
		line := sc.Text()
		if m := progressRe.FindStringSubmatch(line); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && onProgress != nil {
				onProgress(float64(min(n, 100)) / 100)
			}
			continue
		}
		if strings.TrimSpace(line) != "" {
			tail = append(tail, line)
			if len(tail) > 12 {
				tail = tail[1:]
			}
		}
	}
	io.Copy(io.Discard, stderr)
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		media.LogFailure("whisper-cli", err, strings.Join(tail, "\n"), args)
		return fmt.Errorf("whisper-cli failed: %w\n%s", err, strings.Join(tail, "\n"))
	}
	return nil
}

// transcribe converts input to 16 kHz mono WAV, runs whisper-cli and parses the result.
// progress gets 0..1 across both steps.
func (s *Service) transcribe(ctx context.Context, input string, o recogOptions, progress func(float64)) (*Transcript, *media.Probe, error) {
	if progress == nil {
		progress = func(float64) {}
	}
	bin, err := s.deps.FF.Loc.Find("whisper-cli")
	if err != nil {
		return nil, nil, ErrWhisperNotFound
	}
	if err := o.normalize(); err != nil {
		return nil, nil, err
	}
	modelPath, err := s.deps.Models.Path(o.Model)
	if err != nil {
		if errors.Is(err, models.ErrNotInstalled) {
			return nil, nil, models.ErrNotInstalled
		}
		return nil, nil, err
	}
	probe, err := s.deps.FF.Probe(ctx, input)
	if err != nil {
		return nil, nil, err
	}
	if !probe.HasAudio() {
		return nil, probe, ErrNoAudio
	}
	tmp, err := os.MkdirTemp("", "omnikit-whisper-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(tmp)

	wav := filepath.Join(tmp, "in.wav")
	err = s.deps.FF.Run(ctx, []string{"-i", input, "-vn", "-sn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", "-f", "wav", wav},
		media.RunOptions{Duration: probe.Duration, OnProgress: func(p media.Progress) {
			if p.Fraction >= 0 {
				progress(0.05 * p.Fraction)
			}
		}})
	if err != nil {
		return nil, probe, err
	}
	progress(0.05)

	outBase := filepath.Join(tmp, "out")
	err = runWhisper(ctx, bin, whisperArgs(modelPath, wav, outBase, o), func(f float64) { progress(0.05 + 0.95*f) })
	if err != nil {
		return nil, probe, err
	}
	data, err := os.ReadFile(outBase + ".json")
	if err != nil {
		return nil, probe, fmt.Errorf("whisper-cli produced no output: %w", err)
	}
	tr, err := ParseWhisperJSON(data)
	if err != nil {
		return nil, probe, err
	}
	progress(1)
	return tr, probe, nil
}
