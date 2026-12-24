package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/spf13/cobra"
)

// statusView is a transient presentation of saved canonical context.
type statusView struct {
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Branch   string            `json:"branch"`
	Location string            `json:"location"`
	Links    map[string]string `json:"links"`
	// StartMode and the points below are machine output only. The commits are
	// absent when not recorded.
	StartMode  string `json:"start_mode"`
	BaseBranch string `json:"base_branch"`
	BaseCommit string `json:"base_commit,omitempty"`
	HeadCommit string `json:"head_commit,omitempty"`
	// LinkDetails is absent when nothing was ever checked.
	LinkDetails map[string]work.LinkDetails `json:"link_details,omitempty"`
}

func newStatusCmd() *cobra.Command {
	var machine bool
	cmd := &cobra.Command{
		Use:   "status [WORK]",
		Short: "Inspect saved context for the current or named Work",
		Long:  "Inspect saved context for the current or named Work.\n\nWORK is a Work id or a path inside a Work.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return diag.New(diag.Usage, "use `work status [WORK] [--json]` with at most one complete Work id")
			}
			return nil
		},
		SilenceErrors: true, SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && args[0] == "" {
				return diag.New(diag.TargetNotFound, "no Work has an empty id; enter a Work directory or supply its complete id")
			}
			target := ""
			if len(args) == 1 {
				target = args[0]
			}
			c, err := resolveContext(cmd.Context(), target)
			if err != nil {
				if d, ok := errors.AsType[*diag.Error](err); ok && d.Category == diag.TargetNotFound {
					return diag.Wrap(diag.TargetNotFound, err, "no Work found; enter a Work directory or pass its complete id to `work status`").WithHint("For a Work in an old workspace, enter its directory and retry.")
				}
				return err
			}
			jsonOutput := machine
			if !cmd.Flags().Changed("json") {
				jsonOutput, _ = cmd.Root().PersistentFlags().GetBool("json")
			}
			data, err := serializeStatus(c, jsonOutput)
			if err != nil {
				return err
			}
			if err := cmd.Context().Err(); err != nil {
				return diag.Wrap(diag.Cancelled, err, "status cancelled")
			}
			_, err = cmd.OutOrStdout().Write(data)
			return err
		},
	}
	// This local visible flag shadows the hidden inherited read flag.
	cmd.Flags().BoolVar(&machine, "json", false, "emit saved context as JSON")
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return diag.Wrap(diag.Usage, err, "invalid status option; use `work status [WORK] [--json]`")
	})
	return cmd
}

func serializeStatus(c workcontext.Context, machine bool) ([]byte, error) {
	location := c.WorktreePath
	if location == "" {
		location = c.WorkDir
	}
	links := c.State.Links
	if links == nil {
		links = map[string]string{}
	}
	v := statusView{ID: c.State.Work.ID, Status: c.State.Work.Status, Branch: c.State.Work.Branch, Location: location, Links: links, LinkDetails: c.State.LinkDetails,
		StartMode: c.State.Work.StartMode, BaseBranch: c.State.Work.BaseBranch, BaseCommit: c.State.Work.BaseCommit, HeadCommit: c.State.Work.HeadCommit}
	if machine {
		b, err := json.Marshal(v)
		return append(b, '\n'), err
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "work: id %s\nwork: status %s\nwork: branch %s\nwork: path %s\n", statusText(v.ID), statusText(v.Status), statusText(v.Branch), statusText(v.Location))
	keys := make([]string, 0, len(v.Links))
	for key := range v.Links {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		out.WriteString("work: links none\n")
	}
	for _, key := range keys {
		fmt.Fprintf(&out, "work: link %s %s\n", statusText(key), statusText(v.Links[key]))
		if line := linkStatusLine(v.LinkDetails[key]); line != "" {
			fmt.Fprintf(&out, "work: link-status %s %s\n", statusText(key), line)
		}
	}
	return out.Bytes(), nil
}

// linkStatusLine renders what was saved about a link, or "" when nothing but
// the check time is known and there is nothing to report.
func linkStatusLine(d work.LinkDetails) string {
	var parts []string
	if d.Label != "" {
		parts = append(parts, d.Label)
	}
	if d.Status != nil {
		parts = append(parts, d.Status.Text)
	}
	if d.CheckedAt != "" {
		parts = append(parts, "(checked "+d.CheckedAt+")")
	}
	return statusText(strings.Join(parts, " "))
}

// statusText keeps each human record on one terminal-safe line without
// truncation. JSON serialization preserves the original saved text separately.
func statusText(value string) string {
	for _, r := range value {
		if !unicode.IsPrint(r) {
			return strconv.Quote(value)
		}
	}
	return value
}
