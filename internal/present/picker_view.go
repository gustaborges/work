package present

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// pickerMaxWidth keeps the end-of-row status within reading distance of its
	// row on very wide terminals.
	pickerMaxWidth = 88
	// pickerNarrow is the width below which a row with two columns moves its
	// status to a second line.
	pickerNarrow = 65
	// Below pickerCompactHeight the blank spacers are given up to the list;
	// below pickerTightHeight the footer rule is too.
	pickerCompactHeight = 16
	pickerTightHeight   = 12
	pickerRowIndent     = MarkerSlot + CheckboxSlot
)

type pickerHint struct {
	key, label string
	inactive   bool
}

type pickerSegment struct {
	text  string
	style lipgloss.Style
}

func (m *pickerModel) width() int { return max(1, min(m.w, pickerMaxWidth)) }

func (m *pickerModel) spacer() []string {
	if m.h < pickerCompactHeight {
		return nil
	}
	return []string{""}
}

// line draws segments as one row, tinting it across the full width when
// focused and the terminal can show a background.
func (m *pickerModel) line(focused bool, segments ...pickerSegment) string {
	tint := m.th.Focus.GetBackground()
	_, none := tint.(lipgloss.NoColor)
	tinted := focused && !none
	var b strings.Builder
	used := 0
	for _, s := range segments {
		if s.text == "" {
			continue
		}
		style := s.style
		if tinted {
			style = style.Background(tint)
		}
		b.WriteString(style.Render(s.text))
		used += DisplayWidth(s.text)
	}
	if tinted && used < m.width() {
		b.WriteString(lipgloss.NewStyle().Background(tint).Render(strings.Repeat(" ", m.width()-used)))
	}
	return b.String()
}

func (m *pickerModel) titleStyle(focused bool) lipgloss.Style {
	if focused && m.cap.ColorEnabled {
		return m.th.Text.Bold(true)
	}
	return m.th.Text
}

func (m *pickerModel) marker(focused bool) pickerSegment {
	if focused {
		return pickerSegment{"❯ ", m.th.Primary}
	}
	return pickerSegment{"  ", m.th.Text}
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-DisplayWidth(s)))
}

// columns reports whether the list has a second column and, if so, how wide
// the first one is. It looks at every item so filtering never shifts columns.
func (m *pickerModel) columns() (int, bool) {
	longest, hasMeta := 0, false
	for _, it := range m.spec.Items {
		longest = max(longest, DisplayWidth(it.Title))
		hasMeta = hasMeta || it.Meta != ""
	}
	limit := max(8, (m.width()-pickerRowIndent)*2/5)
	if m.width() < pickerNarrow {
		limit = min(limit, 14)
	}
	return min(longest, limit), hasMeta
}

func (m *pickerModel) row(i int, focused bool, titleColumn int, hasMeta bool) []string {
	it := m.spec.Items[i]
	box := pickerSegment{"[ ] ", m.th.Muted}
	switch {
	case it.Unavailable:
		box = pickerSegment{strings.Repeat(" ", CheckboxSlot), m.th.Text}
	case m.selected[it.ID]:
		box = pickerSegment{"[x] ", m.th.Primary}
	}
	textWidth := max(1, m.width()-pickerRowIndent)
	indent := pickerSegment{strings.Repeat(" ", pickerRowIndent), m.th.Text}
	lead := []pickerSegment{m.marker(focused), box}
	statusWidth := DisplayWidth(it.Status)
	inline := it.Status != ""

	if hasMeta {
		metaWidth := textWidth - titleColumn - 2
		// The status stays inline only while the second column keeps a useful
		// width beside it.
		inline = inline && m.width() >= pickerNarrow && metaWidth-statusWidth-2 >= 12
		if inline {
			metaWidth -= statusWidth + 2
		}
		meta := TruncTail(it.Meta, max(0, metaWidth))
		if inline {
			meta = pad(meta, metaWidth)
		}
		lead = append(lead,
			pickerSegment{pad(TruncTail(it.Title, titleColumn), titleColumn), m.titleStyle(focused)},
			pickerSegment{"  ", m.th.Text},
			pickerSegment{meta, m.th.Muted})
		if inline {
			lead = append(lead, pickerSegment{"  ", m.th.Text}, pickerSegment{it.Status, m.th.Warning})
		}
	} else {
		inline = inline && DisplayWidth(it.Title)+2+statusWidth <= textWidth
		title := TruncTail(it.Title, textWidth)
		lead = append(lead, pickerSegment{title, m.titleStyle(focused)})
		if inline {
			lead = append(lead,
				pickerSegment{strings.Repeat(" ", textWidth-DisplayWidth(title)-statusWidth), m.th.Text},
				pickerSegment{it.Status, m.th.Warning})
		}
	}

	out := []string{m.line(focused, lead...)}
	if it.Status != "" && !inline {
		out = append(out, m.line(focused, indent, pickerSegment{TruncTail(it.Status, textWidth), m.th.Warning}))
	}
	if it.Detail != "" {
		out = append(out, m.line(focused, indent, pickerSegment{TruncMiddle(it.Detail, textWidth), m.th.Muted}))
	}
	return out
}

// pickerWindow returns the half-open range of rows to draw in available lines,
// keeping cursor inside it and never splitting a row.
func pickerWindow(heights []int, cursor, offset, available int) (int, int) {
	n := len(heights)
	if n == 0 {
		return 0, 0
	}
	span := func(from, to int) int {
		total := 0
		for _, h := range heights[from:to] {
			total += h
		}
		return total
	}
	offset = max(0, min(offset, cursor))
	for offset < cursor && span(offset, cursor+1) > available {
		offset++
	}
	for offset > 0 && span(offset-1, n) <= available {
		offset--
	}
	end := offset
	for end < n && span(offset, end+1) <= available {
		end++
	}
	return offset, max(end, offset+1)
}

func (m *pickerModel) rule() string { return m.th.Muted.Render(strings.Repeat("─", m.width())) }

// hintLines packs key hints into lines without splitting a hint.
func (m *pickerModel) hintLines(hints []pickerHint) []string {
	var lines []string
	current, used := "", 0
	for _, h := range hints {
		plain := DisplayWidth(h.key) + 1 + DisplayWidth(h.label)
		keyStyle := m.th.Text
		if h.inactive {
			keyStyle = m.th.Muted
		}
		text := keyStyle.Render(h.key) + " " + m.th.Muted.Render(h.label)
		switch {
		case used == 0:
			current, used = text, plain
		case used+2+plain <= m.width():
			current, used = current+"  "+text, used+2+plain
		default:
			lines = append(lines, current)
			current, used = text, plain
		}
	}
	if used > 0 {
		lines = append(lines, current)
	}
	return lines
}

func (m *pickerModel) header(title, scope string) []string {
	out := []string{m.th.Primary.Render(TruncTail(title, m.width()))}
	if scope != "" {
		out = append(out, m.th.Muted.Render(TruncTail(scope, m.width())))
	}
	return append(out, m.spacer()...)
}

func (m *pickerModel) listHints() []pickerHint {
	if m.filtering {
		return []pickerHint{{key: "↑ ↓", label: "move"}, {key: "Enter/Esc", label: "done"}, {key: "Ctrl+U", label: "clear"}}
	}
	count := len(m.selection())
	review := "review"
	if count > 0 {
		review = fmt.Sprintf("review %d", count)
	}
	return []pickerHint{
		{key: "↑ ↓", label: "move"}, {key: "Space", label: "toggle"},
		{key: "Enter", label: review, inactive: count == 0},
		{key: "/", label: "filter"}, {key: "i", label: "details"},
		{key: "Esc", label: m.spec.ExitLabel},
	}
}

func (m *pickerModel) countLine(total, first, end int) string {
	filtering := strings.TrimSpace(m.query) != ""
	var summary string
	switch {
	case total > 0 && (first > 0 || end < total):
		summary = fmt.Sprintf("%d–%d of %d", first+1, end, total)
		if filtering {
			summary += " matches"
		}
	case filtering && total == 1:
		summary = "1 match"
	case filtering:
		summary = fmt.Sprintf("%d matches", total)
	case total == 1:
		summary = "1 " + m.spec.NounOne
	default:
		summary = fmt.Sprintf("%d %s", total, m.spec.Noun)
	}
	return fmt.Sprintf("%s · %d selected", summary, len(m.selection()))
}

func (m *pickerModel) listView() []string {
	head := m.header(m.spec.Title, m.spec.Scope)
	filter := m.th.Muted.Render("Filter…")
	if m.filtering {
		filter = "Filter: " + TruncTail(m.query, max(0, m.width()-10)) + "█"
	} else if m.query != "" {
		filter = m.th.Muted.Render("Filter: " + TruncTail(m.query, max(0, m.width()-8)))
	}
	head = append(head, filter)
	head = append(head, m.spacer()...)

	hints := m.hintLines(m.listHints())
	footerHeight := len(m.spacer()) + 2 + len(hints)
	if m.h >= pickerTightHeight {
		footerHeight++
	}
	available := max(1, m.h-len(head)-footerHeight)

	found := m.matches()
	titleColumn, hasMeta := m.columns()
	m.cursor = max(0, min(m.cursor, len(found)-1))
	rendered := make([][]string, len(found))
	heights := make([]int, len(found))
	for n, i := range found {
		rendered[n] = m.row(i, n == m.cursor, titleColumn, hasMeta)
		heights[n] = len(rendered[n])
	}
	first, end := pickerWindow(heights, m.cursor, m.offset, available)
	m.offset, m.rows = first, max(1, end-first)

	var body []string
	for _, r := range rendered[first:end] {
		body = append(body, r...)
	}
	if len(found) == 0 {
		body = []string{m.th.Muted.Render("No matches.")}
	}
	if len(body) > available {
		body = body[:available]
	}
	for len(body) < available {
		body = append(body, "")
	}

	preview := ""
	if len(found) > 0 {
		preview = m.th.Muted.Render(TruncTail(m.spec.Items[found[m.cursor]].Preview, m.width()))
	}
	out := append(head, body...)
	out = append(out, m.spacer()...)
	out = append(out, preview)
	if m.h >= pickerTightHeight {
		out = append(out, m.rule())
	}
	out = append(out, m.th.Muted.Render(TruncTail(m.countLine(len(found), first, end), m.width())))
	return append(out, hints...)
}

func (m *pickerModel) blockLines(blocks []PickerBlock) []string {
	width := m.width()
	var out []string
	for n, block := range blocks {
		if n > 0 {
			out = append(out, "")
		}
		style := m.th.Text
		if block.Tone == PickerWarning {
			style = m.th.Warning
		}
		if block.Text != "" {
			for line := range strings.SplitSeq(ansi.Wrap(block.Text, width, ""), "\n") {
				out = append(out, style.Render(line))
			}
		}
		out = append(out, propertyLines(block.Properties, width)...)
		out = append(out, m.checkLines(block.Checks)...)
	}
	return out
}

func (m *pickerModel) checkLines(checks []PickerCheck) []string {
	labelWidth := 0
	for _, c := range checks {
		// Only labels that have a value share a column with it.
		if c.Value != "" {
			labelWidth = max(labelWidth, DisplayWidth(c.Label))
		}
	}
	var out []string
	for _, c := range checks {
		mark, style, suffix := markGlyph(m.th, MarkSuccess), m.th.Text, ""
		if !c.Met {
			unmet := c.Unmet
			if unmet == "" {
				unmet = "missing"
			}
			mark, style, suffix = markGlyph(m.th, MarkFailure), m.th.Warning, "   "+unmet
		}
		text := c.Label
		if c.Value != "" {
			text = pad(c.Label, labelWidth) + "  " + c.Value
		}
		for i, line := range strings.Split(ansi.Wrap(text+suffix, max(1, m.width()-4), ""), "\n") {
			lead := "    "
			if i == 0 {
				lead = "  " + mark + " "
			}
			out = append(out, lead+style.Render(line))
		}
	}
	return out
}

// flowView lays out a details or confirmation screen: the content scrolls while
// the choices and key hints stay in view.
func (m *pickerModel) flowView() []string {
	p := m.pos()
	var page PickerPage
	var actions []string
	hints := []pickerHint{}
	escape := "back"
	if len(m.stack) == 1 {
		escape = "cancel"
	}
	action := func(focused bool, label string, style lipgloss.Style) string {
		return m.line(focused, m.marker(focused), pickerSegment{TruncTail(label, max(1, m.width()-MarkerSlot)), style})
	}
	if p.screen == pickerDetails {
		page = m.spec.Items[p.item].Details
		if m.actionable(p.item) {
			label := m.spec.SelectLabel
			if m.selected[m.spec.Items[p.item].ID] {
				label = m.spec.RemoveLabel
			}
			actions = []string{action(true, label, m.titleStyle(true))}
			hints = append(hints, pickerHint{key: "Enter", label: "select"})
		}
	} else {
		prompt := m.prompt()
		page = prompt.Page
		accept := m.titleStyle(p.cursor == 1)
		if prompt.Danger {
			accept = m.th.Danger
		}
		actions = []string{
			action(p.cursor == 0, prompt.Reject, m.titleStyle(p.cursor == 0)),
			action(p.cursor == 1, prompt.Accept, accept),
		}
		hints = append(hints, pickerHint{key: "↑ ↓", label: "move"}, pickerHint{key: "Enter", label: "choose"})
	}

	head := m.header(page.Title, page.Scope)
	body := m.blockLines(page.Blocks)
	if len(actions) > 0 {
		actions = append(m.spacer(), actions...)
	}
	layout := func(hints []pickerHint) ([]string, int) {
		foot := m.spacer()
		if m.h >= pickerTightHeight || len(actions) == 0 {
			foot = append(foot, m.rule())
		}
		foot = append(foot, m.hintLines(append(hints, pickerHint{key: "Esc", label: escape}))...)
		return foot, max(1, m.h-len(head)-len(actions)-len(foot))
	}
	foot, available := layout(hints)
	if len(body) > available {
		foot, available = layout(append(hints, pickerHint{key: "PgUp/PgDn", label: "scroll"}))
	}
	p.scroll = max(0, min(p.scroll, len(body)-available))
	m.rows = available
	body = body[p.scroll:min(len(body), p.scroll+available)]

	out := append(head, body...)
	out = append(out, actions...)
	return append(out, foot...)
}

func (m *pickerModel) View() tea.View {
	var lines []string
	if m.pos().screen == pickerList {
		lines = m.listView()
	} else {
		lines = m.flowView()
	}
	v := m.clamp(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}
