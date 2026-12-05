package mediatools

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/media"
)

func TestVideoQualityMapping(t *testing.T) {
	cases := []struct {
		enc  string
		q    int
		want []string
	}{
		{"h264_videotoolbox", 70, []string{"-q:v 70"}},
		{"hevc_videotoolbox", 1, []string{"-q:v 1"}},
		{"h264_videotoolbox", 500, []string{"-q:v 100"}}, // clamped
		{"h264_nvenc", 100, []string{"-rc vbr", "-cq 15", "-b:v 0"}},
		{"hevc_nvenc", 50, []string{"-cq 27"}},
		{"h264_qsv", 1, []string{"-global_quality 40"}},
		{"h264_amf", 50, []string{"-rc cqp", "-qp_i 27", "-qp_p 27", "-qp_b 27"}},
		{"libx264", 100, []string{"-crf 15", "-preset medium"}},
		{"libx265", 50, []string{"-crf 30"}},
		{"libvpx-vp9", 100, []string{"-b:v 0", "-crf 18"}},
		{"libvpx-vp9", 50, []string{"-crf 40"}},
		{"libvpx-vp9", 1, []string{"-crf 62"}},
		{"libopenh264", 70, []string{"-b:v 4321k"}},
		{"h264_mf", 70, []string{"-b:v 4321k"}},
	}
	for _, c := range cases {
		got := videoQualityArgs(c.enc, c.q, 4321)
		for _, w := range c.want {
			if !has(got, strings.Fields(w)...) {
				t.Errorf("%s q%d: %v lacks %q", c.enc, c.q, got, w)
			}
		}
	}
	// CRF falls as quality rises.
	prev := 99
	for q := 1; q <= 100; q++ {
		c := crfFromQuality(q)
		if c > prev || c < 15 || c > 40 {
			t.Fatalf("crf(%d)=%d after %d", q, c, prev)
		}
		prev = c
	}
	if bppBitrateKbps(1920, 1080, 30, 100) <= bppBitrateKbps(1920, 1080, 30, 10) {
		t.Fatal("bitrate must grow with quality")
	}
	if bppBitrateKbps(0, 0, 0, 50) < 200 {
		t.Fatal("unknown size needs a sane default")
	}
}

func TestPickVideoEncoder(t *testing.T) {
	if e, _ := pickVideoEncoder(fakeInfo("libx264", "h264_videotoolbox", "libopenh264"), "h264"); e != "h264_videotoolbox" {
		t.Fatal(e)
	}
	if e, _ := pickVideoEncoder(fakeInfo("libx264", "libopenh264"), "h264"); e != "libopenh264" {
		t.Fatal(e)
	}
	if _, err := pickVideoEncoder(fakeInfo("libopenh264"), "hevc"); err == nil || !strings.Contains(err.Error(), "HEVC") {
		t.Fatal(err)
	}
	if !isHardwareEncoder("h264_nvenc") || isHardwareEncoder("libx264") || isHardwareEncoder("libopenh264") {
		t.Fatal("hardware detection")
	}
}

func TestScaleFilter(t *testing.T) {
	if scaleFilter(0) != "scale=trunc(iw/2)*2:trunc(ih/2)*2" || scaleFilter(720) != "scale=-2:'min(720,ih)'" {
		t.Fatal(scaleFilter(0), scaleFilter(720))
	}
	if w, h := scaledSize(1919, 1081, 0); w != 1918 || h != 1080 {
		t.Fatal(w, h)
	}
	if w, h := scaledSize(1920, 1080, 720); w != 1280 || h != 720 {
		t.Fatal(w, h)
	}
	if w, h := scaledSize(640, 360, 720); w != 640 || h != 360 {
		t.Fatal("never upscale", w, h)
	}
}

var h264Info = fakeInfo("h264_videotoolbox", "hevc_videotoolbox", "aac", "libvpx-vp9", "libopus")

func TestPlanVideoConvertTable(t *testing.T) {
	p := media.ParseProbe(sampleProbe)
	cases := []struct {
		name  string
		info  *media.Info
		o     videoConvertOptions
		want  []string
		not   []string
		muxer string
		err   string
	}{
		{"mp4 h264", h264Info, videoConvertOptions{Format: "mp4", Quality: 70}, []string{"-c:v h264_videotoolbox", "-q:v 70", "-c:a aac", "-pix_fmt yuv420p", "-movflags +faststart", "-map 0:a?"}, []string{"-tag:v"}, "mp4", ""},
		{"mp4 hevc tagged", h264Info, videoConvertOptions{Format: "mp4", Codec: "hevc", Quality: 60}, []string{"-c:v hevc_videotoolbox", "-tag:v hvc1"}, nil, "mp4", ""},
		{"mkv hevc untagged", h264Info, videoConvertOptions{Format: "mkv", Codec: "hevc", Quality: 60}, []string{"-c:v hevc_videotoolbox"}, []string{"-tag:v", "-movflags"}, "matroska", ""},
		{"mov", h264Info, videoConvertOptions{Format: "mov", Quality: 70}, []string{"-c:v h264_videotoolbox"}, nil, "mov", ""},
		{"720p 30fps", h264Info, videoConvertOptions{Format: "mp4", Quality: 70, MaxHeight: 720, FPS: 30}, []string{"-vf scale=-2:'min(720,ih)',fps=30"}, nil, "mp4", ""},
		{"webm", h264Info, videoConvertOptions{Format: "webm", Quality: 70}, []string{"-c:v libvpx-vp9", "-c:a libopus", "-pix_fmt yuv420p"}, []string{"-movflags"}, "webm", ""},
		{"webm without vp9", fakeInfo("h264_videotoolbox", "aac"), videoConvertOptions{Format: "webm"}, nil, nil, "", "libvpx-vp9"},
		{"gif", h264Info, videoConvertOptions{Format: "gif", GifFPS: 10, GifWidth: 320}, []string{"-an", "-loop 0"}, []string{"-c:v"}, "gif", ""},
		{"remux mkv", h264Info, videoConvertOptions{Format: "mkv", Remux: true}, []string{"-c copy", "-map 0:a?"}, []string{"-c:v"}, "matroska", ""},
		{"remux mp4 ok", h264Info, videoConvertOptions{Format: "mp4", Remux: true}, []string{"-c copy", "-movflags +faststart"}, nil, "mp4", ""},
		{"remux webm impossible", h264Info, videoConvertOptions{Format: "webm", Remux: true}, nil, nil, "", "H.264 video cannot be stored in WEBM"},
		{"remux gif impossible", h264Info, videoConvertOptions{Format: "gif", Remux: false}, []string{"-an"}, nil, "gif", ""},
		{"no h264 encoder", fakeInfo("aac"), videoConvertOptions{Format: "mp4"}, nil, nil, "", "H.264 encoder"},
		{"unknown format", h264Info, videoConvertOptions{Format: "avi"}, nil, nil, "", "unknown format"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan, err := planVideoConvert("in.mp4", c.o, c.info, p)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("want %q, got %v", c.err, err)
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
			for _, n := range c.not {
				if has(plan.Args, n) {
					t.Errorf("args %v must not contain %q", plan.Args, n)
				}
			}
			if plan.Muxer != c.muxer {
				t.Errorf("muxer %s", plan.Muxer)
			}
		})
	}
}

func TestRemuxCheckAudio(t *testing.T) {
	p := media.ParseProbe(sampleProbe)          // has AC-3 as a second audio track
	if why := remuxCheck("mov", p); why != "" { // AC-3 is allowed in MOV by our table
		t.Fatal(why)
	}
	vp9 := media.ParseProbe("Input #0, matroska,webm, from 'a.webm':\n  Duration: 00:00:05.00, start: 0.0, bitrate: 1 kb/s\n  Stream #0:0: Video: vp9, yuv420p, 640x360, 25 fps, 25 tbr\n  Stream #0:1: Audio: aac, 48000 Hz, stereo, fltp\n")
	if why := remuxCheck("webm", vp9); !strings.Contains(why, "AAC audio") {
		t.Fatal(why)
	}
	if why := remuxCheck("mkv", vp9); why != "" {
		t.Fatal(why)
	}
}

func TestTargetVideoKbps(t *testing.T) {
	// 10 MB over 100 s with 128 kbps audio.
	got, err := targetVideoKbps(10, 100*time.Second, 128)
	total := 10.0 * 1024 * 1024 * 8 / 1000 / 100
	want := int(total*sizeSafety) - 128
	if err != nil || got != want {
		t.Fatalf("got %d (%v), want %d", got, err, want)
	}
	if _, err := targetVideoKbps(0.1, 600*time.Second, 128); err == nil {
		t.Fatal("too small must fail")
	}
	if _, err := targetVideoKbps(10, 0, 128); err == nil {
		t.Fatal("unknown duration must fail")
	}
}

func TestPlanCompress(t *testing.T) {
	p := media.ParseProbe(sampleProbe) // 90.5 s, AAC 128k first
	plan, err := planCompress("in.mp4", videoCompressOptions{Mode: "quality", Quality: 40, MaxHeight: 720}, h264Info, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"-c:v h264_videotoolbox", "-q:v 40", "-vf scale=-2:'min(720,ih)'", "-c:a copy", "-map 0:a?"} {
		if !has(plan.Args, strings.Fields(w)...) {
			t.Errorf("%v lacks %q", plan.Args, w)
		}
	}
	plan, err = planCompress("in.mp4", videoCompressOptions{Mode: "size", TargetMB: 20, AudioKbps: 96, Codec: "hevc"}, h264Info, p)
	if err != nil {
		t.Fatal(err)
	}
	wantV, _ := targetVideoKbps(20, p.Duration, 96)
	if plan.VideoKbps != wantV {
		t.Fatalf("video kbps %d want %d", plan.VideoKbps, wantV)
	}
	k := strconv.Itoa(wantV)
	for _, w := range []string{"-c:v hevc_videotoolbox", "-b:v " + k + "k", "-maxrate " + strconv.Itoa(wantV*12/10) + "k", "-bufsize " + strconv.Itoa(wantV*2) + "k", "-c:a aac", "-b:a 96k", "-tag:v hvc1"} {
		if !has(plan.Args, strings.Fields(w)...) {
			t.Errorf("%v lacks %q", plan.Args, w)
		}
	}
	if _, err := planCompress("in.mp4", videoCompressOptions{Mode: "size"}, h264Info, p); err == nil {
		t.Fatal("size mode needs a target")
	}
	if _, err := planCompress("in.mp4", videoCompressOptions{Mode: "size", TargetMB: 0.2}, h264Info, p); err == nil {
		t.Fatal("tiny target must fail")
	}
	audioOnly := media.ParseProbe(sampleMp3Probe)
	if _, err := planCompress("a.mp3", videoCompressOptions{}, h264Info, audioOnly); err == nil {
		t.Fatal("no video must fail")
	}
}

func TestVideoConvertReal(t *testing.T) {
	d, info := testDeps(t)
	src := makeVideo(t, d, "clip.mp4", 3)
	// mp4 (hardware or software H.264 as available)
	if _, err := pickVideoEncoder(info, "h264"); err == nil {
		res, err := runTool(t, d.runVideoConvert, src, map[string]any{"format": "mp4", "quality": 60, "maxHeight": 180, "fps": 15})
		if err != nil {
			t.Fatal(err)
		}
		p := probeOut(t, d, res.Outputs[0])
		v := p.Video()
		if v == nil || v.Codec != "h264" || v.Height != 180 || v.Width%2 != 0 || p.Seconds < 2.5 || !p.HasAudio() {
			t.Fatalf("probe %+v", p)
		}
		if !strings.Contains(res.Note, "H.264") || !strings.Contains(res.Note, "×180") {
			t.Fatalf("note %q", res.Note)
		}
		if !strings.Contains(res.Outputs[0], "clip-converted") {
			t.Fatalf("same-extension output should be suffixed: %s", res.Outputs[0])
		}
	} else {
		t.Log("no H.264 encoder here:", err)
	}
	// remux to mkv keeps the codecs
	res, err := runTool(t, d.runVideoConvert, src, map[string]any{"format": "mkv", "remux": true})
	if err != nil {
		t.Fatal(err)
	}
	p := probeOut(t, d, res.Outputs[0])
	if v := p.Video(); v == nil || v.Codec != "mpeg4" || audioStreams(p)[0].Codec != "aac" {
		t.Fatalf("remux changed codecs: %+v", p.Streams)
	}
	// remux that cannot work reports why
	if _, err := runTool(t, d.runVideoConvert, src, map[string]any{"format": "webm", "remux": true}); err == nil || !strings.Contains(err.Error(), "cannot be stored") {
		t.Fatalf("want remux error, got %v", err)
	}
	// gif
	res, err = runTool(t, d.runVideoConvert, src, map[string]any{"format": "gif", "gifFps": 8, "gifWidth": 200})
	if err != nil {
		t.Fatal(err)
	}
	p = probeOut(t, d, res.Outputs[0])
	if v := p.Video(); v == nil || v.Codec != "gif" || v.Width != 200 {
		t.Fatalf("gif probe %+v", p.Streams)
	}
	// webm when libvpx-vp9 is present, otherwise a clear error
	res, err = runTool(t, d.runVideoConvert, src, map[string]any{"format": "webm", "quality": 50, "maxHeight": 180})
	if info.HasEncoder("libvpx-vp9") {
		if err != nil {
			t.Fatal(err)
		}
		if v := probeOut(t, d, res.Outputs[0]).Video(); v == nil || v.Codec != "vp9" {
			t.Fatal("not vp9")
		}
	} else if err == nil || !strings.Contains(err.Error(), "libvpx-vp9") {
		t.Fatalf("want VP9 error, got %v", err)
	}
	// not a media file
	bad := t.TempDir() + "/x.mp4"
	os.WriteFile(bad, []byte("nope"), 0o644)
	if _, err := runTool(t, d.runVideoConvert, bad, map[string]any{"format": "mp4"}); err == nil {
		t.Fatal("want error for a non-media file")
	}
}

func TestVideoCompressReal(t *testing.T) {
	d, info := testDeps(t)
	if _, err := pickVideoEncoder(info, "h264"); err != nil {
		t.Skip("no H.264 encoder")
	}
	// A high-bitrate source so that compression can win.
	src := makeVideo(t, d, "big.mp4", 4)
	fat := t.TempDir() + "/fat.mp4"
	if err := d.FF.Run(t.Context(), []string{"-i", src, "-c:v", "mpeg4", "-b:v", "8M", "-c:a", "copy", fat}, media.RunOptions{}); err != nil {
		t.Fatal(err)
	}
	inFi, _ := os.Stat(fat)
	res, err := runTool(t, d.runVideoCompress, fat, map[string]any{"mode": "quality", "quality": 40, "maxHeight": 240})
	if err != nil {
		t.Fatal(err)
	}
	outFi, _ := os.Stat(res.Outputs[0])
	if outFi.Size() >= inFi.Size() {
		t.Fatalf("not smaller: %d >= %d", outFi.Size(), inFi.Size())
	}
	if res.Data != nil {
		t.Fatal("this result is smaller, so it must not be flagged as kept")
	}
	if v := probeOut(t, d, res.Outputs[0]).Video(); v == nil || v.Height != 240 {
		t.Fatal("max height not applied")
	}

	// Target size: stays in the neighbourhood of the request (hardware encoders are loose).
	res, err = runTool(t, d.runVideoCompress, fat, map[string]any{"mode": "size", "targetMb": 0.5, "audioKbps": 64})
	if err != nil {
		t.Fatal(err)
	}
	outFi, _ = os.Stat(res.Outputs[0])
	if outFi.Size() > 2*1024*1024/2*2 { // generous: 2 MB for a 0.5 MB request
		t.Fatalf("target 0.5 MB, got %d bytes", outFi.Size())
	}
	t.Logf("size mode: %d bytes (%s)", outFi.Size(), res.Note)

	// Already tiny input: the original is kept, flagged.
	tiny := makeVideo(t, d, "tiny.mp4", 1)
	res, err = runTool(t, d.runVideoCompress, tiny, map[string]any{"mode": "quality", "quality": 100})
	if err != nil {
		t.Fatal(err)
	}
	tinyFi, _ := os.Stat(tiny)
	outFi, _ = os.Stat(res.Outputs[0])
	if outFi.Size() > tinyFi.Size() {
		t.Fatalf("output grew: %d > %d", outFi.Size(), tinyFi.Size())
	}
	if m, ok := res.Data.(map[string]any); ok {
		if m["keptOriginal"] != true || outFi.Size() != tinyFi.Size() {
			t.Fatalf("kept flag %v size %d", m, outFi.Size())
		}
	}
}
