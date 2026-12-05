package filetools

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"
)

func init() { scryptWorkFactor = 10 }

func TestCryptPassphraseRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := write(t, filepath.Join(dir, "doc.txt"), "secret 内容")
	res, err := runTool(t, cryptTool(), `{"mode":"encrypt","passphrase":"correct horse"}`, src)
	if err != nil {
		t.Fatal(err)
	}
	enc := res.Outputs[0]
	if filepath.Base(enc) != "doc.txt.age" {
		t.Fatalf("name %s", enc)
	}
	raw := read(t, enc)
	if !strings.HasPrefix(raw, "age-encryption.org/v1\n-> scrypt") || strings.Contains(raw, "secret") {
		t.Fatalf("not an age scrypt file: %.60q", raw)
	}
	os.Remove(src)
	// auto mode sees the header and decrypts; the .age suffix is stripped.
	res, err = runTool(t, cryptTool(), `{"mode":"auto","passphrase":"correct horse"}`, enc)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(res.Outputs[0]) != "doc.txt" || read(t, res.Outputs[0]) != "secret 内容" {
		t.Fatalf("decrypt: %v %q", res.Outputs, read(t, res.Outputs[0]))
	}
	// Wrong passphrase: error, no output file, passphrase not echoed.
	before, _ := os.ReadDir(dir)
	_, err = runTool(t, cryptTool(), `{"mode":"decrypt","passphrase":"nope-nope"}`, enc)
	if err == nil || !strings.Contains(err.Error(), "wrong passphrase") || strings.Contains(err.Error(), "nope-nope") {
		t.Fatalf("wrong passphrase: %v", err)
	}
	after, _ := os.ReadDir(dir)
	if len(after) != len(before) {
		t.Error("failed decrypt left a file")
	}
	if _, err := runTool(t, cryptTool(), `{"mode":"encrypt"}`, res.Outputs[0]); err == nil {
		t.Error("no key must fail")
	}
}

func TestCryptKeysAndCLICompat(t *testing.T) {
	dir := t.TempDir()
	s := New(Deps{})
	kp, err := s.GenerateAgeKey()
	if err != nil || !strings.HasPrefix(kp.Public, "age1") || !strings.HasPrefix(kp.Secret, "AGE-SECRET-KEY-1") {
		t.Fatalf("keypair %+v %v", kp, err)
	}
	src := write(t, filepath.Join(dir, "a.bin"), strings.Repeat("x", 200000))
	opts := `{"mode":"encrypt","recipients":["` + kp.Public + `"]}`
	res, err := runTool(t, cryptTool(), opts, src)
	if err != nil {
		t.Fatal(err)
	}
	// Decrypt with the reference library exactly as the age CLI would.
	id, _ := age.ParseX25519Identity(kp.Secret)
	f, _ := os.Open(res.Outputs[0])
	defer f.Close()
	r, err := age.Decrypt(f, id)
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	got.ReadFrom(r)
	if got.Len() != 200000 {
		t.Fatalf("len %d", got.Len())
	}
	// Our decrypt with the identity.
	os.Remove(src)
	res2, err := runTool(t, cryptTool(), `{"identity":"`+kp.Secret+`"}`, res.Outputs[0])
	if err != nil || read(t, res2.Outputs[0]) != strings.Repeat("x", 200000) {
		t.Fatalf("identity decrypt: %v", err)
	}
	// Other key fails.
	other, _ := s.GenerateAgeKey()
	if _, err := runTool(t, cryptTool(), `{"mode":"decrypt","identity":"`+other.Secret+`"}`, res.Outputs[0]); err == nil {
		t.Error("other key must fail")
	}
	// Bad key strings.
	if _, err := runTool(t, cryptTool(), `{"mode":"encrypt","recipients":["age1nonsense"]}`, res2.Outputs[0]); err == nil {
		t.Error("bad recipient")
	}
	if _, err := runTool(t, cryptTool(), `{"mode":"decrypt","identity":"AGE-SECRET-KEY-1BAD"}`, res.Outputs[0]); err == nil {
		t.Error("bad identity")
	}
	// A plain file is not an age file.
	if _, err := runTool(t, cryptTool(), `{"mode":"decrypt","passphrase":"x"}`, res2.Outputs[0]); err == nil {
		t.Error("plain file decrypt must fail")
	}
	if s.AgeFileKind(res.Outputs[0]) != "age" || s.AgeFileKind(res2.Outputs[0]) != "plain" {
		t.Error("AgeFileKind")
	}
}

func TestDecryptArmored(t *testing.T) {
	var buf bytes.Buffer
	aw := armor.NewWriter(&buf)
	rec, _ := age.NewScryptRecipient("pw")
	rec.SetWorkFactor(10)
	w, _ := age.Encrypt(aw, rec)
	w.Write([]byte("armored hello"))
	w.Close()
	aw.Close()
	var out bytes.Buffer
	if err := decryptStream(context.Background(), &buf, &out, cryptOptions{Passphrase: "pw"}); err != nil || out.String() != "armored hello" {
		t.Fatalf("%q %v", out.String(), err)
	}
}

func TestEncryptCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if err := encryptStream(ctx, strings.NewReader("data"), &out, cryptOptions{Passphrase: "x"}); err == nil {
		t.Error("cancelled encrypt should fail")
	}
}
