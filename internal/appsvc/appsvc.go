// Package appsvc is the Go service the front end calls for app-level things:
// settings and opening files or links with the OS.
package appsvc

import (
	"log/slog"

	"github.com/daemonx666/omnikit/internal/logx"
	"github.com/daemonx666/omnikit/internal/settings"
)

// Service is bound to the front end by Wails.
type Service struct {
	store *settings.Store
	// OnChange, if set, is called with the stored settings after every successful save.
	OnChange func(settings.Settings)
}

// New returns a service that keeps settings in the given store.
func New(store *settings.Store) *Service { return &Service{store: store} }

// GetSettings returns the saved settings, or defaults on first launch.
func (s *Service) GetSettings() settings.Settings {
	v, err := s.store.Load()
	if err != nil {
		slog.Warn("load settings", "err", logx.Scrub(err.Error()))
	}
	return v
}

// SaveSettings validates, saves and returns the stored settings.
func (s *Service) SaveSettings(v settings.Settings) (settings.Settings, error) {
	return s.saved(s.store.Save(v))
}

func (s *Service) saved(v settings.Settings, err error) (settings.Settings, error) {
	if err == nil && s.OnChange != nil {
		s.OnChange(v)
	}
	return v, err
}

// ResetSettings restores defaults.
func (s *Service) ResetSettings() (settings.Settings, error) {
	return s.saved(s.store.Save(settings.Defaults()))
}
