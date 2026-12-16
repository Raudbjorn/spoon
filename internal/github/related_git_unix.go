//go:build unix

package github

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

const relatedGitSupported = true

func prepareRelatedGitProcess(cmd *exec.Cmd) func() error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stop := func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.Cancel = stop
	// A leader can exit successfully while a helper still holds files or pipes.
	return func() error {
		err := stop()
		if errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		return err
	}
}
