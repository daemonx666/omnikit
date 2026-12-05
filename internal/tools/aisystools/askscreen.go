package aisystools

import (
	"encoding/base64"
	"fmt"
	"os"

	"github.com/daemonx666/omnikit/internal/tools/capturetools"
)

// toAskScreen turns a capture on disk into a data URL the page can use. The file is a temporary
// capture kept by capturetools (it prunes old ones), so it is only read here, never deleted.
func toAskScreen(c capturetools.CaptureResult) AskScreenResult {
	if c.Status != capturetools.StatusOK || c.Capture == nil {
		return AskScreenResult{Status: c.Status, Error: c.Error}
	}
	st, err := os.Stat(c.Capture.Path)
	if err != nil {
		return AskScreenResult{Status: capturetools.StatusError, Error: err.Error()}
	}
	if st.Size() > maxCaptureBytes {
		return AskScreenResult{Status: capturetools.StatusError, Error: fmt.Sprintf("the capture is too large (%d MB)", st.Size()>>20)}
	}
	raw, err := os.ReadFile(c.Capture.Path)
	if err != nil {
		return AskScreenResult{Status: capturetools.StatusError, Error: err.Error()}
	}
	return AskScreenResult{Status: capturetools.StatusOK, Image: &ScreenImage{
		DataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw),
		Width:   c.Capture.Width,
		Height:  c.Capture.Height,
		Bytes:   len(raw),
	}}
}
