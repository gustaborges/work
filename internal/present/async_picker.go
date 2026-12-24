package present

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/gustaborges/work/internal/diag"
)

const (
	searchDebounce = 250 * time.Millisecond
	prefetchRows   = 3
)

// BrowseView is one selectable view. Views of a group must be adjacent.
type BrowseView struct {
	Group        string
	Label        string
	RemoteSearch bool
}

// BrowseItem is one row. ID is its identity across pages; Code is the short
// identifier shown before Title.
type BrowseItem struct {
	ID    string
	Code  string
	Title string
	Meta  string
	Value string
}

// BrowsePage is one page of items. Next is empty when there is no more.
type BrowsePage struct {
	Items []BrowseItem
	Next  string
}

// BrowseSpec describes an asynchronous two-screen browser: a grouped view
// picker and the items of one view. All text must already be safe to print.
type BrowseSpec struct {
	Title string
	Views []BrowseView
	// Initial is the view to open directly, or -1 to start at the view picker.
	Initial int
	// Notices are shown as warnings above the content.
	Notices []string
	// Load retrieves a page. It runs outside the UI loop and must honour ctx.
	Load func(ctx context.Context, view int, search, cursor string) (BrowsePage, error)
	// Opened reports that the user chose a view. It runs outside the UI loop;
	// its error is shown as a notice.
	Opened func(view int) error
}

// BrowseResult is the chosen item and the view it was listed in.
type BrowseResult struct {
	View int
	Item BrowseItem
}

type pageMsg struct {
	gen    int
	cursor string
	page   BrowsePage
	err    error
}
type debounceMsg struct{ gen int }
type noticeMsg string

type browseModel struct {
	baseFrame
	ctx  context.Context
	spec BrowseSpec

	picking    bool // view picker is showing
	opened     bool // items of view have been requested
	view       int
	viewCursor int

	// gen identifies the active result chain; replies from another are dropped.
	gen     int
	cancel  context.CancelFunc
	loading bool
	rows    []BrowseItem
	seen    map[string]bool
	cursors map[string]bool
	next    string
	stalled bool // the last page added nothing: wait for an explicit request
	failed  string
	retry   string // cursor of the failed request

	search  string
	editing bool
	focus   int // index into visible()

	result    *BrowseResult
	cancelled bool
}

// Browse runs the browser in the alternate screen until the user picks an item
// or leaves; leaving returns a diag.Cancelled error.
func Browse(ctx context.Context, pio IO, spec BrowseSpec) (BrowseResult, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	final, err := tea.NewProgram(newBrowseModel(ctx, pio, spec),
		tea.WithContext(ctx), tea.WithInput(pio.in()), tea.WithOutput(pio.ui())).Run()
	if err != nil {
		if ctx.Err() != nil {
			return BrowseResult{}, diag.New(diag.Cancelled, "cancelled")
		}
		return BrowseResult{}, diag.Wrap(diag.Usage, err, "the interactive browser could not be shown")
	}
	m, ok := final.(browseModel)
	if !ok || m.cancelled || m.result == nil {
		return BrowseResult{}, diag.New(diag.Cancelled, "cancelled")
	}
	return *m.result, nil
}

func newBrowseModel(ctx context.Context, pio IO, spec BrowseSpec) browseModel {
	m := browseModel{baseFrame: newBaseFrame(pio), ctx: ctx, spec: spec, picking: spec.Initial < 0}
	if !m.picking {
		m.view, m.viewCursor = spec.Initial, spec.Initial
	}
	return m
}

type openMsg struct{}

func (m browseModel) Init() tea.Cmd {
	if m.picking {
		return tea.RequestBackgroundColor
	}
	return tea.Batch(tea.RequestBackgroundColor, func() tea.Msg { return openMsg{} })
}

// reset abandons the active chain: in-flight replies become stale and rows are
// discarded.
func (m *browseModel) reset() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.gen++
	m.loading, m.rows, m.next, m.failed, m.retry, m.stalled = false, nil, "", "", "", false
	m.seen, m.cursors = map[string]bool{}, map[string]bool{}
	m.focus = 0
}

// load requests one page of the active chain, unless one is in flight.
func (m *browseModel) load(cursor string) tea.Cmd {
	if m.loading {
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel, m.loading, m.failed = cancel, true, ""
	gen, view, search, load := m.gen, m.view, "", m.spec.Load
	if m.spec.Views[view].RemoteSearch {
		search = m.search
	}
	return func() tea.Msg {
		page, err := load(ctx, view, search, cursor)
		return pageMsg{gen, cursor, page, err}
	}
}

func (m *browseModel) open(view int) tea.Cmd {
	m.view, m.picking, m.opened = view, false, true
	m.search, m.editing = "", false
	m.reset()
	return m.load("")
}

func (m *browseModel) refresh() tea.Cmd {
	m.reset()
	return m.load("")
}

// visible is the loaded rows, filtered locally for views without remote search.
func (m browseModel) visible() []BrowseItem {
	if m.search == "" || m.spec.Views[m.view].RemoteSearch {
		return m.rows
	}
	q := strings.ToLower(m.search)
	var out []BrowseItem
	for _, r := range m.rows {
		if strings.Contains(strings.ToLower(r.Code+"\n"+r.Title+"\n"+r.Meta), q) {
			out = append(out, r)
		}
	}
	return out
}

func (m browseModel) focusedID() string {
	if v := m.visible(); m.focus < len(v) {
		return v[m.focus].ID
	}
	return ""
}

func (m *browseModel) restoreFocus(id string) {
	v := m.visible()
	if i := slices.IndexFunc(v, func(r BrowseItem) bool { return r.ID == id }); i >= 0 {
		m.focus = i
	}
	m.focus = max(0, min(m.focus, len(v)-1))
}

func (m *browseModel) receive(msg pageMsg) {
	if msg.gen != m.gen {
		return
	}
	m.loading = false
	if msg.err != nil {
		m.failed, m.retry = msg.err.Error(), msg.cursor
		return
	}
	focused := m.focusedID()
	added := 0
	for _, it := range msg.page.Items {
		if !m.seen[it.ID] {
			m.seen[it.ID] = true
			m.rows = append(m.rows, it)
			added++
		}
	}
	m.cursors[msg.cursor] = true
	m.retry = ""
	m.next, m.stalled = msg.page.Next, added == 0
	if m.next != "" && m.cursors[m.next] {
		m.next, m.failed = "", "The provider repeated a continuation; no further pages are requested."
	}
	m.restoreFocus(focused)
}

// prefetch requests the next page when focus nears the end of the loaded rows.
// A local filter never loads on its own.
func (m *browseModel) prefetch() tea.Cmd {
	filtered := m.search != "" && !m.spec.Views[m.view].RemoteSearch
	if m.next == "" || m.failed != "" || m.stalled || filtered || m.focus < len(m.visible())-prefetchRows {
		return nil
	}
	return m.load(m.next)
}

func (m *browseModel) move(delta int) tea.Cmd {
	m.focus = max(0, min(m.focus+delta, len(m.visible())-1))
	return m.prefetch()
}

// setSearch applies a changed term. Remote search restarts the chain after a
// quiet period; the old chain is invalidated immediately.
func (m *browseModel) setSearch(term string) tea.Cmd {
	if term == m.search {
		return nil
	}
	m.search = term
	m.focus = 0
	if !m.spec.Views[m.view].RemoteSearch {
		return nil
	}
	m.reset()
	gen := m.gen
	m.loading = true
	return tea.Tick(searchDebounce, func(time.Time) tea.Msg { return debounceMsg{gen} })
}

func (m browseModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.absorb(msg) {
		return m, nil
	}
	switch v := msg.(type) {
	case openMsg:
		cmd := m.open(m.view)
		return m, cmd
	case pageMsg:
		m.receive(v)
	case debounceMsg:
		if v.gen == m.gen {
			m.loading = false
			cmd := m.load("")
			return m, cmd
		}
	case noticeMsg:
		m.spec.Notices = append(slices.Clone(m.spec.Notices), string(v))
	case tea.PasteMsg:
		if m.editing && !m.picking {
			cmd := m.setSearch(m.search + collapseToLine(v.Content))
			return m, cmd
		}
	case tea.KeyPressMsg:
		return m.key(v)
	}
	return m, nil
}

func (m browseModel) leave() (tea.Model, tea.Cmd) {
	if m.cancel != nil {
		m.cancel()
	}
	m.cancelled = m.result == nil
	return m, tea.Quit
}

func (m browseModel) key(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := key.String()
	if s == "ctrl+c" {
		return m.leave()
	}
	if m.picking {
		return m.pickerKey(s)
	}
	var cmd tea.Cmd
	switch s {
	case "up":
		cmd = m.move(-1)
	case "down":
		cmd = m.move(1)
	case "enter":
		if v := m.visible(); m.focus < len(v) {
			m.result = &BrowseResult{View: m.view, Item: v[m.focus]}
			return m.leave()
		}
	case "tab":
		m.picking, m.editing, m.viewCursor = true, false, m.view
	case "pgdown", "end":
		if s == "end" {
			m.focus = max(0, len(m.visible())-1)
		}
		if m.next != "" {
			cmd = m.load(m.next)
		}
	case "esc":
		if m.editing {
			m.editing = false
			break
		}
		// Items reached through the picker go back to it; a directly opened
		// view leaves.
		if m.spec.Initial < 0 {
			m.picking, m.viewCursor = true, m.view
			break
		}
		return m.leave()
	default:
		if m.editing {
			switch {
			case s == "ctrl+u":
				cmd = m.setSearch("")
			case s == "backspace":
				if r := []rune(m.search); len(r) > 0 {
					cmd = m.setSearch(string(r[:len(r)-1]))
				}
			case key.Mod&^tea.ModShift == 0 && key.Text != "" && !strings.ContainsFunc(key.Text, unicode.IsControl):
				cmd = m.setSearch(m.search + key.Text)
			}
			break
		}
		switch s {
		case "k":
			cmd = m.move(-1)
		case "j":
			cmd = m.move(1)
		case "/":
			m.editing = true
		case "r":
			if m.failed != "" && m.retry != "" {
				cmd = m.load(m.retry)
			} else {
				cmd = m.refresh()
			}
		}
	}
	return m, cmd
}

func (m browseModel) pickerKey(s string) (tea.Model, tea.Cmd) {
	switch s {
	case "up", "k":
		m.viewCursor = max(0, m.viewCursor-1)
	case "down", "j":
		m.viewCursor = min(len(m.spec.Views)-1, m.viewCursor+1)
	case "esc":
		if !m.opened {
			return m.leave()
		}
		m.picking = false
	case "enter":
		view := m.viewCursor
		var remember tea.Cmd
		if opened := m.spec.Opened; opened != nil {
			remember = func() tea.Msg {
				if err := opened(view); err != nil {
					return noticeMsg("The view choice was not remembered: " + err.Error())
				}
				return nil
			}
		}
		load := m.open(view)
		if remember == nil {
			return m, load
		}
		// In sequence: both need the administration lock.
		return m, tea.Sequence(remember, load)
	}
	return m, nil
}

func (m browseModel) View() tea.View {
	var v tea.View
	if m.picking {
		v = m.clamp(strings.Join(m.pickerLines(), "\n"))
	} else {
		v = m.clamp(strings.Join(m.itemLines(), "\n"))
	}
	v.AltScreen = true
	return v
}

func (m browseModel) noticeLines() []string {
	var out []string
	for _, n := range m.spec.Notices {
		out = append(out, strings.Split(m.th.Warning.Render(Wrap(n, m.w)), "\n")...)
	}
	// Notices yield to content in short terminals.
	return out[:min(len(out), max(0, m.h/4))]
}

func (m browseModel) pickerLines() []string {
	head := append(m.header(m.spec.Title, ""), m.noticeLines()...)
	back := "Back"
	if !m.opened {
		back = "Cancel"
	}
	foot := m.footer([]keyHint{{key: "↑↓", label: "Navigate"}, {key: "Enter", label: "Open"}, {key: "Esc", label: back}})

	// A group heading travels with its first view so the two are never split.
	var entries [][]string
	for i, view := range m.spec.Views {
		var e []string
		if i == 0 || view.Group != m.spec.Views[i-1].Group {
			if i > 0 {
				e = append(e, m.spacer()...)
			}
			e = append(e, m.th.Muted.Render(TruncTail(view.Group, m.w)))
		}
		entries = append(entries, append(e, m.focusRow(view.Label, i == m.viewCursor)))
	}
	heights := make([]int, len(entries))
	for i, e := range entries {
		heights[i] = len(e)
	}
	first, end := rowWindow(heights, m.viewCursor, 0, max(1, m.h-len(head)-len(foot)))
	for _, e := range entries[first:end] {
		head = append(head, e...)
	}
	return append(head, foot...)
}

func (m browseModel) itemRow(it BrowseItem, codeWidth int, focused bool) string {
	code := pad(it.Code, codeWidth) + "  "
	room := max(1, m.w-MarkerSlot-DisplayWidth(code))
	title := TruncTail(it.Title, room)
	segments := []styledSegment{m.marker(focused), {code, m.titleStyle(focused)}, {title, m.titleStyle(focused)}}
	if rest := room - DisplayWidth(title) - 2; it.Meta != "" && rest >= 8 {
		segments = append(segments, styledSegment{"  " + TruncTail(it.Meta, rest), m.th.Muted})
	}
	return m.line(focused, segments...)
}

func (m browseModel) status(visible int) []string {
	view := m.spec.Views[m.view]
	var out []string
	if m.failed != "" {
		out = strings.Split(m.th.Warning.Render(Wrap(m.failed, m.w)), "\n")
		out = out[:min(len(out), 3)]
	}
	text := fmt.Sprintf("Loaded %d", len(m.rows))
	switch {
	case m.loading:
		text += " · loading…"
	case m.next != "":
		text += " · more available"
	}
	if m.search != "" && !view.RemoteSearch {
		text = strconv.Itoa(visible) + " matching · filtering loaded items only · " + text
	}
	return append(out, m.th.Muted.Render(TruncTail(text, m.w)))
}

func (m browseModel) hints(visible int) []keyHint {
	hints := []keyHint{{key: "↑↓", label: "Navigate"}}
	if visible > 0 {
		hints = append(hints, keyHint{key: "Enter", label: "Start"})
	}
	if m.next != "" {
		hints = append(hints, keyHint{key: "PgDn", label: "Load more"})
	}
	if m.editing {
		return append(hints, keyHint{key: "Ctrl+U", label: "Clear"}, keyHint{key: "Tab", label: "Change view"}, keyHint{key: "Esc", label: "Done searching"})
	}
	refresh := "Refresh"
	if m.failed != "" && m.retry != "" {
		refresh = "Retry"
	}
	return append(hints, keyHint{key: "/", label: "Search"}, keyHint{key: "Tab", label: "Change view"},
		keyHint{key: "r", label: refresh}, keyHint{key: "Esc", label: "Back"})
}

func (m browseModel) itemLines() []string {
	view := m.spec.Views[m.view]
	visible := m.visible()
	scope := view.Label + " · " + view.Group
	head := []string{m.th.Primary.Render(TruncTail(m.spec.Title, m.w))}
	head = append(head, m.spacer()...)
	head = append(head, m.line(false,
		styledSegment{TruncTail(view.Label, m.w), m.th.Primary},
		styledSegment{TruncTail(strings.TrimPrefix(scope, view.Label), max(0, m.w-DisplayWidth(view.Label))), m.th.Muted}))
	if m.editing || m.search != "" {
		cursor := ""
		if m.editing {
			cursor = "█"
		}
		head = append(head, m.th.Text.Render(TruncTail("Search: "+m.search+cursor, m.w)))
	}
	head = append(head, m.noticeLines()...)

	foot := append(m.spacer(), m.status(len(visible))...)
	foot = append(foot, m.footer(m.hints(len(visible)))[len(m.spacer()):]...)

	available := max(1, m.h-len(head)-len(foot))
	if len(visible) == 0 {
		empty := "No items."
		if m.loading {
			empty = "Loading…"
		}
		return append(append(head, m.th.Muted.Render("  "+empty)), foot...)
	}
	codeWidth := 0
	for _, it := range visible {
		codeWidth = max(codeWidth, DisplayWidth(it.Code))
	}
	codeWidth = min(codeWidth, max(1, m.w/3))
	heights := make([]int, len(visible))
	for i := range heights {
		heights[i] = 1
	}
	first, end := rowWindow(heights, m.focus, 0, available)
	for i := first; i < end; i++ {
		head = append(head, m.itemRow(visible[i], codeWidth, i == m.focus))
	}
	return append(head, foot...)
}
