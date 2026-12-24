package extension

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/tests/fixtures/installfx"
)

func provider(name, pattern string, inputs ...string) registry.Component {
	return registry.Component{Provider: installfx.P("suite"), Name: name, Role: plugin.RoleImporter, Entrypoint: name,
		Provides: "a.doc", Pattern: pattern, Inputs: inputs}
}

func discoverer(name string, inputs ...string) registry.Component {
	return registry.Component{Provider: installfx.P("suite"), Name: name, Role: plugin.RoleLinker, Entrypoint: name,
		Key: "a.link", Discover: &plugin.Discover{Automatic: true}, Inputs: inputs}
}

func componentNames(components []registry.Component) []string {
	out := []string{}
	for _, c := range components {
		out = append(out, c.Name)
	}
	return out
}

func TestProviders(t *testing.T) {
	state := &work.State{Links: map[string]string{"scm.pull_request": "https://forge.test/1"}}
	s := Subject{State: state}
	item := plugin.Item{Capability: "a.doc"}
	reg := installfx.Reg(nil,
		provider("z-complete", "^https://forge\\.", "link:scm.pull_request"),
		provider("a-needs-link", "", "link:a.link"),
		provider("b-complete", "", "link:scm.pull_request"),
		provider("other-forge", "^https://elsewhere", "link:scm.pull_request"),
		provider("needs-meta", "", "meta:a.meta"),
		provider("no-linker", "", "link:a.other"),
		discoverer("finder"),
	)
	owner := installfx.P("suite")
	if got, want := componentNames(Providers(reg, owner, item, s)), []string{"b-complete", "z-complete", "a-needs-link"}; !slices.Equal(got, want) {
		t.Errorf("by capability = %v, want %v", got, want)
	}
	// A named Importer is chosen whatever its pattern says.
	if got := componentNames(Providers(reg, owner, plugin.Item{Importer: "other-forge"}, s)); !slices.Equal(got, []string{"other-forge"}) {
		t.Errorf("by name = %v", got)
	}
	if got := Providers(reg, installfx.P("elsewhere"), plugin.Item{Importer: "other-forge"}, s); len(got) != 0 {
		t.Errorf("another plugin's importer was named: %v", componentNames(got))
	}
	off := installfx.Reg([]string{"suite"}, reg.Components...)
	if got := Providers(off, owner, item, s); len(got) != 0 {
		t.Errorf("a disabled plugin provided %v", componentNames(got))
	}
	// A Linker that cannot run now does not make its link obtainable.
	blocked := installfx.Reg(nil, provider("a-needs-link", "", "link:a.link"), discoverer("finder", "meta:a.meta"))
	if got := Providers(blocked, owner, item, s); len(got) != 0 {
		t.Errorf("unreachable link: %v", componentNames(got))
	}
}

// supply builds a Supplier over context-suite, its Importers providing a.doc and
// wanting the link its Linkers discover.
func supply(t *testing.T, mode string) (*harness, *Supplier) {
	t.Helper()
	h := newHarness(t, mode)
	for i := range h.ctx.Registry.Components {
		c := &h.ctx.Registry.Components[i]
		c.On = nil
		if c.Role == plugin.RoleImporter {
			c.Provides = "a.doc"
		}
		if c.Discover != nil {
			d := *c.Discover
			d.On = nil
			c.Discover = &d
		}
	}
	return h, NewSupplier(h.ctx)
}

func (h *harness) roles() []string {
	var out []string
	for _, l := range h.launches() {
		out = append(out, l.Role)
	}
	return out
}

func TestSupplierDiscoversTheLinkAndTriesTheNextCandidate(t *testing.T) {
	h, s := supply(t, "importer-exit1")
	owner := h.ctx.Registry.Components[0].Provider
	if err := s.Produce(context.Background(), owner, plugin.Item{Capability: "a.doc", Into: "context"}); err != nil {
		t.Fatal(err)
	}
	// One Linker is asked once, without any start subscription.
	if got, want := h.roles(), []string{"linker", "importer", "importer2"}; !slices.Equal(got, want) {
		t.Errorf("launched %v, want %v", got, want)
	}
	if got := h.snapshot().Links["scm.pull_request"]; got == "" {
		t.Error("the discovered link was not saved")
	}
	if _, err := os.Stat(filepath.Join(h.ctx.WorkDir, "context", "notes", "importer2.md")); err != nil {
		t.Errorf("the second candidate's file is missing: %v", err)
	}
	if len(s.r.report.Warnings) != 1 {
		t.Errorf("warnings = %v", s.r.report.Warnings)
	}
}

func TestSupplierDoesNotAskTwice(t *testing.T) {
	h, s := supply(t, "linker-none")
	owner := h.ctx.Registry.Components[0].Provider
	for range 2 {
		err := s.Produce(context.Background(), owner, plugin.Item{Capability: "a.doc"})
		if diag.ExitCode(err) != diag.ReviewContextMissing.Code {
			t.Fatalf("err = %v", err)
		}
	}
	// Nothing was found, so no Importer starts and no second Linker is tried.
	if got := h.roles(); !slices.Equal(got, []string{"linker"}) {
		t.Errorf("launched %v", got)
	}
}
