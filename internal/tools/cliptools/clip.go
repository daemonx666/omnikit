package cliptools

// Kinds of clipboard entries.
const (
	KindText  = "text"
	KindImage = "image"
	KindFiles = "files"
)

// Limits for what the watcher records.
const (
	MaxTextBytes  = 1 << 20  // 1 MB
	MaxImageBytes = 20 << 20 // 20 MB
)

// Content is what the clipboard held at one moment.
type Content struct {
	Kind   string
	Text   string
	Image  []byte // PNG
	Files  []string
	Source string // frontmost / owning application, "" if unknown
}

// Clipboard is the native clipboard. Implementations exist for macOS and Windows;
// tests use a fake.
type Clipboard interface {
	// Seq is a cheap counter that changes whenever the clipboard content changes.
	Seq() int64
	// Read returns the current content, or nil if it is empty, unsupported, or
	// marked private by the app that copied it (password managers and the like).
	Read(images bool) (*Content, error)
	WriteText(s string) error
	WriteImage(png []byte) error
	WriteFiles(paths []string) error
}

// supported is true on systems with a native clipboard implementation.
var supported = nativeSupported
