package linkrefresh

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
)

// maxProcesses bounds how many Linker processes run at once.
const maxProcesses = 4

// Options configures Run. Every callback may be nil and is called on the
// goroutine that called Run.
type Options struct {
	Home workhome.Home
	// LockWait bounds the wait for the administrative lock.
	LockWait time.Duration
	// Record stores where a new or replaced link came from. A failure is passed
	// to Debug and does not undo the link.
	Record func(workcontext.Context, projection.Provenance) error
	// Running reports that a run of component started.
	Running func(component string)
	// Done reports one check once every Linker asked about it has finished.
	Done func(Result)
	Warn func(diag.Warning)
	// Debug receives internal notes meant only for WORK_DEBUG output.
	Debug func(string)
	// Now defaults to time.Now.
	Now func() time.Time
}

func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

// Report summarizes a Run.
type Report struct {
	// Failed means some run, item or save failed; the warnings say which.
	Failed bool
}

// event is what a worker tells the collector: that a run started, or how it
// ended.
type event struct {
	batch   batch
	started bool
	answers ipc.LinkerAnswers
	result  ipc.Result
	err     error
}

// Run starts the planned Linkers, at most four at a time, holding the
// administrative lock so no plugin is replaced under a running process. Each
// check is saved under its Work lock as soon as every Linker asked about it has
// finished. Cancelling ctx kills the running processes, keeps what was already
// saved and returns an error wrapping ctx.Err().
func Run(ctx context.Context, plan Plan, o Options) (Report, error) {
	var report Report
	if len(plan.batches) == 0 {
		return report, ctx.Err()
	}
	err := adminstate.WithInvocations(ctx, o.Home, plan.components(), o.LockWait, func(*registry.Registry) error {
		report = o.collect(ctx, plan, o.start(ctx, plan))
		return nil
	})
	if ctx.Err() != nil {
		return report, diag.Wrap(diag.Cancelled, ctx.Err(), "refresh cancelled; finished checks were saved")
	}
	return report, err
}

// start launches the workers and returns their events, closed when all are done.
func (o Options) start(ctx context.Context, plan Plan) <-chan event {
	jobs := make(chan batch, len(plan.batches))
	for _, b := range plan.batches {
		jobs <- b
	}
	close(jobs)
	events := make(chan event)
	var workers sync.WaitGroup
	for range min(maxProcesses, len(plan.batches)) {
		workers.Go(func() {
			for b := range jobs {
				if ctx.Err() != nil {
					return
				}
				events <- event{batch: b, started: true}
				answers, result, err := ipc.InvokeLinker(ctx, b.component.Target(o.Home.PluginsDir()), b.input())
				events <- event{batch: b, answers: answers, result: result, err: err}
			}
		})
	}
	go func() {
		workers.Wait()
		close(events)
	}()
	return events
}

// collect merges the answers per check and commits each completed one. It runs
// on a single goroutine, so commits never race each other.
func (o Options) collect(ctx context.Context, plan Plan, events <-chan event) Report {
	var report Report
	answers := make([][]answer, len(plan.Checks))
	for e := range events {
		name := e.batch.component.QualifiedName()
		if e.started {
			if o.Running != nil {
				o.Running(name)
			}
			continue
		}
		// A run cut short by cancellation says nothing about its items.
		if e.err != nil && ctx.Err() != nil {
			continue
		}
		if e.err != nil {
			report.Failed = true
			o.warnRun(plan, e)
		}
		for i, it := range e.batch.items {
			check := plan.Checks[it.check]
			got := answer{linker: name}
			id := strconv.Itoa(i + 1)
			switch invalid := e.answers.Invalid[id]; {
			case e.err != nil:
				got.failed = true
			case invalid != nil:
				got.failed = true
				report.Failed = true
				o.warn(diag.WarnExtensionResponseInvalid, check.Work.State.Work.ID, name,
					"its answer could not be used; the saved values were kept",
					"This is a bug in the plugin, not something fixable from the command line.", invalid)
			default:
				got.result = e.answers.Results[id]
				if got.result.Error != "" {
					got.failed = true
					report.Failed = true
					o.warn(diag.WarnExtensionFailed, check.Work.State.Work.ID, name,
						"it could not check the link; the saved values were kept",
						"Run it again with WORK_DEBUG=1 to see why.",
						&extension.Failure{ExitCode: e.result.ExitCode, Stderr: e.result.Stderr, Err: errors.New(got.result.Error)})
				}
			}
			answers[it.check] = append(answers[it.check], got)
			if len(answers[it.check]) < check.asked {
				continue
			}
			// Finished results are saved even if the interrupt arrives now.
			result, err := o.commit(context.WithoutCancel(ctx), check, o.merge(check, answers[it.check]))
			if err != nil {
				report.Failed = true
				o.warn(diag.WarnExtensionPersistFailed, check.Work.State.Work.ID, name,
					"Work could not save the answer; the saved values were kept",
					"Check that the Work's directory is writable, then run `work refresh` again.", err)
			}
			if o.Done != nil {
				o.Done(result)
			}
		}
	}
	return report
}

// warnRun reports a failed run once, naming the Work when it covered only one.
func (o Options) warnRun(plan Plan, e event) {
	work := plan.Checks[e.batch.items[0].check].Work.State.Work.ID
	for _, it := range e.batch.items[1:] {
		if plan.Checks[it.check].Work.State.Work.ID != work {
			work = ""
			break
		}
	}
	token := extension.FailureToken(e.err, e.result)
	var summary, hint string
	switch token {
	case diag.WarnExtensionFailed:
		summary, hint = "it exited unsuccessfully; the saved values were kept", "Run it again with WORK_DEBUG=1 to see why."
	case diag.WarnExtensionResponseInvalid:
		summary, hint = "it returned a response Work could not use; the saved values were kept", "This is a bug in the plugin, not something fixable from the command line."
	default:
		summary, hint = "it could not be started; the saved values were kept", "Check that the plugin is still installed with: work plugin list"
	}
	o.warn(token, work, e.batch.component.QualifiedName(), summary, hint,
		&extension.Failure{ExitCode: e.result.ExitCode, Stderr: e.result.Stderr, Err: e.err})
}

func (o Options) warn(token, work, component, summary, hint string, cause error) {
	if o.Warn != nil {
		o.Warn(diag.NewWarning(token, work, component, Operation, summary).WithHint(hint).WithCause(cause))
	}
}
