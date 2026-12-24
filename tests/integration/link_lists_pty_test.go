//go:build unix

package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"

	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/tests/fixtures/installfx"
	fixtures "github.com/gustaborges/work/tests/fixtures/plugins"
)

// linkLists is two Works, alpha and bravo, with a scriptable Linker installed.
type linkLists struct {
	bin, script, launches string
	env                   []string
	home                  workhome.Home
	dir                   string
}

func newLinkLists(t *testing.T) *linkLists {
	t.Helper()
	needSeed(t)
	bin := buildWorkBin(t)
	env, homeDir, workHome := ptyEnv(t)
	repo := filepath.Join(homeDir, "demo")
	makeRepo(t, repo)
	seedWorks(t, bin, env, repo, filepath.Join(homeDir, "ws"), "alpha", "bravo")
	l := &linkLists{bin: bin, home: workhome.At(workHome), dir: t.TempDir()}
	installfx.InstallAs(t, l.home, "suite", fixtures.Prepare(t, "refresh-suite"), true)
	l.script = filepath.Join(l.dir, "script.json")
	l.launches = filepath.Join(l.dir, "launches.log")
	l.env = envWith(envWith(env, "WORK_FIXTURE_SCRIPT", l.script), "WORK_FIXTURE_LOG", l.launches)
	return l
}

// answer scripts what the first Linker does; the second always finds nothing.
func (l *linkLists) answer(t *testing.T, linker string) {
	t.Helper()
	if err := os.WriteFile(l.script, []byte(`{"linker":`+linker+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

const bothFound = `"branches":{
  "alpha":{"value":"https://example.test/pr/1","label":"#1","status":{"text":"merged","tone":"info","final":true}},
  "bravo":{"value":"https://example.test/pr/2","label":"#2","status":{"text":"open","tone":"success"}}}`

func (l *linkLists) freshness(t *testing.T, value string) {
	t.Helper()
	cfg, err := config.Load(l.home.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	cfg.LinkFreshness = value
	if err := config.Save(l.home.ConfigFile(), cfg); err != nil {
		t.Fatal(err)
	}
}

func (l *linkLists) log() string {
	data, _ := os.ReadFile(l.launches)
	return string(data)
}

func (l *linkLists) open(t *testing.T, command, title string) *console {
	t.Helper()
	c := newConsoleSize(t, pty.Winsize{Rows: 30, Cols: 100}, l.bin, l.env, command)
	c.expectScreen(title)
	c.expectScreen("demo  alpha")
	return c
}

// lineOf is the row and display column at which sub first appears on screen.
func lineOf(t *testing.T, screen, sub string) (int, int) {
	t.Helper()
	for n, line := range strings.Split(screen, "\n") {
		if i := strings.Index(line, sub); i >= 0 {
			return n, ansi.StringWidth(line[:i])
		}
	}
	t.Fatalf("%q is not on screen:\n%s", sub, screen)
	return 0, 0
}

func TestListShowsBeforeTheLinkerAnswersAndUpdatesInPlace(t *testing.T) {
	l := newLinkLists(t)
	gate := filepath.Join(l.dir, "gate")
	l.answer(t, `{"wait_for":"`+gate+`",`+bothFound+`}`)

	c := l.open(t, "resume", "Resume a Work")
	c.expectScreen("…")
	before := c.screen()
	alphaRow, _ := lineOf(t, before, "demo  alpha")
	pendingRow, column := lineOf(t, before, "…")
	if strings.Contains(before, "#1") || pendingRow != alphaRow-3 {
		t.Fatalf("first frame:\n%s", before)
	}

	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.expectScreen("#1   merged")
	c.expectScreen("#2   open")
	after := c.screen()
	row, got := lineOf(t, after, "#1   merged")
	if row != alphaRow || got != column {
		t.Errorf("alpha moved from row %d to %d, column %d to %d:\n%s", alphaRow, row, column, got, after)
	}
	c.send("q")
	if code := c.wait(); code != 20 {
		t.Fatalf("exit %d\n%s", code, c.screen())
	}

	// Within the freshness window nothing is started again, and the saved
	// values are there from the first frame.
	launches := l.log()
	c = l.open(t, "resume", "Resume a Work")
	c.expectScreen("#2   open")
	settle()
	c.send("q")
	c.wait()
	if l.log() != launches {
		t.Errorf("a fresh list started a Linker again:\n%s", l.log())
	}

	// Once stale, only the link that is not final is checked.
	l.freshness(t, "0s")
	if err := os.Remove(l.launches); err != nil {
		t.Fatal(err)
	}
	c = l.open(t, "archive", "Archive Works")
	c.expectScreen("#1   merged")
	if _, got := lineOf(t, c.screen(), "#1   merged"); got != column {
		t.Errorf("archive column %d, resume column %d:\n%s", got, column, c.screen())
	}
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(l.log(), `"role":"linker"`) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if log := l.log(); !strings.Contains(log, `"branch":"bravo"`) || strings.Contains(log, `"branch":"alpha"`) {
		t.Errorf("rechecked:\n%s", log)
	}

	c.send("/")
	for _, r := range "merged" {
		c.send(string(r))
	}
	c.expectScreen("1 match")
	if screen := c.screen(); strings.Contains(screen, "demo  bravo") || !strings.Contains(screen, "demo  alpha") {
		t.Errorf("filter by status:\n%s", screen)
	}
	c.send("\x03")
	c.wait()
}

func TestClosingTheListCancelsItsRefresh(t *testing.T) {
	l := newLinkLists(t)
	ready := filepath.Join(l.dir, "ready")
	l.answer(t, `{"mode":"hang","ready":"`+ready+`"}`)

	c := l.open(t, "resume", "Resume a Work")
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the Linker never started")
		}
		time.Sleep(20 * time.Millisecond)
	}
	start := time.Now()
	c.send("q")
	if code := c.wait(); code != 20 {
		t.Fatalf("exit %d\n%s", code, c.screen())
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("closing took %v", took)
	}
	for _, unwanted := range []string{"warning", "debug", "refresh"} {
		if strings.Contains(c.screen(), unwanted) {
			t.Errorf("background work printed %q:\n%s", unwanted, c.screen())
		}
	}
}

func TestBackgroundFailuresLeaveTheListAlone(t *testing.T) {
	l := newLinkLists(t)
	l.answer(t, `{"mode":"exit1"}`)
	c := l.open(t, "resume", "Resume a Work")
	// The placeholder goes away once the run has failed.
	deadline := time.Now().Add(10 * time.Second)
	for (!strings.Contains(l.log(), `"role":"linker"`) || strings.Contains(c.screen(), "…")) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	settle()
	screen := c.screen()
	if strings.Contains(screen, "…") || strings.Contains(screen, "warning") || !strings.Contains(screen, "demo  bravo") {
		t.Errorf("after a failed check:\n%s", screen)
	}
	c.send("\r")
	if code := c.wait(); code != 0 {
		t.Fatalf("exit %d\n%s", code, c.screen())
	}
}

// listBudget is SC-001: with 20 Works a list opens at most this much later than
// one without a link column, whatever the Linkers are doing.
const listBudget = 100 * time.Millisecond

func TestListOfTwentyWorksOpensWithoutWaiting(t *testing.T) {
	if testing.Short() {
		t.Skip("creates 20 Works; skipped under -short")
	}
	l := newLinkLists(t)
	l.answer(t, `{"mode":"hang"}`)
	repo := filepath.Join(filepath.Dir(l.home.Root()), "home", "demo")
	for i := range 18 {
		cmd := exec.Command(l.bin, "start", repo, "--base", "main", "--slug", fmt.Sprintf("extra%02d", i), "--prefix", "{slug}", "--yes")
		cmd.Env = l.env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("seed: %v\n%s", err, out)
		}
	}

	// The fastest of a few openings, so a busy machine does not decide.
	opening := func(listLinks []string) time.Duration {
		cfg, err := config.Load(l.home.ConfigFile())
		if err != nil {
			t.Fatal(err)
		}
		cfg.ListLinks = &listLinks
		if err := config.Save(l.home.ConfigFile(), cfg); err != nil {
			t.Fatal(err)
		}
		best := time.Hour
		for range 5 {
			start := time.Now()
			c := newConsoleSize(t, pty.Winsize{Rows: 30, Cols: 100}, l.bin, l.env, "resume")
			for !strings.Contains(c.snapshot(), "demo  extra17") {
				if time.Since(start) > 10*time.Second {
					t.Fatalf("no list:\n%s", c.screen())
				}
				time.Sleep(time.Millisecond)
			}
			best = min(best, time.Since(start))
			c.send("q")
			c.wait()
		}
		return best
	}
	without := opening([]string{})
	with := opening([]string{"scm.pull_request"})
	t.Logf("20 Works: %s without the column, %s with it", without.Round(time.Millisecond), with.Round(time.Millisecond))
	if with-without > listBudget {
		t.Errorf("the column delays the list by %s, over the %s budget", with-without, listBudget)
	}
}
