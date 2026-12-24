package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/spf13/cobra"
)

func newImportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "import [IMPORTER]", Short: "Import artifacts into the current Work", SilenceErrors: true, SilenceUsage: true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 && args[0] == "" {
				return diag.New(diag.Usage, "supply a non-empty Importer name")
			}
			if len(args) > 1 {
				return diag.New(diag.Usage, "run `work import [IMPORTER]` with at most one argument")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("json") {
				return diag.New(diag.Usage, "--json is not accepted on `work import` (it is a mutation)")
			}
			interactive := present.IsInteractive()
			if len(args) == 0 && !interactive {
				return diag.New(diag.Usage, "an Importer is required non-interactively; run `work import IMPORTER`")
			}
			current, err := requireActiveContext(cmd.Context())
			if err != nil {
				return err
			}
			home, _, reg, err := loadContextGlobals()
			if err != nil {
				return err
			}
			subject := extension.Subject{State: current.State, WorktreePath: current.WorktreePath}
			var batch []registry.Component
			if len(args) > 0 {
				selected, err := extension.ResolveManual(reg, plugin.RoleImporter, args[0])
				if err != nil {
					return err
				}
				batch = []registry.Component{selected}
				if interactive {
					evaluations := extension.ManualEvaluations(reg, subject)
					id := selected.QualifiedName()
					// An importer with unmet inputs is not reviewed: running it
					// reports exactly what is missing. This is safe only because
					// Eligible agrees with the input check ImportOne performs
					// before executing anything (see TestManualEvaluationsAgreeWithRuntime).
					if slices.ContainsFunc(evaluations, func(e extension.ManualEvaluation) bool {
						return e.Component.QualifiedName() == id && e.Eligible()
					}) {
						if batch, err = chooseImporters(cmd.Context(), contextIO(cmd), current, evaluations, id); err != nil {
							return err
						}
					}
				}
			} else {
				evaluations := extension.ManualEvaluations(reg, subject)
				if len(evaluations) == 0 {
					return noManualCandidates(plugin.RoleImporter)
				}
				if batch, err = chooseImporters(cmd.Context(), contextIO(cmd), current, evaluations, ""); err != nil {
					return err
				}
			}
			return runImports(cmd, home, current, batch)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return diag.Wrap(diag.Usage, err, err.Error()) })
	return cmd
}

// runImports executes each Importer in turn. Every success is committed and
// reported on its own, so a later failure never discards an earlier import.
func runImports(cmd *cobra.Command, home workhome.Home, current workcontext.Context, batch []registry.Component) error {
	ctx := cmd.Context()
	progress := newProgressObserver(cmd.ErrOrStderr(), cmd.InOrStdin(), present.IsInteractive())
	completed, failed := 0, 0
	var reported *diag.Error
	for _, selected := range batch {
		name := selected.QualifiedName()
		result, err := extension.ImportOne(ctx, extension.ImportParams{Home: home, Expected: current, Component: selected, Started: func() {
			progress.OnEvent(extension.Event{Kind: extension.Running, Component: name, Operation: extension.OpImport})
		}, Reload: func() (*registry.Registry, error) {
			return reloadSelectedProvider(ctx, home, selected)
		}})
		if err == nil {
			completed++
			line := fmt.Sprintf("work: imported %s %s %d", current.State.Work.ID, name, result.Count)
			if result.Replaced > 0 {
				line += fmt.Sprintf(" replaced %d", result.Replaced)
			}
			fmt.Fprintln(cmd.OutOrStdout(), line)
			continue
		}
		var failure *diag.Error
		if len(batch) == 1 || !errors.As(err, &failure) {
			return err
		}
		if failure.Category == diag.Cancelled {
			progress.line(fmt.Sprintf("work: import cancelled; %d of %d completed and kept", completed, len(batch)))
			return err
		}
		failed++
		progress.line(fmt.Sprintf("work: %s: failed: %s", name,
			strings.TrimPrefix(failure.Error(), fmt.Sprintf("%s (import) for Work %s: ", name, current.State.Work.ID))))
		// The first failure sets the exit status, except that unfinished cleanup
		// needs the user's attention above anything else.
		if reported == nil || failure.Category == diag.ExtensionCleanupFailed {
			reported = failure
		}
		if endsBatch(failure.Category) {
			break
		}
	}
	if reported == nil {
		return nil
	}
	return diag.Wrapf(reported.Category, reported, "%d of %d imports completed; %d failed", completed, len(batch), failed).WithHint(reported.Hint)
}

// endsBatch reports failures after which no later import could safely succeed.
func endsBatch(c diag.Category) bool {
	switch c {
	case diag.ExtensionCleanupFailed, diag.TargetArchived, diag.TargetNotFound, diag.SnapshotUnreadable:
		return true
	}
	return false
}
