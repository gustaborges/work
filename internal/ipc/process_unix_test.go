//go:build unix

package ipc

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"testing"
)

func TestCancellableProcessUsesSeparateProcessGroup(t *testing.T) {
	t.Setenv("ECHO_MODE", "hang")
	ctx, cancel := context.WithCancel(context.Background())
	target := Target{Path: buildEcho(t)}
	cmd := target.command(ctx)
	cmd.WaitDelay = killGrace
	configureCancellableProcess(cmd)
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	cancel()
	waitErr := cmd.Wait()
	if err != nil || pgid != cmd.Process.Pid {
		t.Fatalf("plugin process group = %d, want %d (error: %v)", pgid, cmd.Process.Pid, err)
	}
	if exit, ok := errors.AsType[*exec.ExitError](waitErr); !ok || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("plugin did not terminate on cancellation: %v", waitErr)
	}
}
