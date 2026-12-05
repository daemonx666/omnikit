//go:build !darwin && !windows

package wifitools

import (
	"context"
	"os/exec"
)

func prepareCmd(*exec.Cmd) {}

func platformList(context.Context) (*WifiListResult, error) { return nil, wifiErr(CodeUnsupported) }

func platformReveal(context.Context, string) (string, error) { return "", wifiErr(CodeUnsupported) }
