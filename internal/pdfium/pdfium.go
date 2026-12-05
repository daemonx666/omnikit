// Package pdfium gives every tool one shared PDFium engine (PDF rendering,
// text extraction, page objects). PDFium runs as WebAssembly inside the app
// (go-pdfium + wazero), so there is no native library to ship.
//
// The engine starts on first use (about a second) and is shared:
//
//	err := pdfium.With(ctx, func(p pdfium.Pdfium) error { ... })
//
// Instances are not goroutine-safe; With hands out one at a time per caller.
package pdfium

import (
	"context"
	"sync"

	gopdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/webassembly"
)

// Pdfium is the go-pdfium instance interface.
type Pdfium = gopdfium.Pdfium

var (
	once    sync.Once
	pool    gopdfium.Pool
	initErr error
)

// MaxInstances is how many PDFium instances may run at the same time.
const MaxInstances = 2

func get() (gopdfium.Pool, error) {
	once.Do(func() {
		pool, initErr = webassembly.Init(webassembly.Config{MinIdle: 0, MaxIdle: 1, MaxTotal: MaxInstances})
	})
	return pool, initErr
}

// With runs fn with a PDFium instance and returns it to the pool afterwards.
// Close every document you open inside fn (FPDF_CloseDocument).
func With(ctx context.Context, fn func(p Pdfium) error) error {
	pl, err := get()
	if err != nil {
		return err
	}
	inst, err := pl.GetInstanceWithContext(ctx)
	if err != nil {
		return err
	}
	defer inst.Close()
	return fn(inst)
}
