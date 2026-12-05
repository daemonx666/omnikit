package securestore

import (
	"os"
	"path/filepath"
	"testing"
)

type fakeRing map[string]string

func (f fakeRing) Get(service, user string) (string, error) {
	v, ok := f[service+"/"+user]
	if !ok {
		return "", ErrKeyNotFound
	}
	return v, nil
}

func (f fakeRing) Set(service, user, password string) error {
	f[service+"/"+user] = password
	return nil
}

func TestRoundTripAndAtRestEncryption(t *testing.T) {
	dir := t.TempDir()
	ring := fakeRing{}
	s := New(dir, ring)
	if v, err := s.Load("totp"); err != nil || v != "" {
		t.Fatalf("missing doc should load empty, got %q %v", v, err)
	}
	secret := `[{"issuer":"GitHub","secret":"JBSWY3DPEHPK3PXP"}]`
	if err := s.Save("totp", secret); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "totp.enc"))
	if len(raw) == 0 || string(raw) == secret || contains(raw, "JBSWY3DPEHPK3PXP") {
		t.Fatal("file must be encrypted")
	}
	// A fresh store with the same keyring can read it.
	got, err := New(dir, ring).Load("totp")
	if err != nil || got != secret {
		t.Fatalf("round trip failed: %q %v", got, err)
	}
}

func TestTamperAndWrongKeyAreRejected(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, fakeRing{})
	if err := s.Save("doc", "hello"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "doc.enc")
	raw, _ := os.ReadFile(p)
	raw[len(raw)-1] ^= 1
	_ = os.WriteFile(p, raw, 0o600)
	if _, err := New(dir, s.ring).Load("doc"); err == nil {
		t.Fatal("tampered file must not decrypt")
	}
	if err := s.Save("doc", "hello"); err != nil {
		t.Fatal(err)
	}
	if _, err := New(dir, fakeRing{"OmniKit/securestore-key": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}).Load("doc"); err == nil {
		t.Fatal("wrong key must not decrypt")
	}
}

func TestRenamedFileDoesNotDecryptAsAnotherDocument(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, fakeRing{})
	_ = s.Save("a", "secret-a")
	_ = os.Rename(filepath.Join(dir, "a.enc"), filepath.Join(dir, "b.enc"))
	if _, err := s.Load("b"); err == nil {
		t.Fatal("document name is bound into the ciphertext")
	}
}

func TestEmptyValueDeletesAndNamesAreValidated(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, fakeRing{})
	_ = s.Save("doc", "x")
	if err := s.Save("doc", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc.enc")); !os.IsNotExist(err) {
		t.Fatal("empty save should delete")
	}
	for _, bad := range []string{"../x", "A", "", "a/b"} {
		if err := s.Save(bad, "x"); err == nil {
			t.Fatalf("name %q should be rejected", bad)
		}
	}
}

func contains(b []byte, s string) bool {
	return len(s) > 0 && len(b) >= len(s) && (string(b) == s || indexOf(b, s) >= 0)
}

func indexOf(b []byte, s string) int {
	for i := 0; i+len(s) <= len(b); i++ {
		if string(b[i:i+len(s)]) == s {
			return i
		}
	}
	return -1
}

func TestDeriveKey(t *testing.T) {
	s := New(t.TempDir(), fakeRing{})
	a, err := s.DeriveKey("clipboard-history")
	if err != nil || len(a) != 32 {
		t.Fatal(err)
	}
	b, _ := s.DeriveKey("clipboard-history")
	c, _ := s.DeriveKey("other")
	if string(a) != string(b) || string(a) == string(c) {
		t.Fatal("derived keys should be stable per purpose and differ across purposes")
	}
	if _, err := s.DeriveKey(""); err == nil {
		t.Fatal("empty purpose")
	}
}
