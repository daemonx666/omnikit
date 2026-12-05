//go:build windows

package visiontools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/daemonx666/omnikit/internal/imageio"
)

// ocrScript runs Windows.Media.Ocr (WinRT through Windows PowerShell 5).
// Arguments: <mode> <png> <out.json> <language tag or empty>. Mode "langs" ignores png.
// The result is written to a UTF-8 file so console code pages cannot garble Chinese text.
const ocrScript = `
param([string]$Mode, [string]$Png, [string]$Out, [string]$Lang)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType = WindowsRuntime]
$null = [Windows.Globalization.Language, Windows.Globalization, ContentType = WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType = WindowsRuntime]
$null = [Windows.Graphics.Imaging.SoftwareBitmap, Windows.Graphics.Imaging, ContentType = WindowsRuntime]
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
$null = [Windows.Storage.Streams.IRandomAccessStream, Windows.Storage.Streams, ContentType = WindowsRuntime]
$utf8 = New-Object System.Text.UTF8Encoding($false)
if ($Mode -eq 'langs') {
  $l = @([Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages | ForEach-Object { $_.LanguageTag })
  [System.IO.File]::WriteAllText($Out, (ConvertTo-Json -Compress -InputObject @{ languages = $l }), $utf8)
  exit 0
}
$asTask = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
  $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' })[0]
function Await($op, $type) {
  $task = $asTask.MakeGenericMethod($type).Invoke($null, @($op))
  $null = $task.Wait(-1)
  $task.Result
}
$file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync($Png)) ([Windows.Storage.StorageFile])
$stream = Await ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
$decoder = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
$bmp = Await ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
if ($Lang) {
  $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage((New-Object Windows.Globalization.Language($Lang)))
} else {
  $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
}
if ($null -eq $engine) { throw 'NO_OCR_LANGUAGE' }
$res = Await ($engine.RecognizeAsync($bmp)) ([Windows.Media.Ocr.OcrResult])
$lines = @()
foreach ($ln in $res.Lines) {
  $x0 = [double]::MaxValue; $y0 = [double]::MaxValue; $x1 = 0.0; $y1 = 0.0
  foreach ($w in $ln.Words) {
    $r = $w.BoundingRect
    if ($r.X -lt $x0) { $x0 = $r.X }
    if ($r.Y -lt $y0) { $y0 = $r.Y }
    if (($r.X + $r.Width) -gt $x1) { $x1 = $r.X + $r.Width }
    if (($r.Y + $r.Height) -gt $y1) { $y1 = $r.Y + $r.Height }
  }
  $lines += @{ t = $ln.Text; x = $x0; y = $y0; w = ($x1 - $x0); h = ($y1 - $y0) }
}
[System.IO.File]::WriteAllText($Out, (ConvertTo-Json -Compress -Depth 4 -InputObject @{ lines = $lines }), $utf8)
`

const (
	ocrEngineName = "Windows OCR"
	// Windows.Media.Ocr refuses images above OcrEngine.MaxImageDimension (10000); stay well below.
	winMaxDim = 4096
)

func runPowerShell(ctx context.Context, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "omnikit-ocr-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "ocr.ps1")
	// UTF-8 with BOM so Windows PowerShell 5 reads the script correctly.
	if err := os.WriteFile(script, append([]byte{0xEF, 0xBB, 0xBF}, ocrScript...), 0o600); err != nil {
		return err
	}
	full := append([]string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script}, args...)
	cmd := exec.CommandContext(ctx, "powershell.exe", full...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(msg, "NO_OCR_LANGUAGE") {
			return errors.New("NO_OCR_LANGUAGE")
		}
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return errors.New(msg)
	}
	return nil
}

func ocrInfo() OcrEngineInfo {
	out := filepath.Join(os.TempDir(), "omnikit-ocr-langs-"+strconv.Itoa(os.Getpid())+".json")
	defer os.Remove(out)
	if err := runPowerShell(context.Background(), "langs", "-", out, ""); err != nil {
		return OcrEngineInfo{Engine: ocrEngineName, Error: err.Error()}
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return OcrEngineInfo{Engine: ocrEngineName, Error: err.Error()}
	}
	var v struct {
		Languages []string `json:"languages"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), &v); err != nil {
		return OcrEngineInfo{Engine: ocrEngineName, Error: err.Error()}
	}
	return OcrEngineInfo{Engine: ocrEngineName, Supported: true, Languages: v.Languages, AutoDetect: true}
}

func recognize(img image.Image, opts OcrOptions) (*OcrResult, error) {
	b := img.Bounds()
	origW, origH := b.Dx(), b.Dy()
	small := imageio.Fit(img, winMaxDim, winMaxDim)
	sb := small.Bounds()
	scale := float64(origW) / float64(sb.Dx())

	dir, err := os.MkdirTemp("", "omnikit-ocr-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	pngPath, outPath := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.json")
	f, err := os.Create(pngPath)
	if err != nil {
		return nil, err
	}
	if err := png.Encode(f, small); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	lang := ""
	if len(opts.Languages) > 0 {
		lang = opts.Languages[0] // one engine per language
	}
	if err := runPowerShell(context.Background(), "ocr", pngPath, outPath, lang); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		return nil, err
	}
	var v struct {
		Lines []struct {
			T string  `json:"t"`
			X float64 `json:"x"`
			Y float64 `json:"y"`
			W float64 `json:"w"`
			H float64 `json:"h"`
		} `json:"lines"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), &v); err != nil {
		return nil, err
	}
	lines := make([]Line, 0, len(v.Lines))
	for _, l := range v.Lines {
		if strings.TrimSpace(l.T) == "" {
			continue
		}
		lines = append(lines, Line{Text: l.T, Box: Box{X: int(l.X*scale + 0.5), Y: int(l.Y*scale + 0.5), W: int(l.W*scale + 0.5), H: int(l.H*scale + 0.5)}})
	}
	sortReading(lines)
	return &OcrResult{Engine: ocrEngineName, Width: origW, Height: origH, Lines: lines, Text: JoinLines(lines), Paragraphs: JoinParagraphs(lines)}, nil
}
