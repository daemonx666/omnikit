package cliptools

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var errUnsupported = errors.New("Linux clipboard needs wl-clipboard on Wayland or xclip on X11")

type nativeClipboard struct {
	mu          sync.Mutex
	seq         int64
	hash        [32]byte
	initialized bool
	content     *Content
	err         error
}

func linuxBackend() string {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, e := exec.LookPath("wl-paste"); e == nil {
			if _, e = exec.LookPath("wl-copy"); e == nil {
				return "wayland"
			}
		}
	}
	if os.Getenv("DISPLAY") != "" {
		if _, e := exec.LookPath("xclip"); e == nil {
			return "x11"
		}
	}
	return ""
}
func NewNativeClipboard() Clipboard { return &nativeClipboard{} }
func command(input string, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	b, readErr := io.ReadAll(io.LimitReader(out, MaxTextBytes+1))
	if len(b) > MaxTextBytes {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if len(b) > MaxTextBytes {
		return nil, errors.New("clipboard text exceeds limit")
	}
	if waitErr != nil {
		return nil, waitErr
	}
	return b, nil
}
func linuxRead() (*Content, error) {
	backend := linuxBackend()
	if backend == "" {
		return nil, errUnsupported
	}
	var types []byte
	var err error
	if backend == "wayland" {
		types, err = command("", "wl-paste", "--list-types")
	} else {
		types, err = command("", "xclip", "-selection", "clipboard", "-o", "-t", "TARGETS")
	}
	if err != nil {
		return nil, fmt.Errorf("clipboard types: %w", err)
	}
	list := strings.ToLower(string(types))
	for _, s := range []string{"passwordmanagerhint", "x-keepass", "x-1password", "x-kde-passwordmanagerhint", "x-moz-hidden"} {
		if strings.Contains(list, s) {
			return nil, nil
		}
	}
	var target string
	for _, candidate := range []string{"text/plain;charset=utf-8", "utf8_string", "text/plain"} {
		if strings.Contains(list, candidate) {
			target = candidate
			if candidate == "utf8_string" {
				target = "UTF8_STRING"
			}
			break
		}
	}
	if target == "" {
		return nil, nil
	}
	var b []byte
	if backend == "wayland" {
		b, err = command("", "wl-paste", "--no-newline", "--type", target)
	} else {
		b, err = command("", "xclip", "-selection", "clipboard", "-o", "-t", target)
	}
	if err != nil {
		return nil, fmt.Errorf("clipboard read: %w", err)
	}
	if len(b) == 0 {
		return nil, nil
	}
	return &Content{Kind: KindText, Text: string(b)}, nil
}
func (c *nativeClipboard) Seq() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, err := linuxRead()
	var b []byte
	if v != nil {
		b = []byte(v.Text)
	}
	if err != nil {
		b = []byte("error:" + err.Error())
	}
	h := sha256.Sum256(b)
	if !c.initialized || !bytes.Equal(h[:], c.hash[:]) {
		c.seq++
		c.hash = h
		c.initialized = true
	}
	c.content = v
	c.err = err
	return c.seq
}
func (c *nativeClipboard) Read(bool) (*Content, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.initialized {
		return linuxRead()
	}
	return c.content, c.err
}
func (c *nativeClipboard) WriteText(text string) error {
	switch linuxBackend() {
	case "wayland":
		_, err := command(text, "wl-copy", "--type", "text/plain;charset=utf-8")
		return err
	case "x11":
		_, err := command(text, "xclip", "-selection", "clipboard", "-i", "-t", "UTF8_STRING")
		return err
	default:
		return errUnsupported
	}
}
func (*nativeClipboard) WriteImage([]byte) error   { return errUnsupported }
func (*nativeClipboard) WriteFiles([]string) error { return errUnsupported }
