// Package browser hands a web address to the operating system's browser.
package browser

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"time"
)

var (
	// ErrNotWebAddress reports a value that is not an http or https URL with a host.
	ErrNotWebAddress = errors.New("not a web address")
	// ErrNoDisplay reports a Linux or BSD session with nowhere to open a browser.
	ErrNoDisplay = errors.New("no display to open a browser on")
)

// startupWait is how long an opener has to fail. Some stay alive as long as the
// browser they started, so a longer run counts as success.
const startupWait = 2 * time.Second

// Open shows address in the user's browser. Addresses come from plugins and
// users, so anything but http and https is refused. No shell is involved and
// the opener gets no terminal, which leaves a running UI intact. It returns
// ErrNotWebAddress, ErrNoDisplay, or the opener's start or early exit error.
// It may block for up to two seconds.
func Open(address string) error {
	return open(address, runtime.GOOS, os.Getenv, run)
}

func open(address, goos string, getenv func(string) string, run func([]string) error) error {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ErrNotWebAddress
	}
	switch goos {
	case "windows":
		return run([]string{"rundll32", "url.dll,FileProtocolHandler", address})
	case "darwin":
		return run([]string{"open", address})
	}
	// Without a display xdg-open falls back to a terminal browser.
	if getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == "" {
		return ErrNoDisplay
	}
	return run([]string{"xdg-open", address})
}

func run(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(startupWait):
		return nil
	}
}
