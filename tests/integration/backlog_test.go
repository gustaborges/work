package integration

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func installBacklogFixture(t *testing.T, h *f6Harness, marketplace string) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "provider")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "github.com/gustaborges/work/tests/fixtures/backlog/provider").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	manifest := `{"name":"tracker","version":"1.0.0","components":[{"name":"board","role":"backlog-provider","display_name":"Tracker","entrypoint":"provider"}],"conventions":[]}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	h.install(t, marketplace, dir)
	return "tracker@" + marketplace + "/board"
}

func decode(t *testing.T, raw string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return v
}

func viewIDs(t *testing.T, h *f6Harness, dir string) []string {
	t.Helper()
	out, _ := h.run(t, dir, 0, "repository", "backlog", "view", "list", "--json")
	var ids []string
	for _, v := range decode(t, out)["views"].([]any) {
		row := v.(map[string]any)
		if row["hidden"] != true {
			ids = append(ids, row["view"].(string))
		}
	}
	return ids
}

func TestBacklogReadsPageAndStayPure(t *testing.T) {
	h := newF6Harness(t)
	repo := filepath.Join(h.root, "demo")

	before := adminTree(t, h.home().Root())
	h.run(t, repo, 0, "repository", "backlog", "config", "show", "--json")
	if !reflect.DeepEqual(before, adminTree(t, h.home().Root())) {
		t.Fatal("showing settings on a blank home created state")
	}

	a, b := installBacklogFixture(t, h, "alpha"), installBacklogFixture(t, h, "beta")
	if ids := viewIDs(t, h, repo); len(ids) != 6 || ids[0] != a+"/open" || ids[3] != b+"/open" {
		t.Fatalf("views = %v", ids)
	}
	registry := h.home().RegistryFile()
	state, _ := os.ReadFile(registry)

	out, _ := h.run(t, repo, 0, "repository", "backlog", "item", "list", a+"/open", "--limit", "3", "--json")
	page := decode(t, out)
	if items := page["items"].([]any); len(items) != 2 || strings.Contains(out, "\x1b") {
		t.Fatalf("first page = %s", out)
	}
	cursor := page["next_cursor"].(string)
	out, _ = h.run(t, repo, 0, "repository", "backlog", "item", "list", a+"/open", "--limit", "3", "--cursor", cursor, "--json")
	if _, more := decode(t, out)["next_cursor"]; more || !strings.Contains(out, `"5"`) {
		t.Fatalf("second page = %s", out)
	}
	h.run(t, repo, 71, "repository", "backlog", "item", "list", a+"/open", "--cursor", cursor, "--search", "Item")
	h.run(t, repo, 71, "repository", "backlog", "item", "list", b+"/open", "--cursor", cursor)
	h.run(t, repo, 68, "repository", "backlog", "item", "list", a+"/broken-url")
	_, ui := h.run(t, repo, 0, "repository", "backlog", "item", "list", a+"/stuck", "--limit", "1")
	next := ui[strings.LastIndex(ui, " ")+1:]
	h.run(t, repo, 68, "repository", "backlog", "item", "list", a+"/stuck", "--limit", "1", "--cursor", strings.TrimSpace(next))

	if now, _ := os.ReadFile(registry); string(now) != string(state) {
		t.Fatal("reads changed the registry")
	}
	if _, err := os.Stat(h.home().BacklogsFile()); !os.IsNotExist(err) {
		t.Fatalf("reads wrote backlog settings: %v", err)
	}
}

func TestBacklogPersonalizationFollowsClonesAndRegistration(t *testing.T) {
	h := newF6Harness(t)
	repo := filepath.Join(h.root, "demo")
	p := installBacklogFixture(t, h, "alpha")
	settings := filepath.Join(h.root, "view.json")
	if err := os.WriteFile(settings, []byte(`{"tag":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(h.root, "clone")
	if out, err := exec.Command("git", "clone", "-q", repo, clone).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// Identity follows the origin URL, so both clones share one.
	exec.Command("git", "-C", clone, "remote", "remove", "origin").Run()
	for _, dir := range []string{repo, clone} {
		if out, err := exec.Command("git", "-C", dir, "remote", "add", "origin", "https://example.test/demo.git").CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	run := func(want int, args ...string) {
		t.Helper()
		h.run(t, repo, want, append([]string{"repository", "backlog"}, args...)...)
	}
	run(0, "view", "add", p, "custom-mine", "--title", "Mine", "--config", settings)
	run(70, "view", "add", p, "custom-mine", "--title", "Mine", "--config", settings)
	run(0, "view", "override", p+"/open", "--title", "Renamed")
	run(0, "view", "hide", p+"/stuck")
	run(0, "view", "order", p+"/custom-mine", p+"/open")
	run(0, "view", "prefer", p+"/custom-mine")
	if err := os.WriteFile(settings, []byte(`{"unknown":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	run(70, "view", "override", p+"/open", "--config", settings)
	if err := os.WriteFile(settings, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	run(2, "view", "override", p+"/open", "--config", settings)

	if got := viewIDs(t, h, clone); len(got) != 3 || got[0] != p+"/custom-mine" || got[1] != p+"/open" {
		t.Fatalf("clone views = %v", got)
	}
	run(2, "reset")
	run(0, "reset", "--yes")
	if got := viewIDs(t, h, clone); len(got) != 3 || got[2] != p+"/stuck" {
		t.Fatalf("after reset = %v", got)
	}

	run(0, "view", "hide", p+"/stuck")
	h.run(t, repo, 0, "plugin", "disable", "tracker@alpha")
	out, _ := h.run(t, repo, 0, "repository", "backlog", "config", "show", "--json")
	if dormant := decode(t, out)["dormant"].([]any); len(dormant) != 1 {
		t.Fatalf("config show = %s", out)
	}
	run(69, "view", "list")
}

func TestBacklogOrderKeepsDormantProviders(t *testing.T) {
	h := newF6Harness(t)
	repo := filepath.Join(h.root, "demo")
	a, b := installBacklogFixture(t, h, "alpha"), installBacklogFixture(t, h, "beta")
	run := func(args ...string) {
		t.Helper()
		h.run(t, repo, 0, args...)
	}
	run("repository", "backlog", "view", "order", b+"/stuck", b+"/open")
	run("plugin", "disable", "tracker@beta")
	run("repository", "backlog", "view", "order", a+"/stuck")
	run("plugin", "enable", "tracker@beta")
	if ids := viewIDs(t, h, repo); ids[0] != a+"/stuck" || ids[3] != b+"/stuck" {
		t.Fatalf("views = %v", ids)
	}
}
