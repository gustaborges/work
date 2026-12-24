package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/work"
)

var (
	echoOnce sync.Once
	echoBin  string
	echoErr  error
)

// buildEcho compiles the testdata helper once for the whole package. The output
// lives in an OS temp dir (not t.TempDir, which would be removed after the
// first test).
func buildEcho(t *testing.T) string {
	t.Helper()
	echoOnce.Do(func() {
		dir, err := os.MkdirTemp("", "ipc-echo-")
		if err != nil {
			echoErr = err
			return
		}
		bin := filepath.Join(dir, "echo")
		if runtime.GOOS == "windows" {
			bin += ".exe"
		}
		out, buildErr := exec.Command("go", "build", "-o", bin, "./testdata/echo").CombinedOutput()
		if buildErr != nil {
			echoErr = buildErr
			t.Logf("building echo helper: %s", out)
			return
		}
		echoBin = bin
	})
	if echoErr != nil {
		t.Fatalf("building echo helper: %v", echoErr)
	}
	return echoBin
}

func TestRunPassthrough(t *testing.T) {
	echo := buildEcho(t)
	res, err := Run(Target{Path: echo}, []byte(`{"arg":"x"}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.ExitCode != 0 || string(res.Stdout) != `{"arg":"x"}` {
		t.Errorf("res = %+v", res)
	}
}

func TestRunNonZeroExit(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "fail")
	res, err := Run(Target{Path: echo}, nil)
	if err == nil {
		t.Fatal("Run: want error on non-zero exit")
	}
	if res.ExitCode != 3 || !res.Exited {
		t.Errorf("ExitCode = %d, Exited = %v, want 3, true", res.ExitCode, res.Exited)
	}
	if res.Stderr == "" {
		t.Errorf("Stderr empty, want captured diagnostics")
	}
}

func TestRunMissingEntrypoint(t *testing.T) {
	_, err := Run(Target{Path: filepath.Join(t.TempDir(), "nope")}, nil)
	if err == nil {
		t.Fatal("Run(missing): want error")
	}
}

func TestInvokeStarterIgnoresUnknownKeys(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "stdout")
	t.Setenv("ECHO_STDOUT", `{"repository":{"path":"/abs/repo"},"id":"x","status":"in-progress","branch":"evil"}`)

	resp, err := InvokeStarter(Target{Path: echo}, StarterInput{Arg: "/abs/repo"})
	if err != nil {
		t.Fatalf("InvokeStarter: %v", err)
	}
	if resp.Repository.Path != "/abs/repo" {
		t.Errorf("Repository.Path = %q", resp.Repository.Path)
	}
	// The typed struct has no id/status/branch fields, so a malicious Starter
	// cannot smuggle governed work.* values through this boundary.
}

func TestInvokeStarterParsesBaseAndModes(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "stdout")
	t.Setenv("ECHO_STDOUT", `{"repository":{"path":"/r"},"base_branch":"main","start_modes":["new"]}`)
	resp, err := InvokeStarter(Target{Path: echo}, StarterInput{Arg: "/r"})
	if err != nil {
		t.Fatalf("InvokeStarter: %v", err)
	}
	if resp.BaseBranch != "main" || len(resp.StartModes) != 1 || resp.StartModes[0] != "new" {
		t.Errorf("resp = %+v", resp)
	}
}

func TestInvokeStarterRejectsGarbage(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "garbage")
	if _, err := InvokeStarter(Target{Path: echo}, StarterInput{Arg: "x"}); err == nil {
		t.Fatal("InvokeStarter(garbage stdout): want error")
	}
}

func TestInvokeStarterRejectsNonZero(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "fail")
	if _, err := InvokeStarter(Target{Path: echo}, StarterInput{Arg: "x"}); err == nil {
		t.Fatal("InvokeStarter(exit 3): want error")
	}
}

func TestInvokeLocatorHappy(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "stdout")
	t.Setenv("ECHO_STDOUT", `{"matches":[{"repo_path":"/a"},{"repo_path":"/b"}]}`)
	resp, err := InvokeLocator(Target{Path: echo}, LocatorInput{})
	if err != nil {
		t.Fatalf("InvokeLocator: %v", err)
	}
	if len(resp.Matches) != 2 || resp.Matches[0].RepoPath != "/a" {
		t.Errorf("Matches = %+v", resp.Matches)
	}
}

func TestRunWithRuntimeIgnoresShebangAndExecBit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX sh")
	}
	script := filepath.Join(t.TempDir(), "s.sh")
	if err := os.WriteFile(script, []byte("cat\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Run(Target{Runtime: "sh", Path: script}, []byte(`{"a":1}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if string(res.Stdout) != `{"a":1}` {
		t.Errorf("stdout = %q", res.Stdout)
	}
	if _, err := Run(Target{Path: script}, nil); err == nil {
		t.Error("a non-executable script ran without a runtime")
	}
}

func TestRunContextCancellationKillsTheChild(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "hang")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)

	start := time.Now()
	res, err := RunContext(ctx, Target{Path: echo}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("ExitCode = %d, want -1", res.ExitCode)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("cancellation did not stop the child promptly")
	}
}

func TestRunCapsStderrToItsTail(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "noisy")
	res, err := Run(Target{Path: echo}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Stderr) != 4<<10 || !strings.HasSuffix(res.Stderr, "END") {
		t.Errorf("stderr len = %d, want the last 4096 bytes ending in END", len(res.Stderr))
	}
}

// discoveryItem and describeItem are the two shapes a Linker is asked about.
var (
	discoveryItem = LinkerItem{ID: "1", Inputs: map[string]any{"worktree_path": "/w"}}
	describeItem  = LinkerItem{ID: "2", Value: "https://x/2"}
)

func TestInvokeLinker(t *testing.T) {
	echo := buildEcho(t)
	tests := []struct {
		name    string
		stdout  string
		results map[string]LinkerResult
		invalid []string // item ids rejected on their own
		runFail bool
	}{
		{name: "find with description", stdout: `{"items":[{"id":"1","value":"https://x/1","label":"#1","status":{"text":"open","tone":"success"},"extra":1}]}`,
			results: map[string]LinkerResult{"1": {ID: "1", Value: "https://x/1", Label: "#1", Status: &work.LinkStatus{Text: "open", Tone: "success"}}}},
		{name: "description without value", stdout: `{"items":[{"id":"2","label":"#2","status":{"text":"merged","tone":"info","final":true}}]}`,
			results: map[string]LinkerResult{"2": {ID: "2", Label: "#2", Status: &work.LinkStatus{Text: "merged", Tone: "info", Final: true}}}},
		{name: "same value described", stdout: `{"items":[{"id":"2","value":"https://x/2"}]}`,
			results: map[string]LinkerResult{"2": {ID: "2", Value: "https://x/2"}}},
		{name: "discovery without a value finds nothing", stdout: `{"items":[{"id":"1","label":"#1"}]}`,
			results: map[string]LinkerResult{"1": {ID: "1"}}},
		{name: "item error", stdout: `{"items":[{"id":"1","error":"HTTP 401"}]}`,
			results: map[string]LinkerResult{"1": {ID: "1", Error: "HTTP 401"}}},
		{name: "empty object", stdout: `{}`},
		{name: "empty stdout"},
		{name: "empty items", stdout: `{"items":[]}`},
		{name: "old single value form", stdout: `{"value":"https://x/1"}`, runFail: true},
		{name: "replacement not allowed", stdout: `{"items":[{"id":"2","value":"https://x/3"}]}`, invalid: []string{"2"}},
		{name: "one bad item keeps the other", stdout: `{"items":[{"id":"1","value":""},{"id":"2","label":"#2"}]}`,
			results: map[string]LinkerResult{"2": {ID: "2", Label: "#2"}}, invalid: []string{"1"}},
		{name: "non-string value", stdout: `{"items":[{"id":"1","value":42}]}`, invalid: []string{"1"}},
		{name: "control character in value", stdout: `{"items":[{"id":"1","value":"https://x/\u001b[2J"}]}`, invalid: []string{"1"}},
		{name: "empty label", stdout: `{"items":[{"id":"2","label":""}]}`, invalid: []string{"2"}},
		{name: "control character in label", stdout: `{"items":[{"id":"2","label":"a\nb"}]}`, invalid: []string{"2"}},
		{name: "unknown tone", stdout: `{"items":[{"id":"2","status":{"text":"open","tone":"pink"}}]}`, invalid: []string{"2"}},
		{name: "empty error", stdout: `{"items":[{"id":"1","error":""}]}`, invalid: []string{"1"}},
		{name: "error with a value", stdout: `{"items":[{"id":"1","error":"x","value":"v"}]}`, invalid: []string{"1"}},
		{name: "unknown id", stdout: `{"items":[{"id":"9"}]}`, runFail: true},
		{name: "repeated id", stdout: `{"items":[{"id":"1"},{"id":"1"}]}`, runFail: true},
		{name: "missing id", stdout: `{"items":[{"value":"v"}]}`, runFail: true},
		{name: "items not an array", stdout: `{"items":{}}`, runFail: true},
		{name: "items null", stdout: `{"items":null}`, runFail: true},
		{name: "array", stdout: `[1]`, runFail: true},
		{name: "garbage", stdout: `nope`, runFail: true},
		{name: "two documents", stdout: `{} {}`, runFail: true},
	}
	for _, tc := range tests {
		t.Setenv("ECHO_MODE", "stdout")
		t.Setenv("ECHO_STDOUT", tc.stdout)
		got, _, err := InvokeLinker(context.Background(), Target{Path: echo}, LinkerInput{Items: []LinkerItem{discoveryItem, describeItem}})
		if tc.runFail {
			if !errors.Is(err, ErrInvalidResponse) {
				t.Errorf("%s: err = %v, want ErrInvalidResponse", tc.name, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if want := tc.results; len(got.Results) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got.Results, want)) {
			t.Errorf("%s: results = %+v, want %+v", tc.name, got.Results, want)
		}
		var invalid []string
		for id, why := range got.Invalid {
			invalid = append(invalid, id)
			if !errors.Is(why, ErrInvalidResponse) {
				t.Errorf("%s: item %s: %v does not wrap ErrInvalidResponse", tc.name, id, why)
			}
		}
		slices.Sort(invalid)
		if !slices.Equal(invalid, tc.invalid) {
			t.Errorf("%s: invalid = %v, want %v", tc.name, invalid, tc.invalid)
		}
	}
}

func TestInvokeLinkerDeliversTheItems(t *testing.T) {
	echo := buildEcho(t)
	// passthrough echoes stdin, which is a valid response: both items come back
	// with their own ids and no rejected value.
	t.Setenv("ECHO_MODE", "passthrough")
	got, res, err := InvokeLinker(context.Background(), Target{Path: echo}, LinkerInput{Items: []LinkerItem{discoveryItem, {ID: "2", Value: "https://x/2", MayReplace: true}}})
	if err != nil || len(got.Invalid) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	want := `{"items":[{"id":"1","inputs":{"worktree_path":"/w"}},{"id":"2","value":"https://x/2","may_replace":true,"inputs":{}}]}`
	if string(res.Stdout) != want {
		t.Errorf("delivered = %s, want %s", res.Stdout, want)
	}
}

func TestInvokeImporter(t *testing.T) {
	echo := buildEcho(t)
	for stdout, ok := range map[string]bool{``: true, `{}`: true, `{"anything":[1]}`: true, `[]`: false, `text`: false, `{}{}`: false} {
		t.Setenv("ECHO_MODE", "stdout")
		t.Setenv("ECHO_STDOUT", stdout)
		_, err := InvokeImporter(context.Background(), Target{Path: echo}, ImporterInput{OutputDir: "/o"})
		if ok && err != nil {
			t.Errorf("stdout %q: %v", stdout, err)
		}
		if !ok && !errors.Is(err, ErrInvalidResponse) {
			t.Errorf("stdout %q: err = %v, want ErrInvalidResponse", stdout, err)
		}
	}

	t.Setenv("ECHO_MODE", "fail")
	res, err := InvokeImporter(context.Background(), Target{Path: echo}, ImporterInput{OutputDir: "/o"})
	if err == nil || res.ExitCode != 3 || errors.Is(err, ErrInvalidResponse) {
		t.Errorf("non-zero exit: res=%+v err=%v", res, err)
	}
}

func TestRunMissingEntrypointDidNotExit(t *testing.T) {
	res, err := Run(Target{Path: filepath.Join(t.TempDir(), "absent")}, nil)
	if err == nil {
		t.Fatal("Run: want error for a missing entrypoint")
	}
	if res.Exited || res.ExitCode != -1 {
		t.Errorf("Exited = %v, ExitCode = %d, want a start failure (false, -1)", res.Exited, res.ExitCode)
	}
}

func TestStdoutResponseBoundaries(t *testing.T) {
	echo := buildEcho(t)
	for _, size := range []int{StdoutLimitBytes - 1, StdoutLimitBytes, StdoutLimitBytes + 1, 16 * StdoutLimitBytes} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Setenv("ECHO_MODE", "sized")
			t.Setenv("ECHO_BYTES", fmt.Sprint(size-len(`{"items":[{"id":"1","value":"ok"}]}`)))
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			got, res, err := InvokeLinker(ctx, Target{Path: echo}, LinkerInput{Items: []LinkerItem{discoveryItem}})
			if len(res.Stdout) != min(size, StdoutLimitBytes) {
				t.Fatalf("captured %d bytes", len(res.Stdout))
			}
			if size > StdoutLimitBytes {
				if !errors.Is(err, ErrInvalidResponse) || len(got.Results) != 0 {
					t.Fatalf("overflow: results=%v err=%v", got.Results, err)
				}
			} else if err != nil || got.Results["1"].Value != "ok" {
				t.Fatalf("results=%v err=%v", got.Results, err)
			}
		})
	}
}

func TestStdoutOverflowAcrossRoles(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "sized")
	t.Setenv("ECHO_BYTES", fmt.Sprint(StdoutLimitBytes))
	target := Target{Path: echo}
	if _, err := InvokeStarter(target, StarterInput{}); !errors.Is(err, ErrInvalidResponse) {
		t.Errorf("starter: %v", err)
	}
	if _, err := InvokeLocator(target, LocatorInput{}); !errors.Is(err, ErrInvalidResponse) {
		t.Errorf("locator: %v", err)
	}
	if _, err := InvokeImporter(context.Background(), target, ImporterInput{}); !errors.Is(err, ErrInvalidResponse) {
		t.Errorf("importer: %v", err)
	}
	t.Setenv("ECHO_MODE", "sized-fail")
	res, err := Run(target, nil)
	if err == nil || errors.Is(err, ErrInvalidResponse) || !res.Exited || res.ExitCode != 3 {
		t.Fatalf("nonzero overflow: res=%+v err=%v", res.ExitCode, err)
	}
}

func TestContinuousStdoutCanBeCancelled(t *testing.T) {
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "continuous")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(200*time.Millisecond, cancel)
	res, err := RunContext(ctx, Target{Path: echo}, nil)
	if !errors.Is(err, context.Canceled) || len(res.Stdout) != StdoutLimitBytes {
		t.Fatalf("captured=%d err=%v", len(res.Stdout), err)
	}
}

func TestInheritedPipesStillValidateSuccessfulOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("descendant holds the fixture executable open during cleanup")
	}
	echo := buildEcho(t)
	t.Setenv("ECHO_MODE", "inherited")
	const ok = `{"items":[{"id":"1","value":"ok"}]}`
	for _, output := range []string{ok, `{"items":`} {
		t.Setenv("ECHO_STDOUT", output)
		got, res, err := InvokeLinker(context.Background(), Target{Path: echo}, LinkerInput{Items: []LinkerItem{discoveryItem}})
		if res.ExitCode != 0 || string(res.Stdout) != output {
			t.Fatalf("result: %+v", res)
		}
		if output == ok {
			if err != nil || got.Results["1"].Value != "ok" {
				t.Fatalf("results=%v err=%v", got.Results, err)
			}
		} else if !errors.Is(err, ErrInvalidResponse) {
			t.Fatalf("invalid output: %v", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(200*time.Millisecond, cancel)
	if _, err := RunContext(ctx, Target{Path: echo}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("inherited pipes cancellation: %v", err)
	}
}

func TestResponseBufferDrainsLargeAndSubsequentWrites(t *testing.T) {
	var b responseBuffer
	data := []byte(strings.Repeat("x", 2*StdoutLimitBytes))
	for range 3 {
		n, err := b.Write(data)
		if err != nil || n != len(data) {
			t.Fatalf("write=%d err=%v", n, err)
		}
	}
	if !b.overflow || len(b.buf) != StdoutLimitBytes || string(b.buf) != strings.Repeat("x", StdoutLimitBytes) {
		t.Fatal("capture did not keep the bounded prefix")
	}
}

func TestStarterModesRawTransport(t *testing.T) {
	for _, raw := range []string{`null`, `{}`, `[]`, `42`, `{"new":{"links":null}}`} {
		var response StarterResponse
		if err := json.Unmarshal([]byte(`{"repository":{"path":"/repo"},"modes":`+raw+`}`), &response); err != nil {
			t.Fatal(err)
		}
		if string(response.Modes) != raw || response.Repository.Path != "/repo" {
			t.Fatal(response)
		}
		encoded, err := json.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		var round StarterResponse
		if err = json.Unmarshal(encoded, &round); err != nil || string(round.Modes) != raw {
			t.Fatal(string(encoded), err)
		}
	}
}
