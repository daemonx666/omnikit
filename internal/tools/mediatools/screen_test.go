package mediatools

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/daemonx666/omnikit/internal/media"
)

const avfSample = `[AVFoundation indev @ 0x1580058c0] AVFoundation video devices:
[AVFoundation indev @ 0x1580058c0] [0] FaceTime高清摄像头
[AVFoundation indev @ 0x1580058c0] [1] Capture screen 0
[AVFoundation indev @ 0x1580058c0] [2] Capture screen 1
[AVFoundation indev @ 0x1580058c0] AVFoundation audio devices:
[AVFoundation indev @ 0x1580058c0] [0] MCHOSE V9 Turbo+
[AVFoundation indev @ 0x1580058c0] [1] MacBook Air麦克风
: Input/output error
`

const dshowNew = `[dshow @ 000001c5d3a3b200] "Integrated Camera" (video)
[dshow @ 000001c5d3a3b200]   Alternative name "@device_pnp_\\?\usb#vid_0bda&pid_5532&mi_00#6&2a9ba9ba&0&0000#{65e8773d-8f56-11d0-a3b9-00a0c9223196}\global"
[dshow @ 000001c5d3a3b200] "Microphone Array (Realtek(R) Audio)" (audio)
[dshow @ 000001c5d3a3b200]   Alternative name "@device_cm_{33D9A762-90C8-11D0-BD43-00A0C911CE86}\wave_{8D3E2F1A}"
[dshow @ 000001c5d3a3b200] "Stereo Mix (Realtek(R) Audio)" (audio)
[dshow @ 000001c5d3a3b200]   Alternative name "@device_cm_{33D9A762-90C8-11D0-BD43-00A0C911CE86}\wave_{AAAA}"
dummy: Immediate exit requested
`

const dshowOld = `[dshow @ 0x7f8] DirectShow video devices (some may be both video and audio devices)
[dshow @ 0x7f8]  "Integrated Webcam"
[dshow @ 0x7f8]     Alternative name "@device_pnp_x"
[dshow @ 0x7f8] DirectShow audio devices
[dshow @ 0x7f8]  "Microphone (USB Audio)"
[dshow @ 0x7f8]     Alternative name "@device_cm_y"
`

func TestParseAVFoundationDevices(t *testing.T) {
	screens, audio := parseAVFoundationDevices(avfSample)
	if len(screens) != 2 || screens[0] != (Device{1, "Capture screen 0"}) || screens[1].Index != 2 {
		t.Fatalf("screens %+v", screens)
	}
	if len(audio) != 2 || audio[1] != (Device{1, "MacBook Air麦克风"}) {
		t.Fatalf("audio %+v", audio)
	}
	if s, a := parseAVFoundationDevices("garbage\n"); len(s)+len(a) != 0 {
		t.Fatal("garbage must give nothing")
	}
}

func TestParseDshowDevices(t *testing.T) {
	v, a := parseDshowDevices(dshowNew)
	if len(v) != 1 || v[0].Name != "Integrated Camera" || len(a) != 2 || a[0].Name != "Microphone Array (Realtek(R) Audio)" || a[1].Index != 1 {
		t.Fatalf("new format: %+v %+v", v, a)
	}
	v, a = parseDshowDevices(dshowOld)
	if len(v) != 1 || v[0].Name != "Integrated Webcam" || len(a) != 1 || a[0].Name != "Microphone (USB Audio)" {
		t.Fatalf("old format: %+v %+v", v, a)
	}
}

func TestBuildScreenArgsMac(t *testing.T) {
	info := fakeInfo("h264_videotoolbox", "aac_at", "aac")
	args, enc, err := buildScreenArgs("darwin", ScreenOptions{Screen: 1, Audio: "1", FPS: 30, Cursor: true, ShowClicks: true, MaxHeight: 1080}, info, "/tmp/x.part")
	if err != nil {
		t.Fatal(err)
	}
	if enc != "h264_videotoolbox" {
		t.Fatal(enc)
	}
	for _, w := range []string{"-f avfoundation", "-framerate 30", "-capture_cursor 1", "-capture_mouse_clicks 1", "-pixel_format nv12", "-i 1:1", "-c:v h264_videotoolbox", "-q:v 60", "-vf scale=-2:'min(1080,ih)',format=yuv420p", "-c:a aac_at", "-map 0:a", "-f mp4 -y /tmp/x.part"} {
		if !has(args, strings.Fields(w)...) {
			t.Errorf("%v lacks %q", args, w)
		}
	}
	// No microphone, no clicks, a region.
	args, _, err = buildScreenArgs("darwin", ScreenOptions{Screen: 2, FPS: 60, Region: &Region{X: 11, Y: 20, W: 801, H: 601}}, info, "o")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"-i 2:none", "-framerate 60", "-capture_cursor 0", "-vf crop=800:600:11:20,scale=trunc(iw/2)*2:trunc(ih/2)*2,format=yuv420p"} {
		if !has(args, strings.Fields(w)...) {
			t.Errorf("%v lacks %q", args, w)
		}
	}
	if has(args, "-capture_mouse_clicks") || has(args, "-c:a") || has(args, "-map", "0:a") {
		t.Errorf("unexpected audio/clicks: %v", args)
	}
	if _, _, err := buildScreenArgs("darwin", ScreenOptions{Audio: "abc"}, info, "o"); err == nil {
		t.Fatal("bad audio index must fail")
	}
	if _, _, err := buildScreenArgs("darwin", ScreenOptions{}, fakeInfo("aac"), "o"); err == nil {
		t.Fatal("no H.264 encoder must fail")
	}
	// Software x264 gets a fast preset.
	args, _, _ = buildScreenArgs("darwin", ScreenOptions{Screen: 1}, fakeInfo("libx264", "aac"), "o")
	if !has(args, "-preset", "veryfast") {
		t.Errorf("libx264 should use veryfast: %v", args)
	}
	// Without a CRF mode (openh264) a bitrate scaled to the frame rate is used.
	args, _, _ = buildScreenArgs("darwin", ScreenOptions{Screen: 1, FPS: 60}, fakeInfo("libopenh264", "aac"), "o")
	if !has(args, "-b:v", "16000k") {
		t.Errorf("openh264 at 60 fps: %v", args)
	}
}

func TestBuildScreenArgsWindows(t *testing.T) {
	info := fakeInfo("h264_nvenc", "aac") // fakeInfo has ddagrab and hwdownload
	args, _, err := buildScreenArgs("windows", ScreenOptions{Screen: 1, Audio: "Microphone (USB Audio)", FPS: 30, Cursor: true}, info, "o")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"-f lavfi", "-i ddagrab=output_idx=1:framerate=30:draw_mouse=1", "-f dshow", "-i audio=Microphone (USB Audio)", "-map 0:v", "-map 1:a", "-c:v h264_nvenc", "-rc vbr"} {
		if !strings.Contains(strings.Join(args, " "), w) {
			t.Errorf("%v lacks %q", args, w)
		}
	}
	vf := args[indexOf(args, "-vf")+1]
	if !strings.HasPrefix(vf, "hwdownload,format=bgra,") || !strings.HasSuffix(vf, "format=yuv420p") {
		t.Errorf("ddagrab needs hwdownload: %s", vf)
	}
	// Without ddagrab: gdigrab.
	noDD := fakeInfo("h264_mf", "aac")
	noDD.Filters = []string{"crop"}
	args, _, err = buildScreenArgs("windows", ScreenOptions{FPS: 15}, noDD, "o")
	if err != nil {
		t.Fatal(err)
	}
	if !has(args, "-f", "gdigrab") || !has(args, "-i", "desktop") || strings.Contains(args[indexOf(args, "-vf")+1], "hwdownload") {
		t.Errorf("gdigrab fallback: %v", args)
	}
	if _, _, err := buildScreenArgs("linux", ScreenOptions{}, info, "o"); err == nil {
		t.Fatal("linux is unsupported")
	}
}

func indexOf(a []string, s string) int {
	for i, x := range a {
		if x == s {
			return i
		}
	}
	return -1
}

// TestScreenRecorderLive records two seconds of the real screen. It needs a display
// and Screen Recording permission, so it only runs with OMNIKIT_LIVE_CAPTURE=1.
func TestScreenRecorderLive(t *testing.T) {
	if os.Getenv("OMNIKIT_LIVE_CAPTURE") != "1" {
		t.Skip("set OMNIKIT_LIVE_CAPTURE=1 to record the real screen")
	}
	d, _ := testDeps(t)
	svc := New(d)
	devs, err := svc.ScreenRecorderDevices()
	if err != nil || !devs.Supported {
		t.Skipf("no capture devices: %v %+v", err, devs)
	}
	id, err := svc.ScreenRecorderStart(ScreenOptions{Screen: devs.Screens[0].Index, FPS: 30, Cursor: true, Folder: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	st, _ := svc.ScreenRecorderStatus(id)
	if !st.Running {
		t.Fatalf("stopped early: %+v (%s)", st, runtime.GOOS)
	}
	res, err := svc.ScreenRecorderStop(id)
	if err != nil {
		t.Fatal(err)
	}
	if p := probeOut(t, d, res.Path); !p.HasVideo() || p.Seconds < 1.5 {
		t.Fatalf("probe %+v", p)
	}
}

// TestStopWithQ checks the stop mechanism the recorder relies on: "q" on stdin makes
// ffmpeg write the MP4 trailer, so the file is playable. A synthetic source stands in
// for the screen.
func TestStopWithQ(t *testing.T) {
	d, _ := testDeps(t)
	out := filepath.Join(t.TempDir(), "rec.mp4")
	args := []string{"-re", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=25", "-c:v", "mpeg4", "-f", "mp4", "-y", out}
	cmd, stdin, tail, err := d.FF.Start(context.Background(), args, media.RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sess := &screenSession{cmd: cmd, stdin: stdin, stderr: tail, started: time.Now(), done: make(chan struct{})}
	go func() { cmd.Wait(); close(sess.done) }()
	time.Sleep(1500 * time.Millisecond)
	sess.stop(10 * time.Second)
	if sess.killed {
		t.Fatalf("ffmpeg ignored q: %s", tail.String())
	}
	if p := probeOut(t, d, out); !p.HasVideo() || p.Seconds < 1 {
		t.Fatalf("probe %+v", p)
	}
}
