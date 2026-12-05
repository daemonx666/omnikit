package securestore

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// OSKeyring adapts go-keyring to the Keyring interface.
type OSKeyring struct{}

func (OSKeyring) Get(service, user string) (string, error) {
	v, err := keyring.Get(service, user)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrKeyNotFound
	}
	return v, err
}

func (OSKeyring) Set(service, user, password string) error {
	return keyring.Set(service, user, password)
}

// Service exposes the store to the front end. Names are fixed per feature
// (for example "totp"), never user input.
type Service struct{ store *Store }

// NewService wraps a store for Wails binding.
func NewService(store *Store) *Service { return &Service{store: store} }

// Load returns the decrypted document or "".
func (s *Service) Load(name string) (string, error) { return s.store.Load(name) }

// Save encrypts and stores a document; "" deletes it.
func (s *Service) Save(name, value string) error { return s.store.Save(name, value) }
