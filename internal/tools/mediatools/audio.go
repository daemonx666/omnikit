package mediatools

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/media"
)

// audioFormats are the targets of the audio converter and recorder.
var audioFormats = []string{"mp3", "aac", "wav", "flac", "ogg", "opus", "aiff"}

// audioReq describes one audio encode.
type audioReq struct {
	Format     string  // mp3 aac wav flac ogg opus aiff
	Mode       string  // "bitrate" (default) or "vbr"
	Bitrate    int     // kbps; 0 = format default
	VBR        int     // 0 (best) .. 4 (smallest)
	SampleRate int     // Hz; 0 = keep
	Channels   string  // keep | mono | stereo
	Normalize  bool    // loudnorm, single pass
	Start      float64 // trim, seconds
	End        float64 // trim, seconds; 0 = to the end
	Track      int     // audio stream ordinal, 0 = first
}

// audioPlan is the ffmpeg command for one audio encode.
type audioPlan struct {
	Args     []string // input + output options, without "-f muxer -y out"
	Muxer    string
	Ext      string // with dot
	Label    string // "MP3 192k"
	Duration time.Duration
}

var (
	defaultBitrate = map[string]int{"mp3": 192, "aac": 192, "ogg": 160, "opus": 128}
	mp3VBR         = []string{"0", "2", "4", "6", "8"}       // libmp3lame -q:a (V0 = best)
	vorbisVBR      = []string{"8", "6", "4", "3", "1"}       // libvorbis -q:a
	aacAtVBR       = []string{"0", "3", "5", "8", "11"}      // aac_at -q:a (0 = best)
	aacVBR         = []string{"2", "1.5", "1", "0.6", "0.3"} // native aac -q:a
	opusVBRKbps    = []int{192, 128, 96, 64, 32}             // opus: VBR around this bitrate
)

func vbrIndex(v int) int { return max(0, min(4, v)) }

// codecPlan picks the encoder and its quality options for a target format.
func codecPlan(info *media.Info, r audioReq) (codec []string, muxer, ext, label string, err error) {
	vbr := r.Mode == "vbr"
	br := r.Bitrate
	if br <= 0 {
		br = defaultBitrate[r.Format]
	}
	kb := func(n int) string { return strconv.Itoa(n) + "k" }
	switch r.Format {
	case "mp3":
		if !info.HasEncoder("libmp3lame") {
			return nil, "", "", "", errors.New("MP3 encoding is not available in this FFmpeg build (libmp3lame is missing). Choose AAC, FLAC, WAV or Opus instead")
		}
		codec = []string{"-c:a", "libmp3lame"}
		if vbr {
			codec = append(codec, "-q:a", mp3VBR[vbrIndex(r.VBR)])
			label = "MP3 VBR V" + mp3VBR[vbrIndex(r.VBR)]
		} else {
			codec = append(codec, "-b:a", kb(br))
			label = "MP3 " + kb(br)
		}
		codec = append(codec, "-id3v2_version", "3")
		return codec, "mp3", ".mp3", label, nil
	case "aac":
		enc := info.PickEncoder("aac_at", "aac")
		if enc == "" {
			return nil, "", "", "", errors.New("no AAC encoder in this FFmpeg build")
		}
		codec = []string{"-c:a", enc}
		switch {
		case vbr && enc == "aac_at":
			codec = append(codec, "-aac_at_mode", "vbr", "-q:a", aacAtVBR[vbrIndex(r.VBR)])
			label = "AAC VBR"
		case vbr:
			codec = append(codec, "-q:a", aacVBR[vbrIndex(r.VBR)])
			label = "AAC VBR"
		default:
			codec = append(codec, "-b:a", kb(br))
			label = "AAC " + kb(br)
		}
		return codec, "ipod", ".m4a", label, nil
	case "wav":
		return []string{"-c:a", "pcm_s16le"}, "wav", ".wav", "WAV 16-bit", nil
	case "aiff":
		return []string{"-c:a", "pcm_s16be"}, "aiff", ".aiff", "AIFF 16-bit", nil
	case "flac":
		return []string{"-c:a", "flac"}, "flac", ".flac", "FLAC", nil
	case "ogg", "opus":
		ext = "." + r.Format
		if r.Format == "ogg" && info.HasEncoder("libvorbis") {
			codec = []string{"-c:a", "libvorbis"}
			if vbr {
				codec = append(codec, "-q:a", vorbisVBR[vbrIndex(r.VBR)])
				label = "Vorbis VBR"
			} else {
				codec = append(codec, "-b:a", kb(br))
				label = "Vorbis " + kb(br)
			}
			return codec, "ogg", ext, label, nil
		}
		// Opus (also the fallback for OGG when libvorbis is missing).
		if vbr {
			br = opusVBRKbps[vbrIndex(r.VBR)]
		} else if r.Format == "ogg" {
			br = min(br, 256)
		}
		switch {
		case info.HasEncoder("libopus"):
			codec = []string{"-c:a", "libopus", "-b:a", kb(br), "-vbr", "on"}
		case info.HasEncoder("opus"):
			// The native encoder is experimental and wants 48 kHz.
			codec = []string{"-c:a", "opus", "-strict", "-2", "-b:a", kb(br), "-ar", "48000"}
		default:
			return nil, "", "", "", errors.New("no Opus or Vorbis encoder in this FFmpeg build")
		}
		return codec, "ogg", ext, "Opus " + kb(br), nil
	}
	return nil, "", "", "", fmt.Errorf("unknown audio format %q", r.Format)
}

// opusRate maps a sample rate to one Opus supports (8, 12, 16, 24 or 48 kHz).
func opusRate(r int) int {
	switch r {
	case 8000, 12000, 16000, 24000, 48000:
		return r
	}
	return 48000
}

// coverFormats can carry cover art.
func coverOK(format string) bool { return format == "mp3" || format == "aac" || format == "flac" }

// planAudio builds the ffmpeg arguments for r on the probed input.
func planAudio(input string, r audioReq, info *media.Info, p *media.Probe) (audioPlan, error) {
	auds := audioStreams(p)
	if len(auds) == 0 {
		return audioPlan{}, errors.New("no audio track in this file")
	}
	if r.Track < 0 || r.Track >= len(auds) {
		r.Track = 0
	}
	codec, muxer, ext, label, err := codecPlan(info, r)
	if err != nil {
		return audioPlan{}, err
	}
	total := p.Duration
	start := time.Duration(max(0, r.Start) * float64(time.Second))
	dur := total - start
	if r.End > 0 {
		end := time.Duration(r.End * float64(time.Second))
		if total > 0 {
			end = min(end, total)
		}
		dur = end - start
	}
	if total > 0 && dur <= 0 {
		return audioPlan{}, errors.New("the trim range is outside the file")
	}
	if total == 0 {
		dur = 0
	}

	var args []string
	if r.Start > 0 {
		args = append(args, "-ss", secs(r.Start))
	}
	args = append(args, "-i", input, "-map", "0:a:"+strconv.Itoa(r.Track))
	if coverOK(r.Format) {
		for _, s := range p.Streams {
			if s.Kind == "video" && s.Attached && (s.Codec == "mjpeg" || s.Codec == "png") {
				args = append(args, "-map", "0:"+strconv.Itoa(s.Index), "-c:v", "copy", "-disposition:v", "attached_pic")
				break
			}
		}
	}
	args = append(args, "-map_metadata", "0")
	args = append(args, codec...)

	rate := r.SampleRate
	switch r.Channels {
	case "mono":
		args = append(args, "-ac", "1")
	case "stereo":
		args = append(args, "-ac", "2")
	}
	var filters string
	if r.Normalize {
		if !hasFilter(info, "loudnorm") {
			return audioPlan{}, errors.New("this FFmpeg build has no loudnorm filter")
		}
		// loudnorm resamples to 192 kHz internally: restore the rate with -ar (an
		// aresample/aformat inside the filter fails on WAVs without a channel layout).
		if rate == 0 {
			rate = auds[r.Track].Rate
		}
		if rate == 0 {
			rate = 48000
		}
		filters = "loudnorm=I=-16:TP=-1.5:LRA=11"
		args = append(args, "-af", filters)
	}
	if rate > 0 {
		if strings.HasPrefix(label, "Opus") {
			rate = opusRate(rate)
		}
		args = append(args, "-ar", strconv.Itoa(rate))
	}
	if r.End > 0 {
		args = append(args, "-t", secs(dur.Seconds()))
	}
	return audioPlan{Args: args, Muxer: muxer, Ext: ext, Label: label, Duration: dur}, nil
}

type audioConvertOptions struct {
	Format     string  `json:"format"`
	Mode       string  `json:"mode"`
	Bitrate    int     `json:"bitrate"`
	VBR        int     `json:"vbr"`
	SampleRate int     `json:"sampleRate"`
	Channels   string  `json:"channels"`
	Normalize  bool    `json:"normalize"`
	Start      float64 `json:"start"`
	End        float64 `json:"end"`
}

func (d Deps) runAudioConvert(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
	var o audioConvertOptions
	if err := t.Decode(&o); err != nil {
		return jobs.Result{}, err
	}
	if o.Format == "" {
		o.Format = "mp3"
	}
	info, err := d.ffInfo(ctx)
	if err != nil {
		return jobs.Result{}, err
	}
	p, err := d.FF.Probe(ctx, t.Input)
	if err != nil {
		return jobs.Result{}, err
	}
	plan, err := planAudio(t.Input, audioReq{
		Format: o.Format, Mode: o.Mode, Bitrate: o.Bitrate, VBR: o.VBR, SampleRate: o.SampleRate,
		Channels: o.Channels, Normalize: o.Normalize, Start: o.Start, End: o.End,
	}, info, p)
	if err != nil {
		return jobs.Result{}, err
	}
	out := t.Out.For(t.Input, outSuffix(t.Input, plan.Ext), plan.Ext)
	if err := encodeTo(ctx, d.FF, out, plan.Muxer, plan.Args, media.RunOptions{Duration: plan.Duration, OnProgress: progressFn(t.Progress)}); err != nil {
		return jobs.Result{}, err
	}
	return jobs.Result{Outputs: []string{out}, Note: fmtDur(plan.Duration) + " · " + plan.Label}, nil
}
