package media

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Stream is one stream of a media file.
type Stream struct {
	Index    int     `json:"index"`
	Kind     string  `json:"kind"`  // "video", "audio", "subtitle", "data"
	Codec    string  `json:"codec"` // "h264", "aac"…
	Width    int     `json:"width,omitempty"`
	Height   int     `json:"height,omitempty"`
	FPS      float64 `json:"fps,omitempty"`
	Rate     int     `json:"sampleRate,omitempty"`
	Channels string  `json:"channels,omitempty"` // "stereo", "mono", "5.1"
	Language string  `json:"language,omitempty"`
	Attached bool    `json:"attachedPic,omitempty"` // cover art
	Line     string  `json:"-"`
}

// Probe is what OmniKit knows about a media file.
type Probe struct {
	Format   string        `json:"format"`
	Duration time.Duration `json:"duration"` // nanoseconds in JSON
	Seconds  float64       `json:"seconds"`
	Bitrate  int           `json:"bitrateKbps"`
	Streams  []Stream      `json:"streams"`
}

// HasVideo reports a real (non cover art) video stream.
func (p *Probe) HasVideo() bool {
	for _, s := range p.Streams {
		if s.Kind == "video" && !s.Attached {
			return true
		}
	}
	return false
}

// HasAudio reports an audio stream.
func (p *Probe) HasAudio() bool {
	for _, s := range p.Streams {
		if s.Kind == "audio" {
			return true
		}
	}
	return false
}

// Video returns the first real video stream, or nil.
func (p *Probe) Video() *Stream {
	for i := range p.Streams {
		if p.Streams[i].Kind == "video" && !p.Streams[i].Attached {
			return &p.Streams[i]
		}
	}
	return nil
}

// Probe reads media info with `ffmpeg -i` (ffprobe is not required).
func (f *FFmpeg) Probe(ctx context.Context, path string) (*Probe, error) {
	bin, err := f.Path()
	if err != nil {
		return nil, err
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, bin, "-hide_banner", "-nostdin", "-i", path)
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput() // exits 1 ("At least one output file must be specified")
	p := ParseProbe(string(out))
	if p == nil {
		msg := strings.TrimSpace(lastLine(string(out)))
		if msg == "" {
			msg = "not a media file"
		}
		return nil, &Error{Err: ErrNotMedia, Tail: msg}
	}
	return p, nil
}

// ErrNotMedia means ffmpeg could not read the file.
var ErrNotMedia = errorString("not a media file")

type errorString string

func (e errorString) Error() string { return string(e) }

var (
	reInput    = regexp.MustCompile(`(?m)^Input #0, ([^,]+(?:,[^,]+)*?), from `)
	reDuration = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+(?:\.\d+)?)`)
	reBitrate  = regexp.MustCompile(`bitrate: (\d+) kb/s`)
	reStream   = regexp.MustCompile(`(?m)^\s*Stream #0:(\d+)(?:\[[^\]]*\])?(?:\((\w+)\))?: (Video|Audio|Subtitle|Data|Attachment): (\w+)(.*)$`)
	reSize     = regexp.MustCompile(`, (\d{2,5})x(\d{2,5})[ ,\[]`)
	reFPS      = regexp.MustCompile(`, ([\d.]+) (?:fps|tbr)`)
	reRate     = regexp.MustCompile(`, (\d+) Hz, ([^,]+)`)
)

// ParseProbe parses `ffmpeg -i` output. Returns nil if no input was recognised.
func ParseProbe(out string) *Probe {
	m := reInput.FindStringSubmatch(out)
	if m == nil {
		return nil
	}
	p := &Probe{Format: strings.TrimSpace(m[1])}
	if d := reDuration.FindStringSubmatch(out); d != nil {
		h, _ := strconv.Atoi(d[1])
		mi, _ := strconv.Atoi(d[2])
		s, _ := strconv.ParseFloat(d[3], 64)
		p.Seconds = float64(h*3600+mi*60) + s
		p.Duration = time.Duration(p.Seconds * float64(time.Second))
	}
	if b := reBitrate.FindStringSubmatch(out); b != nil {
		p.Bitrate, _ = strconv.Atoi(b[1])
	}
	for _, s := range reStream.FindAllStringSubmatch(out, -1) {
		idx, _ := strconv.Atoi(s[1])
		st := Stream{Index: idx, Language: s[2], Kind: strings.ToLower(s[3]), Codec: s[4], Line: s[5]}
		rest := s[5]
		switch st.Kind {
		case "video":
			if z := reSize.FindStringSubmatch(rest); z != nil {
				st.Width, _ = strconv.Atoi(z[1])
				st.Height, _ = strconv.Atoi(z[2])
			}
			if z := reFPS.FindStringSubmatch(rest); z != nil {
				st.FPS, _ = strconv.ParseFloat(z[1], 64)
			}
			st.Attached = strings.Contains(rest, "(attached pic)")
		case "audio":
			if z := reRate.FindStringSubmatch(rest); z != nil {
				st.Rate, _ = strconv.Atoi(z[1])
				st.Channels = strings.TrimSpace(z[2])
			}
		}
		if st.Language == "und" {
			st.Language = ""
		}
		p.Streams = append(p.Streams, st)
	}
	return p
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		return s[i+1:]
	}
	return s
}
