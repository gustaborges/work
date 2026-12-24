package present

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const openKey = "o"

// openedMsg carries what to tell the user after an attempt to open a link.
type openedMsg struct{ notice string }

// openRow opens the focused row's link away from the UI loop. It returns a
// notice to show at once when there is no link.
func openRow(open func(string) string, column *Column) (string, tea.Cmd) {
	if column == nil || column.URL == "" {
		return "no link to open", nil
	}
	address := column.URL
	return "", func() tea.Msg { return openedMsg{open(address)} }
}

// noticeLines wraps a notice without truncating it, so that an address in it
// can still be copied.
func (m baseFrame) noticeLines(notice string) []string {
	if notice == "" {
		return nil
	}
	var out []string
	for line := range strings.SplitSeq(ansi.Wrap(notice, max(1, m.w), ""), "\n") {
		out = append(out, m.th.Text.Render(line))
	}
	return out
}
