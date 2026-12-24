//go:build unix

package ipc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// redirect points this process's standard streams at files for one test.
func redirect(t *testing.T, input string) (output func() string) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.WriteFile(in, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	stdin, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	oldIn, oldOut, oldErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = stdin, out, out
	t.Cleanup(func() {
		os.Stdin, os.Stdout, os.Stderr = oldIn, oldOut, oldErr
		_ = stdin.Close()
		_ = out.Close()
	})
	return func() string {
		data, err := os.ReadFile(out.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
}

func TestStartInteractive(t *testing.T) {
	script := filepath.Join(t.TempDir(), "reviewer")
	body := "read line\necho \"args=$*\"\necho \"dir=$(pwd -P)\"\necho \"stdin=$line\"\necho \"env=$MARK\"\nenv | grep -c '^WORK_' >&2\nexit 3\n"
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "WORK_") {
			t.Setenv(name, "")
			os.Unsetenv(name)
		}
	}
	t.Setenv("MARK", "kept")
	output := redirect(t, "typed\n")

	wait, err := StartInteractive(Target{Runtime: "sh", Path: script}, dir, []string{"--model", "a b"})
	if err != nil {
		t.Fatal(err)
	}
	if err := wait(); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("wait = %v", err)
	}
	want := "args=--model a b\ndir=" + dir + "\nstdin=typed\nenv=kept\n0\n"
	if got := output(); got != want {
		t.Errorf("output:\n%q\nwant\n%q", got, want)
	}
}

func TestStartInteractiveFailsToStart(t *testing.T) {
	if _, err := StartInteractive(Target{Path: filepath.Join(t.TempDir(), "missing")}, t.TempDir(), nil); err == nil {
		t.Fatal("a missing entrypoint started")
	}
}
