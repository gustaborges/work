package linkrefresh

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/work"
)

// commitLockWait is how long a commit waits for the Work lock, matching the
// archive and resume contention policy.
const commitLockWait = 3 * time.Second

// Result is the outcome of one check.
type Result struct {
	WorkID string
	Key    string
	Before State
	// After is what the snapshot holds now. It equals Before when nothing was
	// written.
	After State
	// Failed means no usable answer arrived or it could not be saved, so the
	// old values stand.
	Failed bool
	// Archived means the Work was archived while it was being checked.
	Archived bool
}

// answer is what one Linker said about one check.
type answer struct {
	linker string
	result ipc.LinkerResult
	failed bool
}

// decision is what a check's answers amount to. A zero value records that
// nothing was found.
type decision struct {
	// value is a link to store: a find, or a replacement of the saved one.
	value string
	// source is the Linker whose value this is.
	source string
	label  string
	status *work.LinkStatus
	failed bool
}

// merge takes, among the answers, the first by qualified name. A newer link
// outranks a description of the saved one, and an error matters only when no
// Linker answered.
func (o Options) merge(check Check, answers []answer) decision {
	answers = slices.Clone(answers)
	slices.SortFunc(answers, func(a, b answer) int { return cmp.Compare(a.linker, b.linker) })
	sent := check.Before.Value

	var winner *answer
	for i := range answers {
		a := &answers[i]
		if a.failed || a.result.Value == "" || a.result.Value == sent {
			continue
		}
		if winner == nil {
			winner = a
		} else if a.result.Value != winner.result.Value {
			o.warn(diag.WarnExtensionResponseInvalid, check.Work.State.Work.ID, a.linker,
				fmt.Sprintf("it answered with a different link than %s, which was used", winner.linker),
				"Disable one of the two plugins with: work plugin disable", nil)
		}
	}
	if winner != nil {
		return decision{value: winner.result.Value, source: winner.linker, label: winner.result.Label, status: winner.result.Status}
	}
	if sent != "" {
		for _, a := range answers {
			r := a.result
			if !a.failed && (r.Label != "" || r.Status != nil) {
				return decision{label: r.Label, status: r.Status}
			}
		}
	}
	return decision{failed: slices.ContainsFunc(answers, func(a answer) bool { return a.failed })}
}

// commit rereads the Work under its lock and applies d only if the link is
// still what was sent and the Work is still active.
func (o Options) commit(ctx context.Context, check Check, d decision) (Result, error) {
	id := check.Work.State.Work.ID
	result := Result{WorkID: id, Key: check.Key, Before: check.Before, After: check.Before, Failed: d.failed}
	if d.failed {
		return result, nil
	}
	current, release, err := extension.LockWork(ctx, o.Home, check.Work, commitLockWait)
	if err != nil {
		if diag.ExitCode(err) == diag.TargetArchived.Code {
			result.Archived = true
			return result, nil
		}
		result.Failed = true
		return result, err
	}
	defer release()
	state := current.State
	now := stateOf(state, check.Key)
	if now.Value != check.Before.Value || (d.value != "" && now.Details.Pinned) {
		// Someone set the link while it was being checked; theirs stands.
		result.Before, result.After = now, now
		return result, nil
	}
	if d.value != "" {
		state.SetLink(check.Key, d.value, false)
	}
	state.RecordCheck(check.Key, d.label, d.status, o.now())
	if err := work.WriteContext(ctx, current.SnapshotPath, state); err != nil {
		result.Failed = true
		return result, err
	}
	result.After = stateOf(state, check.Key)
	if d.value != "" && o.Record != nil {
		entry := projection.Provenance{WorkID: id, Section: "links", Key: check.Key,
			SourceComponent: d.source, SourceOperation: extension.OpDiscover, RecordedAt: o.now().UTC().Format(time.RFC3339)}
		if err := o.Record(current, entry); err != nil && o.Debug != nil {
			o.Debug(fmt.Sprintf("%s: link provenance was not recorded: %v", entry.SourceComponent, err))
		}
	}
	return result, nil
}
