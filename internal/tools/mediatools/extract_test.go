package mediatools

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daemonx666/omnikit/internal/media"
)

func TestPlanExtract(t *testing.T) {
	p := media.ParseProbe(sampleProbe) // track 0 AAC, track 1 AC-3
	full := fakeInfo("aac", "libmp3lame", "libopus", "flac", "pcm_s16le")
	cases := []struct {
		name  string
		o     extractOptions
		track int
		want  []string
		ext   string
		label string
	}{
		{"auto copies AAC", extractOptions{}, 0, []string{"-c:a copy", "-vn", "-map 0:a:0"}, ".m4a", "AAC copy"},
		{"auto re-encodes AC-3 to AAC", extractOptions{Format: "auto", Bitrate: 160}, 1, []string{"-c:a aac", "-b:a 160k", "-map 0:a:1"}, ".m4a", "AAC 160k"},
		{"m4a target copies AAC", extractOptions{Format: "aac"}, 0, []string{"-c:a copy"}, ".m4a", "AAC copy"},
		{"mp3 target encodes", extractOptions{Format: "mp3", Bitrate: 192}, 0, []string{"-c:a libmp3lame", "-b:a 192k"}, ".mp3", "MP3 192k"},
		{"wav target encodes", extractOptions{Format: "wav"}, 0, []string{"-c:a pcm_s16le"}, ".wav", "WAV 16-bit"},
		{"out of range track falls back to the first", extractOptions{}, 7, []string{"-map 0:a:0"}, ".m4a", "AAC copy"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan, err := planExtract("in.mp4", c.o, c.track, full, p)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range c.want {
				if !has(plan.Args, strings.Fields(w)...) {
					t.Errorf("%v lacks %q", plan.Args, w)
				}
			}
			if plan.Ext != c.ext || plan.Label != c.label {
				t.Errorf("ext %s label %s", plan.Ext, plan.Label)
			}
		})
	}
	mp3 := media.ParseProbe(sampleMp3Probe)
	if plan, _ := planExtract("a.mp3", extractOptions{}, 0, full, mp3); plan.Ext != ".mp3" || plan.Muxer != "mp3" {
		t.Fatalf("mp3 copy: %+v", plan)
	}
	silent := media.ParseProbe("Input #0, gif, from 'a.gif':\n  Duration: 00:00:02.00, start: 0.0, bitrate: 10 kb/s\n  Stream #0:0: Video: gif, bgra, 100x100, 10 fps, 10 tbr\n")
	if _, err := planExtract("a.gif", extractOptions{}, 0, full, silent); err == nil {
		t.Fatal("no audio track must fail")
	}
}

func TestExtractAudioReal(t *testing.T) {
	d, info := testDeps(t)
	src := makeVideo(t, d, "movie.mp4", 3)

	res, err := runTool(t, d.runExtractAudio, src, map[string]any{"format": "auto"})
	if err != nil {
		t.Fatal(err)
	}
	p := probeOut(t, d, res.Outputs[0])
	if !strings.HasSuffix(res.Outputs[0], ".m4a") || p.HasVideo() || audioStreams(p)[0].Codec != "aac" || p.Seconds < 2.8 {
		t.Fatalf("copy: %s %+v", res.Outputs[0], p)
	}
	if !strings.Contains(res.Note, "AAC copy") {
		t.Fatalf("note %q", res.Note)
	}

	if info.HasEncoder("libmp3lame") {
		res, err = runTool(t, d.runExtractAudio, src, map[string]any{"format": "mp3", "bitrate": 128})
		if err != nil {
			t.Fatal(err)
		}
		if a := audioStreams(probeOut(t, d, res.Outputs[0])); len(a) != 1 || a[0].Codec != "mp3" {
			t.Fatalf("mp3: %+v", a)
		}
	}
	res, err = runTool(t, d.runExtractAudio, src, map[string]any{"format": "wav", "tracks": map[string]int{src: 0}})
	if err != nil || !strings.HasSuffix(res.Outputs[0], ".wav") {
		t.Fatalf("wav: %v %v", res, err)
	}

	// Two audio tracks: pick the second.
	two := filepath.Join(t.TempDir(), "two.mkv")
	tone := makeAudio(t, d, "tone2.wav", 3)
	args := []string{"-i", src, "-i", tone, "-map", "0:v", "-map", "0:a", "-map", "1:a", "-c:v", "copy", "-c:a:0", "copy", "-c:a:1", "flac", two}
	if err := d.FF.Run(context.Background(), args, media.RunOptions{}); err != nil {
		t.Fatal(err)
	}
	res, err = runTool(t, d.runExtractAudio, two, map[string]any{"format": "auto", "tracks": map[string]int{two: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if a := audioStreams(probeOut(t, d, res.Outputs[0])); !strings.HasSuffix(res.Outputs[0], ".flac") || a[0].Codec != "flac" {
		t.Fatalf("second track: %s %+v", res.Outputs[0], a)
	}

	// A file without sound.
	silent := filepath.Join(t.TempDir(), "silent.mp4")
	if err := d.FF.Run(context.Background(), []string{"-i", src, "-an", "-c:v", "copy", silent}, media.RunOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := runTool(t, d.runExtractAudio, silent, map[string]any{}); err == nil || !strings.Contains(err.Error(), "no audio") {
		t.Fatalf("want no-audio error, got %v", err)
	}
}

func TestRecorderSaveReal(t *testing.T) {
	d, info := testDeps(t)
	// The browser hands over WebM/Opus or MP4/AAC; use WebM/Opus when we can make it.
	src := makeAudio(t, d, "take.wav", 2)
	webm := filepath.Join(t.TempDir(), "take.webm")
	if info.HasEncoder("libopus") {
		if err := d.FF.Run(context.Background(), []string{"-i", src, "-c:a", "libopus", "-f", "webm", webm}, media.RunOptions{}); err != nil {
			t.Fatal(err)
		}
	} else {
		webm = filepath.Join(t.TempDir(), "take.mp4")
		if err := d.FF.Run(context.Background(), []string{"-i", src, "-c:a", "aac", "-f", "mp4", webm}, media.RunOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(webm)
	svc := New(d)
	formats, err := svc.RecorderFormats()
	if err != nil || len(formats) == 0 {
		t.Fatalf("formats %v %v", formats, err)
	}
	for _, f := range formats {
		dst := filepath.Join(t.TempDir(), "sub", "My take."+f)
		got, err := svc.RecorderSave(RecordingSave{Data: base64.StdEncoding.EncodeToString(raw), Mime: "audio/webm;codecs=opus", Format: f, Path: dst})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if p := probeOut(t, d, got); !p.HasAudio() || p.Seconds < 1.8 {
			t.Fatalf("%s: %+v", f, p)
		}
		if got != dst {
			t.Fatalf("path %s != %s", got, dst)
		}
	}
	// The file the user confirmed to replace is replaced; a wrong extension is corrected.
	dst := filepath.Join(t.TempDir(), "x.txt")
	os.WriteFile(dst, []byte("old"), 0o644)
	got, err := svc.RecorderSave(RecordingSave{Data: base64.StdEncoding.EncodeToString(raw), Format: "wav", Path: dst})
	if err != nil || filepath.Ext(got) != ".wav" {
		t.Fatalf("%s %v", got, err)
	}
	if _, err := svc.RecorderSave(RecordingSave{Data: "", Format: "wav", Path: dst}); err == nil {
		t.Fatal("empty data must fail")
	}
	if _, err := svc.RecorderSave(RecordingSave{Data: base64.StdEncoding.EncodeToString(raw), Format: "xyz", Path: dst}); err == nil {
		t.Fatal("unknown format must fail")
	}
	if _, err := svc.RecorderSave(RecordingSave{Data: base64.StdEncoding.EncodeToString([]byte("not audio at all")), Format: "wav", Path: dst}); err == nil {
		t.Fatal("garbage must fail")
	}
	// No leftover .part files.
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(dst), ".omnikit-*"))
	if len(matches) != 0 {
		t.Fatalf("leftovers %v", matches)
	}
}
