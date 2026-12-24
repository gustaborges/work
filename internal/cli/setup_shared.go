package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/bootstrap"
	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/repoconfig"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/internal/workspace"
)

// prepareEnvironment establishes what creating a Work needs — no interrupted
// administration, the seed installed, a usable git — and returns the
// administrative state read afterwards. It replaces cmd's context with one
// that reports a recovery.
func prepareEnvironment(cmd *cobra.Command, home workhome.Home) (*adminstate.Snapshot, error) {
	if err := mutationPreflight(cmd, home); err != nil {
		return nil, err
	}
	ctx := cmd.Context()
	if err := bootstrap.EnsureSeedContext(ctx, home); err != nil {
		return nil, err
	}
	// EnsureSeed may have just appended the seed Locator to the policy (first
	// run only, bootstrap.LocatorPolicyEntry), so the state is read after it.
	snapshot, err := adminstate.Read(ctx, home)
	if err != nil {
		return nil, err
	}
	if err := gitx.Preflight(); err != nil {
		return nil, diag.Wrap(diag.BootstrapFailed, err, "git is required but not usable")
	}
	return snapshot, nil
}

// runFirstRunSetup asks for the workspace root and/or a repository search
// root when either is still unconfigured (contracts/cli-work-start.md
// §First-run setup, research R21). It mutates cfg in place and persists both
// values in one latest-state transaction, named after command, before
// returning; a cancelled prompt (Ctrl-C/Esc) returns diag.Cancelled with cfg
// unchanged on disk. A no-op when both are already configured, or when
// workspaceSet says a --workspace flag covers the only missing piece.
func runFirstRunSetup(ctx context.Context, pio present.IO, home workhome.Home, cfg *config.Config, command string, workspaceSet bool) error {
	wantWorkspace, wantRoot := repoconfig.NeedsSetup(cfg)
	wantWorkspace = wantWorkspace && !workspaceSet
	if !wantWorkspace && !wantRoot {
		return nil
	}

	var setupWorkspace, setupRoot string
	var steps []present.Step

	if wantWorkspace {
		suggested, serr := workspace.SuggestDefault()
		if serr != nil {
			return diag.Wrap(diag.Usage, serr, "cannot suggest a workspace root")
		}
		steps = append(steps, present.InputStep("setup-workspace", func(present.Answers) (present.InputSpec, error) {
			return present.InputSpec{
				Title: "Workspace root",
				Description: "where Work stores and organises worktrees — in-progress and " +
					"archived Works live here, kept separate from your source clones",
				Initial: suggested,
				Validate: func(_ context.Context, raw string) error {
					a, verr := workspace.Validate(raw, cfg.RepositoryRoots)
					if verr != nil {
						return verr // shown in-frame; re-promptable
					}
					// Lay out in-progress/archived now (not deferred to the
					// final persist below) so a search root typed at the next
					// prompt can be checked for overlap against a real
					// directory (quickstart S13: rejecting $WS/in-progress).
					if err := workspace.EnsureLayout(a); err != nil {
						return present.Fatal(err)
					}
					setupWorkspace = a
					return nil
				},
				Receipt: func(string) string { return setupWorkspace },
			}, nil
		}))
	}

	if wantRoot {
		steps = append(steps, present.InputStep("setup-root", func(present.Answers) (present.InputSpec, error) {
			return present.InputSpec{
				Title: "Repository search root",
				Description: "a directory that holds your Git clones, so `work start <name>` can find " +
					"them without a full path — add more later with `work repository root add`",
				Validate: func(_ context.Context, raw string) error {
					probe := *cfg
					if setupWorkspace != "" {
						probe.Workspace = setupWorkspace
					}
					a, verr := repoconfig.ValidateRoot(&probe, raw)
					if verr != nil {
						return verr // shown in-frame; re-promptable (overlap included)
					}
					setupRoot = a
					return nil
				},
				Receipt: func(string) string { return setupRoot },
			}, nil
		}))
	}

	if _, err := present.Wizard(ctx, pio, present.WizardSpec{Title: "Set up Work", Steps: steps}); err != nil {
		return err // Ctrl-C/Esc -> diag.Cancelled (exit 20); nothing persisted
	}

	return adminstate.WithWrite(ctx, home, command, func(s *adminstate.Session) error {
		if setupWorkspace != "" {
			if s.Config.Workspace != cfg.Workspace {
				return diag.New(diag.AdministrationConflict, "workspace changed during setup; retry")
			}
			value, err := workspace.Validate(setupWorkspace, s.Config.RepositoryRoots)
			if err != nil {
				return err
			}
			s.Config.Workspace = value
		}
		if setupRoot != "" {
			if err := repoconfig.AddRoots(s.Config, []string{setupRoot}); err != nil {
				return err
			}
		}
		*cfg = *s.Config
		return nil
	})
}
