package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/pluginid"
	"github.com/gustaborges/work/internal/present"
	"github.com/spf13/cobra"
)

func newConventionCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "convention", Short: "Inspect and change the remembered branch convention for this repository", SilenceErrors: true, SilenceUsage: true, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if err := hubGuard(cmd, "run `work convention show` or `work convention set <convention>`; see `work --help`"); err != nil {
			return err
		}
		return runConventionHub(cmd)
	}}
	cmd.AddCommand(newConventionShowCmd(), newConventionSetCmd())
	return cmd
}
func runConventionHub(cmd *cobra.Command) error {
	if _, err := resolveContext(cmd.Context(), ""); err != nil {
		return err
	}
	home, snapshot, err := loadConventionContext(cmd.Context())
	if err != nil {
		return err
	}
	identity, err := resolveConventionIdentity()
	if err != nil {
		return err
	}
	view := snapshot.Memory.View(identity, snapshot.Registry)
	spec := present.ConventionSpec{Repository: pluginadmin.SafeSource(identity), Available: view.Available}
	if view.Convention != nil {
		spec.Current = pluginadmin.SafeText(*view.Convention)
	}
	if spec.Current != "" && !spec.Available {
		spec.UnavailableReason = "Provider unavailable"
		if ref, err := pluginid.ParseRef(spec.Current); err == nil {
			if _, ok := snapshot.Registry.PackageByProvider(ref.Provider); ok && !snapshot.Registry.PackageEnabled(ref.Provider) {
				spec.UnavailableReason = "Plugin disabled"
			}
		}
	}
	for _, c := range snapshot.Registry.Effective().ListConventions() {
		patterns := make([]string, len(c.Prefixes))
		for i, p := range c.Prefixes {
			patterns[i] = pluginadmin.SafeText(p)
		}
		spec.Options = append(spec.Options, present.ConventionOption{
			Ref: c.Ref().String(), Name: pluginadmin.SafeText(c.Name), Patterns: patterns, Source: installedPluginSource(snapshot.Registry, c.Provider),
		})
	}
	// Recovery notices must wait until the alternate screen has closed.
	var notices bytes.Buffer
	spec.Apply = func(ctx context.Context, ref string) error {
		previous := cmd.ErrOrStderr()
		cmd.SetErr(&notices)
		defer cmd.SetErr(previous)
		if err := mutationPreflight(cmd, home); err != nil {
			return err
		}
		return setReviewedConvention(cmd.Context(), home, identity, ref, snapshot)
	}
	selected, mark, err := present.Convention(cmd.Context(), present.IO{In: cmd.InOrStdin(), UI: cmd.ErrOrStderr()}, spec)
	_, _ = io.Copy(cmd.ErrOrStderr(), &notices)
	if err != nil {
		return err
	}
	if selected.Ref == "" {
		return nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s Changes saved successfully.\n", mark)
	return nil
}
