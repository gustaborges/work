package present

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/gustaborges/work/internal/diag"
)

// RepositorySpec keeps persistence and domain validation outside the terminal model.
type RepositorySpec struct {
	Load  func(context.Context) (RepositoryData, error)
	Apply func(context.Context, RepositoryEdit) error
}
type RepositoryEdit struct {
	Kind                              string
	Values, Reviewed, ReviewedVisible []string
}
type RepositoryLocator struct{ Ref, Name, Description, Source string }
type RepositoryData struct {
	Roots, Policy []string
	Locators      []RepositoryLocator
}
type repositoryPage struct {
	kind           string
	cursor, offset int
	bodyOffset     int
	ref, input     string
}
type repositoryResult struct {
	data      RepositoryData
	err       error
	notice    string
	applied   bool
	refreshed bool
}
type repositoryModel struct {
	baseFrame
	ctx             context.Context
	spec            RepositorySpec
	data            RepositoryData
	tab             int
	pages           []repositoryPage
	draft, reviewed []string
	reviewedVisible []string
	notice, problem string
	busy, cancelled bool
	changed         bool
	loaded          bool
	fatal           error
}

func newRepository(ctx context.Context, pio IO, spec RepositorySpec) *repositoryModel {
	return &repositoryModel{baseFrame: newBaseFrame(pio), ctx: ctx, spec: spec, pages: []repositoryPage{{kind: "root"}}, busy: true}
}
func (m *repositoryModel) Init() tea.Cmd { return tea.Batch(tea.RequestBackgroundColor, m.load()) }
func (m *repositoryModel) load() tea.Cmd {
	return func() tea.Msg { d, e := m.spec.Load(m.ctx); return repositoryResult{data: d, err: e} }
}
func (m *repositoryModel) page() *repositoryPage { return &m.pages[len(m.pages)-1] }
func (m *repositoryModel) push(kind, ref string) {
	m.pages = append(m.pages, repositoryPage{kind: kind, ref: ref})
	m.problem = ""
}
func (m *repositoryModel) back() {
	if len(m.pages) > 1 {
		m.pages = m.pages[:len(m.pages)-1]
	}
	m.problem = ""
}
func (m *repositoryModel) locator(ref string) RepositoryLocator {
	for _, l := range m.data.Locators {
		if l.Ref == ref {
			return l
		}
	}
	return RepositoryLocator{Ref: ref, Name: ref}
}
func (m *repositoryModel) locatorLabel(locator RepositoryLocator) string {
	if m.hasLocatorNameCollision(locator) {
		return locator.Ref + " · " + locator.Name
	}
	return locator.Name
}
func (m *repositoryModel) hasLocatorNameCollision(locator RepositoryLocator) bool {
	for _, other := range m.data.Locators {
		if other.Ref != locator.Ref && other.Name == locator.Name {
			return true
		}
	}
	return false
}
func (m *repositoryModel) addableLocators() []RepositoryLocator {
	var out []RepositoryLocator
	for _, locator := range m.data.Locators {
		if !slices.Contains(m.draft, locator.Ref) {
			out = append(out, locator)
		}
	}
	return out
}
func (m *repositoryModel) visiblePolicy() []string {
	out := []string{}
	for _, ref := range m.data.Policy {
		for _, l := range m.data.Locators {
			if ref == l.Ref {
				out = append(out, ref)
				break
			}
		}
	}
	return out
}
func (m *repositoryModel) rows() []string {
	p := m.page()
	switch p.kind {
	case "root":
		switch m.tab {
		case 0:
			return append([]string{"Add a search root"}, m.data.Roots...)
		case 1:
			out := []string{"Edit search order"}
			for i, ref := range m.visiblePolicy() {
				out = append(out, fmt.Sprintf("%d. %s", i+1, m.locatorLabel(m.locator(ref))))
			}
			return out
		default:
			out := []string{}
			for _, l := range m.data.Locators {
				out = append(out, m.locatorLabel(l))
			}
			return out
		}
	case "edit":
		out := []string{}
		for i, ref := range m.draft {
			out = append(out, fmt.Sprintf("%d. %s", i+1, m.locatorLabel(m.locator(ref))))
		}
		return out
	case "add":
		out := []string{}
		for _, l := range m.addableLocators() {
			out = append(out, m.locatorLabel(l))
		}
		return out
	case "remove":
		return []string{"Cancel", "Remove root"}
	case "review":
		return []string{"Cancel", "Apply order"}
	}
	return nil
}
func (m *repositoryModel) apply(edit RepositoryEdit, notice string) tea.Cmd {
	m.busy = true
	edit.Values = slices.Clone(edit.Values)
	edit.Reviewed = append([]string{}, m.reviewed...)
	edit.ReviewedVisible = slices.Clone(edit.ReviewedVisible)
	return func() tea.Msg {
		if err := m.spec.Apply(m.ctx, edit); err != nil {
			if m.spec.Load != nil {
				d, loadErr := m.spec.Load(m.ctx)
				if loadErr == nil {
					return repositoryResult{data: d, err: err, refreshed: true}
				}
			}
			return repositoryResult{err: err}
		}
		d, e := m.spec.Load(m.ctx)
		return repositoryResult{data: d, err: e, notice: notice, applied: true}
	}
}
func (m *repositoryModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.absorb(msg) {
		return m, nil
	}
	switch v := msg.(type) {
	case repositoryResult:
		m.busy = false
		if !m.loaded && v.err != nil {
			m.fatal = v.err
			return m, tea.Quit
		}
		m.loaded = true
		if v.refreshed {
			m.data = v.data
		}
		if v.applied {
			m.changed = true
			m.pages = m.pages[:1]
			m.notice = v.notice
		} else if m.page().kind == "review" && diag.Token(v.err) == diag.AdministrationConflict.Token {
			m.pages = m.pages[:1]
			m.notice = ""
		}
		if v.err != nil {
			m.problem = v.err.Error()
		} else {
			m.data = v.data
			m.problem = ""
		}
		return m, nil
	case tea.PasteMsg:
		if !m.busy && m.page().kind == "form" {
			m.page().input += collapseToLine(v.Content)
		}
	case tea.KeyPressMsg:
		if m.busy {
			return m, nil
		}
		key := v.String()
		p := m.page()
		if key == "ctrl+c" {
			m.cancelled = true
			return m, tea.Quit
		}
		if key == "esc" {
			if len(m.pages) == 1 {
				return m, tea.Quit
			}
			m.back()
			return m, nil
		}
		if p.kind == "form" {
			switch key {
			case "enter":
				return m, m.apply(RepositoryEdit{Kind: "root-add", Values: []string{p.input}}, "Search root added · "+p.input)
			case "ctrl+u":
				p.input = ""
			case "backspace":
				r := []rune(p.input)
				if len(r) > 0 {
					p.input = string(r[:len(r)-1])
				}
			default:
				if v.Text != "" {
					p.input += strings.Map(func(r rune) rune {
						if unicode.IsControl(r) {
							return -1
						}
						return r
					}, v.Text)
				}
			}
			return m, nil
		}
		if p.kind == "root" && (key == "left" || key == "right") {
			if key == "left" {
				m.tab = (m.tab + 2) % 3
			} else {
				m.tab = (m.tab + 1) % 3
			}
			p.cursor = 0
			p.offset = 0
			m.notice = ""
			return m, nil
		}
		rows := m.rows()
		p.cursor = min(p.cursor, max(0, len(rows)-1))
		switch key {
		case "pgdown":
			p.bodyOffset++
		case "pgup":
			p.bodyOffset = max(0, p.bodyOffset-1)
		case "up":
			p.cursor = max(0, p.cursor-1)
			if p.kind == "add" || p.kind == "edit" {
				p.bodyOffset = 0
			}
		case "down":
			p.cursor = min(max(0, len(rows)-1), p.cursor+1)
			if p.kind == "add" || p.kind == "edit" {
				p.bodyOffset = 0
			}
		case "alt+up", "alt+down", "ctrl+up", "ctrl+down":
			if p.kind == "edit" {
				j := p.cursor - 1
				if key == "alt+down" || key == "ctrl+down" {
					j = p.cursor + 1
				}
				if j >= 0 && j < len(m.draft) {
					m.draft[p.cursor], m.draft[j] = m.draft[j], m.draft[p.cursor]
					p.cursor = j
				}
			}
		case "a":
			if p.kind == "edit" {
				m.push("add", "")
			} else if p.kind == "root" && m.tab == 0 {
				m.reviewed = slices.Clone(m.data.Roots)
				m.push("form", "")
			}
		case "d":
			if p.kind == "edit" && len(m.draft) > 0 {
				m.draft = slices.Delete(m.draft, p.cursor, p.cursor+1)
				p.cursor = min(p.cursor, max(0, len(m.draft)-1))
				p.bodyOffset = 0
			} else if p.kind == "root" && m.tab == 0 && p.cursor > 0 {
				m.reviewed = slices.Clone(m.data.Roots)
				m.push("remove", m.data.Roots[p.cursor-1])
			}
		case "enter":
			switch p.kind {
			case "root":
				switch m.tab {
				case 0:
					m.reviewed = slices.Clone(m.data.Roots)
					if p.cursor == 0 {
						m.push("form", "")
					} else {
						m.push("remove", m.data.Roots[p.cursor-1])
					}
				case 1:
					if p.cursor == 0 {
						m.reviewedVisible = m.visiblePolicy()
						m.draft = slices.Clone(m.reviewedVisible)
						m.reviewed = slices.Clone(m.data.Policy)
						m.push("edit", "")
					} else {
						m.push("details", m.visiblePolicy()[p.cursor-1])
					}
				case 2:
					if len(rows) > 0 {
						m.push("details", m.data.Locators[p.cursor].Ref)
					}
				}
			case "edit":
				m.push("review", "")
			case "add":
				available := m.addableLocators()
				if len(available) > 0 {
					m.draft = append(m.draft, available[p.cursor].Ref)
					m.back()
					m.page().cursor = len(m.draft) - 1
					m.page().bodyOffset = 0
				}
			case "remove":
				if p.cursor == 0 {
					m.back()
				} else {
					return m, m.apply(RepositoryEdit{Kind: "root-remove", Values: []string{p.ref}}, "Search root removed · "+p.ref)
				}
			case "review":
				if p.cursor == 0 {
					m.back()
				} else {
					edit := RepositoryEdit{Kind: "policy-replace", Values: m.draft, ReviewedVisible: m.reviewedVisible}
					return m, m.apply(edit, "Search order saved")
				}
			}
		}
	}
	return m, nil
}

// propertyLines uses display cells, including for continuation indentation.
func propertyLines(properties []CatalogProperty, width int) []string {
	labelWidth := 0
	for _, p := range properties {
		labelWidth = max(labelWidth, DisplayWidth(p.Label))
	}
	out := []string{}
	for _, p := range properties {
		indent := min(labelWidth+2, max(0, width/2))
		label := TruncTail(p.Label, max(0, indent-2))
		values := strings.Split(ansi.Wrap(p.Value, max(1, width-indent), ""), "\n")
		for i, v := range values {
			prefix := strings.Repeat(" ", indent)
			if i == 0 {
				prefix = label + strings.Repeat(" ", max(0, indent-DisplayWidth(label)))
			}
			out = append(out, prefix+v)
		}
	}
	return out
}
func (m *repositoryModel) View() tea.View {
	p := m.page()
	rows := m.rows()
	p.cursor = min(p.cursor, max(0, len(rows)-1))
	title := "Repository discovery"
	content := []string{}
	hints := []keyHint{{key: "↑ ↓", label: "move"}, {key: "Enter", label: "select"}, {key: "← →", label: "sections"}, {key: "Esc", label: "exit"}}
	var focusedLocator RepositoryLocator
	var addable []RepositoryLocator
	switch p.kind {
	case "root":
		if m.tab == 0 {
			content = append(content, "Configured locators can use these directories to find clones.")
			hints = []keyHint{{key: "↑ ↓", label: "move"}, {key: "Enter", label: "select"}, {key: "a", label: "add"}, {key: "d", label: "remove"}, {key: "← →", label: "sections"}, {key: "Esc", label: "exit"}}
		}
		if m.tab == 1 {
			content = append(content, "Locators are tried in the order shown.")
		}
	case "form":
		title = "Add a search root"
		content = []string{"Directory", TruncMiddle(p.input, max(1, m.w-1)) + "█"}
		hints = []keyHint{{key: "Enter", label: "add"}, {key: "Ctrl+U", label: "clear"}, {key: "Esc", label: "back"}}
	case "edit":
		title = "Edit search order"
		if len(m.draft) > 0 {
			focusedLocator = m.locator(m.draft[p.cursor])
		}
		modifier := "Alt"
		if runtime.GOOS == "darwin" {
			modifier = "Option"
		}
		hints = []keyHint{{key: "↑ ↓", label: "move"}, {key: modifier + "+↑ ↓", label: "reorder"}, {key: "a", label: "add"}, {key: "d", label: "remove"}, {key: "Enter", label: "review"}, {key: "Esc", label: "back"}}
	case "add":
		title = "Add to search order"
		hints = []keyHint{{key: "↑ ↓", label: "move"}, {key: "Enter", label: "select"}, {key: "Esc", label: "back"}}
		addable = m.addableLocators()
		if len(addable) > 0 {
			focusedLocator = addable[p.cursor]
		}
	case "remove":
		title = "Remove this search root?"
		content = []string{p.ref, "Repository searches will stop using this directory. Its files stay in place."}
		hints = []keyHint{{key: "↑ ↓", label: "move"}, {key: "Enter", label: "choose"}, {key: "PgUp/PgDn", label: "scroll"}, {key: "Esc", label: "back"}}
	case "review":
		title = "Apply this search order?"
		for i, ref := range m.draft {
			content = append(content, fmt.Sprintf("%d. %s", i+1, m.locatorLabel(m.locator(ref))))
		}
		if len(content) == 0 {
			content = []string{"No locators will be tried."}
		}
		hints = []keyHint{{key: "↑ ↓", label: "move"}, {key: "Enter", label: "choose"}, {key: "PgUp/PgDn", label: "scroll"}, {key: "Esc", label: "back"}}
	case "details":
		l := m.locator(p.ref)
		title = l.Name
		position := "Not configured"
		if i := slices.Index(m.data.Policy, p.ref); i >= 0 {
			position = fmt.Sprintf("Position %d", i+1)
		}
		content = append(content, l.Description, "")
		plugin, _, _ := strings.Cut(l.Ref, "/")
		_, marketplace, _ := strings.Cut(plugin, "@")
		source := l.Source
		if source == "" {
			source = "Unknown"
		}
		content = append(content, propertyLines([]CatalogProperty{{"Locator", l.Ref}, {"Plugin", plugin}, {"Marketplace", marketplace}, {"Source", source}, {"Search order", position}}, m.w)...)
		content = append(content, "", "To disable this locator, disable its plugin.")
		hints = []keyHint{{key: "PgUp/PgDn", label: "scroll"}, {key: "Esc", label: "back"}}
	}
	if focusedLocator.Ref != "" &&
		DisplayWidth(focusedLocator.Ref) > m.w-MarkerSlot-DisplayWidth(fmt.Sprintf("%d. ", p.cursor+1)) &&
		m.hasLocatorNameCollision(focusedLocator) {
		// Keep the full identity readable when a one-line row truncates it.
		content = append(content, focusedLocator.Ref)
		hints = append(hints, keyHint{key: "PgUp/PgDn", label: "scroll"})
	}
	scope := "CLI settings"
	if p.kind == "form" {
		scope = ""
	}
	lines := m.header(title, scope)
	if p.kind == "root" {
		tabs := []string{"Search roots", "Search order", "Locators"}
		for i, t := range tabs {
			if i == m.tab {
				tabs[i] = m.th.Primary.Render("[" + t + "]")
			} else {
				tabs[i] = m.th.Muted.Render(t)
			}
		}
		lines = append(lines, strings.Join(tabs, "  "))
		lines = append(lines, m.spacer()...)
	}
	if m.busy {
		hints = nil
	}
	help := m.footer(hints)
	status := m.notice
	if m.problem != "" {
		status = m.problem
	}
	if m.busy {
		status = "Working…"
	}
	statusLines := []string{}
	if status != "" {
		style := m.th.Success
		if m.problem != "" {
			style = m.th.Danger
		}
		if m.busy {
			style = m.th.Muted
		}
		wrapped := strings.Split(ansi.Wrap(status, max(1, m.w), ""), "\n")
		for _, line := range wrapped[:min(2, len(wrapped))] {
			statusLines = append(statusLines, style.Render(line))
		}
	}
	budget := max(1, m.h-len(lines)-len(help)-len(statusLines))
	body := []string{}
	for _, c := range content {
		body = append(body, strings.Split(ansi.Wrap(c, max(1, m.w), ""), "\n")...)
	}
	if len(rows) > 0 {
		multiline := (p.kind == "root" && m.tab == 2) || p.kind == "add"
		heights := make([]int, len(rows))
		for i := range heights {
			heights[i] = 1
			if multiline {
				heights[i] = 2
			}
		}
		// Prose scrolls independently, leaving a complete focused entry and count.
		reserved := heights[p.cursor] + 1
		if p.kind == "review" || p.kind == "remove" {
			reserved = len(rows)
		}
		limit := max(0, budget-reserved)
		p.bodyOffset = max(0, min(p.bodyOffset, max(0, len(body)-limit)))
		body = body[p.bodyOffset:min(len(body), p.bodyOffset+limit)]
		countHeight := 1
		if p.kind == "review" || p.kind == "remove" {
			countHeight = 0
		}
		first, end := entryWindow(heights, p.cursor, p.offset, max(1, budget-len(body)-countHeight), m.entryGap(multiline))
		p.offset = first
		for i := first; i < end; i++ {
			if i > first && m.entryGap(multiline) > 0 {
				body = append(body, "")
			}
			secondary := ""
			if multiline {
				ref := ""
				if p.kind == "root" {
					ref = m.data.Locators[i].Ref
				} else {
					ref = addable[i].Ref
				}
				secondary = m.locator(ref).Description
				if secondary == "" {
					secondary = " "
				}
			}
			body = append(body, m.optionRow(RowSpec{Width: m.w, Focused: i == p.cursor, Primary: rows[i], Secondary: secondary})...)
		}
		if first > 0 || end < len(rows) {
			body = append(body, m.th.Muted.Render(fmt.Sprintf("%d–%d of %d", first+1, end, len(rows))))
		}
	} else {
		if p.kind == "add" {
			body = append(body, "Every available locator is already in the search order.")
		}
		if p.kind == "edit" {
			body = append(body, "No locators in the search order.")
		}
		if p.kind == "root" && m.tab == 2 {
			body = append(body, "No locators available. Enable a plugin that provides one.")
		}
		if len(body) > budget {
			p.bodyOffset = max(0, min(p.bodyOffset, len(body)-budget))
			body = body[p.bodyOffset:min(len(body), p.bodyOffset+budget)]
		}
	}
	lines = append(lines, body...)
	for len(lines) < m.h-len(help)-len(statusLines) {
		lines = append(lines, "")
	}
	lines = append(lines, statusLines...)
	lines = append(lines, help...)
	v := m.clamp(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}
func Repository(ctx context.Context, pio IO, spec RepositorySpec) error {
	m := newRepository(ctx, pio, spec)
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(pio.in()), tea.WithOutput(pio.ui())).Run()
	if err != nil {
		return err
	}
	if m.fatal != nil {
		return m.fatal
	}
	if m.changed {
		_, _ = io.WriteString(pio.ui(), m.th.Success.Render("✔ Changes saved successfully.")+"\n")
	}
	if m.cancelled {
		return diag.New(diag.Cancelled, "cancelled")
	}
	return nil
}
