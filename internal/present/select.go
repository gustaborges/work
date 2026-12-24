package present

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// SelectSpec describes a single-choice step over a list of options. When Grouped
// and the options carry two or more distinct Group values, a tab bar is shown
// and ←/→/Tab switch tabs. When Filterable, "/" starts a case-insensitive
// substring filter.
type SelectSpec[T any] struct {
	Title            string
	Description      string
	Options          []Option[T]
	Grouped          bool
	Filterable       bool
	GapBeforeOptions bool
	Receipt          func(Option[T]) string
	// Updates, when set, changes option columns while the list is open. It is
	// read until closed; the sender must not block on it once the list is gone.
	Updates <-chan RowUpdate
	// Open, when set, lets "o" open the focused row's Column.URL. It runs off
	// the UI loop and returns a notice to show, or "".
	Open func(url string) string
	// EnterLabel names what Enter does in the key hints; empty means "select".
	EnterLabel string
	// Alternate, when set, is a second action on the focused row. Its key types
	// into the filter while filtering.
	Alternate *Action
	// alternated records that the alternate action chose the row.
	alternated *bool
}

// Action is a key and the word the hints show for it.
type Action struct {
	Key, Label string
}

type selectModel[T any] struct {
	baseFrame
	spec SelectSpec[T]

	tabs   []string // non-empty; nil ⇒ no tab bar
	active int

	filtering bool
	filter    string

	visible []int // indices into spec.Options, for the active tab + filter
	cursor  int   // index into visible
	offset  int   // first visible row
	// held is an option kept listed although an update stopped it matching the
	// filter, so the cursor never jumps to another one; -1 when there is none.
	held int

	twoLine bool
	state   listState
	chosen  int // index into spec.Options; -1 until chosen
	receipt string
	// notice reports on the last "o" until the next key press.
	notice string
}

func newSelectModel[T any](io IO, spec SelectSpec[T]) selectModel[T] {
	// Updates change options in place, which must not reach the caller's slice.
	spec.Options = slices.Clone(spec.Options)
	for i, o := range spec.Options {
		if o.Disabled != "" {
			spec.Options[i].Secondary = o.Disabled
		}
	}
	m := selectModel[T]{
		baseFrame: newBaseFrame(io),
		spec:      spec,
		chosen:    -1,
		held:      -1,
		twoLine:   anySecondary(spec.Options),
	}
	if spec.Grouped {
		if g := distinctGroups(spec.Options); len(g) >= 2 {
			m.tabs = g
		}
	}
	m.refilter()
	// The cursor starts on something that can be chosen.
	if at := slices.IndexFunc(m.visible, func(i int) bool { return spec.Options[i].Disabled == "" }); at > 0 {
		m.cursor, m.offset = clampScroll(at, m.offset, len(m.visible), m.rows())
	}
	return m
}

// activeGroup is the group name filtering the list, or "" when there is no tab
// bar (every option is visible).
func (m selectModel[T]) activeGroup() string {
	if len(m.tabs) == 0 {
		return ""
	}
	return m.tabs[m.active]
}

func (m *selectModel[T]) refilter() {
	group := m.activeGroup()
	m.visible = m.visible[:0]
	for i, o := range m.spec.Options {
		if group != "" && o.Group != group {
			continue
		}
		if i == m.held || matchesFilter(o, m.filter) {
			m.visible = append(m.visible, i)
		}
	}
	m.cursor, m.offset = clampScroll(m.cursor, m.offset, len(m.visible), m.rows())
}

// rows is how many option rows fit the viewport after chrome.
func (m selectModel[T]) rows() int {
	head, foot := m.listChrome()
	first, end, _ := listWindow(optionHeights(m.spec.Options, m.visible), m.cursor, m.offset, max(1, m.h-len(head)-len(foot)), m.entryGap(m.twoLine))
	return max(1, end-first)
}

func (m selectModel[T]) listChrome() ([]string, []string) {
	head := []string{m.th.Primary.Render(TruncTail(m.spec.Title, m.w))}

	if len(m.tabs) > 0 {
		head = append(head, m.tabBar())
		head = append(head, m.spacer()...)
	}
	enter := m.spec.EnterLabel
	if enter == "" {
		enter = "select"
	}
	hints := []keyHint{{key: "↑/↓", label: "move"}, {key: "enter", label: enter}}
	if m.filtering {
		head = append(head, m.th.Text.Render("/ "+TruncTail(m.filter, max(1, m.w-3))+"█"))
		hints = append(hints, keyHint{key: "esc", label: "clear filter"}, keyHint{key: "ctrl+c", label: "cancel"})
	} else {
		if a := m.spec.Alternate; a != nil {
			hints = append(hints, keyHint{key: a.Key, label: a.Label})
		}
		if m.spec.Filterable {
			hints = append(hints, keyHint{key: "/", label: "filter"})
		}
		if m.opens() {
			hints = append(hints, keyHint{key: openKey, label: "open link"})
		}
		hints = append(hints, keyHint{key: "q/esc", label: "quit"})
	}
	if len(m.tabs) > 1 {
		hints = append([]keyHint{{key: "←/→", label: "switch"}}, hints...)
	}
	foot := append(m.noticeLines(m.notice), m.footer(hints)...)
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
	if m.spec.GapBeforeOptions && m.h-len(head)-len(foot) > 2 {
		head = append(head, "")
	}
	return head, foot
}

// opens reports whether any option has a link "o" could open.
func (m selectModel[T]) opens() bool {
	return m.spec.Open != nil && slices.ContainsFunc(m.spec.Options, func(o Option[T]) bool {
		return o.Column != nil && o.Column.URL != ""
	})
}

func (m selectModel[T]) Init() tea.Cmd { return m.listen() }

func (m selectModel[T]) listen() tea.Cmd { return waitForRow(m.spec.Updates) }

// apply changes one option's column, keeping the cursor on the same option.
func (m *selectModel[T]) apply(u RowUpdate) {
	i := slices.IndexFunc(m.spec.Options, func(o Option[T]) bool { return o.ID == u.ID })
	if i < 0 {
		return
	}
	focused := -1
	if m.cursor < len(m.visible) {
		focused = m.visible[m.cursor]
	}
	column := u.Column
	m.spec.Options[i].Column = &column
	m.held = focused
	m.refilter()
	if at := slices.Index(m.visible, focused); at >= 0 {
		m.cursor, m.offset = clampScroll(at, m.offset, len(m.visible), m.rows())
	}
}

// requery applies a changed filter from the top of the list.
func (m *selectModel[T]) requery() {
	m.held, m.cursor, m.offset = -1, 0, 0
	m.refilter()
}

func (m selectModel[T]) withFrame(f baseFrame) stepModel {
	m.baseFrame = f
	return m
}

func (m selectModel[T]) Update(msg tea.Msg) (stepModel, tea.Cmd) {
	if m.absorb(msg) {
		m.refilter()
		return m, nil
	}
	switch msg := msg.(type) {
	case RowUpdate:
		m.apply(msg)
		return m, m.listen()
	case openedMsg:
		m.notice = msg.notice
		m.refilter()
		return m, nil
	case tea.KeyPressMsg:
		if m.notice != "" {
			m.notice = ""
			m.refilter()
		}
		return m.handleKey(msg)
	case tea.PasteMsg:
		if m.filtering {
			m.filter += collapseToLine(msg.Content)
			m.requery()
		}
		return m, nil
	}
	return m, nil
}

func (m selectModel[T]) handleKey(key tea.KeyPressMsg) (stepModel, tea.Cmd) {
	s := key.String()
	if s == "ctrl+c" {
		m.state = listCancelled
		return m, nil
	}

	if m.filtering {
		switch s {
		case "esc":
			m.filter, m.filtering, m.held = "", false, -1
			m.refilter()
		case "enter":
			return m.choose()
		case "backspace":
			if r := []rune(m.filter); len(r) > 0 {
				m.filter = string(r[:len(r)-1])
				m.requery()
			}
		case "up":
			m.move(-1)
		case "down":
			m.move(1)
		case "left", "right", "tab":
			m.switchTab(s)
		default:
			if key.Mod&^tea.ModShift == 0 && key.Text != "" {
				m.filter += key.Text
				m.requery()
			}
		}
		return m, nil
	}

	if a := m.spec.Alternate; a != nil && s == a.Key {
		next, cmd := m.choose()
		if chosen := next.(selectModel[T]); chosen.state == listCompleted && m.spec.alternated != nil {
			*m.spec.alternated = true
		}
		return next, cmd
	}

	switch s {
	case "q", "esc":
		m.state = listCancelled
		return m, nil
	case "/":
		if m.spec.Filterable {
			m.filtering = true
		}
	case "enter":
		return m.choose()
	case openKey:
		if m.spec.Open != nil && m.cursor < len(m.visible) {
			notice, cmd := openRow(m.spec.Open, m.spec.Options[m.visible[m.cursor]].Column)
			m.notice = notice
			m.refilter()
			return m, cmd
		}
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "left", "h", "right", "l", "tab":
		m.switchTab(s)
	}
	return m, nil
}

func (m *selectModel[T]) move(delta int) {
	m.cursor, m.offset = clampScroll(m.cursor+delta, m.offset, len(m.visible), m.rows())
}

func (m *selectModel[T]) switchTab(key string) {
	if len(m.tabs) < 2 {
		return
	}
	switch key {
	case "left", "h", "shift+tab":
		m.active = (m.active - 1 + len(m.tabs)) % len(m.tabs)
	default:
		m.active = (m.active + 1) % len(m.tabs)
	}
	m.filter, m.filtering = "", false
	m.requery()
}

func (m selectModel[T]) choose() (stepModel, tea.Cmd) {
	if m.cursor >= len(m.visible) {
		return m, nil // empty filter result
	}
	if m.spec.Options[m.visible[m.cursor]].Disabled != "" {
		return m, nil
	}
	m.chosen = m.visible[m.cursor]
	opt := m.spec.Options[m.chosen]
	value := opt.Primary
	if m.spec.Receipt != nil {
		value = m.spec.Receipt(opt)
	}
	m.receipt = Receipt(m.th, m.spec.Title, MarkSuccess, value)
	m.state = listCompleted
	return m, nil
}

func (m selectModel[T]) status() stepStatus {
	st := stepStatus{
		done:      m.state == listCompleted,
		cancelled: m.state == listCancelled,
		receipt:   m.receipt,
	}
	if m.chosen >= 0 {
		st.answer = m.spec.Options[m.chosen].Value
	}
	return st
}

func (m selectModel[T]) cursorPos() (tea.Position, bool) { return tea.Position{}, false }

func (m selectModel[T]) body(width, height int) string {
	m.w, m.h = width, height
	if m.state == listCompleted || m.state == listCancelled {
		return ""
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
		if opt.Column != nil {
			out = append(out, m.workRowLines(workRow{focused: i == m.cursor, name: opt.Primary, detail: opt.Secondary, column: *opt.Column})...)
		} else {
			out = append(out, m.optionRow(RowSpec{Width: m.w, Focused: i == m.cursor, Primary: opt.Primary, Secondary: opt.Secondary})...)
		}
	}
	if scrolling {
		out = append(out, m.th.Muted.Render(fmt.Sprintf("  %d–%d of %d", first+1, end, len(m.visible))))
	}
	return strings.Join(append(out, foot...), "\n")
}

func (m selectModel[T]) tabBar() string {
	var parts []string
	for i, name := range m.tabs {
		if i == m.active {
			parts = append(parts, m.th.Primary.Render("["+name+"]"))
		} else {
			parts = append(parts, m.th.Muted.Render(" "+name+" "))
		}
	}
	return strings.Join(parts, "  ")
}

// SelectAction is Select for a spec with an alternate action: it also reports
// whether the alternate, rather than Enter, chose the value.
func SelectAction[T any](ctx context.Context, io IO, spec SelectSpec[T]) (value T, alternate bool, err error) {
	spec.alternated = &alternate
	value, err = Select(ctx, io, spec)
	return value, alternate, err
}

// Select runs a single-choice step and returns the chosen option's Value.
// Cancellation (q / Esc / Ctrl-C) returns diag.Cancelled (exit 20). Callers gate
// on an interactive terminal first.
func Select[T any](ctx context.Context, io IO, spec SelectSpec[T]) (T, error) {
	var zero T
	ans, err := Wizard(ctx, io, WizardSpec{Steps: []Step{
		SelectStep("value", func(Answers) (SelectSpec[T], error) { return spec, nil }),
	}})
	if err != nil {
		return zero, err
	}
	v, _ := ans.Value("value").(T)
	return v, nil
}
