package present

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/gustaborges/work/internal/present/theme"
)

var presentationSizes = []tea.WindowSizeMsg{{Width: 40, Height: 10}, {Width: 80, Height: 24}, {Width: 160, Height: 50}, {Width: 40, Height: 10}}

func assertPresentation(t *testing.T, content string, w, h int, wants ...string) {
	t.Helper()
	plain := ansi.Strip(content)
	if lineCount(content) > h {
		t.Fatalf("%dx%d: %d lines:\n%s", w, h, lineCount(content), plain)
	}
	for _, line := range strings.Split(content, "\n") {
		if DisplayWidth(line) > w {
			t.Fatalf("%dx%d: wide line %q", w, h, line)
		}
	}
	for _, want := range wants {
		if !strings.Contains(plain, want) {
			t.Fatalf("%dx%d: lost %q:\n%s", w, h, want, plain)
		}
	}
}

func TestPresentationPrimitiveResize(t *testing.T) {
	opts := make([]Option[string], 30)
	for i := range opts {
		opts[i] = Option[string]{Primary: fmt.Sprintf("Work-%02d 長い名前 %s", i, strings.Repeat("wide", 30)), Secondary: fmt.Sprintf("meta-%02d • feature/branch", i)}
	}
	for _, multi := range []bool{false, true} {
		t.Run(fmt.Sprint("multi=", multi), func(t *testing.T) {
			var m stepModel = newSelectModel(IO{}, SelectSpec[string]{Title: "Resume a Work", Options: opts, Filterable: true})
			if multi {
				m = newMultiSelectModel(IO{}, MultiSelectSpec[string]{Title: "Choose Works", Options: opts, Filterable: true})
			}
			for _, size := range presentationSizes {
				m, _ = m.Update(size)
				for range 35 {
					m, _ = m.Update(press("down"))
				}
				body := m.body(size.Width, size.Height)
				assertPresentation(t, body, size.Width, size.Height, "❯ ", "Work-29", "meta-29", "quit")
				lines := strings.Split(ansi.Strip(body), "\n")
				for i, line := range lines {
					if strings.Contains(line, "Work-") {
						if i+1 >= len(lines) || !strings.Contains(lines[i+1], "meta-") {
							t.Fatalf("split entry:\n%s", body)
						}
					}
				}
			}
			m, _ = m.Update(press("/"))
			m = typeText(m, "unmatched")
			assertPresentation(t, m.body(40, 10), 40, 10, "no match", "clear filter", "cancel")
		})
	}
}

func TestPresentationResumeEntryGaps(t *testing.T) {
	m := newSelectModel(IO{}, SelectSpec[string]{Title: "Resume a Work", GapBeforeOptions: true, Options: []Option[string]{{Primary: "first", Secondary: "first-meta"}, {Primary: "second", Secondary: "second-meta"}, {Primary: "single"}}})
	for _, size := range presentationSizes {
		m.absorb(size)
		body := ansi.Strip(m.body(size.Width, size.Height))
		if !strings.Contains(body, "Resume a Work\n\n") {
			t.Fatalf("title spacing at %dx%d:\n%s", size.Width, size.Height, body)
		}
		gap := "\n"
		if size.Height >= 16 {
			gap = "\n\n"
		}
		if !strings.Contains(body, "  first-meta"+gap+"  second") {
			t.Fatalf("entry spacing at %dx%d:\n%s", size.Width, size.Height, body)
		}
	}
	compact := newSelectModel(IO{}, SelectSpec[string]{Title: "Branches", Options: []Option[string]{{Primary: "first"}, {Primary: "second"}}})
	if !strings.Contains(compact.body(80, 24), "❯ first\n  second") {
		t.Fatal("single-line list gained gaps")
	}
}

func TestPresentationWizardCursorAndControls(t *testing.T) {
	for _, size := range presentationSizes {
		w := testWizard(WizardSpec{Title: "Start a Work", Steps: []Step{InputStep("path", func(Answers) (InputSpec, error) {
			return InputSpec{Title: "Path", Description: strings.Repeat("long description ", 40), Initial: strings.Repeat("界é", 50), InitialError: strings.Repeat("validation problem ", 30)}, nil
		})}})
		w.receipts = []string{Receipt(w.th, "Slug", MarkSuccess, "demo")}
		w = send(w, size)
		v := w.View()
		assertPresentation(t, v.Content, size.Width, size.Height, "Path", "❯ ", "enter accept", "esc cancel")
		if v.Cursor == nil {
			t.Fatal("lost cursor")
		}
		pos := v.Cursor.Position
		if pos.X < 0 || pos.X >= size.Width || pos.Y < 0 || pos.Y >= size.Height {
			t.Fatalf("cursor outside frame: %+v", pos)
		}
		if !strings.Contains(strings.Split(ansi.Strip(v.Content), "\n")[pos.Y], "❯ ") {
			t.Fatalf("cursor on wrong line: %+v\n%s", pos, v.Content)
		}
		c := newConfirmModel(IO{}, ConfirmSpec{Title: "Create Work", Impact: strings.Repeat("repository: /long/界/path\n", 30), Accept: "Create", Reject: "Cancel"})
		c.absorb(size)
		assertPresentation(t, c.body(size.Width, size.Height), size.Width, size.Height, "[ Create ]", "Cancel", "esc cancel")
	}
}

func TestPresentationManagerResize(t *testing.T) {
	for _, size := range presentationSizes {
		t.Run(fmt.Sprintf("%dx%d", size.Width, size.Height), func(t *testing.T) {
			m := managerFixture()
			m.Update(size)
			m.cursor = 49
			assertPresentation(t, m.View().Content, size.Width, size.Height, "plugin-49", "❯ ", "Esc close")
			catalogPress(m, "enter")
			m.action = 2
			assertPresentation(t, m.View().Content, size.Width, size.Height, "❯ Remove", "Esc back")
			m.review = &CatalogReview{Title: "Remove plugin", Content: strings.Repeat("Review content\n", 40), Accept: "Remove", Destructive: true, Dependencies: []string{"policy/reference"}, Apply: func(context.Context, bool) (string, error) { return "", nil }}
			m.screen = catalogReview
			m.control = 2
			assertPresentation(t, m.View().Content, size.Width, size.Height, "❯ Remove", "Esc back", "Space authorize")
			m.screen = catalogForm
			m.spec.Fields = []CatalogField{{Key: "name", Label: "Name", Hint: "A display name"}, {Key: "url", Label: "URL", Hint: "Repository URL"}}
			m.field = 1
			m.values["url"] = strings.Repeat("界url", 40)
			m.inputAt = len([]rune(m.values["url"]))
			assertPresentation(t, m.View().Content, size.Width, size.Height, "❯ URL:", "█", "Esc back")
			m.screen = catalogList
			m.query = "missing"
			m.searching = true
			assertPresentation(t, m.View().Content, size.Width, size.Height, "No matching entries.", "Esc clear")
			m.screen = catalogList
			m.query = ""
			m.searching = false
			m.cursor = 49
			m.problem = strings.Repeat("long recoverable error ", 10)
			m.stack = nil
			assertPresentation(t, m.View().Content, size.Width, size.Height, "plugin-49", "Esc close")
			m.problem = ""
			m.busy = true
			m.working = "Loading…"
			assertPresentation(t, m.View().Content, size.Width, size.Height, "Loading…", "Esc stop when safe")
		})
	}
}

func TestPresentationRepositoryAndConventionResize(t *testing.T) {
	for _, size := range presentationSizes {
		r := newRepository(context.Background(), IO{}, RepositorySpec{})
		r.busy = false
		r.loaded = true
		r.tab = 2
		r.Update(size)
		for i := range 30 {
			r.data.Locators = append(r.data.Locators, RepositoryLocator{Ref: fmt.Sprintf("plugin@local/locator-%02d", i), Name: fmt.Sprintf("locator-%02d", i), Description: fmt.Sprintf("meta-%02d 長い説明", i)})
		}
		r.page().cursor = 29
		assertPresentation(t, r.View().Content, size.Width, size.Height, "❯ locator-29", "meta-29", "Esc exit")
		r.push("details", r.data.Locators[29].Ref)
		assertPresentation(t, r.View().Content, size.Width, size.Height, "Esc back", "PgUp/PgDn scroll")
		r.pages = []repositoryPage{{kind: "edit", cursor: 29}}
		for _, l := range r.data.Locators {
			r.draft = append(r.draft, l.Ref)
		}
		assertPresentation(t, r.View().Content, size.Width, size.Height, "locator-29", "Enter review", "Esc back")
		r.pages = []repositoryPage{{kind: "review", cursor: 1}}
		assertPresentation(t, r.View().Content, size.Width, size.Height, "❯ Apply order", "Esc back")
		c := newConvention(context.Background(), IO{}, ConventionSpec{Repository: "repository", Current: "missing", UnavailableReason: "provider unavailable"})
		c.Update(size)
		for i := range 30 {
			c.spec.Options = append(c.spec.Options, ConventionOption{Ref: fmt.Sprintf("plugin@local/convention-%02d", i), Name: fmt.Sprintf("convention-%02d", i), Patterns: []string{strings.Repeat("branch/{slug}", 40)}})
		}
		c.cursor = 29
		assertPresentation(t, c.View().Content, size.Width, size.Height, "❯ convention-29", "Esc exit")
		c.review = true
		c.choice = 1
		assertPresentation(t, c.View().Content, size.Width, size.Height, "❯ Use convention", "Esc back", "PgUp/PgDn scroll")
	}
}

func TestPresentationProfiles(t *testing.T) {
	for _, profile := range []colorprofile.Profile{colorprofile.ANSI, colorprofile.ANSI256, colorprofile.TrueColor} {
		for _, dark := range []bool{false, true} {
			for _, enabled := range []bool{false, true} {
				cap := theme.Capability{ColorEnabled: enabled, Profile: profile}
				f := baseFrame{th: theme.New(cap, dark), cap: cap, w: 40, h: 24}
				row := f.optionRow(RowSpec{Primary: "Name", Secondary: "Metadata", Focused: true, Checkable: true, Checked: true})
				assertPresentation(t, strings.Join(row, "\n"), 40, 24, "❯ [x] Name", "Metadata")
				if enabled {
					if !strings.Contains(row[0], f.titleStyle(true).Background(f.th.Focus.GetBackground()).Render("Name")) && profile >= colorprofile.ANSI256 {
						t.Fatalf("name lost foreground/bold: %q", row[0])
					}
				} else if strings.Contains(strings.Join(row, ""), "\x1b") {
					t.Fatal("color-disabled styling escaped")
				}
				m := managerFixture()
				m.baseFrame = f
				for _, screen := range []catalogScreen{catalogList, catalogDetails, catalogForm, catalogReview} {
					m.screen = screen
					m.selected = m.data.Installed[0].ID
					m.review = &CatalogReview{Title: "Review", Content: "Body", Accept: "Remove", Destructive: true, Apply: func(context.Context, bool) (string, error) { return "", nil }}
					content := m.View().Content
					if strings.Contains(content, "\x1b[7m") || strings.Contains(content, ";7m") {
						t.Fatal("reverse selection returned")
					}
					if !enabled && strings.Contains(content, "\x1b") {
						t.Fatalf("color-disabled manager emits ANSI: %q", content)
					}
				}
			}
		}
	}
}

func TestPresentationHintPackingAndDensity(t *testing.T) {
	f := baseFrame{th: offTheme(), w: 26, h: 24}
	hints := []keyHint{{key: "Enter", label: "choose"}, {key: "PgUp/PgDn", label: "scroll"}, {key: "Esc", label: "back"}}
	got := strings.Join(f.hintLines(hints), "\n")
	if got != "Enter choose\nPgUp/PgDn scroll  Esc back" {
		t.Fatal(got)
	}
	for _, height := range []int{10, 12, 15, 16, 24} {
		f.h = height
		foot := strings.Join(f.footer(hints), "\n")
		if strings.Contains(foot, "─") != (height >= 12) {
			t.Fatalf("rule at height %d: %q", height, foot)
		}
		if strings.HasPrefix(foot, "\n") != (height >= 16) {
			t.Fatalf("gap at height %d: %q", height, foot)
		}
	}
}

func TestPresentationLongListDescriptionsAndSupportedHints(t *testing.T) {
	opts := []Option[string]{{Primary: "first", Secondary: "metadata"}, {Primary: "second"}}
	for _, size := range presentationSizes {
		single := newSelectModel(IO{}, SelectSpec[string]{Title: "Choose", Description: strings.Repeat("description ", 100), Options: opts})
		multi := newMultiSelectModel(IO{}, MultiSelectSpec[string]{Title: "Choose", Description: strings.Repeat("description ", 100), Options: opts})
		for _, model := range []stepModel{single, multi} {
			model, _ = model.Update(size)
			content := model.body(size.Width, size.Height)
			assertPresentation(t, content, size.Width, size.Height, "first", "metadata", "quit")
			if strings.Contains(ansi.Strip(content), "/ filter") {
				t.Fatal("unsupported filter hint")
			}
		}
	}
}

func TestPresentationEntryWindowClampsAfterFilter(t *testing.T) {
	m := newSelectModel(IO{}, SelectSpec[string]{Title: "Pick", Filterable: true, Options: []Option[string]{{Primary: "first"}, {Primary: "second"}}})
	m.cursor = 1
	m.filter = "first"
	m.refilter()
	if m.cursor != 0 {
		t.Fatal("focus did not clamp after filter")
	}
}

func TestPresentationHiddenReceiptsDoNotShrinkUpdateViewport(t *testing.T) {
	w := testWizard(WizardSpec{Title: "Start a Work", Steps: []Step{SelectStep("base", func(Answers) (SelectSpec[string], error) {
		return SelectSpec[string]{Title: "Base branch", Options: branchOptions(), Filterable: true}, nil
	})}})
	for range 30 {
		w.receipts = append(w.receipts, Receipt(w.th, "Accepted", MarkSuccess, "value"))
	}
	w = send(w, tea.WindowSizeMsg{Width: 40, Height: 10})
	control := w.cur.(selectModel[string])
	if control.h != w.sizeMsg().Height || control.h < 6 {
		t.Fatalf("hidden receipts shrank viewport to %d", control.h)
	}
	w = send(w, press("down"))
	assertPresentation(t, w.View().Content, 40, 10, "❯ origin/dev", "a1b2c3d", "quit")
}
