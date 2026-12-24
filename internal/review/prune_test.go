package review

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/work"
)

// withStatus saves what a Linker last reported for the area's pull request.
func withStatus(t *testing.T, a Area, text string, final bool) Area {
	t.Helper()
	a.State.RecordCheck(work.ReviewLinkKey, "#1", &work.LinkStatus{Text: text, Tone: "neutral", Final: final}, time.Now())
	if err := work.Write(a.SnapshotPath(), a.State); err != nil {
		t.Fatal(err)
	}
	return a
}

func dirs(areas []Area) []string {
	var out []string
	for _, a := range areas {
		out = append(out, a.Dir)
	}
	return out
}

func TestPrune(t *testing.T) {
	b := newBench(t)
	ws, home := b.spec.Workspace, b.spec.Home
	merged := withStatus(t, b.create(t), "merged", true)
	if err := os.WriteFile(merged.Dir+"/note.md", []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	closed := withStatus(t, writeArea(t, ws, "repo_closed", testLink+"2"), "closed", true)
	open := withStatus(t, writeArea(t, ws, "repo_open", testLink+"3"), "open", false)
	unchecked := writeArea(t, ws, "repo_unchecked", testLink+"4")
	busy := withStatus(t, writeArea(t, ws, "repo_busy", testLink+"5"), "merged", true)
	current := withStatus(t, writeArea(t, ws, "repo_current", testLink+"6"), "merged", true)

	unlock, err := Lock(context.Background(), home, ws, busy.Link())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	t.Chdir(current.Dir)

	removed, skipped, err := Prune(context.Background(), home, ws)
	if err != nil {
		t.Fatal(err)
	}
	got, want := dirs(removed), []string{merged.Dir, closed.Dir}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("removed %v, want %v", got, want)
	}
	reasons := map[string]string{}
	for _, s := range skipped {
		reasons[s.Area.Dir] = s.Reason
	}
	if len(reasons) != 2 || reasons[busy.Dir] != SkippedBusy || reasons[current.Dir] != SkippedCurrent {
		t.Errorf("skipped %v", reasons)
	}
	for _, dir := range []string{open.Dir, unchecked.Dir, busy.Dir, current.Dir} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s was touched: %v", dir, err)
		}
	}
}
