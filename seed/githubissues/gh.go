// Package githubissues implements the github-issues@builtin components: a
// backlog provider and an issue-URL Starter. Both call the gh CLI for data and
// authentication and need it only when they run, never at installation.
package githubissues

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// callTimeout keeps every gh call inside the core's provider deadline.
const callTimeout = 25 * time.Second

var (
	errMissingGH = errors.New("the gh CLI is not installed")
	errAuth      = errors.New("gh is not authenticated for github.com")
)

// Runner runs gh with args and stdin and returns its stdout.
type Runner func(ctx context.Context, stdin []byte, args ...string) ([]byte, error)

// GH is the Runner backed by the gh executable on PATH.
func GH(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return nil, errMissingGH
	case err != nil:
		text := errOut.String()
		if strings.Contains(text, "HTTP 401") || strings.Contains(text, "gh auth login") {
			return nil, errAuth
		}
		return nil, errors.New("gh failed: " + strings.TrimSpace(text))
	}
	return out.Bytes(), nil
}
