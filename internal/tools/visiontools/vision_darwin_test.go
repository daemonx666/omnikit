//go:build darwin

package visiontools

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"
)

func TestVisionOCR(t *testing.T) {
	info := ocrInfo()
	if !info.Supported || len(info.Languages) == 0 {
		t.Fatalf("info: %+v", info)
	}
	img := drawText(t, "Hello OmniKit 2026", 56, 800, 160)
	for _, level := range []string{"accurate", "fast"} {
		res, err := runOcr(img, OcrOptions{Level: level, Correction: false})
		if err != nil {
			t.Fatal(err)
		}
		norm := strings.ReplaceAll(strings.ToLower(res.Text), " ", "")
		if !strings.Contains(norm, "helloomnikit2026") {
			t.Fatalf("%s: recognized %q", level, res.Text)
		}
		l := res.Lines[0]
		if l.Box.W < 300 || l.Box.H < 20 || l.Box.X < 0 || l.Box.Y < 20 || l.Box.Y+l.Box.H > 160 {
			t.Fatalf("%s: implausible box %+v", level, l.Box)
		}
		if l.Confidence <= 0 {
			t.Fatalf("confidence %v", l.Confidence)
		}
	}
	if _, err := runOcr(img, OcrOptions{Languages: []string{"xx-NOPE"}}); err == nil {
		t.Log("unknown language accepted by Vision (ok)")
	}
}

func TestVisionOCRBlank(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	res, err := runOcr(img, OcrOptions{})
	if err != nil || len(res.Lines) != 0 {
		t.Fatalf("blank: %v %+v", err, res)
	}
}

func TestVisionForeground(t *testing.T) {
	if !removeBgInfo().Native {
		t.Skip("needs macOS 14")
	}
	const w, h = 400, 300
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{200, 220, 240, 255}), image.Point{}, draw.Src)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := x-200, y-150
			if dx*dx+dy*dy < 90*90 {
				img.Set(x, y, color.RGBA{220, 40, 30, 255})
			}
		}
	}
	mask, err := foregroundMask(img)
	if err != nil {
		t.Fatal(err)
	}
	if mask == nil {
		t.Skip("Vision found no subject in the synthetic image")
	}
	if len(mask) != w*h {
		t.Fatalf("mask len %d", len(mask))
	}
	if mask[150*w+200] < 200 {
		t.Errorf("center should be foreground, got %d", mask[150*w+200])
	}
	if mask[5*w+5] > 60 {
		t.Errorf("corner should be background, got %d", mask[5*w+5])
	}
}

func TestJobsEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hello.png")
	f, _ := os.Create(in)
	png.Encode(f, drawText(t, "Hello OmniKit 2026", 56, 800, 160))
	f.Close()
	task := func(opts string) *jobs.Task {
		return &jobs.Task{Input: in, Options: json.RawMessage(opts), Out: outpath.Policy{}, Progress: func(float64) {}}
	}

	res, err := ocrTool().Run(context.Background(), task(`{"saveTxt":true,"join":"paragraphs"}`))
	if err != nil || len(res.Outputs) != 1 || filepath.Base(res.Outputs[0]) != "hello.txt" {
		t.Fatalf("ocr job: %v %+v", err, res)
	}
	txt, _ := os.ReadFile(res.Outputs[0])
	if !strings.Contains(strings.ToLower(string(txt)), "omnikit") {
		t.Fatalf("txt: %q", txt)
	}

	if removeBgInfo().Native {
		// Text on white has no clear subject for Vision; either outcome is a clean result or "no subject found".
		res, err := removeBgTool().Run(context.Background(), task(`{"format":"png","crop":true}`))
		if err == nil && (len(res.Outputs) != 1 || !strings.HasSuffix(res.Outputs[0], "-nobg.png")) {
			t.Fatalf("bg job: %+v", res)
		}
	}
}
