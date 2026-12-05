package mediatools

import (
	"context"
	"errors"
	"strconv"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/media"
)

type extractOptions struct {
	Format  string         `json:"format"` // auto | mp3 | aac | wav | flac | opus | ogg
	Bitrate int            `json:"bitrate"`
	Tracks  map[string]int `json:"tracks"` // input path → audio track ordinal
}

// copyTarget says which container a stream can be copied into unchanged.
var copyTarget = map[string]struct{ format, muxer, ext string }{
	"aac":       {"aac", "ipod", ".m4a"},
	"alac":      {"aac", "ipod", ".m4a"},
	"mp3":       {"mp3", "mp3", ".mp3"},
	"opus":      {"opus", "ogg", ".opus"},
	"vorbis":    {"ogg", "ogg", ".ogg"},
	"flac":      {"flac", "flac", ".flac"},
	"pcm_s16le": {"wav", "wav", ".wav"},
}

// planExtract decides between stream copy and re-encoding.
func planExtract(input string, o extractOptions, track int, info *media.Info, p *media.Probe) (audioPlan, error) {
	auds := audioStreams(p)
	if len(auds) == 0 {
		return audioPlan{}, errors.New("no audio track in this file")
	}
	if track < 0 || track >= len(auds) {
		track = 0
	}
	codec := auds[track].Codec
	ct, copyable := copyTarget[codec]
	format := o.Format
	if format == "" || format == "auto" {
		if copyable {
			format = ct.format
		} else {
			format = "aac"
		}
	}
	if copyable && ct.format == format {
		return audioPlan{
			Args:     []string{"-i", input, "-map", "0:a:" + strconv.Itoa(track), "-vn", "-map_metadata", "0", "-c:a", "copy"},
			Muxer:    ct.muxer,
			Ext:      ct.ext,
			Label:    codecLabel(codec) + " copy",
			Duration: p.Duration,
		}, nil
	}
	return planAudio(input, audioReq{Format: format, Bitrate: o.Bitrate, Track: track}, info, p)
}

func (d Deps) runExtractAudio(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
	var o extractOptions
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
	plan, err := planExtract(t.Input, o, o.Tracks[t.Input], info, p)
	if err != nil {
		return jobs.Result{}, err
	}
	out := t.Out.For(t.Input, "", plan.Ext)
	if err := encodeTo(ctx, d.FF, out, plan.Muxer, plan.Args, media.RunOptions{Duration: plan.Duration, OnProgress: progressFn(t.Progress)}); err != nil {
		return jobs.Result{}, err
	}
	return jobs.Result{Outputs: []string{out}, Note: fmtDur(plan.Duration) + " · " + plan.Label}, nil
}
