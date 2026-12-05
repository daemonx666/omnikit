package mediatools

import (
	"strings"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/media"
)

func TestPlanAudioTable(t *testing.T) {
	full := fakeInfo("libmp3lame", "aac_at", "aac", "libopus", "libvorbis", "flac", "pcm_s16le", "pcm_s16be")
	lgpl := fakeInfo("aac", "opus", "flac", "pcm_s16le")
	p := media.ParseProbe(sampleMp3Probe)
	cases := []struct {
		name  string
		info  *media.Info
		req   audioReq
		want  []string // adjacent argument groups that must appear
		muxer string
		ext   string
		label string
		err   string
	}{
		{"mp3 cbr", full, audioReq{Format: "mp3", Bitrate: 256}, []string{"-c:a libmp3lame", "-b:a 256k", "-map 0:a:0", "-map_metadata 0", "-map 0:1 -c:v copy -disposition:v attached_pic"}, "mp3", ".mp3", "MP3 256k", ""},
		{"mp3 default bitrate", full, audioReq{Format: "mp3"}, []string{"-b:a 192k"}, "mp3", ".mp3", "MP3 192k", ""},
		{"mp3 vbr", full, audioReq{Format: "mp3", Mode: "vbr", VBR: 1}, []string{"-q:a 2"}, "mp3", ".mp3", "MP3 VBR V2", ""},
		{"mp3 missing lame", lgpl, audioReq{Format: "mp3"}, nil, "", "", "", "libmp3lame"},
		{"aac prefers aac_at", full, audioReq{Format: "aac", Bitrate: 128}, []string{"-c:a aac_at", "-b:a 128k"}, "ipod", ".m4a", "AAC 128k", ""},
		{"aac native vbr", lgpl, audioReq{Format: "aac", Mode: "vbr", VBR: 0}, []string{"-c:a aac", "-q:a 2"}, "ipod", ".m4a", "AAC VBR", ""},
		{"wav", full, audioReq{Format: "wav"}, []string{"-c:a pcm_s16le"}, "wav", ".wav", "WAV 16-bit", ""},
		{"aiff", full, audioReq{Format: "aiff"}, []string{"-c:a pcm_s16be"}, "aiff", ".aiff", "AIFF 16-bit", ""},
		{"flac keeps cover", full, audioReq{Format: "flac"}, []string{"-c:a flac", "-disposition:v attached_pic"}, "flac", ".flac", "FLAC", ""},
		{"ogg vorbis", full, audioReq{Format: "ogg", Bitrate: 160}, []string{"-c:a libvorbis", "-b:a 160k"}, "ogg", ".ogg", "Vorbis 160k", ""},
		{"ogg falls back to opus", lgpl, audioReq{Format: "ogg"}, []string{"-c:a opus", "-strict -2", "-ar 48000"}, "ogg", ".ogg", "Opus 160k", ""},
		{"opus libopus", full, audioReq{Format: "opus", Bitrate: 96}, []string{"-c:a libopus", "-b:a 96k"}, "ogg", ".opus", "Opus 96k", ""},
		{"opus vbr level", full, audioReq{Format: "opus", Mode: "vbr", VBR: 3}, []string{"-b:a 64k"}, "ogg", ".opus", "Opus 64k", ""},
		{"mono 22k", full, audioReq{Format: "wav", Channels: "mono", SampleRate: 22050}, []string{"-ac 1", "-ar 22050"}, "wav", ".wav", "", ""},
		{"normalize restores rate", full, audioReq{Format: "wav", Normalize: true}, []string{"-af loudnorm=I=-16:TP=-1.5:LRA=11", "-ar 44100"}, "wav", ".wav", "", ""},
		{"trim", full, audioReq{Format: "wav", Start: 10, End: 40}, []string{"-ss 10.000", "-t 30.000"}, "wav", ".wav", "", ""},
		{"trim outside", full, audioReq{Format: "wav", Start: 400}, nil, "", "", "", "outside"},
		{"unknown", full, audioReq{Format: "xyz"}, nil, "", "", "", "unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan, err := planAudio("in.mp3", c.req, c.info, p)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("want error %q, got %v", c.err, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range c.want {
				if !has(plan.Args, strings.Fields(w)...) {
					t.Errorf("args %v lack %q", plan.Args, w)
				}
			}
			if plan.Muxer != c.muxer || plan.Ext != c.ext {
				t.Errorf("muxer/ext %s %s", plan.Muxer, plan.Ext)
			}
			if c.label != "" && plan.Label != c.label {
				t.Errorf("label %q want %q", plan.Label, c.label)
			}
		})
	}
}

func TestPlanAudioNoCoverForWav(t *testing.T) {
	plan, err := planAudio("in.mp3", audioReq{Format: "wav"}, fakeInfo("pcm_s16le"), media.ParseProbe(sampleMp3Probe))
	if err != nil {
		t.Fatal(err)
	}
	if has(plan.Args, "-disposition:v", "attached_pic") {
		t.Fatal("cover art must be skipped for WAV")
	}
	if plan.Duration != 205*time.Second {
		t.Fatalf("duration %v", plan.Duration)
	}
}

func TestPlanAudioNoAudio(t *testing.T) {
	p := media.ParseProbe("Input #0, gif, from 'a.gif':\n  Duration: 00:00:02.00, start: 0.0, bitrate: 10 kb/s\n  Stream #0:0: Video: gif, bgra, 100x100, 10 fps, 10 tbr\n")
	if _, err := planAudio("a.gif", audioReq{Format: "wav"}, fakeInfo("pcm_s16le"), p); err == nil {
		t.Fatal("want no audio error")
	}
}

func TestAudioConvertReal(t *testing.T) {
	d, info := testDeps(t)
	src := makeAudio(t, d, "tone.wav", 3)
	formats := []struct {
		format, ext, codec string
		need               string
	}{
		{"wav", ".wav", "pcm_s16le", ""},
		{"flac", ".flac", "flac", ""},
		{"aac", ".m4a", "aac", ""},
		{"aiff", ".aiff", "pcm_s16be", ""},
		{"opus", ".opus", "opus", ""},
		{"ogg", ".ogg", "", ""},
		{"mp3", ".mp3", "mp3", "libmp3lame"},
	}
	for _, f := range formats {
		t.Run(f.format, func(t *testing.T) {
			if f.need != "" && !info.HasEncoder(f.need) {
				t.Skip(f.need + " missing")
			}
			res, err := runTool(t, d.runAudioConvert, src, map[string]any{"format": f.format, "bitrate": 128, "channels": "mono", "sampleRate": 44100})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(res.Outputs[0], f.ext) {
				t.Fatalf("output %s", res.Outputs[0])
			}
			p := probeOut(t, d, res.Outputs[0])
			a := audioStreams(p)
			if len(a) != 1 || p.Seconds < 2.8 || p.Seconds > 3.3 {
				t.Fatalf("probe %+v", p)
			}
			if f.codec != "" && a[0].Codec != f.codec {
				t.Fatalf("codec %s", a[0].Codec)
			}
			if !strings.Contains(a[0].Channels, "mono") && !strings.HasPrefix(a[0].Channels, "1 ") {
				t.Fatalf("channels %q", a[0].Channels)
			}
			if !strings.HasPrefix(res.Note, "0:03 · ") {
				t.Fatalf("note %q", res.Note)
			}
		})
	}
}

func TestAudioConvertTrimNormalizeAndMissing(t *testing.T) {
	d, _ := testDeps(t)
	src := makeAudio(t, d, "tone.wav", 6)
	res, err := runTool(t, d.runAudioConvert, src, map[string]any{"format": "flac", "start": 1, "end": 3.5, "normalize": true})
	if err != nil {
		t.Fatal(err)
	}
	p := probeOut(t, d, res.Outputs[0])
	if p.Seconds < 2.3 || p.Seconds > 2.7 {
		t.Fatalf("trimmed duration %v", p.Seconds)
	}
	if r := audioStreams(p)[0].Rate; r != 44100 {
		t.Fatalf("loudnorm must keep the sample rate, got %d", r)
	}
	if _, err := runTool(t, d.runAudioConvert, src+".missing", map[string]any{"format": "wav"}); err == nil {
		t.Fatal("want error for a missing file")
	}
}
