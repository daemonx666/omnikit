package localai

import "context"

// New constructs the local status service.
func New() *Service { return &Service{} }

// Refresh reads sanitized local client metadata. The service never reads credentials.
func (s *Service) Refresh(force bool) (Snapshot, error) {
	return s.Read(context.Background(), force)
}
