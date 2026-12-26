package localai

import (
	"os/exec"
	"syscall"
)

func prepareCLI(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
