package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const marker = "X-OmniKit-Managed=true"

func desktopPath() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("XDG_CONFIG_HOME must be absolute")
	}
	return filepath.Join(dir, "autostart", Label+".desktop"), nil
}
func enabled() (bool, error) {
	p, err := desktopPath()
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	text := string(b)
	if !strings.Contains(text, marker+"\n") {
		return false, errors.New("autostart entry is not managed by OmniKit")
	}
	return !strings.Contains(text, "Hidden=true\n"), nil
}
func enable(exe string) error {
	if !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\x00\n\r") {
		return errors.New("invalid executable path")
	}
	replacer := strings.NewReplacer("\\", "\\\\", `"`, `\"`, "$", `\$`, "`", "\\`", "%", "%%")
	command := replacer.Replace(exe)
	data := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=OmniKit\nExec=\"%s\" %s\nTerminal=false\n%s\nHidden=false\n", command, Flag, marker)
	return writeEntry(data)
}
func disable() error {
	p, err := desktopPath()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	text := string(b)
	if !strings.Contains(text, marker+"\n") {
		return errors.New("autostart entry is not managed by OmniKit")
	}
	if strings.Contains(text, "Hidden=true\n") {
		return nil
	}
	if strings.Contains(text, "Hidden=false\n") {
		text = strings.Replace(text, "Hidden=false\n", "Hidden=true\n", 1)
	} else {
		text += "\nHidden=true\n"
	}
	return writeEntry(text)
}
func writeEntry(data string) error {
	p, err := desktopPath()
	if err != nil {
		return err
	}
	if old, e := os.ReadFile(p); e == nil && !strings.Contains(string(old), marker+"\n") {
		return errors.New("autostart entry is not managed by OmniKit")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".omnikit-autostart-*")
	if err != nil {
		return err
	}
	if _, err = f.WriteString(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), p)
}
