//go:build unix

package service

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// Some converters launch child processes that inherit the output pipes.
// Cancel the process group so those children cannot keep the request open.
func setLocalCommandCancellation(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
}
