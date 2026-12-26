package portability

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/crypto/pbkdf2"
)

const maxBytes = 10 << 20
const prefix = "omnikit-snapshot-"

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,96}$`)
var kinds = map[string]bool{"task": true, "event": true, "note": true, "inbox": true, "habit": true, "focus": true, "notice": true, "log": true}

type Entry struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	Data      map[string]any `json:"data"`
	CreatedAt int64          `json:"createdAt"`
	UpdatedAt int64          `json:"updatedAt"`
	DueAt     int64          `json:"dueAt"`
	NextAt    int64          `json:"nextAt"`
	Done      bool           `json:"done"`
	Archived  bool           `json:"archived"`
}
type Envelope struct {
	Format     string `json:"format"`
	Version    int    `json:"version"`
	KDF        string `json:"kdf"`
	Iterations int    `json:"iterations"`
	Cipher     string `json:"cipher"`
	Salt       string `json:"salt"`
	IV         string `json:"iv"`
	Data       string `json:"data"`
}
type Service struct {
	mu        sync.Mutex
	directory string
}

func NewService() *Service { return &Service{} }

// SelectFolder stores only the user's explicit selection for this process.
func (s *Service) SelectFolder() (string, error) {
	dlg := application.Get().Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true)
	if w := application.Get().Window.Current(); w != nil {
		dlg = dlg.AttachToWindow(w)
	}
	p, err := dlg.PromptForSingleSelection()
	if err != nil || p == "" {
		return "", err
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("invalid directory")
	}
	s.mu.Lock()
	s.directory = p
	s.mu.Unlock()
	return p, nil
}
func encode(entries []Entry, password string) ([]byte, error) {
	if utf8.RuneCountInString(password) < 8 || len(entries) > 10000 {
		return nil, errors.New("invalid password or too many records")
	}
	seen := map[string]bool{}
	clean := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if !kinds[e.Kind] {
			continue
		}
		if !validID.MatchString(e.ID) || seen[e.ID] || len(utf16.Encode([]rune(e.Title))) > 10000 || len(utf16.Encode([]rune(e.Body))) > 1000000 || e.Data == nil || e.CreatedAt < 0 || e.UpdatedAt < 0 || e.DueAt < 0 || e.NextAt < 0 {
			return nil, errors.New("invalid record")
		}
		d, err := json.Marshal(e.Data)
		if err != nil || len(d) > 100000 {
			return nil, errors.New("invalid record data")
		}
		seen[e.ID] = true
		clean = append(clean, e)
	}
	plain, err := json.Marshal(struct {
		Entries []Entry `json:"entries"`
	}{clean})
	if err != nil {
		return nil, err
	}
	if len(plain) > maxBytes {
		return nil, errors.New("snapshot too large")
	}
	salt := make([]byte, 16)
	iv := make([]byte, 12)
	if _, err = rand.Read(salt); err != nil {
		return nil, err
	}
	if _, err = rand.Read(iv); err != nil {
		return nil, err
	}
	key := pbkdf2.Key([]byte(password), salt, 310000, 32, sha256.New)
	block, err := aes.NewCipher(key)
	clear(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	encrypted := gcm.Seal(nil, iv, plain, []byte("omnikit-snapshot-v1"))
	clear(plain)
	return json.Marshal(Envelope{"omnikit-snapshot", 1, "PBKDF2-SHA256", 310000, "AES-256-GCM", base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(iv), base64.StdEncoding.EncodeToString(encrypted)})
}

// WriteSnapshot validates and encrypts records before creating a new file. It cannot overwrite a file.
func (s *Service) WriteSnapshot(entries []Entry, password string) (string, error) {
	data, err := encode(entries, password)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == "" {
		return "", errors.New("select a sync folder first")
	}
	sum := sha256.Sum256(data)
	name := prefix + hex.EncodeToString(sum[:]) + ".json"
	f, err := os.OpenFile(filepath.Join(s.directory, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, we := f.Write(data)
	se := f.Sync()
	ce := f.Close()
	if err = errors.Join(we, se, ce); err != nil {
		return "", fmt.Errorf("incomplete encrypted snapshot %s: %w", name, err)
	}
	return name, nil
}

var snapshotName = regexp.MustCompile("^" + prefix + "[0-9a-f]{64}\\.json$")

// ListSnapshots only returns the names. Each payload is checked and transferred
// separately so an old sync folder never needs to fit in one webview message.
func (s *Service) ListSnapshots() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == "" {
		return nil, errors.New("select a sync folder first")
	}
	dir, err := os.Open(s.directory)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	out := []string{}
	for {
		entries, readErr := dir.ReadDir(256)
		for _, e := range entries {
			name := e.Name()
			if !snapshotName.MatchString(name) {
				continue
			}
			if len(out) >= 1000 {
				return nil, errors.New("too many snapshots")
			}
			if e.Type()&os.ModeSymlink != 0 || !e.Type().IsRegular() {
				return nil, fmt.Errorf("invalid snapshot %s", name)
			}
			out = append(out, name)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	slices.Sort(out)
	return out, nil
}

// ReadSnapshot accepts only the canonical content-addressed filename from a
// user-selected directory. Entries can change between listing and opening.
func (s *Service) ReadSnapshot(name string) (string, error) {
	if !snapshotName.MatchString(name) {
		return "", errors.New("invalid snapshot name")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == "" {
		return "", errors.New("select a sync folder first")
	}
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxBytes*2 {
		return "", fmt.Errorf("invalid snapshot %s", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return "", errors.New("snapshot changed while opening")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxBytes*2+1))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	if len(b) > maxBytes*2 || prefix+hex.EncodeToString(sum[:])+".json" != name {
		return "", fmt.Errorf("snapshot incomplete or modified: %s", name)
	}
	var env Envelope
	if json.Unmarshal(b, &env) != nil || env.Format != "omnikit-snapshot" || env.Version != 1 || env.KDF != "PBKDF2-SHA256" || env.Iterations != 310000 || env.Cipher != "AES-256-GCM" {
		return "", fmt.Errorf("invalid encrypted snapshot: %s", name)
	}
	return string(b), nil
}

// ExportSnapshot prompts for a new file and never replaces an existing path.
func (s *Service) ExportSnapshot(entries []Entry, password string) (string, error) {
	data, err := encode(entries, password)
	if err != nil {
		return "", err
	}
	dlg := application.Get().Dialog.SaveFile().SetFilename("omnikit-encrypted.json").CanCreateDirectories(true)
	if w := application.Get().Window.Current(); w != nil {
		dlg = dlg.AttachToWindow(w)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return "", errors.New("file already exists; choose a new filename")
	}
	if err != nil {
		return "", err
	}
	_, writeErr := f.Write(data)
	syncErr := f.Sync()
	closeErr := f.Close()
	if err = errors.Join(writeErr, syncErr, closeErr); err != nil {
		return "", fmt.Errorf("encrypted export incomplete: %w", err)
	}
	return path, nil
}
