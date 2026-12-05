package mediatools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/media"
)

type videoConvertOptions struct {
	Format    string `json:"format"`    // mp4 mov mkv webm gif
	Remux     bool   `json:"remux"`     // copy streams, change the container only
	Codec     string `json:"codec"`     // h264 | hevc (mp4, mov, mkv)
	MaxHeight int    `json:"maxHeight"` // 0 = keep
	FPS       int    `json:"fps"`       // 0 = keep
	Quality   int    `json:"quality"`   // 1..100
	GifFPS    int    `json:"gifFps"`
	GifWidth  int    `json:"gifWidth"` // 0 = keep
}

type videoPlan struct {
	Args     []string
	Muxer    string
	Ext      string
	Label    string // "H.264 · hevc_videotoolbox"
	Duration time.Duration
}

var containers = map[string]struct{ muxer, ext string }{
	"mp4":  {"mp4", ".mp4"},
	"mov":  {"mov", ".mov"},
	"mkv":  {"matroska", ".mkv"},
	"webm": {"webm", ".webm"},
	"gif":  {"gif", ".gif"},
}

// remuxVideo / remuxAudio list the codecs each container can hold without re-encoding.
// nil means "anything" (Matroska).
var (
	remuxVideo = map[string][]string{
		"mp4":  {"h264", "hevc", "mpeg4", "av1", "vp9", "mpeg2video"},
		"mov":  {"h264", "hevc", "mpeg4", "prores", "mjpeg"},
		"mkv":  nil,
		"webm": {"vp8", "vp9", "av1"},
	}
	remuxAudio = map[string][]string{
		"mp4":  {"aac", "mp3", "ac3", "eac3", "opus", "flac", "alac"},
		"mov":  {"aac", "mp3", "alac", "ac3", "pcm_s16le", "pcm_s16be", "pcm_s24le", "pcm_s24be"},
		"mkv":  nil,
		"webm": {"opus", "vorbis"},
	}
)

// remuxCheck says why the streams of p cannot go into format without re-encoding ("" = fine).
func remuxCheck(format string, p *media.Probe) string {
	vs, ok := remuxVideo[format]
	if !ok {
		return fmt.Sprintf("%s cannot be produced by remuxing; turn off \"remux only\"", strings.ToUpper(format))
	}
	if v := p.Video(); v != nil && vs != nil && !slices.Contains(vs, v.Codec) {
		return fmt.Sprintf("%s video cannot be stored in %s without re-encoding", codecLabel(v.Codec), strings.ToUpper(format))
	}
	if as := remuxAudio[format]; as != nil {
		for _, s := range audioStreams(p) {
			if !slices.Contains(as, s.Codec) {
				return fmt.Sprintf("%s audio cannot be stored in %s without re-encoding", codecLabel(s.Codec), strings.ToUpper(format))
			}
		}
	}
	return ""
}

func planVideoConvert(input string, o videoConvertOptions, info *media.Info, p *media.Probe) (videoPlan, error) {
	c, ok := containers[o.Format]
	if !ok {
		return videoPlan{}, fmt.Errorf("unknown format %q", o.Format)
	}
	v := p.Video()
	if v == nil {
		return videoPlan{}, errors.New("no video stream in this file")
	}
	plan := videoPlan{Muxer: c.muxer, Ext: c.ext, Duration: p.Duration}
	args := []string{"-i", input, "-map", "0:v:0"}
	faststart := o.Format == "mp4" || o.Format == "mov"

	switch {
	case o.Format == "gif":
		fps := o.GifFPS
		if fps <= 0 {
			fps = 12
		}
		chain := "fps=" + strconv.Itoa(fps)
		if o.GifWidth > 0 {
			chain += fmt.Sprintf(",scale='min(%d,iw)':-1:flags=lanczos", o.GifWidth)
		}
		chain += ",split[s0][s1];[s0]palettegen=max_colors=256[p];[s1][p]paletteuse=dither=bayer:bayer_scale=5"
		args = append(args, "-vf", chain, "-an", "-loop", "0")
		plan.Label = fmt.Sprintf("GIF %d fps", fps)

	case o.Remux:
		if why := remuxCheck(o.Format, p); why != "" {
			return videoPlan{}, errors.New(why)
		}
		args = append(args, "-map", "0:a?", "-c", "copy", "-map_metadata", "0")
		if (o.Format == "mp4" || o.Format == "mov") && v.Codec == "hevc" {
			args = append(args, "-tag:v", "hvc1")
		}
		plan.Label = codecLabel(v.Codec) + " copy"

	case o.Format == "webm":
		if !info.HasEncoder("libvpx-vp9") {
			return videoPlan{}, errors.New("WebM needs the VP9 encoder (libvpx-vp9), which this FFmpeg build does not include. Choose MP4 or MKV, or install a full FFmpeg build")
		}
		au, err := opusArgs(info, 128)
		if err != nil {
			return videoPlan{}, err
		}
		args = append(args, "-map", "0:a?", "-vf", vfChain(o), "-c:v", "libvpx-vp9")
		args = append(args, videoQualityArgs("libvpx-vp9", o.Quality, 0)...)
		args = append(args, "-pix_fmt", "yuv420p")
		args = append(args, au...)
		args = append(args, "-map_metadata", "0")
		plan.Label = "VP9"

	default: // mp4, mov, mkv: H.264 / HEVC + AAC
		codec := o.Codec
		if codec != "hevc" {
			codec = "h264"
		}
		enc, err := pickVideoEncoder(info, codec)
		if err != nil {
			return videoPlan{}, err
		}
		aac, err := aacEncoder(info)
		if err != nil {
			return videoPlan{}, err
		}
		outW, outH := scaledSize(v.Width, v.Height, o.MaxHeight)
		fps := float64(o.FPS)
		if fps == 0 {
			fps = v.FPS
		}
		args = append(args, "-map", "0:a?", "-vf", vfChain(o), "-c:v", enc)
		args = append(args, videoQualityArgs(enc, o.Quality, bppBitrateKbps(outW, outH, fps, o.Quality))...)
		args = append(args, "-pix_fmt", "yuv420p", "-c:a", aac, "-b:a", "160k", "-map_metadata", "0")
		if codec == "hevc" && o.Format != "mkv" {
			args = append(args, "-tag:v", "hvc1")
		}
		plan.Label = codecLabel(codec)
	}
	if faststart {
		args = append(args, "-movflags", "+faststart")
	}
	plan.Args = args
	return plan, nil
}

// vfChain builds the scale + fps filter chain.
func vfChain(o videoConvertOptions) string {
	chain := scaleFilter(o.MaxHeight)
	if o.FPS > 0 {
		chain += ",fps=" + strconv.Itoa(o.FPS)
	}
	return chain
}

// scaledSize is the output size after limiting the height to maxH (even numbers).
func scaledSize(w, h, maxH int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	if maxH > 0 && h > maxH {
		w = w * maxH / h
		h = maxH
	}
	return w &^ 1, h &^ 1
}

func (d Deps) runVideoConvert(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
	var o videoConvertOptions
	if err := t.Decode(&o); err != nil {
		return jobs.Result{}, err
	}
	if o.Format == "" {
		o.Format = "mp4"
	}
	if o.Quality == 0 {
		o.Quality = 70
	}
	info, err := d.ffInfo(ctx)
	if err != nil {
		return jobs.Result{}, err
	}
	p, err := d.FF.Probe(ctx, t.Input)
	if err != nil {
		return jobs.Result{}, err
	}
	plan, err := planVideoConvert(t.Input, o, info, p)
	if err != nil {
		return jobs.Result{}, err
	}
	out := t.Out.For(t.Input, outSuffix(t.Input, plan.Ext), plan.Ext)
	if err := encodeTo(ctx, d.FF, out, plan.Muxer, plan.Args, media.RunOptions{Duration: plan.Duration, OnProgress: progressFn(t.Progress)}); err != nil {
		return jobs.Result{}, err
	}
	return jobs.Result{Outputs: []string{out}, Note: describeVideo(ctx, d.FF, out, plan.Label)}, nil
}

// describeVideo probes the output for "1280×720 · H.264 · 0:12".
func describeVideo(ctx context.Context, ff *media.FFmpeg, path, label string) string {
	pr, err := ff.Probe(ctx, path)
	if err != nil {
		return label
	}
	parts := []string{}
	if v := pr.Video(); v != nil && v.Width > 0 {
		parts = append(parts, fmt.Sprintf("%d×%d", v.Width, v.Height))
	}
	parts = append(parts, label)
	if pr.Duration > 0 {
		parts = append(parts, fmtDur(pr.Duration))
	}
	return strings.Join(parts, " · ")
}
