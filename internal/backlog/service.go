package backlog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/backlogstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/pluginid"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/workhome"
)

const customPrefix = "custom-"

// Service serves one repository from one administrative snapshot.
type Service struct {
	Home     workhome.Home
	Registry *registry.Registry
	Record   backlogstate.Record
	Repo     Repository
}

// Open reads the current snapshot for repo without changing any state.
func Open(ctx context.Context, h workhome.Home, repo Repository) (*Service, error) {
	s, err := adminstate.Read(ctx, h)
	if err != nil {
		return nil, err
	}
	return &Service{Home: h, Registry: s.Registry, Record: s.Backlogs.Repositories[repo.Key], Repo: repo}, nil
}

// Provider is the discovery outcome of one enabled component.
type Provider struct {
	Component  registry.Component
	Owner      backlogstate.Owner
	Label      string
	Status     string
	Diagnostic string
	Response   ipc.BacklogDiscoverResponse
	RepoSchema *Schema
	ViewSchema *Schema
	// Stderr is the bounded tail of the discovery call's stderr, for WORK_DEBUG.
	Stderr string
	// RepoConfig is the effective repository configuration sent on list calls.
	RepoConfig json.RawMessage
}

// ownerOf binds a component to the source registration it was installed from.
func ownerOf(reg *registry.Registry, c registry.Component) backlogstate.Owner {
	p, _ := reg.PackageByProvider(c.Provider)
	return backlogstate.Owner{Component: c.QualifiedName(), RegistrationID: p.Provenance.RegistrationID}
}

// Components are the enabled backlog providers in deterministic order.
func (s *Service) Components() []registry.Component {
	out := slices.Clone(s.Registry.Effective().ByRole(registry.RoleBacklogProvider))
	slices.SortFunc(out, func(a, b registry.Component) int { return strings.Compare(a.QualifiedName(), b.QualifiedName()) })
	return out
}

// Discover asks every enabled provider for its views. A provider's failure is
// recorded in its entry and never hides the others; only cancellation is an
// error.
func (s *Service) Discover(ctx context.Context) ([]Provider, error) {
	var out []Provider
	for _, c := range s.Components() {
		p := s.discover(ctx, c)
		if ctx.Err() != nil {
			return nil, diag.Wrap(diag.Cancelled, ctx.Err(), "cancelled")
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) discover(ctx context.Context, c registry.Component) Provider {
	p := Provider{Component: c, Owner: ownerOf(s.Registry, c), Label: safe(c.DisplayName)}
	if p.Label == "" {
		p.Label = c.QualifiedName()
	}
	fail := func(status, why string) Provider {
		p.Status, p.Diagnostic, p.Response.Views = status, why, nil
		return p
	}
	var stored json.RawMessage
	for _, ps := range s.Record.Providers {
		if ps.Owner == p.Owner {
			stored = ps.Config
		}
	}
	sent := stored
	if len(sent) == 0 {
		sent = json.RawMessage(`{}`)
	}
	res, err := s.invoke(ctx, c, ipc.BacklogDiscoverInput{Operation: ipc.BacklogDiscover, Repository: s.Repo.Context, RepositoryConfig: sent}, &p.Response)
	p.Stderr = stderrTail(res)
	if err != nil {
		return fail(ipc.BacklogExecutionFailed, failureText(res, err))
	}
	p.Status = p.Response.Status
	var repoErr, viewErr error
	p.RepoSchema, repoErr = ParseSchema(p.Response.RepositorySchema)
	p.ViewSchema, viewErr = ParseSchema(p.Response.ViewSchema)
	if repoErr != nil || viewErr != nil {
		return fail(ipc.BacklogExecutionFailed, "The provider declared an unsupported configuration schema.")
	}
	switch p.Status {
	case ipc.BacklogApplicable:
	case ipc.BacklogInapplicable:
		p.Response.Views = nil
		return p
	default:
		text, ok := statusText[p.Status]
		if !ok {
			return fail(ipc.BacklogExecutionFailed, "The provider returned an unknown status.")
		}
		return fail(p.Status, text)
	}
	seen := map[string]bool{}
	for i, v := range p.Response.Views {
		if pluginid.ValidateName(v.ID) != nil || strings.HasPrefix(v.ID, customPrefix) || seen[v.ID] || strings.TrimSpace(v.Title) == "" {
			return fail(ipc.BacklogExecutionFailed, "The provider returned an invalid or repeated view.")
		}
		seen[v.ID] = true
		p.Response.Views[i].Title = safe(v.Title)
	}
	if p.RepoConfig, err = p.RepoSchema.Apply(stored); err != nil {
		return fail(ipc.BacklogConfigurationInvalid, "The saved repository settings no longer match the provider: "+safe(err.Error()))
	}
	return p
}

var statusText = map[string]string{
	ipc.BacklogAuthenticationRequired: "Authentication is required. Sign in with the tracker's own tool and retry.",
	ipc.BacklogConfigurationInvalid:   "The provider configuration is invalid. Inspect it with `work repository backlog config show`.",
	ipc.BacklogDependencyUnavailable:  "A required program or runtime is unavailable. Install it and retry.",
	ipc.BacklogExecutionFailed:        "The provider could not complete the request. Retry, or set WORK_DEBUG for details.",
}

// invoke runs c while guarding its installed revision. The lock is held only
// for the call.
func (s *Service) invoke(ctx context.Context, c registry.Component, in, out any) (ipc.Result, error) {
	var res ipc.Result
	err := adminstate.WithInvocation(ctx, s.Home, c, func() error {
		var err error
		res, err = ipc.InvokeBacklog(ctx, c.Target(s.Home.PluginsDir()), in, out)
		return err
	})
	return res, err
}

func stderrTail(res ipc.Result) string { return strings.TrimSpace(string(res.Stderr)) }

// debugCause keeps the provider's stderr on the error chain, which is printed
// only under WORK_DEBUG.
func debugCause(err error, res ipc.Result) error {
	tail := stderrTail(res)
	switch {
	case tail == "":
		return err
	case err == nil:
		return errors.New("stderr: " + tail)
	}
	return fmt.Errorf("%w\nstderr: %s", err, tail)
}

// failureText explains a failed call without interpolating provider output.
func failureText(res ipc.Result, err error) string {
	switch {
	case diag.ExitCode(err) == diag.AdministrationConflict.Code:
		return "The installed provider changed. Retry."
	case errors.Is(err, context.DeadlineExceeded):
		return "The provider did not answer in time. Retry."
	case errors.Is(err, ipc.ErrInvalidResponse):
		return "The provider returned an invalid response."
	case !res.Exited && res.ExitCode == -1:
		return statusText[ipc.BacklogDependencyUnavailable]
	}
	return statusText[ipc.BacklogExecutionFailed]
}

func safe(v string) string { return pluginadmin.SafeText(strings.TrimSpace(v)) }

// printable reports whether v can be shown as is: no control or format
// characters.
func printable(v string) bool { return pluginadmin.SafeText(v) == v }
