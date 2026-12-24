package present

import (
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/gustaborges/work/internal/present/theme"
)

func rowFrame(width int, color bool) baseFrame {
	cap := theme.Capability{}
	if color {
		cap = theme.Capability{ColorEnabled: true, Interactive: true, Profile: colorprofile.TrueColor}
	}
	return baseFrame{cap: cap, th: theme.New(cap, true), w: width, h: 24}
}

func TestWorkRowLayout(t *testing.T) {
	link := workRow{focused: true, name: "repo_work  automatic-link-discovery-2", detail: "12 minutes ago • feature/automatic-link-discovery-2", column: Column{Label: "#433", Status: "open", Tone: ToneSuccess}}
	dirty := workRow{checkable: true, name: "repo_realizzo-plus  calculator", detail: "3 days ago • feature/calculator", column: Column{Label: "!87", Status: "draft"}, warning: "! Uncommitted changes"}
	blank := workRow{name: "repo  topic", detail: "now • topic"}

	golden := map[int][]string{
		100: {
			"❯ repo_work  automatic-link-discovery-2                           #433 open",
			"  12 minutes ago • feature/automatic-link-discovery-2",
			"  [ ] repo_realizzo-plus  calculator                              !87  draft",
			"      3 days ago • feature/calculator                             ! Uncommitted changes",
			"  repo  topic",
			"  now • topic",
		},
		88: {
			"❯ repo_work  automatic-link-discovery-2                           #433 open",
			"  12 minutes ago • feature/automatic-link-discovery-2",
			"  [ ] repo_realizzo-plus  calculator                              !87  draft",
			"      3 days ago • feature/calculator                             ! Uncommitted changes",
			"  repo  topic",
			"  now • topic",
		},
		70: {
			"❯ repo_work  automatic-link-discovery-2         #433 open",
			"  12 minutes ago • feature/automatic-link-dis…",
			"  [ ] repo_realizzo-plus  calculator            !87  draft",
			"      3 days ago • feature/calculator           ! Uncommitted changes",
			"  repo  topic",
			"  now • topic",
		},
		64: {
			"❯ repo_work  automatic-link-discovery-2",
			"  #433 open • 12 minutes ago • feature/automatic-link-discovery…",
			"  [ ] repo_realizzo-plus  calculator",
			"      !87 draft • 3 days ago • feature/calculator",
			"      ! Uncommitted changes",
			"  repo  topic",
			"  now • topic",
		},
		40: {
			"❯ repo_work  automatic-link-discovery-2",
			"  #433 open • 12 minutes ago • feature/…",
			"  [ ] repo_realizzo-plus  calculator",
			"      !87 draft • 3 days ago • feature/…",
			"      ! Uncommitted changes",
			"  repo  topic",
			"  now • topic",
		},
	}
	for width, want := range golden {
		for _, color := range []bool{false, true} {
			m := rowFrame(width, color)
			var got []string
			for _, r := range []workRow{link, dirty, blank} {
				lines := m.workRowLines(r)
				if len(lines) != workRowHeight(width, r.warning) {
					t.Errorf("width %d: %d lines, height says %d", width, len(lines), workRowHeight(width, r.warning))
				}
				got = append(got, lines...)
			}
			for i, line := range got {
				if w := ansi.StringWidth(line); w > width {
					t.Errorf("width %d color %v: line %d is %d cells", width, color, i, w)
				}
				got[i] = strings.TrimRight(ansi.Strip(line), " ")
			}
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("width %d color %v:\n%s\nwant:\n%s", width, color, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
	}
}

func TestWorkRowColorsOnlyTheStatusWord(t *testing.T) {
	m := rowFrame(88, true)
	line := m.workRowLines(workRow{name: "n", detail: "d", column: Column{Label: "#1", Status: "closed", Tone: ToneDanger}})[0]
	if !strings.Contains(line, m.th.Danger.Render("closed")) || strings.Contains(line, m.th.Danger.Render("#1")) {
		t.Errorf("line = %q", line)
	}
	if plain := rowFrame(88, false).workRowLines(workRow{name: "n", column: Column{Status: "closed", Tone: ToneDanger}})[0]; strings.Contains(plain, "\x1b") {
		t.Errorf("styled without color: %q", plain)
	}
}

func TestWorkRowColumnTruncatesAndAligns(t *testing.T) {
	m := rowFrame(88, false)
	long := m.workRowLines(workRow{name: "n", column: Column{Label: "#123456", Status: strings.Repeat("x", 30)}})[0]
	if ansi.StringWidth(long) != 88 || !strings.HasSuffix(long, "…") {
		t.Errorf("long column = %q", long)
	}
	statusOnly := m.workRowLines(workRow{name: "n", column: Column{Status: "open"}})[0]
	if i := strings.Index(statusOnly, "open"); ansi.StringWidth(statusOnly[:i]) != 88-workColumnWidth+workLabelWidth+1 {
		t.Errorf("status without label = %q", statusOnly)
	}
}

func TestTruncatedNameKeepsTheDisambiguatingID(t *testing.T) {
	name := "repository-with-a-long-name  a-rather-long-slug  (01ABCD)"
	for _, width := range []int{40, 80} {
		line := rowFrame(width, false).workRowLines(workRow{name: name, detail: "d"})[0]
		if !strings.Contains(line, "(01ABCD)") {
			t.Errorf("width %d: %q", width, line)
		}
	}
}
