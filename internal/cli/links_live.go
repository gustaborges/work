package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"time"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/browser"
	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/linkrefresh"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/internal/worklist"
)

// listLockWait is how long a list's background refresh waits for plugin
// administration before giving up silently.
const listLockWait = time.Second

// pendingLabel stands for a link that was never checked and is being looked up.
const pendingLabel = "…"

// listLinks is the link column of an open list: what each row shows now, and
// the background refresh that keeps it current.
type listLinks struct {
	columns map[string]present.Column
	updates chan present.RowUpdate
	cancel  context.CancelFunc
	done    chan struct{}
	// notes holds WORK_DEBUG output until the list no longer owns the screen.
	notes  bytes.Buffer
	errOut io.Writer
}

// linkRow is what a row's column is computed from while it is refreshed.
type linkRow struct {
	links   map[string]linkrefresh.State
	pending map[string]bool
}

// column shows the first listed key that has a link.
func (r linkRow) column(keys []string) present.Column {
	for _, key := range keys {
		state := r.links[key]
		if state.Value == "" {
			continue
		}
		d := state.Details
		var column present.Column
		switch {
		case d.Label != "" || d.Status != nil:
			column = linkColumn(d)
		case r.pending[key]:
			column.Label = pendingLabel
		}
		column.URL = state.Value
		return column
	}
	for _, key := range keys {
		if r.pending[key] {
			return present.Column{Label: pendingLabel}
		}
	}
	return present.Column{}
}

func linkColumn(d work.LinkDetails) present.Column {
	c := present.Column{Label: pluginadmin.SafeText(d.Label)}
	if d.Status != nil {
		c.Status, c.Tone = pluginadmin.SafeText(d.Status.Text), present.Tone(d.Status.Tone)
	}
	return c
}

// openLink opens a row's link and words what went wrong. When no browser can be
// started the address is shown so it can be copied.
func openLink(address string) string {
	return openNotice(address, browser.Open(address))
}

func openNotice(address string, err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, browser.ErrNotWebAddress):
		return "not a web address: " + pluginadmin.SafeText(address)
	}
	return "could not open a browser; the link is\n" + pluginadmin.SafeText(address)
}

// startListLinks computes the column of each row from its saved link and starts
// rechecking the stale ones. It waits for no plugin: results arrive on updates.
// Failures are silent. The caller must call stop once the list is closed, before
// it acts on a Work; rows must already have their links attached.
func startListLinks(ctx context.Context, errOut io.Writer, home workhome.Home, cfg *config.Config, rows []worklist.WorkRow) *listLinks {
	keys := cfg.ListedLinks()
	l := &listLinks{columns: map[string]present.Column{}, errOut: errOut}

	state := map[string]linkRow{}
	for _, r := range rows {
		row := linkRow{links: map[string]linkrefresh.State{}, pending: map[string]bool{}}
		if r.Link != nil {
			row.links[r.Link.Key] = linkrefresh.State{Value: r.Link.Value, Details: r.Link.Details}
		}
		state[r.ID] = row
	}

	plan := duePlan(ctx, home, cfg, rows)
	for _, c := range plan.Checks {
		row := state[c.Work.State.Work.ID]
		// The snapshot also holds listed keys the row did not have to show.
		row.links[c.Key] = c.Before
		if c.Before.Details.CheckedAt == "" {
			row.pending[c.Key] = true
		}
	}
	for id, row := range state {
		l.columns[id] = row.column(keys)
	}
	if len(plan.Checks) == 0 {
		return l
	}

	// Room for every update there can be, so a send never waits for a list that
	// has stopped reading.
	l.updates = make(chan present.RowUpdate, len(plan.Checks)+len(state))
	l.done = make(chan struct{})
	ctx, l.cancel = context.WithCancel(ctx)
	// The goroutine compares against its own copy; l.columns stays as opened.
	go l.run(ctx, home, plan, keys, state, maps.Clone(l.columns))
	return l
}

// duePlan selects the listed links that need rechecking. Anything that cannot
// be read leaves its Work out.
func duePlan(ctx context.Context, home workhome.Home, cfg *config.Config, rows []worklist.WorkRow) linkrefresh.Plan {
	keys := cfg.ListedLinks()
	if len(keys) == 0 {
		return linkrefresh.Plan{}
	}
	snapshot, err := adminstate.Read(ctx, home)
	if err != nil {
		return linkrefresh.Plan{}
	}
	var works []workcontext.Context
	for _, r := range rows {
		if c, err := workcontext.Read(r.DirPath); err == nil && c.State.Work.Status == work.StatusInProgress {
			works = append(works, c)
		}
	}
	return linkrefresh.NewPlan(linkrefresh.Params{
		Registry: snapshot.Registry,
		Works:    works,
		Due:      &linkrefresh.Due{Keys: keys, Freshness: cfg.Freshness()},
	})
}

// run refreshes plan, sending a row's column each time it changes.
func (l *listLinks) run(ctx context.Context, home workhome.Home, plan linkrefresh.Plan, keys []string, state map[string]linkRow, current map[string]present.Column) {
	defer close(l.done)
	defer close(l.updates)
	debug := os.Getenv("WORK_DEBUG") != ""
	note := func(s string) {
		if debug {
			fmt.Fprintln(&l.notes, "debug: "+s)
		}
	}
	show := func(id string) {
		if column := state[id].column(keys); column != current[id] {
			current[id] = column
			l.updates <- present.RowUpdate{ID: id, Column: column}
		}
	}
	_, err := linkrefresh.Run(ctx, plan, linkrefresh.Options{
		Home:     home,
		LockWait: listLockWait,
		Record:   func(c workcontext.Context, p projection.Provenance) error { return recordContextLink(home, c, p) },
		Warn: func(w diag.Warning) {
			if debug {
				renderWarning(&l.notes, nil, false, w)
			}
		},
		Debug: note,
		Done: func(r linkrefresh.Result) {
			row := state[r.WorkID]
			delete(row.pending, r.Key)
			if r.Archived {
				delete(row.links, r.Key)
			} else {
				row.links[r.Key] = r.After
			}
			show(r.WorkID)
		},
	})
	if err != nil {
		note(err.Error())
	}
	// Whatever never finished stops looking as if it were still running.
	for id, row := range state {
		clear(row.pending)
		show(id)
	}
}

// column is what the row of the Work showed when the list opened.
func (l *listLinks) column(id string) *present.Column {
	c := l.columns[id]
	return &c
}

// halt cancels the refresh and waits for it, printing nothing, so it is safe
// while the list is on screen. Whatever was already saved stays.
func (l *listLinks) halt() {
	if l.cancel != nil {
		l.cancel()
		<-l.done
	}
}

// stop halts the refresh and prints what WORK_DEBUG asked for, so the list must
// be closed. Both may be called more than once.
func (l *listLinks) stop() {
	if l.cancel == nil {
		return
	}
	l.halt()
	_, _ = l.errOut.Write(l.notes.Bytes())
	l.notes.Reset()
}
