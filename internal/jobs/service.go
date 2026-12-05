package jobs

// Service exposes the queue to the front end (bound by Wails).
// Progress arrives as the "jobs:update" event carrying an Update.
type Service struct{ q *Queue }

// EventName is the Wails event that carries an Update.
const EventName = "jobs:update"

// NewService wraps a queue.
func NewService(q *Queue) *Service { return &Service{q: q} }

// Start queues a batch and returns its id.
func (s *Service) Start(req Request) (string, error) { return s.q.Start(req) }

// Cancel stops the unfinished tasks of a batch.
func (s *Service) Cancel(batchID string) { s.q.Cancel(batchID) }

// Retry runs one task again.
func (s *Service) Retry(batchID string, index int) error { return s.q.Retry(batchID, index) }

// Forget drops a batch from memory.
func (s *Service) Forget(batchID string) { s.q.Forget(batchID) }
