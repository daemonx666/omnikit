package wifitools

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
)

// Error codes. Wails passes errors to the front end as text, so the message IS the code.
const (
	CodeCancelled   = "WIFI_CANCELLED"   // the user dismissed the system authentication dialog
	CodeDenied      = "WIFI_DENIED"      // wrong administrator password or access refused
	CodeNotFound    = "WIFI_NOT_FOUND"   // no saved password for this network
	CodeUnsupported = "WIFI_UNSUPPORTED" // this OS (or machine without Wi-Fi) is not supported
	CodeNoWifi      = "WIFI_NO_ADAPTER"  // no Wi-Fi adapter found
)

// WifiError is a typed error; Error() returns just the code.
type WifiError struct{ Code string }

func (e *WifiError) Error() string { return e.Code }

func wifiErr(code string) error { return &WifiError{Code: code} }

// WifiNetwork is one saved network.
type WifiNetwork struct {
	// SSID is the network name.
	SSID string `json:"ssid"`
	// Security is the authentication type when the OS tells us ("WPA2-Personal", "Open"…); may be empty.
	Security string `json:"security"`
	// Current is true for the network the computer is connected to now (when it can be told).
	Current bool `json:"current"`
}

// WifiListResult is the saved networks of the Wi-Fi adapter.
type WifiListResult struct {
	Interface string        `json:"interface"`
	Networks  []WifiNetwork `json:"networks"`
}

// runner runs a program without a shell. err is non-nil only when it could not be started;
// a non-zero exit is reported through exit.
type runner func(ctx context.Context, name string, args ...string) (stdout, stderr []byte, exit int, err error)

func execRunner(ctx context.Context, name string, args ...string) ([]byte, []byte, int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	prepareCmd(cmd)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.Bytes(), errb.Bytes(), ee.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, -1, err
	}
	return out.Bytes(), errb.Bytes(), 0, nil
}

// WifiList returns the saved Wi-Fi networks. It never reads any password.
func (s *Service) WifiList() (*WifiListResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return platformList(ctx)
}

// WifiReveal returns the password of one saved network. On macOS this makes the system ask the user
// for an administrator password; errors are *WifiError (cancelled / denied / not found).
// The password is not stored or logged here.
func (s *Service) WifiReveal(ssid string) (string, error) {
	if ssid == "" {
		return "", wifiErr(CodeNotFound)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return platformReveal(ctx, ssid)
}

// WifiQR renders text (a WIFI: join string built by the front end) as a PNG data URL.
func (s *Service) WifiQR(text string) (string, error) {
	if text == "" {
		return "", errors.New("empty text")
	}
	png, err := qrcode.Encode(text, qrcode.Medium, 280)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// trimNewline removes the single line ending a command appends to its output.
func trimNewline(b []byte) string {
	s := string(b)
	s = strings.TrimSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\r")
	return s
}
