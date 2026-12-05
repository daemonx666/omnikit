// Package securestore keeps small private documents (TOTP secrets, later
// clipboard history) encrypted on disk. A random 256-bit key lives in the OS
// keychain (macOS Keychain, Windows Credential Manager); the encrypted files
// live in the app's config directory. This avoids keychain size limits
// (Windows allows only ~2.5 KB per credential) while keeping data at rest
// unreadable without the keychain entry.
package securestore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// Keyring is the subset of go-keyring the store needs; tests use a fake.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, password string) error
}

// ErrKeyNotFound must be returned by Keyring.Get when there is no entry.
var ErrKeyNotFound = errors.New("secret not found in keyring")

const (
	keyringService = "OmniKit"
	keyringUser    = "securestore-key"
	magic          = "OKS1" // file format version
)

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// Store reads and writes encrypted documents under dir.
type Store struct {
	dir  string
	ring Keyring
	mu   sync.Mutex
	key  []byte
}

// New returns a store that keeps files in dir and its key in ring.
func New(dir string, ring Keyring) *Store { return &Store{dir: dir, ring: ring} }

func (s *Store) dataKey(create bool) ([]byte, error) {
	if s.key != nil {
		return s.key, nil
	}
	enc, err := s.ring.Get(keyringService, keyringUser)
	if errors.Is(err, ErrKeyNotFound) {
		if !create {
			return nil, ErrKeyNotFound
		}
		k := make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			return nil, err
		}
		if err := s.ring.Set(keyringService, keyringUser, base64.StdEncoding.EncodeToString(k)); err != nil {
			return nil, fmt.Errorf("save key to keychain: %w", err)
		}
		s.key = k
		return k, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read key from keychain: %w", err)
	}
	k, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || len(k) != 32 {
		return nil, errors.New("keychain entry is corrupt")
	}
	s.key = k
	return k, nil
}

func (s *Store) path(name string) (string, error) {
	if !validName.MatchString(name) {
		return "", fmt.Errorf("invalid document name %q", name)
	}
	return filepath.Join(s.dir, name+".enc"), nil
}

// Load returns the decrypted document, or "" if it does not exist yet.
func (s *Store) Load(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.path(name)
	if err != nil {
		return "", err
	}
	blob, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	key, err := s.dataKey(false)
	if err != nil {
		return "", err
	}
	if len(blob) < len(magic) || string(blob[:len(magic)]) != magic {
		return "", errors.New("unknown file format")
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	body := blob[len(magic):]
	if len(body) < gcm.NonceSize() {
		return "", errors.New("file is truncated")
	}
	plain, err := gcm.Open(nil, body[:gcm.NonceSize()], body[gcm.NonceSize():], []byte(name))
	if err != nil {
		return "", errors.New("cannot decrypt: file was changed or the keychain key differs")
	}
	return string(plain), nil
}

// Save encrypts and writes a document atomically. An empty value deletes it.
func (s *Store) Save(name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.path(name)
	if err != nil {
		return err
	}
	if value == "" {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	key, err := s.dataKey(true)
	if err != nil {
		return err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	out := append([]byte(magic), nonce...)
	out = gcm.Seal(out, nonce, []byte(value), []byte(name))
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// DeriveKey returns a 32-byte key for purpose (e.g. "clipboard-history"),
// derived from the store's keychain key, creating that key on first use.
// Different purposes get independent keys; the same purpose always gets the same key.
func (s *Store) DeriveKey(purpose string) ([]byte, error) {
	if purpose == "" {
		return nil, errors.New("securestore: empty key purpose")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k, err := s.dataKey(true)
	if err != nil {
		return nil, err
	}
	m := hmac.New(sha256.New, k)
	m.Write([]byte("omnikit-derive:" + purpose))
	return m.Sum(nil), nil
}
