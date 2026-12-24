package browser

import (
	"errors"
	"slices"
	"testing"
)

func TestOpen(t *testing.T) {
	const address = "https://github.com/o/r/pull/1"
	for _, c := range []struct {
		name, address, goos, display string
		want                         []string
		err                          error
	}{
		{name: "linux", address: address, goos: "linux", display: ":0", want: []string{"xdg-open", address}},
		{name: "macos", address: address, goos: "darwin", want: []string{"open", address}},
		{name: "windows", address: address, goos: "windows", want: []string{"rundll32", "url.dll,FileProtocolHandler", address}},
		{name: "headless", address: address, goos: "linux", err: ErrNoDisplay},
		{name: "free text", address: "dasdas", goos: "darwin", err: ErrNotWebAddress},
		{name: "other scheme", address: "file:///etc/passwd", goos: "darwin", err: ErrNotWebAddress},
		{name: "no host", address: "https:///x", goos: "darwin", err: ErrNotWebAddress},
		{name: "option", address: "--help", goos: "darwin", err: ErrNotWebAddress},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			err := open(c.address, c.goos, func(key string) string {
				if key == "DISPLAY" {
					return c.display
				}
				return ""
			}, func(argv []string) error { got = argv; return nil })
			if !errors.Is(err, c.err) || !slices.Equal(got, c.want) {
				t.Fatalf("open = %q, %v", got, err)
			}
		})
	}
}
