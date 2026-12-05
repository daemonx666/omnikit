// Package filesvc gives front-end tools access to local files: native open and
// save dialogs, folder expansion, thumbnails, Reveal in Finder, Trash.
// A WebView cannot do these on its own.
package filesvc

import (
	"encoding/base64"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Service is bound to the front end by Wails.
type Service struct{}

// New returns the file service.
func New() *Service { return &Service{} }

// SaveFile asks the user where to save, then writes the data there.
// data is Base64 so binary output (PNG, SVG, ZIP) survives the bridge.
// It returns the chosen path, or "" if the user cancelled.
func (s *Service) SaveFile(defaultName string, data string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", fmt.Errorf("decode data: %w", err)
	}
	dlg := application.Get().Dialog.SaveFile().
		SetFilename(defaultName).
		CanCreateDirectories(true)
	if w := application.Get().Window.Current(); w != nil {
		dlg = dlg.AttachToWindow(w)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// SavePath asks the user for a save location without writing anything
// (for tools that produce the file in Go). Returns "" if cancelled.
func (s *Service) SavePath(defaultName string) (string, error) {
	dlg := application.Get().Dialog.SaveFile().
		SetFilename(defaultName).
		CanCreateDirectories(true)
	if w := application.Get().Window.Current(); w != nil {
		dlg = dlg.AttachToWindow(w)
	}
	return dlg.PromptForSingleSelection()
}
