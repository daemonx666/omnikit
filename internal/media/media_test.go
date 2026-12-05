package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testFF(t *testing.T) *FFmpeg {
	t.Helper()
	f := &FFmpeg{Loc: &Locator{}}
	if _, err := f.Path(); err != nil {
		t.Skip("ffmpeg not installed")
	}
	return f
}

func TestProbeAndRunWithProgress(t *testing.T) {
	f := testFF(t)
	ctx := context.Background()
	info, err := f.Info(ctx)
	if err != nil || info.Version == "" || len(info.Encoders) == 0 {
		t.Fatalf("info %+v %v", info, err)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "clip.mp4")
	var last Progress
	err = f.Run(ctx, []string{
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=25:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-c:v", "mpeg4", "-c:a", "aac", "-shortest", out,
	}, RunOptions{Duration: 2 * time.Second, OnProgress: func(p Progress) { last = p }})
	if err != nil {
		t.Fatal(err)
	}
	if last.Fraction < 0.9 {
		t.Fatalf("progress %+v", last)
	}
	p, err := f.Probe(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	v := p.Video()
	if v == nil || v.Width != 320 || v.Height != 240 || !p.HasAudio() || p.Seconds < 1.9 {
		t.Fatalf("probe %+v", p)
	}
}

func TestRunErrorAndCancel(t *testing.T) {
	f := testFF(t)
	bad := filepath.Join(t.TempDir(), "x.txt")
	os.WriteFile(bad, []byte("not media"), 0o644)
	if _, err := f.Probe(context.Background(), bad); !errors.Is(err, ErrNotMedia) {
		t.Fatalf("want ErrNotMedia, got %v", err)
	}
	err := f.Run(context.Background(), []string{"-i", bad, filepath.Join(t.TempDir(), "o.mp3")}, RunOptions{})
	var fe *Error
	if !errors.As(err, &fe) || fe.Tail == "" {
		t.Fatalf("want ffmpeg error with stderr, got %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	err = f.Run(ctx, []string{"-re", "-f", "lavfi", "-i", "sine=duration=30", "-f", "null", "-"}, RunOptions{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline, got %v", err)
	}
}

func TestParseProbeSample(t *testing.T) {
	out := `Input #0, mov,mp4,m4a,3gp,3g2,mj2, from 'a.mov':
  Duration: 00:01:02.50, start: 0.000000, bitrate: 5123 kb/s
  Stream #0:0[0x1](und): Video: hevc (Main) (hvc1 / 0x31637668), yuv420p(tv), 1920x1080, 5000 kb/s, 29.97 fps, 29.97 tbr, 600 tbn (default)
  Stream #0:1[0x2](eng): Audio: aac (LC) (mp4a / 0x6134706D), 48000 Hz, stereo, fltp, 128 kb/s (default)
  Stream #0:2: Video: mjpeg (Baseline), yuvj420p, 300x300, 90k tbr (attached pic)`
	p := ParseProbe(out)
	if p == nil || p.Seconds != 62.5 || p.Bitrate != 5123 || len(p.Streams) != 3 {
		t.Fatalf("%+v", p)
	}
	v := p.Video()
	if v.Codec != "hevc" || v.Width != 1920 || v.FPS != 29.97 {
		t.Fatalf("%+v", v)
	}
	a := p.Streams[1]
	if a.Rate != 48000 || a.Channels != "stereo" || a.Language != "eng" {
		t.Fatalf("%+v", a)
	}
	if !p.Streams[2].Attached {
		t.Fatal("cover art not detected")
	}
}

func TestLocatorOverride(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "myff")
	os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755)
	l := &Locator{Overrides: func() map[string]string { return map[string]string{"ffmpeg": fake} }}
	if p, err := l.Find("ffmpeg"); err != nil || p != fake {
		t.Fatalf("%s %v", p, err)
	}
	if _, err := l.Find("definitely-not-a-program-omnikit"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
