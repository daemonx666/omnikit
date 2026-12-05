package speechtools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// ErrNoSubtitlesFilter: this FFmpeg build cannot burn subtitles in.
var ErrNoSubtitlesFilter = errors.New("SUBTITLES_FILTER_MISSING")

// ErrNoEncoder: no H.264 encoder to re-encode the video with.
var ErrNoEncoder = errors.New("NO_VIDEO_ENCODER")

type subtitleOptions struct {
	recogOptions
	Formats []string `json:"formats"` // srt, vtt
	// MaxChars is the line length in characters: 0 = automatic by script.
	MaxChars int `json:"maxChars"`
	// MaxLines per cue, 1 or 2 (default 2).
	MaxLines int `json:"maxLines"`
	// Burn hardcodes the subtitles into a new MP4.
	Burn bool `json:"burn"`
	// Mux adds the subtitles as a selectable track: "", "mp4" or "mkv".
	Mux string `json:"mux"`
}

const previewCues = 30

// baseNoExt returns the file name without its extension.
func baseNoExt(p string) string {
	b := filepath.Base(p)
	return strings.TrimSuffix(b, filepath.Ext(b))
}

// escapeFilterPath quotes a path for use as the ffmpeg `subtitles` filter's file name.
func escapeFilterPath(p string) string {
	p = strings.ReplaceAll(p, `\`, `/`)
	r := strings.NewReplacer(`'`, `'\\\''`, `:`, `\\:`, `[`, `\\[`, `]`, `\\]`, `,`, `\\,`, `;`, `\;`)
	return "'" + r.Replace(p) + "'"
}

// burnArgs builds the ffmpeg arguments that hardcode srtPath into the video. encoder is the chosen H.264 encoder.
func burnArgs(input, srtPath, encoder, outFormat string, kbps int) []string {
	args := []string{"-i", input, "-map", "0:v:0", "-map", "0:a?", "-vf", "subtitles=filename=" + escapeFilterPath(srtPath), "-c:v", encoder}
	switch encoder {
	case "libx264":
		args = append(args, "-crf", "20", "-preset", "medium")
	case "h264_videotoolbox":
		args = append(args, "-q:v", "65")
	default:
		if kbps <= 0 {
			kbps = 5000
		}
		args = append(args, "-b:v", fmt.Sprintf("%dk", kbps))
	}
	return append(args, "-pix_fmt", "yuv420p", "-c:a", "copy", "-sn", "-movflags", "+faststart", "-f", outFormat)
}

// muxArgs adds srtPath as a subtitle track without re-encoding. container is "mp4" or "mkv".
func muxArgs(input, srtPath, container, lang string) []string {
	codec, format := "mov_text", "mp4"
	if container == "mkv" {
		codec, format = "srt", "matroska"
	}
	args := []string{"-i", input, "-i", srtPath, "-map", "0:v", "-map", "0:a?", "-map", "1:0", "-c", "copy", "-c:s", codec}
	if len(lang) >= 2 {
		args = append(args, "-metadata:s:s:0", "language="+iso3(lang))
	}
	return append(args, "-f", format)
}

// iso3 maps the common two-letter codes to the three-letter ones containers expect.
func iso3(l string) string {
	m := map[string]string{"zh": "zho", "en": "eng", "ja": "jpn", "ko": "kor", "fr": "fra", "de": "deu", "es": "spa", "ru": "rus", "yue": "yue",
		"it": "ita", "pt": "por", "ar": "ara", "hi": "hin", "vi": "vie", "th": "tha", "id": "ind", "tr": "tur", "nl": "nld", "pl": "pol", "uk": "ukr"}
	if v, ok := m[l]; ok {
		return v
	}
	if len(l) == 3 {
		return l
	}
	return "und"
}

func (s *Service) subtitles(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
	var o subtitleOptions
	if err := t.Decode(&o); err != nil {
		return jobs.Result{}, err
	}
	if len(o.Formats) == 0 {
		o.Formats = []string{"srt"}
	}
	for _, f := range o.Formats {
		if f != "srt" && f != "vtt" {
			return jobs.Result{}, fmt.Errorf("unknown subtitle format %q", f)
		}
	}
	if o.Mux != "" && o.Mux != "mp4" && o.Mux != "mkv" {
		return jobs.Result{}, fmt.Errorf("unknown container %q", o.Mux)
	}
	if o.MaxChars < 0 || o.MaxChars > 200 {
		return jobs.Result{}, errors.New("invalid line length")
	}
	if o.MaxLines != 1 {
		o.MaxLines = 2
	}
	extras := o.Burn || o.Mux != ""
	var encoder string
	if o.Burn {
		info, err := s.deps.FF.Info(ctx)
		if err != nil {
			return jobs.Result{}, err
		}
		if !slices.Contains(info.Filters, "subtitles") {
			return jobs.Result{}, ErrNoSubtitlesFilter
		}
		if encoder = info.PickEncoder(media.H264Encoders...); encoder == "" {
			return jobs.Result{}, ErrNoEncoder
		}
	}
	share := 1.0
	if extras {
		share = 0.6
	}
	tr, probe, err := s.transcribe(ctx, t.Input, o.recogOptions, func(f float64) {
		if t.Progress != nil {
			t.Progress(f * share)
		}
	})
	if err != nil {
		return jobs.Result{}, err
	}
	cues := Cues(tr.Segments, o.MaxChars, o.MaxLines)
	if len(cues) == 0 {
		return jobs.Result{}, ErrNoSpeech
	}

	var outputs []string
	cleanup := func() {
		for _, p := range outputs {
			os.Remove(p)
		}
	}
	// Subtitle files keep the video's base name so players load them automatically.
	for _, f := range o.Formats {
		path := t.Out.For(t.Input, "", "."+f)
		data := SRT(cues)
		if f == "vtt" {
			data = VTT(cues)
		}
		if err := outpath.Write(path, []byte(data)); err != nil {
			cleanup()
			return jobs.Result{}, err
		}
		outputs = append(outputs, path)
	}

	if extras {
		tmp, err := os.MkdirTemp("", "omnikit-subs-*")
		if err != nil {
			cleanup()
			return jobs.Result{}, err
		}
		defer os.RemoveAll(tmp)
		srt := filepath.Join(tmp, "subs.srt")
		if err := os.WriteFile(srt, []byte(SRT(cues)), 0o600); err != nil {
			cleanup()
			return jobs.Result{}, err
		}
		type job struct {
			suffix, ext string
			args        []string
		}
		var jobsList []job
		if o.Burn {
			kbps := 0
			if probe != nil {
				kbps = probe.Bitrate
			}
			jobsList = append(jobsList, job{"-hardsub", ".mp4", burnArgs(t.Input, srt, encoder, "mp4", kbps)})
		}
		if o.Mux != "" {
			jobsList = append(jobsList, job{"-subbed", "." + o.Mux, muxArgs(t.Input, srt, o.Mux, tr.Language)})
		}
		for i, j := range jobsList {
			base := 0.6 + 0.4*float64(i)/float64(len(jobsList))
			span := 0.4 / float64(len(jobsList))
			f, err := outpath.Create(t.Out.For(t.Input, j.suffix, j.ext))
			if err != nil {
				cleanup()
				return jobs.Result{}, err
			}
			args := append(slices.Clone(j.args), "-y", f.Name())
			err = s.deps.FF.Run(ctx, args, media.RunOptions{Duration: probe.Duration, OnProgress: func(p media.Progress) {
				if p.Fraction >= 0 && t.Progress != nil {
					t.Progress(base + span*p.Fraction)
				}
			}})
			if err != nil {
				f.Abort()
				cleanup()
				return jobs.Result{}, err
			}
			if err := f.Commit(); err != nil {
				cleanup()
				return jobs.Result{}, err
			}
			outputs = append(outputs, f.Path())
		}
	}
	preview := cues[:min(len(cues), previewCues)]
	return jobs.Result{
		Outputs: outputs,
		Note:    tr.Language,
		Data:    map[string]any{"language": tr.Language, "cues": len(cues), "preview": preview},
	}, nil
}
