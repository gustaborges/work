package present

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	compactHeight = 16
	tightHeight   = 12
)

// Shared presentation is domain-free: models supply supported bindings and
// content, while these helpers keep identity, metadata and controls consistent.
type keyHint struct {
	key, label string
	inactive   bool
}

type styledSegment struct {
	text  string
	style lipgloss.Style
}

func (m baseFrame) spacer() []string {
	if m.terminalHeight() < compactHeight {
		return nil
	}
	return []string{""}
}

func (m baseFrame) line(focused bool, segments ...styledSegment) string {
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
	if tinted && used < max(1, m.w) {
		b.WriteString(lipgloss.NewStyle().Background(tint).Render(strings.Repeat(" ", max(1, m.w)-used)))
	}
	return b.String()
}

func (m baseFrame) titleStyle(focused bool) lipgloss.Style {
	if focused && m.cap.ColorEnabled {
		return m.th.Text.Bold(true)
	}
	return m.th.Text
}

func (m baseFrame) marker(focused bool) styledSegment {
	if focused {
		return styledSegment{"❯ ", m.th.Primary}
	}
	return styledSegment{"  ", m.th.Text}
}

// hintLines packs key hints into lines without splitting a hint.
func (m baseFrame) hintLines(hints []keyHint) []string {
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
		case used+2+plain <= max(1, m.w):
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

func (m baseFrame) header(title, scope string) []string {
	out := []string{m.th.Primary.Render(TruncTail(title, max(1, m.w)))}
	if scope != "" {
		out = append(out, m.th.Muted.Render(TruncTail(scope, max(1, m.w))))
	}
	return append(out, m.spacer()...)
}

func (m baseFrame) terminalHeight() int {
	if m.screenHeight > 0 {
		return m.screenHeight
	}
	return m.h
}

func (m baseFrame) footer(hints []keyHint) []string {
	out := m.spacer()
	if m.terminalHeight() >= tightHeight {
		out = append(out, m.rule())
	}
	return append(out, m.hintLines(hints)...)
}

func (m baseFrame) focusRow(text string, focused bool) string {
	return m.line(focused, m.marker(focused), styledSegment{TruncTail(text, max(1, m.w-MarkerSlot)), m.titleStyle(focused)})
}

// entryWindow measures complete entries, including a gap only between entries.
// A final gap never consumes the last line needed by the focused entry.
func entryWindow(heights []int, cursor, offset, available, gap int) (int, int) {
	if len(heights) == 0 {
		return 0, 0
	}
	cursor = max(0, min(cursor, len(heights)-1))
	offset = max(0, min(offset, cursor))
	padded := make([]int, len(heights))
	for i, h := range heights {
		padded[i] = h + gap
	}
	return rowWindow(padded, cursor, offset, available+gap)
}

func (m baseFrame) entryGap(multiline bool) int {
	if multiline && m.terminalHeight() >= compactHeight {
		return 1
	}
	return 0
}

// listWindow reserves a position line only when the entries actually scroll.
func listWindow(heights []int, cursor, offset, available, gap int) (int, int, bool) {
	total := max(0, len(heights)-1) * gap
	for _, h := range heights {
		total += h
	}
	if total <= available {
		return 0, len(heights), false
	}
	first, end := entryWindow(heights, cursor, offset, max(1, available-1), gap)
	return first, end, true
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-DisplayWidth(s)))
}

// rowWindow returns the half-open range of rows to draw in available lines,
// keeping cursor inside it and never splitting a row.
func rowWindow(heights []int, cursor, offset, available int) (int, int) {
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
