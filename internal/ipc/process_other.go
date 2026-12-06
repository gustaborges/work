//go:build !unix

package ipc

import "os/exec"

// Keep CommandContext's default process cancellation on other platforms.
func configureCancellableProcess(*exec.Cmd) {}
