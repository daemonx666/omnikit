package mediatools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// ffInfo returns the FFmpeg build info (media.ErrNoFFmpeg when missing).
func (d Deps) ffInfo(ctx context.Context) (*media.Info, error) {
	if d.FF == nil {
		return nil, media.ErrNoFFmpeg
	}
	return d.FF.Info(ctx)
}

// encodeTo runs ffmpeg with args (inputs and output options, no output file) and
// writes the result atomically to out: ffmpeg writes to the temporary file of
// outpath.Create with an explicit muxer, then the file is committed.
func encodeTo(ctx context.Context, ff *media.FFmpeg, out, muxer string, args []string, ro media.RunOptions) error {
	f, err := outpath.Create(out)
	if err != nil {
		return err
	}
	full := append(slices.Clone(args), "-f", muxer, "-y", f.Name())
	if err := ff.Run(ctx, full, ro); err != nil {
		f.Abort()
		return err
	}
	if fi, err := os.Stat(f.Name()); err != nil || fi.Size() == 0 {
		f.Abort()
		return errors.New("ffmpeg produced no output")
	}
	return f.Commit()
}

// progressFn adapts media progress to Task.Progress (nil-safe).
func progressFn(p func(float64)) func(media.Progress) {
	if p == nil {
		return nil
	}
	return func(m media.Progress) {
		if m.Fraction >= 0 {
			// Keep the bar below 100% until the file is committed.
			p(min(m.Fraction, 0.99))
		}
	}
}

// outSuffix avoids "a (2).mp3" for a conversion that keeps the extension.
func outSuffix(input, ext string) string {
	if strings.EqualFold(inputExt(input), ext) {
		return "-converted"
	}
	return ""
}

func inputExt(p string) string { return filepath.Ext(p) }

// fmtDur formats a duration as "3:25" or "1:02:03".
func fmtDur(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	if s < 0 {
		s = 0
	}
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// secs formats seconds for ffmpeg options.
func secs(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

var codecNames = map[string]string{
	"h264": "H.264", "hevc": "HEVC", "vp9": "VP9", "vp8": "VP8", "av1": "AV1", "mpeg4": "MPEG-4", "mpeg2video": "MPEG-2",
	"prores": "ProRes", "mjpeg": "MJPEG", "wmv3": "WMV", "vc1": "VC-1", "mpeg1video": "MPEG-1", "theora": "Theora",
	"aac": "AAC", "mp3": "MP3", "opus": "Opus", "vorbis": "Vorbis", "flac": "FLAC", "alac": "ALAC",
	"ac3": "AC-3", "eac3": "E-AC-3", "dts": "DTS", "wmav2": "WMA", "amr_nb": "AMR", "amr_wb": "AMR-WB",
}

func codecLabel(c string) string {
	if n, ok := codecNames[c]; ok {
		return n
	}
	if strings.HasPrefix(c, "pcm_") {
		return "PCM"
	}
	return strings.ToUpper(c)
}

var reKbps = regexp.MustCompile(`(\d+) kb/s`)

// streamKbps reads the bitrate from a stream line of `ffmpeg -i` output (0 if absent).
func streamKbps(s media.Stream) int {
	if m := reKbps.FindStringSubmatch(s.Line); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// audioStreams returns the audio streams of p in order.
func audioStreams(p *media.Probe) []media.Stream {
	var out []media.Stream
	for _, s := range p.Streams {
		if s.Kind == "audio" {
			out = append(out, s)
		}
	}
	return out
}

func hasFilter(info *media.Info, name string) bool { return slices.Contains(info.Filters, name) }

// copyFile copies src to dst through outpath (atomic, never overwrites).
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		outpath.Release(dst)
		return err
	}
	defer in.Close()
	f, err := outpath.Create(dst)
	if err != nil {
		return err
	}
	if _, err := f.ReadFrom(in); err != nil {
		f.Abort()
		return err
	}
	return f.Commit()
}
