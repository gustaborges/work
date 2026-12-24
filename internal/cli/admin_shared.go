package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/spf13/cobra"
)

func readAdministration(ctx context.Context) (workhome.Home, *adminstate.Snapshot, error) {
	h, err := workhome.Resolve()
	if err != nil {
		return h, nil, diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	s, err := adminstate.Read(ctx, h)
	return h, s, err
}
func mutationPreflight(cmd *cobra.Command, h workhome.Home) error {
	ctx := adminstate.WithRecoveryObserver(cmd.Context(), func(string) { fmt.Fprintln(cmd.ErrOrStderr(), "work: recovered interrupted administrative operation") })
	cmd.SetContext(ctx)
	_, err := adminstate.Preflight(ctx, h)
	return err
}

func safeCommand(args []string) string {
	parts := []string{"work"}
	for i, arg := range args {
		if len(args) > 3 && args[0] == "plugin" && args[1] == "marketplace" && args[2] == "add" && i == 3 {
			arg = pluginadmin.SafeSource(arg)
		} else {
			arg = pluginadmin.SafeText(arg)
		}
		if strings.ContainsAny(arg, " \t'\"`$;&|<>()[]{}*?!\\") {
			arg = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
		}
		parts = append(parts, arg)
	}
	return strings.Join(parts, " ")
}
func hubGuard(cmd *cobra.Command, guidance string) error {
	if cmd.Flags().Changed("json") {
		return diag.New(diag.Usage, "--json requires a concrete read action; "+guidance)
	}
	if !present.IsInteractive() {
		return diag.New(diag.Usage, guidance)
	}
	return nil
}
