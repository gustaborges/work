package extension

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/pluginid"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/workcontext"
)

// Providers returns the enabled Importers that could produce item for a
// Reviewer of owner in s, in the order they are tried: those whose inputs are
// complete first, then by qualified name. The decision is static, so an empty
// result means nothing installed can produce the item.
//
// An Importer whose only missing inputs are links counts when an on-demand
// Linker could find each of them; its pattern is then checked after discovery.
func Providers(reg *registry.Registry, owner pluginid.Provider, item plugin.Item, s Subject) []registry.Component {
	type candidate struct {
		c        registry.Component
		complete bool
	}
	var found []candidate
	for _, c := range reg.Effective().Extensions(plugin.RoleImporter) {
		if item.Importer != "" {
			if c.Provider != owner || c.Name != item.Importer {
				continue
			}
		} else if c.Provides != item.Capability || !accepts(reg, c, s) {
			continue
		}
		keys, ok := missingLinks(reg, c, s)
		if !ok || slices.ContainsFunc(keys, func(key string) bool {
			_, has := onDemandLinker(reg, key, s)
			return !has
		}) {
			continue
		}
		found = append(found, candidate{c, len(keys) == 0})
	}
	slices.SortFunc(found, func(a, b candidate) int {
		if a.complete != b.complete {
			if a.complete {
				return -1
			}
			return 1
		}
		return strings.Compare(a.c.QualifiedName(), b.c.QualifiedName())
	})
	out := make([]registry.Component, len(found))
	for i, f := range found {
		out[i] = f.c
	}
	return out
}

// accepts reports whether c's pattern matches its link. A link that is not
// there yet cannot rule c out.
func accepts(reg *registry.Registry, c registry.Component, s Subject) bool {
	if c.Pattern == "" {
		return true
	}
	for _, raw := range c.Inputs {
		in, err := plugin.ParseInput(raw)
		if err != nil || in.Source != plugin.SourceLink || in.Optional {
			continue
		}
		v, found := lookup(reg, c.Provider, in, s)
		if !found {
			return true
		}
		value, _ := v.(string)
		ok, err := regexp.MatchString(c.Pattern, value)
		return err == nil && ok
	}
	return false
}

// missingLinks returns the stored keys of the required links c still lacks. It
// reports false when something discovery cannot supply is missing.
func missingLinks(reg *registry.Registry, c registry.Component, s Subject) ([]string, bool) {
	_, missing, err := ResolveInputs(reg, c.Provider, c.Inputs, s)
	if err != nil {
		return nil, false
	}
	var keys []string
	for _, raw := range missing {
		in, err := plugin.ParseInput(raw)
		if err != nil || in.Source != plugin.SourceLink {
			return nil, false
		}
		key, ok := storedKey(reg, c.Provider, in.Key)
		if !ok {
			return nil, false
		}
		keys = append(keys, key)
	}
	return keys, true
}

// onDemandLinker returns the first enabled Linker that discovers key and has
// everything it needs to do it now. Event subscriptions play no part.
func onDemandLinker(reg *registry.Registry, key string, s Subject) (Decision, bool) {
	linkers := slices.Clone(reg.Effective().Extensions(plugin.RoleLinker))
	slices.SortFunc(linkers, func(a, b registry.Component) int {
		return strings.Compare(a.QualifiedName(), b.QualifiedName())
	})
	for _, c := range linkers {
		if c.Key == "" || c.Discover == nil || !c.Discover.Automatic {
			continue
		}
		if stored, ok := storedKey(reg, c.Provider, c.Key); !ok || stored != key {
			continue
		}
		inputs, missing, err := ResolveInputs(reg, c.Provider, c.Inputs, s)
		if err != nil || len(missing) != 0 {
			continue
		}
		return Decision{Component: c, Inputs: inputs}, true
	}
	return Decision{}, false
}

// Supplier produces a Reviewer's items in one Work, remembering which links it
// already looked for. It is not safe for concurrent use.
type Supplier struct {
	r     *runner
	asked map[string]bool
}

// NewSupplier supplies items to the Work c describes. c.Registry decides which
// components exist.
func NewSupplier(c Context) *Supplier {
	return &Supplier{r: newRunner(c), asked: map[string]bool{}}
}

// Produce places item's content in the Work, trying each of Providers until one
// succeeds. A link a candidate lacks is looked for first and saved in the Work.
// Progress and each candidate's failure reach the Context's Observer.
//
// It returns a diag.ReviewContextMissing error when no candidate succeeded, a
// diag.Cancelled one when ctx ended, and nil once the item is there.
func (s *Supplier) Produce(ctx context.Context, owner pluginid.Provider, item plugin.Item) error {
	r := s.r
	cancelled := func() error { return diag.Wrap(diag.Cancelled, ctx.Err(), "the review was interrupted") }
	providers := Providers(r.c.Registry, owner, item, r.subject())
	ran := false
	for _, c := range providers {
		if ctx.Err() != nil {
			return cancelled()
		}
		s.discover(ctx, c)
		if ctx.Err() != nil {
			return cancelled()
		}
		if keys, ok := missingLinks(r.c.Registry, c, r.subject()); !ok || len(keys) != 0 {
			continue
		}
		if item.Capability != "" && !accepts(r.c.Registry, c, r.subject()) {
			continue
		}
		ran = true
		done, carryOn := s.run(ctx, owner, item, c)
		if done {
			return nil
		}
		if !carryOn {
			return cancelled()
		}
	}
	reason := "nothing installed can provide %q"
	switch {
	case ran:
		reason = "every Importer of %q failed"
	case len(providers) > 0:
		reason = "no Importer of %q applies: the link it needs was not found"
	}
	return diag.Newf(diag.ReviewContextMissing, reason, item.Name())
}

// discover looks once for each link c lacks.
func (s *Supplier) discover(ctx context.Context, c registry.Component) {
	r := s.r
	keys, ok := missingLinks(r.c.Registry, c, r.subject())
	if !ok {
		return
	}
	for _, key := range keys {
		if s.asked[key] {
			continue
		}
		d, found := onDemandLinker(r.c.Registry, key, r.subject())
		if !found {
			return
		}
		s.asked[key] = true
		if !r.runLinker(ctx, d) {
			return
		}
	}
}

// run starts one candidate. done reports that its files were incorporated and
// carryOn that another candidate may be tried.
func (s *Supplier) run(ctx context.Context, owner pluginid.Provider, item plugin.Item, c registry.Component) (done, carryOn bool) {
	r := s.r
	name := c.QualifiedName()
	r.emit(Event{Kind: Running, Component: name, Operation: OpImport})
	dir, snapshot := r.realPaths()
	// The candidate is re-read by the same rule that chose it.
	stillProvides := func(reg *registry.Registry, subject Subject, qualified string) (registry.Component, bool, error) {
		for _, p := range Providers(reg, owner, item, subject) {
			if p.QualifiedName() == qualified {
				return p, true, nil
			}
		}
		return registry.Component{}, false, nil
	}
	result, err := ImportOne(ctx, ImportParams{
		Home:      r.c.Home,
		Expected:  workcontext.Context{State: r.state, WorkDir: dir, SnapshotPath: snapshot, WorktreePath: r.c.WorktreePath},
		Component: c, Select: stillProvides, Starter: r.c.Starter, Into: item.Into,
		Reload: func() (*registry.Registry, error) { return r.reload(ctx, c) },
	})
	if result.Ran {
		r.report.Ran++
	}
	if err != nil {
		var failure *diag.Error
		if errors.As(err, &failure) && failure.Category == diag.Cancelled {
			return false, false
		}
		return false, r.warnImport(ctx, name, err)
	}
	if result.Count > 0 {
		r.emit(Event{Kind: Imported, Component: name, Operation: OpImport, Count: result.Count})
	}
	return true, true
}

// realPaths resolves the Work directory and snapshot the way publication will
// compare them; temp directories can contain symlinks or short names.
func (r *runner) realPaths() (dir, snapshot string) {
	dir = r.c.WorkDir
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	snapshot = r.c.SnapshotPath
	if real, err := filepath.EvalSymlinks(filepath.Dir(snapshot)); err == nil {
		snapshot = filepath.Join(real, filepath.Base(snapshot))
	}
	return dir, snapshot
}
