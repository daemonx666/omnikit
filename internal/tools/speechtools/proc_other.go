//go:build !windows

package speechtools

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}
