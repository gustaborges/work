// Package linkrefresh finds missing links and describes saved ones for a set of
// Works. NewPlan decides, without starting anything, what each Linker is asked;
// Run starts the Linkers and saves what they answer.
//
// The package never prints. Progress, results and warnings are handed to the
// callbacks in Options.
package linkrefresh

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
)

// Operation names refresh in warnings and progress lines.
const Operation = "refresh"

// Due narrows a plan to what a list rechecks on its own: the keys it shows,
// when their status is not final and their last check is at least Freshness old.
type Due struct {
	Keys      []string
	Freshness time.Duration
}

// Params is what a plan is built from.
type Params struct {
	Registry *registry.Registry
	// Works are the active Works to refresh, in display order.
	Works []workcontext.Context
	// Due, when nil, plans every key regardless of age and finality.
	Due *Due
	// Now defaults to time.Now.
	Now func() time.Time
}

// State is a link key's saved value and details.
type State struct {
	Value   string
	Details work.LinkDetails
}

func stateOf(s *work.State, key string) State {
	return State{Value: s.Links[key], Details: s.LinkDetails[key]}
}

// Check is one Work and link key to be checked.
type Check struct {
	Work workcontext.Context
	Key  string
	// Before is what the snapshot held when the plan was built. An empty value
	// asks for discovery.
	Before State
	asked  int
}

type item struct {
	check int
	query extension.LinkQuery
}

// batch is one run of one Linker.
type batch struct {
	component registry.Component
	items     []item
}

// Plan is every check and the Linker runs that answer them.
type Plan struct {
	Checks  []Check
	batches []batch
}

// NewPlan selects the checks and groups their questions into as few runs per
// Linker as the item limit allows. All inputs are resolved here, before any
// process starts, so no Linker depends on another's answer.
func NewPlan(p Params) Plan {
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	var plan Plan
	byLinker := map[string][]item{}
	components := map[string]registry.Component{}
	for _, w := range p.Works {
		subject := extension.Subject{State: w.State, WorktreePath: w.WorktreePath, Starter: extension.StarterNamed(p.Registry, w.State.Work.Starter)}
		previous := ""
		for _, q := range extension.RefreshQueries(p.Registry, subject) {
			if p.Due != nil && !p.Due.wants(w.State, q.Key, now()) {
				continue
			}
			// Queries are ordered by key, so one check gathers consecutive ones.
			if q.Key != previous {
				previous = q.Key
				plan.Checks = append(plan.Checks, Check{Work: w, Key: q.Key, Before: stateOf(w.State, q.Key)})
			}
			check := len(plan.Checks) - 1
			plan.Checks[check].asked++
			name := q.Component.QualifiedName()
			components[name] = q.Component
			byLinker[name] = append(byLinker[name], item{check: check, query: q})
		}
	}
	names := make([]string, 0, len(byLinker))
	for name := range byLinker {
		names = append(names, name)
	}
	slices.SortFunc(names, strings.Compare)
	for _, name := range names {
		for chunk := range slices.Chunk(byLinker[name], ipc.MaxLinkerItems) {
			plan.batches = append(plan.batches, batch{component: components[name], items: chunk})
		}
	}
	return plan
}

func (d Due) wants(s *work.State, key string, now time.Time) bool {
	if !slices.Contains(d.Keys, key) {
		return false
	}
	details := s.LinkDetails[key]
	if details.Status != nil && details.Status.Final {
		return false
	}
	checked, ok := details.CheckedTime()
	return !ok || now.Sub(checked) >= d.Freshness
}

// components lists each Linker the plan starts, once.
func (p Plan) components() []registry.Component {
	var out []registry.Component
	seen := map[string]bool{}
	for _, b := range p.batches {
		if name := b.component.QualifiedName(); !seen[name] {
			seen[name] = true
			out = append(out, b.component)
		}
	}
	return out
}

// input is the request for one run. Item ids are positions within it.
func (b batch) input() ipc.LinkerInput {
	in := ipc.LinkerInput{Items: make([]ipc.LinkerItem, len(b.items))}
	for i, it := range b.items {
		q := it.query
		in.Items[i] = ipc.LinkerItem{ID: strconv.Itoa(i + 1), Value: q.Value, MayReplace: q.MayReplace, Inputs: q.Inputs}
	}
	return in
}
