package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/internal/worklist"
)

// archiveChoice is what the user accepted in the archive picker.
type archiveChoice struct {
	rows []worklist.WorkRow
	// dirty lists the chosen Works that were dirty when reviewed; approved says,
	// in the same order, which of them may be archived anyway.
	dirty    []worklist.WorkRow
	approved []bool
}

// chooseArchive opens the archive picker over the active Works. A non-empty
// targets skips the list and reviews exactly those Works, without rechecking any
// link. active is the whole inventory, used to tell apart Works that share a
// repository and branch.
func chooseArchive(ctx context.Context, pio present.IO, home workhome.Home, cfg *config.Config, active, targets []worklist.WorkRow, forceDirty bool) (archiveChoice, error) {
	candidates := targets
	if len(targets) == 0 {
		candidates = active
	}
	isDirty := map[string]bool{}
	for _, r := range dirtyArchiveRows(candidates) {
		isDirty[r.ID] = true
	}
	// Dirty Works lead because they need a decision; recency orders each group.
	candidates = slices.Clone(candidates)
	if len(targets) == 0 {
		slices.SortStableFunc(candidates, func(a, b worklist.WorkRow) int {
			switch {
			case isDirty[a.ID] == isDirty[b.ID]:
				return 0
			case isDirty[a.ID]:
				return -1
			}
			return 1
		})
	}

	titles := map[string]int{}
	for _, r := range active {
		titles[archiveTitle(r)]++
	}
	links := &listLinks{}
	if len(targets) == 0 {
		worklist.AttachLinks(candidates, cfg.ListedLinks())
		links = startListLinks(ctx, pio.UI, home, cfg, cfg.ListedLinks(), candidates)
		defer links.stop()
	}

	byID := map[string]worklist.WorkRow{}
	items := make([]present.PickerItem, len(candidates))
	var direct []string
	for i, r := range candidates {
		byID[r.ID] = r
		path := pluginadmin.SafeText(r.WorktreePath)
		branch, repo := pluginadmin.SafeText(r.Branch), pluginadmin.SafeText(r.RepoName)
		item := present.PickerItem{
			ID: r.ID, Title: pluginadmin.SafeText(r.DisplayName), Meta: r.RelativeTime + " • " + branch,
			Search: r.ID + " " + path, Column: links.column(r.ID),
		}
		status := "Clean worktree"
		if isDirty[r.ID] {
			item.Status, status = "! Uncommitted changes", "Uncommitted changes"
		}
		item.Details = present.PickerPage{Title: branch, Scope: repo, Blocks: []present.PickerBlock{
			{Properties: []present.CatalogProperty{{Label: "Status", Value: status}, {Label: "Last opened", Value: r.RelativeTime}, {Label: "Work ID", Value: r.ID}}},
			{Text: "Worktree\n" + path},
		}}
		items[i] = item
		if len(targets) > 0 {
			direct = append(direct, r.ID)
		}
	}

	var choice archiveChoice
	review := func(ids []string) (present.PickerReview, error) {
		choice = archiveChoice{}
		list := make([]string, len(ids))
		for i, id := range ids {
			r := byID[id]
			choice.rows = append(choice.rows, r)
			list[i] = "· " + archiveTitle(r)
			if titles[archiveTitle(r)] > 1 {
				list[i] += "\n  " + pluginadmin.SafeText(r.WorktreePath)
			}
		}
		// Read again: the worktrees may have changed since the picker opened.
		// Link checks keep running, because the user may still back out to the
		// list; the deferred stop ends them before anything is archived.
		choice.dirty = dirtyArchiveRows(choice.rows)

		question := fmt.Sprintf("Archive %d Works?", len(ids))
		if len(ids) == 1 {
			question = "Archive 1 Work?"
		}
		out := present.PickerReview{PickerPrompt: present.PickerPrompt{
			Page: present.PickerPage{Title: question, Blocks: []present.PickerBlock{
				{Text: "Archiving removes the selected worktrees and keeps their saved Work context. Branches are kept."},
			}},
			Accept: "Archive", Reject: "Keep working", Danger: true,
		}}
		if n := len(choice.dirty); n > 0 {
			warning := fmt.Sprintf("%d Works have uncommitted changes", n)
			if n == 1 {
				warning = "1 Work has uncommitted changes"
			}
			if forceDirty {
				warning += " that will be lost."
			} else {
				warning += ". Review each before archiving."
				out.Accept, out.Danger = "Review dirty worktrees", false
				for _, r := range choice.dirty {
					out.FollowUps = append(out.FollowUps, present.PickerFollowUp{ID: r.ID, PickerPrompt: present.PickerPrompt{
						Page: present.PickerPage{Title: "Archive this worktree anyway?", Scope: archiveTitle(r), Blocks: []present.PickerBlock{
							{Text: "Uncommitted or untracked changes will be lost.", Tone: present.PickerWarning},
							{Text: "Worktree\n" + pluginadmin.SafeText(r.WorktreePath)},
						}},
						Accept: "Archive anyway", Reject: "Keep active", Danger: true,
					}})
				}
			}
			out.Page.Blocks = append(out.Page.Blocks, present.PickerBlock{Text: warning, Tone: present.PickerWarning})
		}
		out.Page.Blocks = append(out.Page.Blocks, present.PickerBlock{Text: strings.Join(list, "\n")})
		return out, nil
	}

	result, err := present.Picker(ctx, pio, present.PickerSpec{
		Title: "Archive Works", Noun: "active", NounOne: "active", ExitLabel: "cancel",
		Items: items, Direct: direct, Review: review, Updates: links.updates,
		Open: openLink,
	})
	if err != nil {
		return archiveChoice{}, err
	}
	choice.approved = make([]bool, len(choice.dirty))
	for i, r := range choice.dirty {
		choice.approved[i] = !forceDirty && !slices.Contains(result.Declined, r.ID)
	}
	return choice, nil
}

func archiveTitle(r worklist.WorkRow) string {
	return pluginadmin.SafeText(r.RepoName) + "  " + pluginadmin.SafeText(r.Branch)
}

// dirtyCheckLimit bounds the concurrent `git status` processes.
const dirtyCheckLimit = 8

// dirtyArchiveRows returns, in order, the rows whose worktree has uncommitted
// or untracked changes. A worktree that cannot be inspected counts as clean;
// archiving checks it again under the Work lock. The scan covers Works the user
// may never select, so it must not write to their repositories.
func dirtyArchiveRows(rows []worklist.WorkRow) []worklist.WorkRow {
	flags := make([]bool, len(rows))
	slots := make(chan struct{}, dirtyCheckLimit)
	var wg sync.WaitGroup
	for i, r := range rows {
		if r.WorktreePath == "" {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			d, err := gitx.Open(r.WorktreePath).IsDirtyReadOnly()
			flags[i] = err == nil && d
		})
	}
	wg.Wait()
	var dirty []worklist.WorkRow
	for i, r := range rows {
		if flags[i] {
			dirty = append(dirty, r)
		}
	}
	return dirty
}
