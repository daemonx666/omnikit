package mediatools

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/daemonx666/omnikit/internal/media"
)

// Device is a capture device. Index is the avfoundation index; on Windows Name is what ffmpeg wants.
type Device struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
}

var reAVF = regexp.MustCompile(`\[(\d+)\] (.+?)\s*$`)

// parseAVFoundationDevices reads the output of
// `ffmpeg -f avfoundation -list_devices true -i ""`: the "Capture screen N" video
// devices and the audio devices (microphones).
func parseAVFoundationDevices(out string) (screens, audio []Device) {
	section := ""
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(line, "AVFoundation video devices"):
			section = "video"
			continue
		case strings.Contains(line, "AVFoundation audio devices"):
			section = "audio"
			continue
		}
		// "[AVFoundation indev @ 0x…] [1] Capture screen 0": the device index is the last "[n]".
		i := strings.LastIndex(line, "] [")
		if i < 0 {
			continue
		}
		m := reAVF.FindStringSubmatch(line[i+2:])
		if m == nil {
			continue
		}
		idx, _ := strconv.Atoi(m[1])
		d := Device{Index: idx, Name: m[2]}
		switch {
		case section == "video" && strings.HasPrefix(d.Name, "Capture screen"):
			screens = append(screens, d)
		case section == "audio":
			audio = append(audio, d)
		}
	}
	return
}

var (
	reDshowTyped = regexp.MustCompile(`"([^"]+)" \((video|audio|none)\)`)
	reDshowName  = regexp.MustCompile(`^\[dshow @ [^\]]+\]\s+"([^"]+)"\s*$`)
)

// parseDshowDevices reads `ffmpeg -list_devices true -f dshow -i dummy`, both the
// newer format ("name" (audio)) and the older one with section headings.
func parseDshowDevices(out string) (video, audio []Device) {
	section := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.Contains(line, "Alternative name") {
			continue
		}
		if strings.Contains(line, "DirectShow video devices") {
			section = "video"
			continue
		}
		if strings.Contains(line, "DirectShow audio devices") {
			section = "audio"
			continue
		}
		kind, name := "", ""
		if m := reDshowTyped.FindStringSubmatch(line); m != nil {
			name, kind = m[1], m[2]
		} else if m := reDshowName.FindStringSubmatch(line); m != nil && section != "" {
			name, kind = m[1], section
		}
		switch kind {
		case "video":
			video = append(video, Device{Index: len(video), Name: name})
		case "audio":
			audio = append(audio, Device{Index: len(audio), Name: name})
		}
	}
	return
}

// Region is a capture rectangle in pixels of the captured screen.
type Region struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// ScreenOptions is what the screen recorder page sends.
type ScreenOptions struct {
	Screen     int     `json:"screen"`     // avfoundation index (macOS) or monitor number (Windows, 0-based)
	Audio      string  `json:"audio"`      // macOS: device index as text; Windows: device name; "" = no audio
	FPS        int     `json:"fps"`        // 15, 30 or 60
	Region     *Region `json:"region"`     // nil = whole screen
	ShowClicks bool    `json:"showClicks"` // macOS only
	Cursor     bool    `json:"cursor"`
	MaxHeight  int     `json:"maxHeight"` // 0 = capture size
	Folder     string  `json:"folder"`    // "" = default
	// PixelFormat is the avfoundation capture format (macOS): "nv12" (default) or "uyvy422".
	PixelFormat string `json:"pixelFormat"`
}

func evenDown(n int) int { return n &^ 1 }

// screenFilter builds the video filter chain after capture.
func screenFilter(goos string, o ScreenOptions, ddagrab bool) string {
	var f []string
	if goos == "windows" && ddagrab {
		f = append(f, "hwdownload", "format=bgra")
	}
	if r := o.Region; r != nil && r.W > 0 && r.H > 0 {
		f = append(f, fmt.Sprintf("crop=%d:%d:%d:%d", evenDown(r.W), evenDown(r.H), max(0, r.X), max(0, r.Y)))
	}
	if o.MaxHeight > 0 {
		f = append(f, fmt.Sprintf("scale=-2:'min(%d,ih)'", o.MaxHeight))
	} else {
		f = append(f, "scale=trunc(iw/2)*2:trunc(ih/2)*2")
	}
	f = append(f, "format=yuv420p")
	return strings.Join(f, ",")
}

// buildScreenArgs builds the ffmpeg arguments that record the screen into out (an
// MP4 file; the muxer is explicit because the temporary name has no extension).
// It returns the arguments and the video encoder used. Pure: no process is run.
func buildScreenArgs(goos string, o ScreenOptions, info *media.Info, out string) ([]string, string, error) {
	fps := o.FPS
	if fps <= 0 {
		fps = 30
	}
	enc, err := pickVideoEncoder(info, "h264")
	if err != nil {
		return nil, "", err
	}
	var args []string
	hasAudio := o.Audio != ""
	ddagrab := false
	switch goos {
	case "darwin":
		args = append(args, "-f", "avfoundation", "-framerate", strconv.Itoa(fps), "-capture_cursor", b01(o.Cursor))
		if o.ShowClicks {
			args = append(args, "-capture_mouse_clicks", "1")
		}
		audio := "none"
		if hasAudio {
			if _, err := strconv.Atoi(o.Audio); err != nil {
				return nil, "", errors.New("invalid audio device")
			}
			audio = o.Audio
		}
		// avfoundation screens do not offer yuv420p: ask for one they do.
		pf := o.PixelFormat
		if pf == "" {
			pf = "nv12"
		}
		args = append(args, "-pixel_format", pf, "-i", fmt.Sprintf("%d:%s", o.Screen, audio))
	case "windows":
		ddagrab = hasFilter(info, "ddagrab") && hasFilter(info, "hwdownload")
		if ddagrab {
			args = append(args, "-f", "lavfi", "-i", fmt.Sprintf("ddagrab=output_idx=%d:framerate=%d:draw_mouse=%s", max(0, o.Screen), fps, b01(o.Cursor)))
		} else {
			args = append(args, "-f", "gdigrab", "-framerate", strconv.Itoa(fps), "-draw_mouse", b01(o.Cursor), "-i", "desktop")
		}
		if hasAudio {
			args = append(args, "-f", "dshow", "-thread_queue_size", "1024", "-i", "audio="+o.Audio)
		}
	default:
		return nil, "", fmt.Errorf("screen recording is not supported on %s", goos)
	}
	args = append(args, "-map", "0:v")
	if hasAudio && goos == "windows" {
		args = append(args, "-map", "1:a")
	} else if hasAudio {
		args = append(args, "-map", "0:a")
	}
	args = append(args, "-vf", screenFilter(goos, o, ddagrab), "-c:v", enc)
	q := videoQualityArgs(enc, 60, 8000*fps/30)
	for i, a := range q {
		if a == "medium" { // software x264: keep up with the screen
			q[i] = "veryfast"
		}
	}
	args = append(args, q...)
	args = append(args, "-r", strconv.Itoa(fps))
	if hasAudio {
		aac, err := aacEncoder(info)
		if err != nil {
			return nil, "", err
		}
		args = append(args, "-c:a", aac, "-b:a", "160k")
	}
	args = append(args, "-f", "mp4", "-y", out)
	return args, enc, nil
}

func b01(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
