package cliptools

import (
	"errors"
	"time"
)

// ClipStatus is the state of clipboard history.
type ClipStatus struct {
	Enabled   bool   `json:"enabled"`
	Count     int    `json:"count"`
	Encrypted bool   `json:"encrypted"` // new entries are stored encrypted
	Running   bool   `json:"running"`   // the watcher is polling
	Error     string `json:"error"`     // why it is not running / the last recording error
	Supported bool   `json:"supported"`
}

// ClipList is one page of history.
type ClipList struct {
	Items []Item `json:"items"`
	More  bool   `json:"more"`
}

// ClipboardStatus reports whether history is on, how many entries exist and the watcher state.
func (s *Service) ClipboardStatus() ClipStatus {
	e := s.e
	cfg := e.config()
	st := ClipStatus{Enabled: cfg.Enabled, Encrypted: cfg.Encrypt, Supported: supported}
	e.mu.Lock()
	store, w, startErr := e.store, e.watcher, e.startErr
	e.mu.Unlock()
	if store != nil {
		st.Count, _ = store.Count()
	}
	if w != nil {
		st.Running, st.Error = w.State()
	}
	if st.Error == "" {
		st.Error = startErr
	}
	return st
}

// ClipboardList returns history entries, pinned first then newest, filtered by kind and search text.
func (s *Service) ClipboardList(q Query) (*ClipList, error) {
	store, err := s.e.openStore()
	if err != nil {
		return nil, err
	}
	items, more, err := store.List(q)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []Item{}
	}
	return &ClipList{Items: items, More: more}, nil
}

// ClipboardGet returns an entry with its full content.
func (s *Service) ClipboardGet(id int64) (*Full, error) {
	store, err := s.e.openStore()
	if err != nil {
		return nil, err
	}
	return store.Get(id)
}

// ClipboardCopy puts an entry back on the clipboard and moves it to the top.
func (s *Service) ClipboardCopy(id int64) error {
	e := s.e
	store, err := e.openStore()
	if err != nil {
		return err
	}
	f, err := store.Get(id)
	if err != nil {
		return err
	}
	write := func() error {
		switch f.Kind {
		case KindText:
			return e.clip.WriteText(f.Text)
		case KindImage:
			png, err := decodeDataURL(f.Image)
			if err != nil {
				return err
			}
			return e.clip.WriteImage(png)
		case KindFiles:
			return e.clip.WriteFiles(f.Files)
		}
		return errors.New("unknown item kind")
	}
	e.mu.Lock()
	w := e.watcher
	e.mu.Unlock()
	if w != nil {
		err = w.Write(write)
	} else {
		err = write()
	}
	if err != nil {
		return err
	}
	return store.Touch(id, time.Now())
}

// ClipboardPin pins or unpins an entry (pinned entries are never pruned).
func (s *Service) ClipboardPin(id int64, pinned bool) error {
	store, err := s.e.openStore()
	if err != nil {
		return err
	}
	return store.Pin(id, pinned)
}

// ClipboardDelete removes one entry.
func (s *Service) ClipboardDelete(id int64) error {
	store, err := s.e.openStore()
	if err != nil {
		return err
	}
	return store.Delete(id)
}

// ClipboardClear removes all entries, or all but the pinned ones. It returns how many were removed.
func (s *Service) ClipboardClear(keepPinned bool) (int64, error) {
	store, err := s.e.openStore()
	if err != nil {
		return 0, err
	}
	return store.Clear(keepPinned)
}
