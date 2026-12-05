//go:build darwin

package wifitools

import (
	"context"
	"os/exec"
)

func prepareCmd(*exec.Cmd) {}

func platformList(ctx context.Context) (*WifiListResult, error) { return macList(ctx, execRunner) }

func platformReveal(ctx context.Context, ssid string) (string, error) {
	return macReveal(ctx, execRunner, ssid)
}
