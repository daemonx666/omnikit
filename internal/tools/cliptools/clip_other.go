//go:build !darwin && !windows && !linux

package cliptools

import "errors"

var errUnsupported = errors.New("clipboard history is not supported on this system")

type nativeClipboard struct{}

// NewNativeClipboard returns a clipboard that does nothing on this system.
func NewNativeClipboard() Clipboard { return nativeClipboard{} }

func (nativeClipboard) Seq() int64                  { return 0 }
func (nativeClipboard) Read(bool) (*Content, error) { return nil, errUnsupported }
func (nativeClipboard) WriteText(string) error      { return errUnsupported }
func (nativeClipboard) WriteImage([]byte) error     { return errUnsupported }
func (nativeClipboard) WriteFiles([]string) error   { return errUnsupported }
