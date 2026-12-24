package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/spf13/cobra"
)

func newLinkCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "link [LINKER] [VALUE]", Short: "Add a link to the current Work",
		SilenceErrors: true, SilenceUsage: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 && args[0] == "" {
				return diag.New(diag.Usage, "supply a non-empty Linker name")
			}
			if len(args) > 2 {
				return diag.New(diag.Usage, "run `work link [LINKER] [VALUE]` with at most two arguments")
			}
			if len(args) == 2 && args[1] == "" {
				return diag.New(diag.Usage, "enter a non-empty value; run `work link LINKER VALUE`")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("json") {
				return diag.New(diag.Usage, "--json is not accepted on `work link` (it is a mutation)")
			}
			if len(args) < 2 && !present.IsInteractive() {
				return diag.New(diag.Usage, "both arguments are required non-interactively; run `work link LINKER VALUE`")
			}
			current, err := requireActiveContext(cmd.Context())
			if err != nil {
				return err
			}
			home, _, reg, err := loadContextGlobals()
			if err != nil {
				return err
			}
			var selected registry.Component
			if len(args) > 0 {
				selected, err = extension.ResolveManual(reg, plugin.RoleLinker, args[0])
				if err != nil {
					return err
				}
			}
			value := ""
			if len(args) == 2 {
				value = args[1]
			} else {
				choices := extension.ManualCandidates(reg, plugin.RoleLinker, extension.Subject{State: current.State, WorktreePath: current.WorktreePath})
				if len(choices) == 0 {
					return diag.New(diag.NoEligibleComponent, "nothing can be linked to this Work: no installed plugin offers a link for it").WithHint("To add one, install or enable a plugin that offers it; see `work plugin list`.")
				}
				answers, err := present.Wizard(cmd.Context(), contextIO(cmd), present.WizardSpec{Title: "Add a link", Steps: []present.Step{
					present.SelectStep("provider", func(present.Answers) (present.SelectSpec[registry.Component], error) {
						if len(args) > 0 {
							return present.SelectSpec[registry.Component]{}, present.StepResolved(selected)
						}
						options := manualOptions(choices)
						return present.SelectSpec[registry.Component]{Title: "What do you want to link?", Options: options, Filterable: true, Receipt: func(o present.Option[registry.Component]) string { return o.Primary }}, nil
					}),
					present.InputStep("value", func(a present.Answers) (present.InputSpec, error) {
						c := a.Value("provider").(registry.Component)
						return present.InputSpec{Title: linkName(c), Description: "Paste its address or reference", Validate: func(_ context.Context, s string) error {
							if s == "" {
								return fmt.Errorf("enter the address or reference")
							}
							return nil
						}, Receipt: pluginadmin.SafeText}, nil
					}),
				}})
				if err != nil {
					return err
				}
				selected = answers.Value("provider").(registry.Component)
				value = answers.String("value")
			}
			var result extension.PublishResult
			err = adminstate.WithInvocation(cmd.Context(), home, selected, func() error {
				result, err = extension.PublishLink(cmd.Context(), extension.PublishParams{Home: home, Expected: current, Component: selected, Operation: extension.OpLink, Value: value,
					Reload: func() (*registry.Registry, error) {
						return reloadSelectedProvider(cmd.Context(), home, selected)
					},
					Record: func(c workcontext.Context, p projection.Provenance) error { return recordContextLink(home, c, p) },
				})
				return err
			})
			if err != nil {
				if diag.ExitCode(err) == diag.AdministrationConflict.Code || diag.ExitCode(err) == diag.AdministrationRecoveryRequired.Code {
					return diag.Wrap(diag.ManualComponentUnavailable, err, "the selected manual component changed or is unavailable; select it again")
				}
				return err
			}
			if os.Getenv("WORK_DEBUG") != "" {
				for _, note := range result.Diagnostics {
					fmt.Fprintln(cmd.ErrOrStderr(), "debug: "+note)
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "work: linked %s %s\n", linkName(selected), pluginadmin.SafeText(value))
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return diag.Wrap(diag.Usage, err, err.Error()) })
	return cmd
}
