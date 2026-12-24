package present

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/gustaborges/work/internal/diag"
)

// PickerTone selects the semantic styling of a picker block.
type PickerTone int

const (
	// PickerPlain is body text in the terminal foreground.
	PickerPlain PickerTone = iota
	// PickerWarning marks text that states a problem or a consequence.
	PickerWarning
)

// PickerCheck is one criterion on a details page. A criterion that is not met
// is marked and worded as such, so it stays readable without colour.
type PickerCheck struct {
	Label, Value string
	Met          bool
	// Unmet words the failure; empty means "missing".
	Unmet string
}

// PickerBlock is one paragraph of a details or confirmation page. Text, when
// set, precedes Properties and Checks as their heading.
type PickerBlock struct {
	Text       string
	Tone       PickerTone
	Properties []CatalogProperty
	Checks     []PickerCheck
}

// PickerPage is the title, orientation line and scrollable content of a screen.
type PickerPage struct {
	Title, Scope string
	Blocks       []PickerBlock
}

// PickerItem is one row of the list. Strings are drawn as given: the caller
// must neutralise terminal control characters in untrusted text.
type PickerItem struct {
	// ID identifies the row in selections and results; it must be unique.
	ID string
	// Title leads the row. Meta, when set on any item, forms a second aligned
	// column.
	Title, Meta string
	// Status is a short warning label shown at the end of the row.
	Status string
	// Preview is shown on the reserved line while the row has focus.
	Preview string
	// Detail is an optional second line, for rows that would otherwise look
	// identical.
	Detail string
	// Search is extra text the filter matches but the row does not show.
	Search string
	// Unavailable rows cannot be selected; toggling one opens its details.
	Unavailable bool
	Details     PickerPage
	// Column, when non-nil, lays the item out as a Work row: Title with the
	// column at its right, Meta below with Status at its right. Detail is not
	// shown.
	Column *Column
}

// PickerPrompt is a two-choice screen. Focus starts on Reject.
type PickerPrompt struct {
	Page           PickerPage
	Accept, Reject string
	// Danger styles the accepting choice as destructive.
	Danger bool
}

// PickerFollowUp is a further decision about one selected item, asked after the
// review is accepted. Rejecting it records ID as declined and moves on.
type PickerFollowUp struct {
	ID string
	PickerPrompt
}

// PickerReview is the consent screen for a selection. Rejecting it returns to
// the list, or cancels when there is no list behind it.
type PickerReview struct {
	PickerPrompt
	FollowUps []PickerFollowUp
}

// PickerSpec configures a Picker.
type PickerSpec struct {
	Title, Scope string
	// Noun and NounOne name the rows in the count line, e.g. "importers" and
	// "importer".
	Noun, NounOne string
	// ExitLabel words what Esc does on the list, e.g. "exit".
	ExitLabel string
	// SelectLabel and RemoveLabel are the selection action offered on the
	// details page of an available item. An empty SelectLabel offers none.
	SelectLabel, RemoveLabel string
	Items                    []PickerItem
	// Direct names items already chosen by the caller: the picker opens on
	// their review and never shows the list.
	Direct []string
	// Review builds the consent screen for the chosen ids, given in item order
	// (or Direct order). It is called synchronously from the UI loop each time
	// the review opens; an error ends the picker and is returned unchanged.
	Review func(ids []string) (PickerReview, error)
	// Updates, when set, changes item columns while the picker is open. It is
	// read until closed; the sender must not block on it once the picker is gone.
	Updates <-chan RowUpdate
	// Open, when set, lets "o" on the list open the focused item's Column.URL.
	// It runs off the UI loop and returns a notice to show, or "".
	Open func(url string) string
}

// PickerResult is an accepted selection.
type PickerResult struct {
	// Selected holds the reviewed ids.
	Selected []string
	// Declined holds the follow-up ids that were rejected.
	Declined []string
}

type pickerScreen int

const (
	pickerList pickerScreen = iota
	pickerDetails
	pickerConfirm
	pickerFollowUp
)

// pickerPos is one entry of the back stack; cursor is the focused action row.
type pickerPos struct {
	screen         pickerScreen
	item           int
	cursor, scroll int
}

type pickerModel struct {
	baseFrame
	spec     PickerSpec
	selected map[string]bool

	cursor, offset int
	query          string
	filtering      bool
	// held is an item kept listed although an update stopped it matching the
	// query, so the cursor never jumps to another one.
	held string

	stack    []pickerPos
	review   PickerReview
	reviewed []string
	follow   int
	declined []string

	// rows is how many list rows or body lines the last frame showed; paging
	// moves by that much.
	rows int

	done, cancelled bool
	fatal           error
	// notice reports on the last "o" until the next key press.
	notice string
}

func newPickerModel(pio IO, spec PickerSpec) (*pickerModel, error) {
	// Updates change items in place, which must not reach the caller's slice.
	spec.Items = slices.Clone(spec.Items)
	m := &pickerModel{baseFrame: newBaseFrame(pio), spec: spec, selected: map[string]bool{}, stack: []pickerPos{{screen: pickerList}}, rows: 1}
	if len(spec.Direct) == 0 {
		return m, nil
	}
	review, err := spec.Review(slices.Clone(spec.Direct))
	if err != nil {
		return nil, err
	}
	m.review, m.reviewed = review, slices.Clone(spec.Direct)
	m.stack = []pickerPos{{screen: pickerConfirm}}
	return m, nil
}

func (m *pickerModel) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, waitForRow(m.spec.Updates))
}

// apply changes one item's column, keeping the cursor on the same item.
func (m *pickerModel) apply(u RowUpdate) {
	i := slices.IndexFunc(m.spec.Items, func(it PickerItem) bool { return it.ID == u.ID })
	if i < 0 {
		return
	}
	focused, ok := m.focused()
	column := u.Column
	m.spec.Items[i].Column = &column
	if ok {
		m.held = m.spec.Items[focused].ID
		m.cursor = max(0, slices.Index(m.matches(), focused))
	}
}

func (m *pickerModel) pos() *pickerPos { return &m.stack[len(m.stack)-1] }

func (m *pickerModel) push(p pickerPos) { m.stack = append(m.stack, p) }

// back pops one screen; with nothing behind it, the picker is cancelled.
func (m *pickerModel) back() tea.Cmd {
	if len(m.stack) == 1 {
		return m.cancel()
	}
	m.stack = m.stack[:len(m.stack)-1]
	return nil
}

func (m *pickerModel) cancel() tea.Cmd {
	m.cancelled = true
	return tea.Quit
}

func (m *pickerModel) finish() tea.Cmd {
	m.done = true
	return tea.Quit
}

// matches returns the indices of the items the query lets through.
func (m *pickerModel) matches() []int {
	needle := strings.ToLower(strings.TrimSpace(m.query))
	out := make([]int, 0, len(m.spec.Items))
	for i, it := range m.spec.Items {
		hay := strings.Join([]string{it.Title, it.Meta, it.Status, it.Detail, it.Preview, it.Search}, " ")
		if it.Column != nil {
			hay += " " + it.Column.text()
		}
		if needle == "" || it.ID == m.held || strings.Contains(strings.ToLower(hay), needle) {
			out = append(out, i)
		}
	}
	return out
}

func (m *pickerModel) focused() (int, bool) {
	found := m.matches()
	if len(found) == 0 {
		return 0, false
	}
	m.cursor = max(0, min(m.cursor, len(found)-1))
	return found[m.cursor], true
}

func (m *pickerModel) selection() []string {
	var ids []string
	for _, it := range m.spec.Items {
		if m.selected[it.ID] {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

func (m *pickerModel) toggle(i int) {
	id := m.spec.Items[i].ID
	if m.selected[id] {
		delete(m.selected, id)
	} else {
		m.selected[id] = true
	}
}

func (m *pickerModel) actionable(i int) bool {
	return m.spec.SelectLabel != "" && !m.spec.Items[i].Unavailable
}

func (m *pickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.absorb(msg) {
		return m, nil
	}
	switch v := msg.(type) {
	case RowUpdate:
		m.apply(v)
		return m, waitForRow(m.spec.Updates)
	case openedMsg:
		m.notice = v.notice
	case tea.PasteMsg:
		if m.pos().screen == pickerList && m.filtering {
			m.setQuery(m.query + collapseToLine(v.Content))
		}
	case tea.KeyPressMsg:
		if m.done || m.cancelled {
			return m, nil
		}
		m.notice = ""
		key := v.String()
		if key == "ctrl+c" {
			return m, m.cancel()
		}
		switch m.pos().screen {
		case pickerList:
			return m, m.updateList(key, v.Text)
		case pickerDetails:
			return m, m.updateDetails(key)
		default:
			return m, m.updatePrompt(key)
		}
	}
	return m, nil
}

func (m *pickerModel) setQuery(q string) {
	m.query, m.held = q, ""
	m.cursor, m.offset = 0, 0
}

func (m *pickerModel) move(to int) {
	m.cursor = max(0, min(to, len(m.matches())-1))
}

func (m *pickerModel) updateList(key, text string) tea.Cmd {
	if m.filtering {
		switch key {
		case "enter", "esc":
			m.filtering = false
		case "up":
			m.move(m.cursor - 1)
		case "down":
			m.move(m.cursor + 1)
		case "backspace":
			if r := []rune(m.query); len(r) > 0 {
				m.setQuery(string(r[:len(r)-1]))
			}
		case "ctrl+u":
			m.setQuery("")
		default:
			printable := strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return -1
				}
				return r
			}, text)
			if printable != "" {
				m.setQuery(m.query + printable)
			}
		}
		return nil
	}
	switch key {
	case "esc":
		return m.cancel()
	case "up", "k":
		m.move(m.cursor - 1)
	case "down", "j":
		m.move(m.cursor + 1)
	case "pgup":
		m.move(m.cursor - m.rows)
	case "pgdown":
		m.move(m.cursor + m.rows)
	case "home":
		m.move(0)
	case "end":
		m.move(len(m.spec.Items))
	case "/":
		m.filtering = true
	case openKey:
		if i, ok := m.focused(); ok && m.spec.Open != nil {
			notice, cmd := openRow(m.spec.Open, m.spec.Items[i].Column)
			m.notice = notice
			return cmd
		}
	case "space", " ":
		if i, ok := m.focused(); ok {
			if m.spec.Items[i].Unavailable {
				m.push(pickerPos{screen: pickerDetails, item: i})
			} else {
				m.toggle(i)
			}
		}
	case "i":
		if i, ok := m.focused(); ok {
			m.push(pickerPos{screen: pickerDetails, item: i})
		}
	case "enter":
		ids := m.selection()
		if len(ids) == 0 {
			return nil
		}
		review, err := m.spec.Review(slices.Clone(ids))
		if err != nil {
			m.fatal = err
			return tea.Quit
		}
		m.review, m.reviewed = review, ids
		m.push(pickerPos{screen: pickerConfirm})
	}
	return nil
}

func (m *pickerModel) scroll(key string) {
	p := m.pos()
	switch key {
	case "pgup":
		p.scroll -= m.rows
	case "pgdown":
		p.scroll += m.rows
	}
	p.scroll = max(0, p.scroll)
}

func (m *pickerModel) updateDetails(key string) tea.Cmd {
	p := m.pos()
	switch key {
	case "esc":
		return m.back()
	case "enter", "space", " ":
		if m.actionable(p.item) {
			m.toggle(p.item)
			return m.back()
		}
	case "up", "k":
		p.scroll = max(0, p.scroll-1)
	case "down", "j":
		p.scroll++
	default:
		m.scroll(key)
	}
	return nil
}

func (m *pickerModel) prompt() PickerPrompt {
	if m.pos().screen == pickerFollowUp {
		return m.review.FollowUps[m.follow].PickerPrompt
	}
	return m.review.PickerPrompt
}

func (m *pickerModel) updatePrompt(key string) tea.Cmd {
	p := m.pos()
	switch key {
	case "esc":
		return m.back()
	case "up", "k", "home":
		p.cursor = 0
	case "down", "j", "end":
		p.cursor = 1
	case "enter", "space", " ":
		accepted := p.cursor == 1
		if p.screen == pickerConfirm {
			if !accepted {
				return m.back()
			}
			if len(m.review.FollowUps) == 0 {
				return m.finish()
			}
			m.follow, m.declined = 0, nil
			m.push(pickerPos{screen: pickerFollowUp})
			return nil
		}
		if !accepted {
			m.declined = append(m.declined, m.review.FollowUps[m.follow].ID)
		}
		if m.follow == len(m.review.FollowUps)-1 {
			return m.finish()
		}
		m.follow++
		// The next question replaces this one, so Esc always returns to the
		// review rather than walking back through answers.
		*p = pickerPos{screen: pickerFollowUp}
	default:
		m.scroll(key)
	}
	return nil
}

// Picker runs a full-screen multi-selection with details, filtering and a
// reviewed confirmation, and returns once the terminal has been restored.
// Nothing is mutated: the caller acts on the result. Esc with nothing behind it,
// rejecting a Direct review, Ctrl+C and context cancellation all return
// diag.Cancelled. Callers gate on an interactive terminal first.
func Picker(ctx context.Context, pio IO, spec PickerSpec) (PickerResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	m, err := newPickerModel(pio, spec)
	if err != nil {
		return PickerResult{}, err
	}
	if _, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(pio.in()), tea.WithOutput(pio.ui())).Run(); err != nil {
		if errors.Is(err, context.Canceled) {
			return PickerResult{}, diag.New(diag.Cancelled, "cancelled")
		}
		return PickerResult{}, diag.Wrap(diag.Usage, err, "the interactive prompt could not be shown")
	}
	return m.result()
}

func (m *pickerModel) result() (PickerResult, error) {
	switch {
	case m.fatal != nil:
		return PickerResult{}, m.fatal
	case !m.done:
		return PickerResult{}, diag.New(diag.Cancelled, "cancelled")
	}
	return PickerResult{Selected: m.reviewed, Declined: m.declined}, nil
}
