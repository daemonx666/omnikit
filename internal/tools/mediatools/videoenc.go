package mediatools

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/daemonx666/omnikit/internal/media"
)

// pickVideoEncoder returns the encoder for "h264" or "hevc": hardware first, then
// the LGPL software encoders, then x264/x265 when the user's own FFmpeg has them.
func pickVideoEncoder(info *media.Info, codec string) (string, error) {
	prefs, name := media.H264Encoders, "H.264"
	if codec == "hevc" {
		prefs, name = media.HEVCEncoders, "HEVC"
	}
	if e := info.PickEncoder(prefs...); e != "" {
		return e, nil
	}
	return "", fmt.Errorf("no %s encoder is available in this FFmpeg build", name)
}

// isHardwareEncoder reports whether name uses the GPU or a media engine.
func isHardwareEncoder(name string) bool {
	for _, s := range []string{"videotoolbox", "nvenc", "qsv", "amf", "_mf"} {
		if strings.Contains(name, s) {
			return true
		}
	}
	return false
}

func clampQ(q int) int { return max(1, min(100, q)) }

// crfFromQuality maps the 1..100 quality scale (higher = better) to an x264-style CRF:
// 100 → 15, 50 → 27, 1 → 40.
func crfFromQuality(q int) int { return 40 - (clampQ(q)*25+50)/100 }

// bppBitrateKbps estimates a bitrate for encoders without a constant-quality mode
// (libopenh264, Media Foundation) from pixels per second and the quality.
func bppBitrateKbps(w, h int, fps float64, q int) int {
	if w <= 0 || h <= 0 {
		w, h = 1920, 1080
	}
	if fps <= 0 {
		fps = 30
	}
	bpp := 0.015 + float64(clampQ(q))/100*0.1
	return max(200, int(float64(w)*float64(h)*fps*bpp/1000))
}

// videoQualityArgs returns the rate-control options for a constant-quality encode
// at quality q (1..100, higher is better). fallbackKbps is used by encoders that
// only know a target bitrate.
//
//	encoder            option                          q=100  q=50  q=1
//	*_videotoolbox     -q:v q                          100    50    1
//	*_nvenc            -rc vbr -cq CRF -b:v 0          15     27    40
//	*_qsv              -global_quality CRF             15     27    40
//	*_amf              -rc cqp -qp_i/p/b CRF           15     27    40
//	libx264            -crf CRF                        15     27    40
//	libx265            -crf CRF+3                      18     30    43
//	libvpx-vp9         -b:v 0 -crf 63-q*0.45 (clamped) 18     40    62
//	others             -b:v fallbackKbps
func videoQualityArgs(enc string, q, fallbackKbps int) []string {
	q = clampQ(q)
	crf := strconv.Itoa(crfFromQuality(q))
	switch {
	case strings.HasSuffix(enc, "_videotoolbox"):
		return []string{"-q:v", strconv.Itoa(q)}
	case strings.HasSuffix(enc, "_nvenc"):
		return []string{"-rc", "vbr", "-cq", crf, "-b:v", "0"}
	case strings.HasSuffix(enc, "_qsv"):
		return []string{"-global_quality", crf}
	case strings.HasSuffix(enc, "_amf"):
		return []string{"-rc", "cqp", "-qp_i", crf, "-qp_p", crf, "-qp_b", crf}
	case enc == "libx264":
		return []string{"-crf", crf, "-preset", "medium"}
	case enc == "libx265":
		return []string{"-crf", strconv.Itoa(crfFromQuality(q) + 3), "-preset", "medium"}
	case enc == "libvpx-vp9":
		return []string{"-b:v", "0", "-crf", strconv.Itoa(max(10, min(62, 63-(q*45+50)/100))), "-row-mt", "1", "-deadline", "good", "-cpu-used", "4"}
	}
	return []string{"-b:v", strconv.Itoa(max(200, fallbackKbps)) + "k"}
}

// scaleFilter limits the height to maxH (0 = keep size). Dimensions stay even,
// which every H.264/HEVC encoder requires.
func scaleFilter(maxH int) string {
	if maxH > 0 {
		return fmt.Sprintf("scale=-2:'min(%d,ih)'", maxH)
	}
	return "scale=trunc(iw/2)*2:trunc(ih/2)*2"
}

// aacEncoder picks the AAC encoder (AudioToolbox on macOS, else native).
func aacEncoder(info *media.Info) (string, error) {
	if e := info.PickEncoder("aac_at", "aac"); e != "" {
		return e, nil
	}
	return "", errors.New("no AAC encoder in this FFmpeg build")
}

// opusArgs encodes Opus audio for WebM/Ogg, with the experimental native encoder as fallback.
func opusArgs(info *media.Info, kbps int) ([]string, error) {
	b := strconv.Itoa(kbps) + "k"
	switch {
	case info.HasEncoder("libopus"):
		return []string{"-c:a", "libopus", "-b:a", b}, nil
	case info.HasEncoder("opus"):
		return []string{"-c:a", "opus", "-strict", "-2", "-b:a", b, "-ar", "48000"}, nil
	case info.HasEncoder("libvorbis"):
		return []string{"-c:a", "libvorbis", "-b:a", b}, nil
	}
	return nil, errors.New("no Opus or Vorbis encoder in this FFmpeg build")
}
