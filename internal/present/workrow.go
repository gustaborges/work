package present

import (
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Tone picks the color of a status word. The word carries the meaning; without
// color nothing is lost.
type Tone string

const (
	ToneNeutral Tone = "neutral"
	ToneInfo    Tone = "info"
	ToneSuccess Tone = "success"
	ToneWarning Tone = "warning"
	ToneDanger  Tone = "danger"
)

// Column is the right-hand column of a two-line row: a short label followed by a
// status word. Both must already be safe for terminal display. The zero value
// leaves the column blank.
type Column struct {
	Label, Status string
	Tone          Tone
	// URL is the address behind the row. It is never drawn or searched.
	URL string
}

func (c Column) text() string { return strings.TrimSpace(c.Label + " " + c.Status) }

// RowUpdate replaces the column of one row of an open list, named by the ID of
// its Option or PickerItem.
type RowUpdate struct {
	ID     string
	Column Column
}

// waitForRow delivers the next update as a message. The list asks again after
// each one; a closed or nil channel ends the chain.
func waitForRow(updates <-chan RowUpdate) tea.Cmd {
	if updates == nil {
		return nil
	}
	return func() tea.Msg {
		if u, ok := <-updates; ok {
			return u
		}
		return nil
	}
}

const (
	workRowMaxWidth = 88
	// workColumnWidth fits a label, a status word and the archive warning.
	workColumnWidth = 22
	workLabelWidth  = 4
	// workRowNarrow is the width below which the column moves to line two.
	workRowNarrow = 65
)

// workRow is one entry of the resume or archive list.
type workRow struct {
	focused, checkable, checked bool
	name, detail                string
	column                      Column
	warning                     string
}

// workRowHeight is how many lines workRowLines returns at width.
func workRowHeight(width int, warning string) int {
	if width < workRowNarrow && warning != "" {
		return 3
	}
	return 2
}

// workRowLines lays out a row: the name with the column at its right, and the
// detail below with the warning at its right. A narrow terminal folds the column
// into the second line and gives the warning a line of its own. The column keeps
// its position whether or not it has content, so nothing moves when it arrives.
func (m baseFrame) workRowLines(r workRow) []string {
	lead := []styledSegment{m.marker(r.focused)}
	indent := MarkerSlot
	if r.checkable {
		box := styledSegment{"[ ] ", m.th.Muted}
		if r.checked {
			box = styledSegment{"[x] ", m.th.Primary}
		}
		lead = append(lead, box)
		indent += CheckboxSlot
	}
	pad := func(n int) styledSegment { return styledSegment{strings.Repeat(" ", max(0, n)), m.th.Text} }

	width := max(1, m.w)
	if width < workRowNarrow {
		textWidth := max(1, width-indent)
		second := []styledSegment{pad(indent)}
		if r.column.text() != "" {
			column := m.columnSegments(r.column, false, textWidth)
			second = append(append(second, column...), styledSegment{TruncTail(" • "+r.detail, textWidth-segmentsWidth(column)), m.th.Muted})
		} else {
			second = append(second, styledSegment{TruncTail(r.detail, textWidth), m.th.Muted})
		}
		out := []string{
			m.line(r.focused, append(lead, styledSegment{truncName(r.name, textWidth), m.titleStyle(r.focused)})...),
			m.line(r.focused, second...),
		}
		if r.warning != "" {
			out = append(out, m.line(r.focused, pad(indent), styledSegment{TruncTail(r.warning, textWidth), m.th.Warning}))
		}
		return out
	}

	start := min(width, workRowMaxWidth) - workColumnWidth
	textWidth := max(1, start-indent-2)
	// withRight places right at the column, after a left part ending at used.
	withRight := func(left []styledSegment, used int, right []styledSegment) string {
		if len(right) > 0 {
			left = append(append(left, pad(start-used)), right...)
		}
		return m.line(r.focused, left...)
	}
	name := truncName(r.name, textWidth)
	detail := TruncTail(r.detail, textWidth)
	var column, warning []styledSegment
	if r.column.text() != "" {
		column = m.columnSegments(r.column, true, workColumnWidth)
	}
	if r.warning != "" {
		warning = []styledSegment{{TruncTail(r.warning, workColumnWidth), m.th.Warning}}
	}
	return []string{
		withRight(append(lead, styledSegment{name, m.titleStyle(r.focused)}), indent+DisplayWidth(name), column),
		withRight([]styledSegment{pad(indent), {detail, m.th.Muted}}, indent+DisplayWidth(detail), warning),
	}
}

// nameSuffix is the short id that tells apart Works with the same repository
// and branch.
var nameSuffix = regexp.MustCompile(`  \([0-9A-Za-z]{6}\)$`)

// truncName truncates a row's name, cutting before the short id so that rows
// which differ only there stay distinguishable.
func truncName(name string, width int) string {
	suffix := nameSuffix.FindString(name)
	if DisplayWidth(name) <= width || DisplayWidth(suffix) >= width {
		return TruncTail(name, width)
	}
	return TruncTail(strings.TrimSuffix(name, suffix), width-DisplayWidth(suffix)) + suffix
}

// columnSegments renders a column in at most width cells, coloring only the
// status word. aligned pads the label so status words line up between rows.
func (m baseFrame) columnSegments(c Column, aligned bool, width int) []styledSegment {
	label := c.Label
	if aligned && c.Status != "" {
		label += strings.Repeat(" ", max(0, workLabelWidth-DisplayWidth(label)))
	}
	if c.Status != "" && (aligned || label != "") {
		label += " "
	}
	label = TruncTail(label, width)
	return []styledSegment{
		{label, m.th.Text},
		{TruncTail(c.Status, width-DisplayWidth(label)), m.toneStyle(c.Tone)},
	}
}

func (m baseFrame) toneStyle(t Tone) lipgloss.Style {
	switch t {
	case ToneInfo:
		return m.th.Secondary
	case ToneSuccess:
		return m.th.Success
	case ToneWarning:
		return m.th.Warning
	case ToneDanger:
		return m.th.Danger
	}
	return m.th.Muted
}

func segmentsWidth(segments []styledSegment) int {
	total := 0
	for _, s := range segments {
		total += DisplayWidth(s.text)
	}
	return total
}
