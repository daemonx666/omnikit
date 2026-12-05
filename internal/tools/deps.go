//go:build tools

// Package tools pins modules the M2 tool packages use, so `go mod tidy` keeps
// them while those packages are being written. Never built (build tag "tools").
package tools

import (
	_ "filippo.io/age"
	_ "github.com/bodgit/sevenzip"
	_ "github.com/gen2brain/avif"
	_ "github.com/gen2brain/webp"
	_ "github.com/grandcat/zeroconf"
	_ "github.com/klippa-app/go-pdfium/webassembly" // via internal/pdfium
	_ "github.com/makiuchi-d/gozxing/qrcode"
	_ "github.com/nwaples/rardecode/v2"
	_ "github.com/pdfcpu/pdfcpu/pkg/api"
	_ "github.com/skip2/go-qrcode"
	_ "github.com/tetratelabs/wazero"
	_ "github.com/ulikunitz/xz"
	_ "github.com/xuri/excelize/v2"
	_ "github.com/yuin/goldmark"
	_ "golang.org/x/image/draw"
	_ "golang.org/x/text/encoding"
	_ "modernc.org/sqlite"
)
