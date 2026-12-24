package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/backlog"
	"github.com/gustaborges/work/internal/backlogstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/pluginid"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/reporef"
	"github.com/gustaborges/work/internal/workhome"
)

// newRepositoryBacklogCmd registers `work repository backlog …`, the
// non-interactive surface of repository backlogs.
func newRepositoryBacklogCmd() *cobra.Command {
	root := group("backlog", "Inspect and personalize repository backlogs")
	root.PersistentFlags().String("repository", "", "repository name, path or URL (default: the current repository)")

	provider := group("provider", "Inspect and configure backlog providers")
	provider.AddCommand(
		leaf("list", "List providers and their status", cobra.NoArgs, backlogProviderList),
		withConfigFlag(leaf("set PROVIDER", "Set a provider's repository settings", cobra.ExactArgs(1), backlogProviderSet)),
	)

	view := group("view", "List and personalize views")
	add := withConfigFlag(leaf("add PROVIDER ID", "Add a custom view (ID starts with custom-)", cobra.ExactArgs(2), backlogViewAdd))
	add.Flags().String("title", "", "view title")
	override := leaf("override VIEW", "Override a preset view's title or settings", cobra.ExactArgs(1), backlogViewOverride)
	override.Flags().String("title", "", "view title")
	override.Flags().String("config", "", "JSON file with view settings")
	view.AddCommand(
		leaf("list", "List effective views", cobra.NoArgs, backlogViewList),
		add, override,
		leaf("hide VIEW", "Hide a preset view", cobra.ExactArgs(1), backlogViewVisibility(true)),
		leaf("show VIEW", "Show a hidden preset view", cobra.ExactArgs(1), backlogViewVisibility(false)),
		leaf("remove VIEW", "Remove a custom view", cobra.ExactArgs(1), backlogViewRemove),
		leaf("order VIEW...", "Order views; unlisted views keep their default order", cobra.MinimumNArgs(1), backlogViewOrder),
		leaf("prefer VIEW", "Open this view next time", cobra.ExactArgs(1), backlogViewPrefer),
	)

	item := group("item", "List backlog items")
	list := leaf("list VIEW", "List one page of a view's items", cobra.ExactArgs(1), backlogItemList)
	list.Flags().Int("limit", backlog.DefaultLimit, "page size, 1-100")
	list.Flags().String("cursor", "", "continuation returned by a previous page")
	list.Flags().String("search", "", "remote search text")
	item.AddCommand(list)

	config := group("config", "Inspect stored settings")
	config.AddCommand(leaf("show", "Show the repository's stored settings without running plugins", cobra.NoArgs, backlogConfigShow))

	reset := leaf("reset", "Delete the repository's settings and preferences", cobra.NoArgs, backlogReset)
	reset.Flags().Bool("yes", false, "skip the confirmation prompt")

	root.AddCommand(provider, view, item, config, reset)
	return root
}

func group(use, short string) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: noArgsUsage, SilenceErrors: true, SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() }}
}

func leaf(use, short string, args cobra.PositionalArgs, run func(*cobra.Command, []string) error) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: args, RunE: run, SilenceErrors: true, SilenceUsage: true}
}

func withConfigFlag(c *cobra.Command) *cobra.Command {
	c.Flags().String("config", "", "JSON file with settings")
	return c
}

// rejectJSON keeps --json to read commands.
func rejectJSON(cmd *cobra.Command) error {
	if cmd.Flags().Changed("json") {
		return diag.New(diag.Usage, "--json is not accepted on a command that changes settings")
	}
	return nil
}

// openBacklog resolves --repository and reads one snapshot. It never
// bootstraps and records no preference.
func openBacklog(cmd *cobra.Command) (*backlog.Service, error) {
	home, err := workhome.Resolve()
	if err != nil {
		return nil, diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	source, _ := cmd.Flags().GetString("repository")
	path, err := backlogRepositoryPath(cmd.Context(), home, present.IO{}, source, false)
	if err != nil {
		return nil, err
	}
	repo, err := backlog.OpenRepository(path)
	if err != nil {
		return nil, err
	}
	return backlog.Open(cmd.Context(), home, repo)
}

// recoverBeforeChange completes an interrupted administrative write, so that
// rerunning a settings command works. Read commands leave it in place.
func recoverBeforeChange(cmd *cobra.Command) error {
	home, err := workhome.Resolve()
	if err != nil {
		return diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	return mutationPreflight(cmd, home)
}

// printProviderStderr shows what failed providers wrote, under WORK_DEBUG only.
func printProviderStderr(ui io.Writer, providers []backlog.Provider) {
	if os.Getenv("WORK_DEBUG") == "" {
		return
	}
	for _, p := range providers {
		if p.Diagnostic != "" && p.Stderr != "" {
			fmt.Fprintf(ui, "%s stderr: %s\n", p.Owner.Component, p.Stderr)
		}
	}
}

// discoverViews is openBacklog followed by live discovery.
func discoverViews(cmd *cobra.Command) (*backlog.Service, []backlog.Provider, []backlog.View, error) {
	svc, err := openBacklog(cmd)
	if err != nil {
		return nil, nil, nil, err
	}
	providers, err := svc.Discover(cmd.Context())
	if err != nil {
		return nil, nil, nil, err
	}
	printProviderStderr(cmd.ErrOrStderr(), providers)
	return svc, providers, backlog.EffectiveViews(providers, svc.Record), nil
}

func findProvider(providers []backlog.Provider, ref string) (backlog.Provider, error) {
	for _, p := range providers {
		if p.Owner.Component == ref {
			if p.Status != ipc.BacklogApplicable && p.Status != ipc.BacklogConfigurationInvalid {
				return p, diag.Newf(diag.BacklogUnavailable, "provider %s is %s", ref, p.Status)
			}
			return p, nil
		}
	}
	return backlog.Provider{}, diag.Newf(diag.BacklogUnavailable, "no enabled backlog provider %q; see `work repository backlog provider list`", ref)
}

// findView reports why the owning provider offers no views rather than only
// that the view is missing.
func findView(providers []backlog.Provider, views []backlog.View, id string) (backlog.View, error) {
	for _, v := range views {
		if v.ID() == id {
			return v, nil
		}
	}
	for _, p := range providers {
		if p.Diagnostic != "" && strings.HasPrefix(id, p.Owner.Component+"/") {
			return backlog.View{}, diag.Newf(diag.BacklogUnavailable, "provider %s is %s: %s", p.Owner.Component, p.Status, p.Diagnostic)
		}
	}
	return backlog.View{}, diag.Newf(diag.BacklogUnavailable, "no view %q; see `work repository backlog view list`", id)
}

func readSettings(path string) (json.RawMessage, error) {
	if path == "" {
		return nil, diag.New(diag.Usage, "--config FILE is required")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, diag.Wrap(diag.Usage, err, "cannot read the settings file")
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, diag.New(diag.Usage, "the settings file is empty")
	}
	return b, nil
}

type providerRow struct {
	Provider         string          `json:"provider"`
	RegistrationID   string          `json:"registration_id"`
	DisplayName      string          `json:"display_name"`
	Status           string          `json:"status"`
	Diagnostic       string          `json:"diagnostic,omitempty"`
	RepositorySchema json.RawMessage `json:"repository_schema,omitempty"`
	ViewSchema       json.RawMessage `json:"view_schema,omitempty"`
	CustomViews      bool            `json:"custom_views"`
}

func providerRows(providers []backlog.Provider) []providerRow {
	rows := []providerRow{}
	for _, p := range providers {
		rows = append(rows, providerRow{p.Owner.Component, p.Owner.RegistrationID, p.Label, p.Status, p.Diagnostic,
			p.Response.RepositorySchema, p.Response.ViewSchema, p.Response.CustomViews})
	}
	return rows
}

func backlogProviderList(cmd *cobra.Command, _ []string) error {
	_, providers, _, err := discoverViews(cmd)
	if err != nil {
		return err
	}
	if cmd.Flags().Changed("json") {
		return printJSON(cmd, map[string]any{"providers": providerRows(providers)})
	}
	for _, p := range providers {
		fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", p.Owner.Component, p.Status, p.Diagnostic)
	}
	return nil
}

type viewRow struct {
	View         string          `json:"view"`
	Title        string          `json:"title"`
	Config       json.RawMessage `json:"config,omitempty"`
	RemoteSearch bool            `json:"remote_search"`
	Custom       bool            `json:"custom"`
	Hidden       bool            `json:"hidden"`
	Invalid      string          `json:"invalid,omitempty"`
	Preferred    bool            `json:"preferred"`
	LastUsed     bool            `json:"last_used"`
}

func backlogViewList(cmd *cobra.Command, _ []string) error {
	svc, providers, views, err := discoverViews(cmd)
	if err != nil {
		return err
	}
	usable := slices.ContainsFunc(providers, func(p backlog.Provider) bool { return p.Status == ipc.BacklogApplicable })
	if len(views) == 0 && !usable {
		return unavailableBacklog(providers, views)
	}
	if cmd.Flags().Changed("json") {
		rows := []viewRow{}
		is := func(ref *backlogstate.ViewRef, v backlog.View) bool { return ref != nil && *ref == v.Ref }
		for _, v := range views {
			rows = append(rows, viewRow{v.ID(), v.Title, v.Config, v.RemoteSearch, v.Custom, v.Hidden, v.Invalid,
				is(svc.Record.Preferred, v), is(svc.Record.LastUsed, v)})
		}
		return printJSON(cmd, map[string]any{"views": rows, "providers": providerRows(providers)})
	}
	for _, v := range views {
		state := ""
		switch {
		case v.Hidden:
			state = "hidden"
		case v.Invalid != "":
			state = "invalid"
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", v.ID(), v.Title, state)
	}
	for _, p := range providers {
		if p.Diagnostic != "" {
			fmt.Fprintf(cmd.ErrOrStderr(), "note: %s: %s\n", p.Owner.Component, p.Diagnostic)
		}
	}
	return nil
}

func backlogItemList(cmd *cobra.Command, args []string) error {
	svc, providers, views, err := discoverViews(cmd)
	if err != nil {
		return err
	}
	v, err := findView(providers, views, args[0])
	if err != nil {
		return err
	}
	limit, _ := cmd.Flags().GetInt("limit")
	cursor, _ := cmd.Flags().GetString("cursor")
	search, _ := cmd.Flags().GetString("search")
	page, err := svc.ListPage(cmd.Context(), v, limit, cursor, search)
	if err != nil {
		return err
	}
	if cmd.Flags().Changed("json") {
		out := map[string]any{"view": v.ID(), "items": page.Items}
		if page.Next != "" {
			out["next_cursor"] = page.Next
		}
		return printJSON(cmd, out)
	}
	for _, it := range page.Items {
		fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", it.ID, it.Title, it.URL)
	}
	if page.Next != "" {
		fmt.Fprintf(cmd.ErrOrStderr(), "note: more items; continue with --cursor %s\n", page.Next)
	}
	return nil
}

// backlogConfigShow reads stored settings only: no plugin runs, no lock is
// taken and nothing is created.
func backlogConfigShow(cmd *cobra.Command, _ []string) error {
	source, _ := cmd.Flags().GetString("repository")
	if source == "" {
		source = currentRepository()
	}
	if source == "" {
		return diag.New(diag.Usage, "pass --repository PATH or run inside a Git repository")
	}
	path, err := reporef.ValidatePath(source)
	if err != nil {
		return err
	}
	repo, err := backlog.OpenRepository(path)
	if err != nil {
		return err
	}
	_, snapshot, err := readAdministration(cmd.Context())
	if err != nil {
		return err
	}
	record := snapshot.Backlogs.Repositories[repo.Key]
	if cmd.Flags().Changed("json") {
		return printJSON(cmd, map[string]any{"repository": repo.Key, "settings": record, "dormant": dormantOwners(snapshot, record)})
	}
	b, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), string(b))
	for _, o := range dormantOwners(snapshot, record) {
		fmt.Fprintf(cmd.ErrOrStderr(), "note: settings of %s are dormant: that registration is not installed and enabled\n", o.Component)
	}
	return nil
}

// dormantOwners lists the owners of stored settings that no enabled component
// matches.
func dormantOwners(s *adminstate.Snapshot, r backlogstate.Record) []backlogstate.Owner {
	owners := []backlogstate.Owner{}
	for _, p := range r.Providers {
		owners = append(owners, p.Owner)
	}
	for _, o := range r.Overrides {
		owners = append(owners, o.Owner)
	}
	for _, c := range r.Custom {
		owners = append(owners, c.Owner)
	}
	for _, v := range append(slices.Clone(r.Hidden), r.Order...) {
		owners = append(owners, v.Owner)
	}
	for _, v := range []*backlogstate.ViewRef{r.Preferred, r.LastUsed} {
		if v != nil {
			owners = append(owners, v.Owner)
		}
	}
	live := map[backlogstate.Owner]bool{}
	for _, c := range (&backlog.Service{Registry: s.Registry}).Components() {
		p, _ := s.Registry.PackageByProvider(c.Provider)
		live[backlogstate.Owner{Component: c.QualifiedName(), RegistrationID: p.Provenance.RegistrationID}] = true
	}
	out := []backlogstate.Owner{}
	for _, o := range owners {
		if !live[o] && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// publish applies one settings change and acknowledges it.
func publish(cmd *cobra.Command, svc *backlog.Service, operation string, owners []backlogstate.Owner, change func(*backlogstate.Record)) error {
	err := svc.Apply(cmd.Context(), "work repository backlog "+operation, owners, func(r *backlogstate.Record) error {
		change(r)
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "Backlog settings saved.")
	return nil
}

func backlogProviderSet(cmd *cobra.Command, args []string) error {
	if err := rejectJSON(cmd); err != nil {
		return err
	}
	file, _ := cmd.Flags().GetString("config")
	raw, err := readSettings(file)
	if err != nil {
		return err
	}
	if err := recoverBeforeChange(cmd); err != nil {
		return err
	}
	svc, providers, _, err := discoverViews(cmd)
	if err != nil {
		return err
	}
	p, err := findProvider(providers, args[0])
	if err != nil {
		return err
	}
	if _, err := p.RepoSchema.Apply(raw); err != nil {
		return backlog.Invalid("invalid provider settings: %v", err)
	}
	return publish(cmd, svc, "provider set", []backlogstate.Owner{p.Owner}, func(r *backlogstate.Record) {
		r.Providers = backlog.Upsert(r.Providers, backlogstate.ProviderSettings{Owner: p.Owner, Config: raw},
			func(e backlogstate.ProviderSettings) bool { return e.Owner == p.Owner })
	})
}

func backlogViewAdd(cmd *cobra.Command, args []string) error {
	if err := rejectJSON(cmd); err != nil {
		return err
	}
	id := args[1]
	title, _ := cmd.Flags().GetString("title")
	if !strings.HasPrefix(id, "custom-") || pluginid.ValidateName(id) != nil {
		return diag.New(diag.Usage, "a custom view ID starts with custom- and is a portable name")
	}
	if strings.TrimSpace(title) == "" {
		return diag.New(diag.Usage, "--title is required")
	}
	file, _ := cmd.Flags().GetString("config")
	raw, err := readSettings(file)
	if err != nil {
		return err
	}
	if err := recoverBeforeChange(cmd); err != nil {
		return err
	}
	svc, providers, _, err := discoverViews(cmd)
	if err != nil {
		return err
	}
	p, err := findProvider(providers, args[0])
	if err != nil {
		return err
	}
	if !p.Response.CustomViews {
		return backlog.Invalid("provider %s does not support custom views", args[0])
	}
	if _, err := p.ViewSchema.Apply(raw); err != nil {
		return backlog.Invalid("invalid view settings: %v", err)
	}
	ref := backlogstate.ViewRef{Owner: p.Owner, View: id}
	if slices.ContainsFunc(svc.Record.Custom, func(c backlogstate.CustomView) bool { return c.ViewRef == ref }) {
		return backlog.Invalid("view %s already exists", id)
	}
	return publish(cmd, svc, "view add", []backlogstate.Owner{p.Owner}, func(r *backlogstate.Record) {
		r.Custom = append(r.Custom, backlogstate.CustomView{ViewRef: ref, Title: title, Config: raw})
	})
}

// selectView discovers and returns the named view of a current registration.
func selectView(cmd *cobra.Command, id string) (*backlog.Service, backlog.View, []backlog.View, error) {
	if err := rejectJSON(cmd); err != nil {
		return nil, backlog.View{}, nil, err
	}
	if err := recoverBeforeChange(cmd); err != nil {
		return nil, backlog.View{}, nil, err
	}
	svc, providers, views, err := discoverViews(cmd)
	if err != nil {
		return nil, backlog.View{}, nil, err
	}
	v, err := findView(providers, views, id)
	return svc, v, views, err
}

func backlogViewOverride(cmd *cobra.Command, args []string) error {
	title, _ := cmd.Flags().GetString("title")
	file, _ := cmd.Flags().GetString("config")
	if title == "" && file == "" {
		return diag.New(diag.Usage, "pass --title, --config or both")
	}
	var raw json.RawMessage
	if file != "" {
		var err error
		if raw, err = readSettings(file); err != nil {
			return err
		}
	}
	svc, v, _, err := selectView(cmd, args[0])
	if err != nil {
		return err
	}
	if v.Custom {
		return backlog.Invalid("override applies to preset views; remove and add a custom view instead")
	}
	next := backlogstate.Override{ViewRef: v.Ref}
	for _, o := range svc.Record.Overrides {
		if o.ViewRef == v.Ref {
			next = o
		}
	}
	if title != "" {
		next.Title = title
	}
	if raw != nil {
		next.Config = raw
	}
	var preset json.RawMessage
	for _, d := range v.Provider.Response.Views {
		if d.ID == v.Ref.View {
			preset = d.Config
		}
	}
	if _, err := v.Provider.ViewSchema.Apply(preset, next.Config); err != nil {
		return backlog.Invalid("invalid view settings: %v", err)
	}
	return publish(cmd, svc, "view override", []backlogstate.Owner{v.Ref.Owner}, func(r *backlogstate.Record) {
		r.Overrides = backlog.Upsert(r.Overrides, next, func(o backlogstate.Override) bool { return o.ViewRef == next.ViewRef })
	})
}

func backlogViewVisibility(hide bool) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		svc, v, _, err := selectView(cmd, args[0])
		if err != nil {
			return err
		}
		if v.Custom {
			return backlog.Invalid("custom views are removed, not hidden")
		}
		operation := "view show"
		if hide {
			operation = "view hide"
		}
		return publish(cmd, svc, operation, []backlogstate.Owner{v.Ref.Owner}, func(r *backlogstate.Record) {
			r.Hidden = slices.DeleteFunc(r.Hidden, func(ref backlogstate.ViewRef) bool { return ref == v.Ref })
			if hide {
				r.Hidden = append(r.Hidden, v.Ref)
			}
		})
	}
}

func backlogViewRemove(cmd *cobra.Command, args []string) error {
	svc, v, _, err := selectView(cmd, args[0])
	if err != nil {
		return err
	}
	if !v.Custom {
		return backlog.Invalid("only custom views can be removed; hide a preset instead")
	}
	return publish(cmd, svc, "view remove", []backlogstate.Owner{v.Ref.Owner}, func(r *backlogstate.Record) {
		same := func(ref backlogstate.ViewRef) bool { return ref == v.Ref }
		r.Custom = slices.DeleteFunc(r.Custom, func(c backlogstate.CustomView) bool { return c.ViewRef == v.Ref })
		r.Order = slices.DeleteFunc(r.Order, same)
		if r.Preferred != nil && same(*r.Preferred) {
			r.Preferred = nil
		}
		if r.LastUsed != nil && same(*r.LastUsed) {
			r.LastUsed = nil
		}
	})
}

func backlogViewOrder(cmd *cobra.Command, args []string) error {
	if err := rejectJSON(cmd); err != nil {
		return err
	}
	if err := recoverBeforeChange(cmd); err != nil {
		return err
	}
	svc, providers, views, err := discoverViews(cmd)
	if err != nil {
		return err
	}
	var refs []backlogstate.ViewRef
	var owners []backlogstate.Owner
	for _, id := range args {
		v, err := findView(providers, views, id)
		if err != nil {
			return err
		}
		if v.Hidden || slices.Contains(refs, v.Ref) {
			return backlog.Invalid("order takes distinct visible views; check %s", id)
		}
		refs, owners = append(refs, v.Ref), append(owners, v.Ref.Owner)
	}
	return publish(cmd, svc, "view order", owners, func(r *backlogstate.Record) {
		next := slices.Clone(refs)
		// Entries with no visible view now may belong to a dormant or failing
		// provider, whose settings are kept.
		for _, old := range r.Order {
			if !slices.ContainsFunc(views, func(v backlog.View) bool { return v.Ref == old && !v.Hidden }) {
				next = append(next, old)
			}
		}
		r.Order = next
	})
}

func backlogViewPrefer(cmd *cobra.Command, args []string) error {
	svc, v, _, err := selectView(cmd, args[0])
	if err != nil {
		return err
	}
	if !v.Available() {
		return backlog.Invalid("view %s is hidden or invalid", args[0])
	}
	return publish(cmd, svc, "view prefer", []backlogstate.Owner{v.Ref.Owner}, func(r *backlogstate.Record) {
		ref := v.Ref
		r.Preferred, r.LastUsed = &ref, &ref
	})
}

func backlogReset(cmd *cobra.Command, _ []string) error {
	if err := rejectJSON(cmd); err != nil {
		return err
	}
	yes, _ := cmd.Flags().GetBool("yes")
	if !yes && !present.IsInteractive() {
		return diag.New(diag.Usage, "pass --yes to reset without a terminal")
	}
	if err := recoverBeforeChange(cmd); err != nil {
		return err
	}
	svc, err := openBacklog(cmd)
	if err != nil {
		return err
	}
	if !yes {
		ok, err := present.Confirm(cmd.Context(), present.IO{In: cmd.InOrStdin(), UI: cmd.ErrOrStderr()}, present.ConfirmSpec{
			Title: "Reset backlog settings", Impact: "Deletes every backlog setting and preference of " + svc.Repo.Context.Name + ".",
			Accept: "Reset", Reject: "Cancel",
		})
		if err != nil {
			return err
		}
		if !ok {
			return diag.New(diag.Cancelled, "cancelled")
		}
	}
	if err := svc.Reset(cmd.Context()); err != nil {
		return err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "Backlog settings reset.")
	return nil
}
