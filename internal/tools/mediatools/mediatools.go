// Package mediatools holds the Go side of the mediatools tools (docs/specs/mvp.md, M3).
package mediatools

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

// Register adds file-batch processors and declares models.
func Register(reg *jobs.Registry, d Deps) {
	reg.Add(jobs.Tool{ID: "audio.convert", Mode: jobs.Each, Run: d.runAudioConvert})
	reg.Add(jobs.Tool{ID: "video.convert", Mode: jobs.Each, Heavy: true, Run: d.runVideoConvert})
	reg.Add(jobs.Tool{ID: "video.compress", Mode: jobs.Each, Heavy: true, Run: d.runVideoCompress})
	reg.Add(jobs.Tool{ID: "video.extract-audio", Mode: jobs.Each, Run: d.runExtractAudio})
}
