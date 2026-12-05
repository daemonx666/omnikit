//go:build !darwin && !windows

package capturetools

import (
	"image"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func newSystem() system { return system{goos: "other"} }

func physicalToDip(r image.Rectangle) *application.Rect {
	return &application.Rect{X: r.Min.X, Y: r.Min.Y, Width: r.Dx(), Height: r.Dy()}
}
