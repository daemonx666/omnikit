// Package speechtools holds the Go side of the speechtools tools (docs/specs/mvp.md, M3):
// audio.speech-to-text and video.subtitles, both using whisper.cpp's whisper-cli
// (a separate executable, found with FF.Loc.Find("whisper-cli")) and FFmpeg.
//
// Pipeline: ffmpeg → 16 kHz mono WAV in a temp folder → whisper-cli -oj → ParseWhisperJSON →
// pure formatters (transcript.go). Nothing leaves the computer.
package speechtools

import (
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/localfiles"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/models"
)

// Deps are what the app passes in.
type Deps struct {
	// DataDir is OmniKit's app data folder. Use a subfolder for caches.
	DataDir string
	// NetworkAllowed reports whether the user allowed a tool to go online (Settings → Privacy).
	NetworkAllowed func(toolID string) bool
	// FF runs FFmpeg; FF.Loc finds other programs (whisper-cli…).
	FF *media.FFmpeg
	// Models downloads and locates model files.
	Models *models.Manager
	// Local makes local files loadable by the WebView (/_local/…).
	Local *localfiles.Registry
}

// Service holds methods the front end calls directly.
// The tools need none: everything goes through the job queue.
type Service struct{ deps Deps }

// New returns the service.
func New(d Deps) *Service { return &Service{deps: d} }

// Tool ids.
const (
	ToolSpeechToText = "audio.speech-to-text"
	ToolSubtitles    = "video.subtitles"
)

// Register adds file-batch processors and declares models.
func Register(reg *jobs.Registry, d Deps) {
	registerModels()
	s := New(d)
	reg.Add(jobs.Tool{ID: ToolSpeechToText, Mode: jobs.Each, Run: s.speechToText})
	reg.Add(jobs.Tool{ID: ToolSubtitles, Mode: jobs.Each, Heavy: true, Run: s.subtitles})
}
