//go:build !darwin

package visiontools

import (
	"errors"
	"image"
)

func removeBgInfo() RemoveBgEngineInfo { return RemoveBgEngineInfo{} }

func foregroundMask(image.Image) ([]byte, error) {
	return nil, errors.New("not supported on this system")
}
