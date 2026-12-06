package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/pluginid"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/repoconfig"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/spf13/cobra"
)

func runRepositoryHub(cmd *cobra.Command) error {
	home, err := workhome.Resolve()
	if err != nil {
		return err
	}
	spec := present.RepositorySpec{
		Load: func(ctx context.Context) (present.RepositoryData, error) {
			_, s, err := readAdministration(ctx)
			if err != nil {
				return present.RepositoryData{}, err
			}
			data := present.RepositoryData{Roots: slices.Clone(s.Config.RepositoryRoots), Policy: slices.Clone(s.Config.RepositoryResolution.Locators)}
			for _, l := range repoconfig.ListLocators(s.Config, s.Registry) {
				if !l.Enabled {
					continue
				}
				name := l.DisplayName
				if name == "" {
					name = l.Ref
				}
				ref, _ := pluginid.ParseRef(l.Ref)
				data.Locators = append(data.Locators, present.RepositoryLocator{Ref: l.Ref, Name: pluginadmin.SafeText(name), Description: pluginadmin.SafeText(l.Description), Source: installedPluginSource(s.Registry, ref.Provider)})
			}
			return data, nil
		},
		Apply: func(ctx context.Context, edit present.RepositoryEdit) error {
			if err := mutationPreflight(cmd, home); err != nil {
				return err
			}
			if edit.Kind == "root-add" {
				_, snapshot, err := readAdministration(ctx)
				if err != nil {
					return err
				}
				path, err := repoconfig.ValidateRoot(snapshot.Config, edit.Values[0])
				if err != nil {
					return err
				}
				if slices.Contains(snapshot.Config.RepositoryRoots, path) {
					return fmt.Errorf("that directory is already a search root")
				}
			}
			_, err := applyRepositoryEdit(ctx, home, repositoryEdit{
				Kind: edit.Kind, Values: edit.Values, Reviewed: edit.Reviewed, ReviewedVisible: edit.ReviewedVisible,
			})
			return err
		},
	}
	return present.Repository(cmd.Context(), present.IO{In: cmd.InOrStdin(), UI: cmd.ErrOrStderr()}, spec)
}
