//go:build !darwin && !windows

package visiontools

import (
	"errors"
	"image"
)

var errUnsupported = errors.New("OCR is not supported on this system")

func ocrInfo() OcrEngineInfo { return OcrEngineInfo{Error: errUnsupported.Error()} }

func recognize(image.Image, OcrOptions) (*OcrResult, error) { return nil, errUnsupported }
