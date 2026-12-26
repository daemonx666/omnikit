//go:build !windows

package localai

import "os/exec"

func prepareCLI(cmd *exec.Cmd) {}
