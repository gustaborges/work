package present

import "strings"

// optionRow paints name and metadata as one focused unit with fixed slots.
func (m baseFrame) optionRow(spec RowSpec) []string {
	lead := []styledSegment{m.marker(spec.Focused)}
	if spec.Checkable {
		box, style := "[ ] ", m.th.Muted
		if spec.Checked {
			box, style = "[x] ", m.th.Primary
		}
		lead = append(lead, styledSegment{box, style})
	}
	indent := MarkerSlot
	if spec.Checkable {
		indent += CheckboxSlot
	}
	lead = append(lead, styledSegment{TruncTail(spec.Primary, max(1, m.w-indent)), m.titleStyle(spec.Focused)})
	out := []string{m.line(spec.Focused, lead...)}
	if spec.Secondary != "" {
		out = append(out, m.line(spec.Focused, styledSegment{strings.Repeat(" ", indent), m.th.Text}, styledSegment{TruncTail(spec.Secondary, max(1, m.w-indent)), m.th.Muted}))
	}
	return out
}

func optionHeights[T any](opts []Option[T], visible []int) []int {
	out := make([]int, len(visible))
	for i, idx := range visible {
		out[i] = 1
		if opts[idx].Secondary != "" || opts[idx].Column != nil {
			out[i]++
		}
	}
	return out
}

// Option is one selectable value. present sees only the presentation strings and
// an opaque Value; the CLI maps Value back to its domain object (data-model §2).
type Option[T any] struct {
	// ID names the option in row updates; only lists that receive them need it.
	ID        string
	Value     T
	Primary   string // identity line
	Secondary string // optional metadata line; truncated before Primary
	Group     string // optional; when the spec is Grouped this becomes a tab
	// Column, when non-nil, lays the option out as a Work row: Primary with the
	// column at its right and Secondary below.
	Column *Column
	// Disabled, when set, says why the option cannot be chosen. It is listed
	// with that in place of Secondary. Only Select honors it.
	Disabled string
}

type listState int

const (
	listChoosing listState = iota
	listConfirming
	listCompleted
	listCancelled
)

// distinctGroups returns the non-empty Group values in first-appearance order.
// Empty groups are never surfaced (contracts/interaction.md §5).
func distinctGroups[T any](opts []Option[T]) []string {
	seen := map[string]bool{}
	var out []string
	for _, o := range opts {
		if o.Group == "" || seen[o.Group] {
			continue
		}
		seen[o.Group] = true
		out = append(out, o.Group)
	}
	return out
}

// matchesFilter reports whether an option's visible text contains needle
// (case-insensitive). An empty needle matches everything.
func matchesFilter[T any](o Option[T], needle string) bool {
	if needle == "" {
		return true
	}
	hay := o.Primary + " " + o.Secondary
	if o.Column != nil {
		hay += " " + o.Column.text()
	}
	hay = strings.ToLower(hay)
	return strings.Contains(hay, strings.ToLower(needle))
}

// anySecondary reports whether the collection needs multiline spacing.
func anySecondary[T any](opts []Option[T]) bool {
	for _, o := range opts {
		if o.Secondary != "" || o.Column != nil {
			return true
		}
	}
	return false
}

// clampScroll keeps cursor in [0,n) and offset within a window of height rows
// that keeps the cursor visible.
func clampScroll(cursor, offset, n, height int) (int, int) {
	if height < 1 {
		height = 1
	}
	cursor = max(min(cursor, n-1), 0)
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+height {
		offset = cursor - height + 1
	}
	offset = max(min(offset, max(n-height, 0)), 0)
	return cursor, offset
}
