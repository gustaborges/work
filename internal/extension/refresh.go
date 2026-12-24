package extension

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
)

// LinkQuery is what a refresh asks one Linker about one of a Work's link keys.
type LinkQuery struct {
	Component registry.Component
	// Key is the stored link key.
	Key string
	// Value is the saved link; empty asks for discovery.
	Value  string
	Inputs map[string]any
	// MayReplace lets the Linker answer with a newer link.
	MayReplace bool
}

// RefreshQueries returns every question the enabled Linkers can be asked about
// s, ordered by stored key and then qualified name. A missing link is asked of
// the Linkers that subscribe to refresh:requested, a saved one of those that
// describe it. Like Eligible, the decision is static: nothing is started.
func RefreshQueries(reg *registry.Registry, s Subject) []LinkQuery {
	var out []LinkQuery
	for _, c := range reg.Effective().Extensions(plugin.RoleLinker) {
		key, ok := storedKey(reg, c.Provider, c.Key)
		if !ok || c.Key == "" {
			continue
		}
		q := LinkQuery{Component: c, Key: key, Value: s.State.Links[key]}
		discoverable, discovery := refreshDiscovery(reg, c, s)
		if _, linked := s.State.Links[key]; !linked {
			if !discoverable {
				continue
			}
			q.Inputs = discovery
		} else {
			d := c.Describe
			if d == nil || !describes(d, q.Value) {
				continue
			}
			inputs, missing, err := ResolveInputs(reg, c.Provider, d.Inputs, s)
			if err != nil || len(missing) != 0 {
				continue
			}
			q.Inputs = inputs
			if discoverable && !s.State.LinkDetails[key].Pinned {
				q.MayReplace = true
				maps.Copy(q.Inputs, discovery)
			}
		}
		out = append(out, q)
	}
	slices.SortFunc(out, func(a, b LinkQuery) int {
		if n := strings.Compare(a.Key, b.Key); n != 0 {
			return n
		}
		return strings.Compare(a.Component.QualifiedName(), b.Component.QualifiedName())
	})
	return out
}

// refreshDiscovery reports whether c may look for its link again, and with
// which inputs.
func refreshDiscovery(reg *registry.Registry, c registry.Component, s Subject) (bool, map[string]any) {
	// A review is of one pull request: no refresh looks for links in it.
	if s.State.Work.StartMode == work.StartModeReview {
		return false, nil
	}
	if ok, _ := subscribed(reg, c, plugin.EventRefreshRequested, s.Starter); !ok {
		return false, nil
	}
	inputs, missing, err := ResolveInputs(reg, c.Provider, c.Inputs, s)
	if err != nil || len(missing) != 0 {
		return false, nil
	}
	return true, inputs
}

// describes reports whether d recognizes value. The pattern was compiled when
// the manifest was validated, so an error here only excludes a tampered entry.
func describes(d *plugin.Describe, value string) bool {
	ok, err := regexp.MatchString(d.Pattern, value)
	return err == nil && ok
}

// StarterNamed resolves the logical name a Work records for its Starter. The
// zero Component, which matches no Starter filter, means the name no longer
// identifies exactly one installed Starter.
func StarterNamed(reg *registry.Registry, name string) registry.Component {
	var found []registry.Component
	for _, c := range reg.ByRole(registry.RoleStarter) {
		if c.QualifiedName() == name {
			return c
		}
		if c.Name == name {
			found = append(found, c)
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return registry.Component{}
}

// LockWork takes the per-Work lock and rereads the Work expected names. It
// fails, without holding the lock, when the Work was archived, moved or can no
// longer be read. The caller must release the lock.
func LockWork(ctx context.Context, home workhome.Home, expected workcontext.Context, wait time.Duration) (workcontext.Context, func(), error) {
	release, err := lockfile.AcquireContext(ctx, home.WorkLockPath(expected.State.Work.ID), wait)
	if err != nil {
		return workcontext.Context{}, nil, err
	}
	current, err := publicationContext(ctx, expected)
	if err != nil {
		release()
		return workcontext.Context{}, nil, err
	}
	return current, release, nil
}
