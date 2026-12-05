package mediatools

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// testDeps returns Deps with a real FFmpeg, or skips the test.
func testDeps(t *testing.T) (Deps, *media.Info) {
	t.Helper()
	ff := &media.FFmpeg{Loc: &media.Locator{}}
	if _, err := ff.Path(); err != nil {
		t.Skip("ffmpeg not installed")
	}
	info, err := ff.Info(context.Background())
	if err != nil {
		t.Skip("ffmpeg unusable: ", err)
	}
	return Deps{FF: ff}, info
}

// makeVideo writes a short test clip (testsrc + sine) using only native encoders.
func makeVideo(t *testing.T, d Deps, name string, secs int) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	args := []string{
		"-f", "lavfi", "-i", "testsrc=size=640x360:rate=25:duration=" + itoa(secs),
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=" + itoa(secs),
		"-c:v", "mpeg4", "-q:v", "3", "-c:a", "aac", "-b:a", "96k", "-shortest", out,
	}
	if err := d.FF.Run(context.Background(), args, media.RunOptions{}); err != nil {
		t.Fatal(err)
	}
	return out
}

// makeAudio writes a sine WAV.
func makeAudio(t *testing.T, d Deps, name string, secs int) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	args := []string{"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=" + itoa(secs), "-ac", "2", out}
	if err := d.FF.Run(context.Background(), args, media.RunOptions{}); err != nil {
		t.Fatal(err)
	}
	return out
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// runTool runs a processor on one input with the options and returns the result.
func runTool(t *testing.T, run jobs.Processor, input string, opts any) (jobs.Result, error) {
	t.Helper()
	raw, _ := json.Marshal(opts)
	task := &jobs.Task{Input: input, Options: raw, Out: outpath.Policy{Folder: t.TempDir()}, Progress: func(float64) {}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return run(ctx, task)
}

func probeOut(t *testing.T, d Deps, path string) *media.Probe {
	t.Helper()
	p, err := d.FF.Probe(context.Background(), path)
	if err != nil {
		t.Fatalf("probe %s: %v", path, err)
	}
	return p
}

// fakeInfo is a build description for pure tests.
func fakeInfo(encoders ...string) *media.Info {
	return &media.Info{Encoders: encoders, Filters: []string{"loudnorm", "ddagrab", "hwdownload", "crop", "scale"}}
}

func has(args []string, pairs ...string) bool {
	for i := 0; i+len(pairs) <= len(args); i++ {
		if slices.Equal(args[i:i+len(pairs)], pairs) {
			return true
		}
	}
	return false
}

const sampleProbe = `Input #0, mov,mp4,m4a,3gp,3g2,mj2, from 'a.mp4':
  Duration: 00:01:30.50, start: 0.000000, bitrate: 1200 kb/s
  Stream #0:0[0x1](und): Video: h264 (High), yuv420p, 1920x1080, 1100 kb/s, 30 fps, 30 tbr, 15360 tbn (default)
  Stream #0:1[0x2](eng): Audio: aac (LC), 48000 Hz, stereo, fltp, 128 kb/s (default)
  Stream #0:2[0x3](jpn): Audio: ac3, 48000 Hz, 5.1(side), fltp, 384 kb/s
`

const sampleMp3Probe = `Input #0, mp3, from 'a.mp3':
  Duration: 00:03:25.00, start: 0.025057, bitrate: 192 kb/s
  Stream #0:0: Audio: mp3, 44100 Hz, stereo, fltp, 192 kb/s
  Stream #0:1: Video: mjpeg (Baseline), yuvj444p(pc, bt470bg/unknown/unknown), 500x500 [SAR 1:1 DAR 1:1], 90k tbr, 90k tbn (attached pic)
`
