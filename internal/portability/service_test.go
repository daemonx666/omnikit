package portability

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/pbkdf2"
)

func TestEncodeEncryptedInteroperableEnvelope(t *testing.T) {
	input := []Entry{{ID: "task_1", Kind: "task", Title: "private title", Body: "sensitive text", Data: map[string]any{}, CreatedAt: 1, UpdatedAt: 2}, {ID: "hidden", Kind: "plugin", Title: "excluded", Data: map[string]any{}}}
	raw, err := encode(input, "test password")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sensitive text") {
		t.Fatal("plaintext leaked")
	}
	var env Envelope
	if err = json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	salt, _ := base64.StdEncoding.DecodeString(env.Salt)
	iv, _ := base64.StdEncoding.DecodeString(env.IV)
	payload, _ := base64.StdEncoding.DecodeString(env.Data)
	key := pbkdf2.Key([]byte("test password"), salt, env.Iterations, 32, sha256.New)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := gcm.Open(nil, iv, payload, []byte("omnikit-snapshot-v1"))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Entries []Entry `json:"entries"`
	}
	if err = json.Unmarshal(plain, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Entries) != 1 || out.Entries[0].ID != "task_1" {
		t.Fatalf("unexpected records: %+v", out.Entries)
	}
	payload[0] ^= 1
	if _, err = gcm.Open(nil, iv, payload, []byte("omnikit-snapshot-v1")); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
}
func TestEncodeRejectsInvalidRecords(t *testing.T) {
	for _, entry := range []Entry{{ID: "../bad", Kind: "task", Data: map[string]any{}}, {ID: "ok", Kind: "task", Data: nil}, {ID: "ok", Kind: "task", Data: map[string]any{}, UpdatedAt: -1}} {
		if _, err := encode([]Entry{entry}, "test password"); err == nil {
			t.Fatalf("accepted invalid entry %+v", entry)
		}
	}
	if _, err := encode(nil, "short"); err == nil {
		t.Fatal("accepted short password")
	}
}

func TestReadEncryptedSnapshotsIndividually(t *testing.T) {
	s := NewService()
	if _, err := s.ListSnapshots(); err == nil {
		t.Fatal("listed a folder before selection")
	}
	s.directory = t.TempDir()
	in := []Entry{{ID: "entry", Kind: "note", Title: "仅供测试", Body: "工作台跨端验证", Data: map[string]any{}, CreatedAt: 1, UpdatedAt: 2}}
	name, err := s.WriteSnapshot(in, "test password")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.directory, "unrelated.json"), []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	names, err := s.ListSnapshots()
	if err != nil || len(names) != 1 || names[0] != name {
		t.Fatalf("list: %v %v", names, err)
	}
	raw, err := s.ReadSnapshot(name)
	if err != nil || !strings.Contains(raw, "omnikit-snapshot") || strings.Contains(raw, "仅供测试") {
		t.Fatalf("read: %v", err)
	}
	for _, bad := range []string{"../" + name, "unrelated.json", name + "/extra", strings.ToUpper(name)} {
		if _, err := s.ReadSnapshot(bad); err == nil {
			t.Fatal("accepted a non-canonical name")
		}
	}
	if err := os.WriteFile(filepath.Join(s.directory, name), []byte(raw+" "), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadSnapshot(name); err == nil {
		t.Fatal("accepted damaged snapshot")
	}
	link := prefix + strings.Repeat("0", 64) + ".json"
	if err := os.Symlink(filepath.Join(s.directory, name), filepath.Join(s.directory, link)); err == nil {
		if _, err := s.ListSnapshots(); err == nil {
			t.Fatal("listed linked snapshot")
		}
		if _, err := s.ReadSnapshot(link); err == nil {
			t.Fatal("followed linked snapshot")
		}
	}
}

// Use the shipped mobile decoder so changing either side of the wire format
// cannot silently make existing desktop exports unreadable on a phone.
func TestMobileReadsDesktopSnapshot(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("requires Node with Web Crypto")
	}
	input := []Entry{{ID: "test", Kind: "note", Title: "跨设备 📚", Data: map[string]any{"tags": []string{"学习"}}, CreatedAt: 1, UpdatedAt: 2}}
	data, err := encode(input, "仅测试用的备份密码")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", `
        import { readFileSync } from "node:fs";
        import { decrypt } from "./frontend/public/companion/core.js";
        const data=readFileSync(0,"utf8");
        const entries=await decrypt(data,"仅测试用的备份密码");
        if (entries.length!==1 || entries[0].title!=="跨设备 📚" || entries[0].data.tags[0]!=="学习") throw Error("round trip");
        let rejected=false;
        try {await decrypt(data,"wrong password")} catch {rejected=true}
        if (!rejected) throw Error("wrong passphrase accepted");
    `)
	cmd.Dir = filepath.Join("..", "..")
	cmd.Stdin = bytes.NewReader(data)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mobile import: %v %s", err, out)
	}
}
