package present

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ConfirmSpec describes a yes/no gate in front of a mutation. Impact is the
// multi-line preview shown until the user decides; it is the consent surface,
// not the audit record (research R7).
type ConfirmSpec struct {
	Title  string
	Impact string
	Accept string // affirmative label, e.g. "Create"
	Reject string // negative label, e.g. "Cancel"
	// Receipt optionally overrides the collapsed line for the accepted case.
	Receipt func(accepted bool) string
	// DefaultReject makes Enter reject until the user moves the focus, for a
	// mutation that destroys something.
	DefaultReject bool
}

func (s ConfirmSpec) accept() string {
	if s.Accept == "" {
		return "Yes"
	}
	return s.Accept
}

func (s ConfirmSpec) reject() string {
	if s.Reject == "" {
		return "No"
	}
	return s.Reject
}

type confirmModel struct {
	baseFrame
	spec  ConfirmSpec
	focus int // 0 = accept, 1 = reject

	state    listState
	accepted bool
	final    string
}

func newConfirmModel(io IO, spec ConfirmSpec) confirmModel {
	// Enter is the common "continue / confirm" key across the interactive
	// controls. Keep its initial target consistent with that contract; users can
	// still choose the explicit Reject action with arrows, n, Esc, or Ctrl-C.
	m := confirmModel{baseFrame: newBaseFrame(io), spec: spec}
	if spec.DefaultReject {
		m.focus = 1
	}
	return m
}

func (m confirmModel) Init() tea.Cmd { return nil }

func (m confirmModel) withFrame(f baseFrame) stepModel {
	m.baseFrame = f
	return m
}

func (m confirmModel) Update(msg tea.Msg) (stepModel, tea.Cmd) {
	if m.absorb(msg) {
		return m, nil
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "ctrl+c", "esc":
		m.state = listCancelled
		return m, nil
	case "left", "h", "right", "l", "tab":
		m.focus ^= 1
	case "y", "Y":
		return m.decide(true)
	case "n", "N":
		return m.decide(false)
	case "enter":
		return m.decide(m.focus == 0)
	}
	return m, nil
}

func (m confirmModel) decide(accepted bool) (stepModel, tea.Cmd) {
	m.accepted = accepted
	m.state = listCompleted
	switch {
	case m.spec.Receipt != nil:
		m.final = m.spec.Receipt(accepted)
		if !strings.HasSuffix(m.final, "\n") {
			m.final += "\n"
		}
	case accepted:
		m.final = ConfirmReceipt(m.th, m.spec.Title)
	default:
		m.final = fmt.Sprintf("%s %s\n", markGlyph(m.th, MarkFailure), m.spec.reject())
	}
	return m, nil
}

func (m confirmModel) status() stepStatus {
	return stepStatus{
		done:      m.state == listCompleted,
		cancelled: m.state == listCancelled,
		receipt:   m.final,
		answer:    m.accepted,
	}
}

func (m confirmModel) cursorPos() (tea.Position, bool) { return tea.Position{}, false }

func (m confirmModel) body(width, height int) string {
	m.w, m.h = width, height
	switch m.state {
	case listCancelled, listCompleted:
		return ""
	}
	head := m.header(m.spec.Title, "")
	foot := m.footer([]keyHint{{key: "←/→", label: "move"}, {key: "enter", label: "choose"}, {key: "y/n", label: "answer"}, {key: "esc", label: "cancel"}})
	impact := []string{}
	if m.spec.Impact != "" {
		impact = strings.Split(ansi.Wrap(m.spec.Impact, max(1, m.w), ""), "\n")
	}
	available := max(0, m.h-len(head)-len(foot)-1)
	if len(impact) > available {
		impact = impact[:available]
		if available > 0 {
			impact[available-1] = TruncTail(impact[available-1]+"…", m.w)
		}
	}
	out := append(head, impact...)
	out = append(out, m.choiceBar())
	return strings.Join(append(out, foot...), "\n")
}

func (m confirmModel) choiceBar() string {
	accept, reject := "  "+m.spec.accept()+"  ", "  "+m.spec.reject()+"  "
	if m.focus == 0 {
		accept = "[ " + m.spec.accept() + " ]"
	} else {
		reject = "[ " + m.spec.reject() + " ]"
	}
	return m.line(true, m.marker(true), styledSegment{accept, m.titleStyle(m.focus == 0)}, styledSegment{"  ", m.th.Text}, styledSegment{reject, m.titleStyle(m.focus == 1)})
}

// Confirm runs a yes/no gate. It returns (true,nil) on accept, (false,nil) on
// reject, and diag.Cancelled on Esc / Ctrl-C. Callers gate on an interactive
// terminal first.
func Confirm(ctx context.Context, io IO, spec ConfirmSpec) (bool, error) {
	ans, err := Wizard(ctx, io, WizardSpec{Steps: []Step{
		ConfirmStep("value", func(Answers) (ConfirmSpec, error) { return spec, nil }),
	}})
	if err != nil {
		return false, err
	}
	return ans.Bool("value"), nil
}
