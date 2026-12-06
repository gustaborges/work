//go:build unix

package ipc

import (
	"os"
	"os/exec"
	"syscall"
)

func configureCancellableProcess(cmd *exec.Cmd) {
	// Deliver terminal interrupts to Work first. A plugin in the foreground
	// group can otherwise exit before Work observes its own interrupt.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// Signal helpers in the same group as well as the entrypoint.
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
}
