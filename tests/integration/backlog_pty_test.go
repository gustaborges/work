//go:build unix

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/creack/pty"
)

// An item selected in the browser enters the ordinary start journey with its
// exact URL, and leaving either screen creates nothing.
func TestBacklogBrowseHandsURLToStart(t *testing.T) {
	needSeed(t)
	bin := buildWorkBin(t)
	for _, mode := range []string{"cancel-picker", "start"} {
		t.Run(mode, func(t *testing.T) {
			env, home, _ := ptyEnv(t)
			installBacklogFixture(t, &f6Harness{env: env}, "alpha")
			repo := filepath.Join(home, "demo")
			makeRepo(t, repo)
			cmd := exec.Command(bin, "backlog")
			cmd.Env, cmd.Dir = env, repo
			c := startConsole(t, pty.Winsize{Rows: 24, Cols: 80}, cmd)
			c.expect("Tracker")
			c.expect("Stuck")
			if mode == "cancel-picker" {
				c.send("\x1b")
			} else {
				c.send("\r")
				c.expect("Item 1")
				c.send("\r")
				// A fresh home: the ordinary first-run setup comes first.
				c.expect("Workspace root")
				c.send("\r")
				c.expect("Repository search root")
				c.send(repo + "\r")
				c.expect("https://example.test/issues/1")
				c.send("\x03")
			}
			if code := c.wait(); code != 20 {
				t.Fatal(code, c.screen())
			}
			entries, _ := os.ReadDir(filepath.Join(home, "ws", "in-progress"))
			out, _ := exec.Command("git", "-C", repo, "branch", "--format=%(refname:short)").Output()
			if len(entries) != 0 || strings.TrimSpace(string(out)) != "main" {
				t.Fatalf("something was created: %v %q", entries, out)
			}
		})
	}
}
