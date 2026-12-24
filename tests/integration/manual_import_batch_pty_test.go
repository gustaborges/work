//go:build unix

// Interactive (pty) coverage for importing several Importers in one run.
package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/creack/pty"
)

// startBatchImport selects both eligible importers of the manual suite, which
// run in qualified-name order: "importer", then "second".
func startBatchImport(t *testing.T, h *f6Harness) *console {
	t.Helper()
	h.run(t, h.dir, 0, "link", "manual-suite@manual/linker", "saved reference")
	cmd := exec.Command(h.bin, "import")
	cmd.Env = h.env
	cmd.Dir = h.dir
	c := startConsole(t, pty.Winsize{Rows: 24, Cols: 100}, cmd)
	c.expect("Second importer")
	c.send(" \x1b[B ")
	c.expect("Enter review 2")
	c.send("\r")
	c.expect("Run 2 importers?")
	c.send("\x1b[B\r")
	return c
}

func TestManualImportBatch(t *testing.T) {
	t.Run("all succeed", func(t *testing.T) {
		h := newF6Harness(t)
		c := startBatchImport(t, h)
		if code := c.wait(); code != 0 {
			t.Fatal(code, c.screen())
		}
		for _, want := range []string{"manual-suite@manual/importer 4", "manual-suite@manual/second 2"} {
			if !strings.Contains(c.screen(), want) {
				t.Fatalf("missing %q:\n%s", want, c.screen())
			}
		}
	})

	t.Run("a failure does not stop the rest", func(t *testing.T) {
		h := newF6Harness(t)
		if err := os.MkdirAll(filepath.Join(h.dir, "notes"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.dir, "notes", "context.md"), []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		c := startBatchImport(t, h)
		if code := c.wait(); code != 47 {
			t.Fatal(code, c.screen())
		}
		for _, want := range []string{"manual-suite@manual/importer: failed:", "manual-suite@manual/second 2", "1 of 2 imports completed; 1 failed"} {
			if !strings.Contains(c.screen(), want) {
				t.Fatalf("missing %q:\n%s", want, c.screen())
			}
		}
		if b, err := os.ReadFile(filepath.Join(h.dir, "notes", "context.md")); err != nil || string(b) != "mine" {
			t.Fatal("existing file changed", err)
		}
	})

	t.Run("interrupt cancels the remaining importers", func(t *testing.T) {
		h := newF6Harness(t)
		fifo := filepath.Join(h.root, "ready")
		if err := syscall.Mkfifo(fifo, 0o600); err != nil {
			t.Fatal(err)
		}
		h.env = append(h.env, "WORK_FIXTURE_MODE=importer-hang", "WORK_FIXTURE_READY="+fifo)
		c := startBatchImport(t, h)
		if _, err := os.ReadFile(fifo); err != nil {
			t.Fatal(err)
		}
		c.send("\x03")
		if code := c.wait(); code != 20 {
			t.Fatal(code, c.screen())
		}
		assertOneCancelNotice(t, c.screen())
		if !strings.Contains(c.screen(), "import cancelled; 0 of 2 completed and kept") || strings.Contains(c.screen(), "running manual-suite@manual/second") {
			t.Fatal(c.screen())
		}
		for _, path := range []string{"notes", "second"} {
			if _, err := os.Stat(filepath.Join(h.dir, path)); !os.IsNotExist(err) {
				t.Fatal("partial output remains", path, err)
			}
		}
	})
}
