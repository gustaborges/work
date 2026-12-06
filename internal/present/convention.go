package present

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/gustaborges/work/internal/diag"
)

// ConventionOption contains only provider-declared presentation data.
type ConventionOption struct {
	Ref, Name, Source string
	Patterns          []string
}
type ConventionSpec struct {
	Repository, Current, UnavailableReason string
	Available                              bool
	Options                                []ConventionOption
	Apply                                  func(context.Context, string) error
}
type conventionSaved struct{ err error }
type conventionModel struct {
	baseFrame
	ctx                                context.Context
	spec                               ConventionSpec
	cursor, offset, bodyOffset, choice int
	review, busy, saved, cancelled     bool
	fatal                              error
}

func newConvention(ctx context.Context, pio IO, spec ConventionSpec) *conventionModel {
	m := &conventionModel{baseFrame: newBaseFrame(pio), ctx: ctx, spec: spec}
	for i, o := range spec.Options {
		if spec.Available && o.Ref == spec.Current {
			m.cursor = i
			break
		}
	}
	return m
}
func (m *conventionModel) Init() tea.Cmd  { return tea.RequestBackgroundColor }
func (o ConventionOption) plugin() string { p, _, _ := strings.Cut(o.Ref, "/"); return p }
func (m *conventionModel) current(o ConventionOption) bool {
	return m.spec.Available && o.Ref == m.spec.Current
}
func (m *conventionModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.absorb(msg) {
		return m, nil
	}
	if result, ok := msg.(conventionSaved); ok {
		m.busy = false
		m.fatal = result.err
		m.saved = result.err == nil
		return m, tea.Quit
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok || m.busy {
		return m, nil
	}
	switch key.String() {
	case "ctrl+c":
		m.cancelled = true
		return m, tea.Quit
	case "esc":
		if m.review {
			m.review = false
			return m, nil
		}
		return m, tea.Quit
	}
	if m.review {
		switch key.String() {
		case "up", "k", "home":
			m.choice = 0
		case "down", "j", "end":
			m.choice = 1
		case "pgdown":
			m.bodyOffset += max(1, m.h-12)
		case "pgup":
			m.bodyOffset = max(0, m.bodyOffset-max(1, m.h-12))
		case "enter", "space":
			if m.choice == 0 || m.current(m.spec.Options[m.cursor]) {
				m.review = false
				return m, nil
			}
			m.busy = true
			ref := m.spec.Options[m.cursor].Ref
			return m, func() tea.Msg { return conventionSaved{m.spec.Apply(m.ctx, ref)} }
		}
	} else {
		count := len(m.spec.Options)
		switch key.String() {
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = min(max(0, count-1), m.cursor+1)
		case "home":
			m.cursor = 0
		case "end":
			m.cursor = max(0, count-1)
		case "pgdown":
			m.cursor = min(max(0, count-1), m.cursor+max(1, (m.h-9)/2))
		case "pgup":
			m.cursor = max(0, m.cursor-max(1, (m.h-9)/2))
		case "enter", "space":
			if count > 0 {
				m.review = true
				m.choice = 0
				m.bodyOffset = 0
			}
		}
	}
	return m, nil
}
func (m *conventionModel) row(text string, focused bool) string { return m.focusRow(text, focused) }

func (m *conventionModel) entry(o ConventionOption, state string, focused bool) string {
	available := max(1, m.w-2-4-7)
	nameWidth := min(24, max(10, available/2))
	pluginWidth := max(1, available-nameWidth)
	return m.line(focused, m.marker(focused), styledSegment{pad(TruncTail(o.Name, nameWidth), nameWidth), m.titleStyle(focused)}, styledSegment{"  " + pad(TruncMiddle(o.plugin(), pluginWidth), pluginWidth) + "  " + state, m.th.Muted})
}

// columns budgets the identity, provider, and state in terminal cells.
func (m *conventionModel) columns(name, plugin, state string) string {
	available := max(1, m.w-2-4-7)
	nameWidth := min(24, max(10, available/2))
	pluginWidth := max(1, available-nameWidth)
	cell := func(s string, w int) string {
		s = TruncTail(s, w)
		return s + strings.Repeat(" ", max(0, w-DisplayWidth(s)))
	}
	return cell(name, nameWidth) + "  " + cell(TruncMiddle(plugin, pluginWidth), pluginWidth) + "  " + state
}
func (m *conventionModel) View() tea.View {
	lines := m.header("Branch convention", m.spec.Repository)
	hints := []keyHint{{key: "↑ ↓", label: "move"}, {key: "Enter", label: "details"}, {key: "Esc", label: "exit"}}
	var help []string
	if m.review {
		o := m.spec.Options[m.cursor]
		lines[0] = m.th.Primary.Render(TruncTail(o.Name, m.w))
		_, marketplace, _ := strings.Cut(o.plugin(), "@")
		source := o.Source
		if source == "" {
			source = "Unknown"
		}
		body := propertyLines([]CatalogProperty{{"Convention", o.Ref}, {"Plugin", o.plugin()}, {"Marketplace", marketplace}, {"Source", source}}, m.w)
		body = append(body, "", "Branch patterns")
		for _, p := range o.Patterns {
			body = append(body, strings.Split(ansi.Wrap("  "+p, max(1, m.w), ""), "\n")...)
		}
		body = append(body, "", "Applies to new branches in this repository.")
		current := m.current(o)
		hints = []keyHint{{key: "↑ ↓", label: "move"}, {key: "Enter", label: "choose"}, {key: "Esc", label: "back"}, {key: "PgUp/PgDn", label: "scroll"}}
		if current {
			hints = []keyHint{{key: "Enter", label: "back"}, {key: "Esc", label: "back"}, {key: "PgUp/PgDn", label: "scroll"}}
		}
		help = m.footer(hints)
		actions := 2
		budget := max(1, m.h-len(lines)-actions-len(help)-1-len(m.spacer()))
		m.bodyOffset = min(m.bodyOffset, max(0, len(body)-budget))
		lines = append(lines, body[m.bodyOffset:min(len(body), m.bodyOffset+budget)]...)
		if len(body) > budget {
			lines = append(lines, m.th.Muted.Render(fmt.Sprintf("%d–%d of %d · PgUp/PgDn scroll", m.bodyOffset+1, min(len(body), m.bodyOffset+budget), len(body))))
		} else {
			lines = append(lines, m.spacer()...)
		}
		lines = append(lines, m.spacer()...)
		lines = append(lines, m.row("Back", m.choice == 0 || current))
		if current {
			lines = append(lines, m.th.Muted.Render("Current convention"))
		} else {
			lines = append(lines, m.row("Use convention", m.choice == 1))
		}
	} else {
		if m.spec.Current == "" {
			lines = append(lines, "No branch convention selected.")
			lines = append(lines, m.spacer()...)
		} else if !m.spec.Available {
			reason := m.spec.UnavailableReason
			if reason == "" {
				reason = "Provider unavailable"
			}
			lines = append(lines, m.th.Warning.Render("Current convention unavailable"))
			lines = append(lines, TruncTail(m.spec.Current, m.w), TruncTail(reason, m.w))
			lines = append(lines, m.spacer()...)
		}
		help = m.footer(hints)
		if len(m.spec.Options) == 0 {
			help = m.footer([]keyHint{{key: "Esc", label: "exit"}})
			lines = append(lines, "No available conventions. Install or enable a provider.")
		} else {
			lines = append(lines, m.th.Muted.Render("  "+m.columns("Convention", "Plugin", "State")))
			visible := max(1, m.h-len(lines)-len(help)-1)
			if m.cursor < m.offset {
				m.offset = m.cursor
			}
			if m.cursor >= m.offset+visible {
				m.offset = m.cursor - visible + 1
			}
			m.offset = min(m.offset, max(0, len(m.spec.Options)-visible))
			end := min(len(m.spec.Options), m.offset+visible)
			for i := m.offset; i < end; i++ {
				o := m.spec.Options[i]
				state := ""
				if m.current(o) {
					state = "Current"
				}
				lines = append(lines, m.entry(o, state, i == m.cursor))
			}
			if end < len(m.spec.Options) || m.offset > 0 {
				lines = append(lines, m.th.Muted.Render(fmt.Sprintf("%d–%d of %d", m.offset+1, end, len(m.spec.Options))))
			}
		}
	}
	if m.busy {
		help = append([]string{m.th.Muted.Render("Saving convention…")}, m.footer(nil)...)
	}
	for len(lines) < m.h-len(help) {
		lines = append(lines, "")
	}
	lines = append(lines, help...)
	v := m.clamp(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}

// Convention owns one alternate-screen lifecycle. It returns the accepted
// option and a themed mark only after the terminal has been restored.
func Convention(ctx context.Context, pio IO, spec ConventionSpec) (ConventionOption, string, error) {
	m := newConvention(ctx, pio, spec)
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(pio.in()), tea.WithOutput(pio.ui())).Run()
	if errors.Is(err, context.Canceled) || m.cancelled {
		return ConventionOption{}, "", diag.New(diag.Cancelled, "cancelled")
	}
	if err != nil {
		return ConventionOption{}, "", diag.Wrap(diag.Usage, err, "the interactive convention picker could not be shown")
	}
	if m.fatal != nil {
		return ConventionOption{}, "", m.fatal
	}
	if !m.saved {
		return ConventionOption{}, "", nil
	}
	return m.spec.Options[m.cursor], markGlyph(m.th, MarkSuccess), nil
}
