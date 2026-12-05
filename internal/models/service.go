package models

// Service exposes the model manager to the front end.
// Progress arrives as the "models:progress" event (ProgressEvent).
type Service struct{ m *Manager }

// NewService wraps a manager.
func NewService(m *Manager) *Service { return &Service{m: m} }

// ModelsList returns models of a group ("" = all) with their local state.
func (s *Service) ModelsList(group string) []Status { return s.m.List(group) }

// ModelsDownload starts a download. Fails with NETWORK_DISABLED when none of the
// model's tools may go online.
func (s *Service) ModelsDownload(id string) error { return s.m.Download(id) }

// ModelsCancel stops a download (the partial file is kept for resuming).
func (s *Service) ModelsCancel(id string) { s.m.Cancel(id) }

// ModelsDelete removes a downloaded model.
func (s *Service) ModelsDelete(id string) error { return s.m.Delete(id) }
