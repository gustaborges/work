package ipc

import (
	"fmt"
	"os"
	"os/exec"
)

// StartInteractive starts t in dir as "<t> args...", with this process's own
// stdin, stdout and stderr and its environment, unchanged. No JSON is sent or
// read.
//
// The process stays in the foreground process group and is never cancelled, so
// Ctrl+C reaches it and is its to handle. The returned function waits for it
// and must be called exactly once; its error is non-nil when the process ended
// with a non-zero status or by a signal.
func StartInteractive(t Target, dir string, args []string) (wait func() error, err error) {
	name, argv := t.Path, args
	if t.Runtime != "" {
		name, argv = t.Runtime, append([]string{t.Path}, args...)
	}
	cmd := exec.Command(name, argv...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Left nil, Env would get PWD rewritten for Dir.
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ipc: running %s: %w", t, err)
	}
	return func() error {
		if err := cmd.Wait(); err != nil {
			return fmt.Errorf("ipc: %s: %w", t, err)
		}
		return nil
	}, nil
}
