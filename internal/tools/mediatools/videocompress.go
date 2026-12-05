package mediatools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/media"
)

type videoCompressOptions struct {
	Mode      string  `json:"mode"`      // quality | size
	Quality   int     `json:"quality"`   // 1..100
	TargetMB  float64 `json:"targetMb"`  // size mode
	MaxHeight int     `json:"maxHeight"` // 0 = keep
	AudioKbps int     `json:"audioKbps"` // 0 = keep (copy AAC/MP3, else 128k AAC)
	Codec     string  `json:"codec"`     // h264 | hevc
}

type compressPlan struct {
	Args      []string
	Label     string
	Duration  time.Duration
	VideoKbps int // size mode: the computed video bitrate
}

const (
	sizeSafety      = 0.95 // container overhead and rate-control drift
	minVideoKbps    = 50
	defaultAudioKbs = 128
)

// targetVideoKbps is the video bitrate that lands a file of sizeMB (MiB) after
// audioKbps of audio over dur.
func targetVideoKbps(sizeMB float64, dur time.Duration, audioKbps int) (int, error) {
	if dur <= 0 {
		return 0, errors.New("the duration is unknown, so a target size cannot be computed")
	}
	totalKbps := sizeMB * 1024 * 1024 * 8 / 1000 / dur.Seconds() * sizeSafety
	v := int(totalKbps) - audioKbps
	if v < minVideoKbps {
		return 0, fmt.Errorf("a target of %.1f MB is too small for %s of video; choose a larger size", sizeMB, fmtDur(dur))
	}
	return v, nil
}

func planCompress(input string, o videoCompressOptions, info *media.Info, p *media.Probe) (compressPlan, error) {
	v := p.Video()
	if v == nil {
		return compressPlan{}, errors.New("no video stream in this file")
	}
	codec := o.Codec
	if codec != "hevc" {
		codec = "h264"
	}
	enc, err := pickVideoEncoder(info, codec)
	if err != nil {
		return compressPlan{}, err
	}
	aacEnc, err := aacEncoder(info)
	if err != nil {
		return compressPlan{}, err
	}
	plan := compressPlan{Duration: p.Duration}
	args := []string{"-i", input, "-map", "0:v:0", "-map", "0:a?", "-vf", scaleFilter(o.MaxHeight), "-c:v", enc}

	// Audio: copy when kept and already MP4-friendly, else AAC.
	auds := audioStreams(p)
	audioKbps := 0
	var audioArgs []string
	switch {
	case len(auds) == 0:
	case o.AudioKbps <= 0 && slices.Contains([]string{"aac", "mp3"}, auds[0].Codec):
		audioArgs = []string{"-c:a", "copy"}
		audioKbps = streamKbps(auds[0])
		if audioKbps == 0 {
			audioKbps = defaultAudioKbs
		}
	default:
		audioKbps = o.AudioKbps
		if audioKbps <= 0 {
			audioKbps = defaultAudioKbs
		}
		audioArgs = []string{"-c:a", aacEnc, "-b:a", strconv.Itoa(audioKbps) + "k"}
	}

	outW, outH := scaledSize(v.Width, v.Height, o.MaxHeight)
	switch o.Mode {
	case "size":
		if o.TargetMB <= 0 {
			return compressPlan{}, errors.New("enter a target size in MB")
		}
		kbps, err := targetVideoKbps(o.TargetMB, p.Duration, audioKbps*min(1, len(auds)))
		if err != nil {
			return compressPlan{}, err
		}
		plan.VideoKbps = kbps
		// Hardware encoders have no two-pass mode: average bitrate with a capped peak.
		args = append(args, "-b:v", strconv.Itoa(kbps)+"k", "-maxrate", strconv.Itoa(kbps*12/10)+"k", "-bufsize", strconv.Itoa(kbps*2)+"k")
		plan.Label = fmt.Sprintf("%s ≈%d kbps", codecLabel(codec), kbps)
	default:
		q := o.Quality
		if q == 0 {
			q = 55
		}
		args = append(args, videoQualityArgs(enc, q, bppBitrateKbps(outW, outH, v.FPS, q))...)
		plan.Label = fmt.Sprintf("%s q%d", codecLabel(codec), clampQ(q))
	}
	args = append(args, "-pix_fmt", "yuv420p")
	args = append(args, audioArgs...)
	args = append(args, "-map_metadata", "0", "-movflags", "+faststart")
	if codec == "hevc" {
		args = append(args, "-tag:v", "hvc1")
	}
	plan.Args = args
	return plan, nil
}

func (d Deps) runVideoCompress(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
	var o videoCompressOptions
	if err := t.Decode(&o); err != nil {
		return jobs.Result{}, err
	}
	info, err := d.ffInfo(ctx)
	if err != nil {
		return jobs.Result{}, err
	}
	p, err := d.FF.Probe(ctx, t.Input)
	if err != nil {
		return jobs.Result{}, err
	}
	plan, err := planCompress(t.Input, o, info, p)
	if err != nil {
		return jobs.Result{}, err
	}
	out := t.Out.For(t.Input, "-compressed", ".mp4")
	if err := encodeTo(ctx, d.FF, out, "mp4", plan.Args, media.RunOptions{Duration: plan.Duration, OnProgress: progressFn(t.Progress)}); err != nil {
		return jobs.Result{}, err
	}
	note := describeVideo(ctx, d.FF, out, plan.Label)
	in, err1 := os.Stat(t.Input)
	res, err2 := os.Stat(out)
	if err1 == nil && err2 == nil && res.Size() >= in.Size() {
		// Never keep a bigger file: hand back a copy of the original instead.
		if err := os.Remove(out); err != nil {
			return jobs.Result{}, err
		}
		kept := t.Out.For(t.Input, "-compressed", "")
		if err := copyFile(t.Input, kept); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{Outputs: []string{kept}, Note: note, Data: map[string]any{"keptOriginal": true}}, nil
	}
	return jobs.Result{Outputs: []string{out}, Note: note}, nil
}
