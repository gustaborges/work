package present

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// MultiSelectSpec describes a multi-choice step. When Confirm is non-nil, Enter
// with at least one row checked moves to a confirmation sub-state showing
// Confirm.Impact before the selection is returned; Esc there returns to the
// list without mutating anything (present cannot mutate).
type MultiSelectSpec[T comparable] struct {
	Title       string
	Description string
	Options     []Option[T]
	Filterable  bool
	Confirm     *ConfirmSpec
	// ConfirmImpact, when set, replaces Confirm.Impact with a line computed from
	// the checked options at the moment the confirmation opens — for a
	// consequence that depends on how many rows are checked. Presentation
	// strings only; present never inspects the underlying Values.
	ConfirmImpact func(picked []Option[T]) string
	Receipt       func(picked []Option[T]) string
}

type multiSelectModel[T comparable] struct {
	baseFrame
	spec MultiSelectSpec[T]

	filtering bool
	filter    string

	visible []int        // indices into spec.Options
	cursor  int          // index into visible
	offset  int          // first visible row
	checked map[int]bool // indices into spec.Options

	twoLine bool
	state   listState
	receipt string
}

func newMultiSelectModel[T comparable](io IO, spec MultiSelectSpec[T]) multiSelectModel[T] {
	m := multiSelectModel[T]{
		baseFrame: newBaseFrame(io),
		spec:      spec,
		checked:   make(map[int]bool, len(spec.Options)),
		twoLine:   anySecondary(spec.Options),
	}
	m.refilter()
	return m
}

func (m *multiSelectModel[T]) refilter() {
	m.visible = m.visible[:0]
	for i, o := range m.spec.Options {
		if matchesFilter(o, m.filter) {
			m.visible = append(m.visible, i)
		}
	}
	m.cursor, m.offset = clampScroll(m.cursor, m.offset, len(m.visible), m.rows())
}

func (m multiSelectModel[T]) rows() int {
	head, foot := m.listChrome()
	first, end, _ := listWindow(optionHeights(m.spec.Options, m.visible), m.cursor, m.offset, max(1, m.h-len(head)-len(foot)), m.entryGap(m.twoLine))
	return max(1, end-first)
}

func (m multiSelectModel[T]) listChrome() ([]string, []string) {
	head := []string{m.th.Primary.Render(TruncTail(m.spec.Title, m.w))}

	hints := []keyHint{{key: "↑/↓", label: "move"}, {key: "space", label: "toggle"}, {key: "enter", label: "continue"}}
	if m.filtering {
		head = append(head, m.th.Text.Render("/ "+TruncTail(m.filter, max(1, m.w-3))+"█"))
		hints = append(hints, keyHint{key: "esc", label: "clear filter"}, keyHint{key: "ctrl+c", label: "cancel"})
	} else {
		if m.spec.Filterable {
			hints = append(hints, keyHint{key: "/", label: "filter"})
		}
		hints = append(hints, keyHint{key: "q/esc", label: "quit"})
	}
	foot := m.footer(hints)
	if m.spec.Description != "" {
		desc := strings.Split(m.th.Muted.Render(Wrap(m.spec.Description, m.w)), "\n")
		entryHeight := 1
		if m.twoLine {
			entryHeight = 2
		}
		desc = desc[:min(len(desc), max(0, m.h-len(head)-len(foot)-entryHeight-1))]
		rest := append(desc, head[1:]...)
		head = append(head[:1:1], rest...)
	}
	return head, foot
}

func (m multiSelectModel[T]) checkedIndices() []int {
	var out []int
	for i := range m.spec.Options {
		if m.checked[i] {
			out = append(out, i)
		}
	}
	return out
}

func (m multiSelectModel[T]) Init() tea.Cmd { return nil }

func (m multiSelectModel[T]) withFrame(f baseFrame) stepModel {
	m.baseFrame = f
	return m
}

func (m multiSelectModel[T]) Update(msg tea.Msg) (stepModel, tea.Cmd) {
	if m.absorb(msg) {
		m.refilter()
		return m, nil
	}
	if paste, ok := msg.(tea.PasteMsg); ok {
		if m.filtering {
			m.filter += collapseToLine(paste.Content)
			m.cursor, m.offset = 0, 0
			m.refilter()
		}
		return m, nil
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	s := key.String()
	if s == "ctrl+c" {
		m.state = listCancelled
		return m, nil
	}

	if m.state == listConfirming {
		switch s {
		case "esc":
			m.state = listChoosing // back to the list; nothing was mutated
		case "enter", "y", "Y":
			return m.complete()
		case "n", "N":
			m.state = listChoosing
		}
		return m, nil
	}

	if m.filtering {
		switch s {
		case "esc":
			m.filter, m.filtering = "", false
			m.refilter()
		case "enter":
			return m.advance()
		case "backspace":
			if r := []rune(m.filter); len(r) > 0 {
				m.filter = string(r[:len(r)-1])
				m.cursor, m.offset = 0, 0
				m.refilter()
			}
		case "up":
			m.move(-1)
		case "down":
			m.move(1)
		case "space":
			m.toggle()
		default:
			if key.Mod&^tea.ModShift == 0 && key.Text != "" && key.Text != " " {
				m.filter += key.Text
				m.cursor, m.offset = 0, 0
				m.refilter()
			}
		}
		return m, nil
	}

	switch s {
	case "q", "esc":
		m.state = listCancelled
		return m, nil
	case "/":
		if m.spec.Filterable {
			m.filtering = true
		}
	case "space":
		m.toggle()
	case "enter":
		return m.advance()
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	}
	return m, nil
}

func (m *multiSelectModel[T]) move(delta int) {
	m.cursor, m.offset = clampScroll(m.cursor+delta, m.offset, len(m.visible), m.rows())
}

func (m *multiSelectModel[T]) toggle() {
	if m.cursor >= len(m.visible) {
		return
	}
	idx := m.visible[m.cursor]
	if m.checked[idx] {
		delete(m.checked, idx)
	} else {
		m.checked[idx] = true
	}
}

// advance handles Enter on the list: a no-op with nothing checked, otherwise
// either the confirmation sub-state or straight to completion.
func (m multiSelectModel[T]) advance() (stepModel, tea.Cmd) {
	if len(m.checkedIndices()) == 0 {
		return m, nil
	}
	m.filtering = false
	if m.spec.Confirm != nil {
		m.state = listConfirming
		return m, nil
	}
	return m.complete()
}

func (m multiSelectModel[T]) complete() (stepModel, tea.Cmd) {
	picked := make([]Option[T], 0, len(m.checkedIndices()))
	for _, idx := range m.checkedIndices() {
		picked = append(picked, m.spec.Options[idx])
	}
	switch {
	case m.spec.Confirm != nil:
		m.receipt = ConfirmReceipt(m.th, m.spec.Confirm.Title)
	case m.spec.Receipt != nil:
		m.receipt = Receipt(m.th, m.spec.Title, MarkSuccess, m.spec.Receipt(picked))
	default:
		labels := make([]string, len(picked))
		for i, p := range picked {
			labels[i] = p.Primary
		}
		m.receipt = Receipt(m.th, m.spec.Title, MarkSuccess, strings.Join(labels, ", "))
	}
	m.state = listCompleted
	return m, nil
}

func (m multiSelectModel[T]) status() stepStatus {
	return stepStatus{
		done:      m.state == listCompleted,
		cancelled: m.state == listCancelled,
		receipt:   m.receipt,
		answer:    m.picked(),
	}
}

func (m multiSelectModel[T]) cursorPos() (tea.Position, bool) { return tea.Position{}, false }

func (m multiSelectModel[T]) picked() []T {
	var out []T
	for _, idx := range m.checkedIndices() {
		out = append(out, m.spec.Options[idx].Value)
	}
	return out
}

func (m multiSelectModel[T]) body(width, height int) string {
	m.w, m.h = width, height
	if m.state == listCompleted || m.state == listCancelled {
		return ""
	}
	if m.state == listConfirming {
		return m.confirmView()
	}
	head, foot := m.listChrome()
	available := max(1, m.h-len(head)-len(foot))
	gap := m.entryGap(m.twoLine)
	first, end, scrolling := listWindow(optionHeights(m.spec.Options, m.visible), m.cursor, m.offset, available, gap)
	out := head
	if len(m.visible) == 0 {
		out = append(out, m.th.Muted.Render("  no match"))
	}
	for i := first; i < end; i++ {
		if i > first && gap > 0 {
			out = append(out, "")
		}
		idx := m.visible[i]
		opt := m.spec.Options[idx]
		out = append(out, m.optionRow(RowSpec{Width: m.w, Focused: i == m.cursor, Primary: opt.Primary, Secondary: opt.Secondary, Checkable: true, Checked: m.checked[idx]})...)
	}
	if scrolling {
		out = append(out, m.th.Muted.Render(fmt.Sprintf("  %d–%d of %d", first+1, end, len(m.visible))))
	}
	return strings.Join(append(out, foot...), "\n")
}

func (m multiSelectModel[T]) confirmView() string {
	c := m.spec.Confirm
	head := m.header(c.Title, "")
	content := []string{}
	for _, idx := range m.checkedIndices() {
		content = append(content, "  "+TruncTail(m.spec.Options[idx].Primary, max(1, m.w-2)))
	}

	impact := c.Impact
	if m.spec.ConfirmImpact != nil {
		picked := make([]Option[T], 0, len(m.checkedIndices()))
		for _, idx := range m.checkedIndices() {
			picked = append(picked, m.spec.Options[idx])
		}
		impact = m.spec.ConfirmImpact(picked)
	}
	if impact != "" {
		content = append(content, strings.Split(Wrap(impact, m.w), "\n")...)
	}
	foot := m.footer([]keyHint{{key: "enter", label: "confirm"}, {key: "esc", label: "back"}, {key: "ctrl+c", label: "cancel"}})
	content = content[:min(len(content), max(0, m.h-len(head)-len(foot)))]
	return strings.Join(append(append(head, content...), foot...), "\n")
}

// MultiSelect runs a multi-choice step and returns the checked options' Values
// in list order. Enter with nothing checked is a no-op. Cancellation
// (q / Esc on the list, Ctrl-C anywhere) returns diag.Cancelled (exit 20).
// Callers gate on an interactive terminal first.
func MultiSelect[T comparable](ctx context.Context, io IO, spec MultiSelectSpec[T]) ([]T, error) {
	ans, err := Wizard(ctx, io, WizardSpec{Steps: []Step{
		MultiSelectStep("value", func(Answers) (MultiSelectSpec[T], error) { return spec, nil }),
	}})
	if err != nil {
		return nil, err
	}
	v, _ := ans.Value("value").([]T)
	return v, nil
}
