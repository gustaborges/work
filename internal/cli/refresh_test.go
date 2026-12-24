package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/linkrefresh"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
)

func reportTarget(links map[string]string) []refreshTarget {
	return []refreshTarget{{repo: "repo", context: workcontext.Context{State: &work.State{
		Work:  work.WorkSection{ID: "w1", Slug: "topic"},
		Links: links,
	}}}}
}

func TestRefreshReportSaysLastSeenOnlyForALinkThatWasSeen(t *testing.T) {
	checked := linkrefresh.State{Details: work.LinkDetails{CheckedAt: "2026-01-01T00:00:00Z"}}
	var out bytes.Buffer
	writeRefreshReport(&out, reportTarget(nil), linkrefresh.Plan{}, []linkrefresh.Result{
		{WorkID: "w1", Key: "scm.pull_request", Before: checked, After: checked, Failed: true},
	}, time.Now())
	if got := out.String(); !strings.Contains(got, "not checked") || strings.Contains(got, "last seen") {
		t.Errorf("report = %q", got)
	}
}

func TestRefreshReportEscapesTheReplacedLink(t *testing.T) {
	var out bytes.Buffer
	writeRefreshReport(&out, reportTarget(map[string]string{"k": "https://x/2"}), linkrefresh.Plan{}, []linkrefresh.Result{
		{WorkID: "w1", Key: "k", Before: linkrefresh.State{Value: "https://x/\x1b[2J"}, After: linkrefresh.State{Value: "https://x/2"}},
	}, time.Now())
	if got := out.String(); strings.Contains(got, "\x1b") || !strings.Contains(got, "was ") {
		t.Errorf("report = %q", got)
	}
}

func TestNamingWork(t *testing.T) {
	got := namingWork(diag.Warning{Work: "w1", Summary: "failed"}, reportTarget(nil))
	if got.Summary != "repo  topic: failed" {
		t.Errorf("summary = %q", got.Summary)
	}
	if got := namingWork(diag.Warning{Summary: "failed"}, reportTarget(nil)); got.Summary != "failed" {
		t.Errorf("summary without a Work = %q", got.Summary)
	}
}
