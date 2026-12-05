package filetools

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// cryptOptions come from the UI. The passphrase and identity live only in this
// process for the length of the job: they are never stored or logged.
type cryptOptions struct {
	Mode       string   `json:"mode"`       // encrypt | decrypt | auto
	Passphrase string   `json:"passphrase"` // scrypt passphrase
	Recipients []string `json:"recipients"` // age1... public keys (encrypt)
	Identity   string   `json:"identity"`   // AGE-SECRET-KEY-1... (decrypt)
}

// scryptWorkFactor overrides age's default scrypt cost (logN) when > 0; tests lower it.
var scryptWorkFactor = 0

var ageMagic = []byte("age-encryption.org/v1")

const armorMagic = "-----BEGIN AGE ENCRYPTED FILE-----"

// looksEncrypted reports whether head starts like an age file (binary or armored).
func looksEncrypted(head []byte) bool {
	if bytes.HasPrefix(head, ageMagic) {
		return true
	}
	t := bytes.TrimLeft(head, " \t\r\n")
	return bytes.HasPrefix(t, []byte(armorMagic))
}

// parseRecipients accepts age1... keys separated by spaces, commas or newlines.
func parseRecipients(list []string) ([]age.Recipient, error) {
	var out []age.Recipient
	for _, item := range list {
		for _, f := range strings.FieldsFunc(item, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' }) {
			if strings.HasPrefix(f, "#") {
				continue
			}
			r, err := age.ParseX25519Recipient(f)
			if err != nil {
				return nil, fmt.Errorf("invalid public key %q", shorten(f))
			}
			out = append(out, r)
		}
	}
	return out, nil
}

func shorten(s string) string {
	if len(s) > 16 {
		return s[:16] + "…"
	}
	return s
}

// encryptStream encrypts r to w (binary age format).
func encryptStream(ctx context.Context, r io.Reader, w io.Writer, o cryptOptions) error {
	var recips []age.Recipient
	switch {
	case len(o.Recipients) > 0:
		rs, err := parseRecipients(o.Recipients)
		if err != nil {
			return err
		}
		recips = rs
	case o.Passphrase != "":
		sr, err := age.NewScryptRecipient(o.Passphrase)
		if err != nil {
			return errors.New("invalid passphrase")
		}
		if scryptWorkFactor > 0 {
			sr.SetWorkFactor(scryptWorkFactor)
		}
		recips = []age.Recipient{sr}
	}
	if len(recips) == 0 {
		return errors.New("enter a passphrase or a public key (age1…)")
	}
	ew, err := age.Encrypt(w, recips...)
	if err != nil {
		return err
	}
	if _, err := io.Copy(ew, ctxReader{ctx, r}); err != nil {
		return err
	}
	return ew.Close()
}

// decryptStream decrypts r to w. Armored input is detected automatically.
func decryptStream(ctx context.Context, r io.Reader, w io.Writer, o cryptOptions) error {
	var ids []age.Identity
	if o.Identity != "" {
		for _, line := range strings.Split(o.Identity, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			id, err := age.ParseX25519Identity(line)
			if err != nil {
				return errors.New("invalid secret key (expected AGE-SECRET-KEY-1…)")
			}
			ids = append(ids, id)
		}
	}
	if o.Passphrase != "" {
		si, err := age.NewScryptIdentity(o.Passphrase)
		if err != nil {
			return errors.New("invalid passphrase")
		}
		ids = append(ids, si)
	}
	if len(ids) == 0 {
		return errors.New("enter the passphrase or the secret key")
	}
	br := bufio.NewReader(r)
	head, _ := br.Peek(64)
	var src io.Reader = br
	if !bytes.HasPrefix(head, ageMagic) {
		if t := bytes.TrimLeft(head, " \t\r\n"); bytes.HasPrefix(t, []byte(armorMagic)) {
			src = armor.NewReader(br)
		} else {
			return errors.New("not an age encrypted file")
		}
	}
	dr, err := age.Decrypt(src, ids...)
	if err != nil {
		var nm *age.NoIdentityMatchError
		if errors.As(err, &nm) {
			return errors.New("wrong passphrase or key")
		}
		return err
	}
	_, err = io.Copy(w, ctxReader{ctx, dr})
	return err
}

// AgeKeyPair is a freshly generated X25519 key pair.
type AgeKeyPair struct {
	Public string `json:"public"` // age1...
	Secret string `json:"secret"` // AGE-SECRET-KEY-1...
}

// GenerateAgeKey makes a new key pair. Nothing is stored; the UI shows it once.
func (s *Service) GenerateAgeKey() (AgeKeyPair, error) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return AgeKeyPair{}, err
	}
	return AgeKeyPair{Public: id.Recipient().String(), Secret: id.String()}, nil
}

// AgeFileKind tells the UI what a file is, so it can pick encrypt or decrypt: "age" or "plain".
func (s *Service) AgeFileKind(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "plain"
	}
	defer f.Close()
	head := make([]byte, 64)
	n, _ := io.ReadFull(f, head)
	if looksEncrypted(head[:n]) {
		return "age"
	}
	return "plain"
}

func cryptTool() jobs.Tool {
	return jobs.Tool{
		ID:   "security.file-encrypt",
		Mode: jobs.Each,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o cryptOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			fi, err := os.Stat(t.Input)
			if err != nil {
				return jobs.Result{}, err
			}
			if fi.IsDir() {
				return jobs.Result{}, errors.New("is a folder")
			}
			src, err := os.Open(t.Input)
			if err != nil {
				return jobs.Result{}, err
			}
			defer src.Close()
			head := make([]byte, 64)
			n, _ := io.ReadFull(src, head)
			if _, err := src.Seek(0, io.SeekStart); err != nil {
				return jobs.Result{}, err
			}
			decrypt := o.Mode == "decrypt" || (o.Mode != "encrypt" && looksEncrypted(head[:n]))
			base := filepath.Base(t.Input)
			var out string
			if decrypt {
				if strings.HasSuffix(strings.ToLower(base), ".age") && len(base) > 4 {
					out = t.Out.Named(t.Input, base[:len(base)-4])
				} else {
					out = t.Out.For(t.Input, "-decrypted", "")
				}
			} else {
				out = t.Out.Named(t.Input, base+".age")
			}
			f, err := outpath.Create(out)
			if err != nil {
				return jobs.Result{}, err
			}
			pr := &progressReader{r: src, total: fi.Size(), fn: t.Progress}
			if decrypt {
				err = decryptStream(ctx, pr, f, o)
			} else {
				err = encryptStream(ctx, pr, f, o)
			}
			if err != nil {
				f.Abort()
				return jobs.Result{}, err
			}
			if err := f.Commit(); err != nil {
				return jobs.Result{}, err
			}
			action, note := "encrypted", "🔒"
			if decrypt {
				action, note = "decrypted", "🔓"
			}
			return jobs.Result{Outputs: []string{out}, Note: note, Data: map[string]string{"action": action}}, nil
		},
	}
}
