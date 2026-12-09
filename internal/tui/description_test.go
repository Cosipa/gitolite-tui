package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestDescriptionRevealsThenEditsInline(t *testing.T) {
	for _, width := range []int{40, 120} {
		m := modelWithManyRepositories(30)
		m.width, m.height = width, 24
		edit := runeKey("e")
		updated, cmd := m.Update(edit)
		m = updated.(Model)
		if cmd == nil || m.prompt != promptNone || inlineRow(m.View()) != "Loading description…" {
			t.Fatal("first e should reveal an inline loading row and start a fetch")
		}
		updated, cmd = m.Update(edit)
		if cmd != nil || updated.(Model).prompt != promptNone {
			t.Fatal("pressing e while loading should not edit or fetch again")
		}
		updated, cmd = m.Update(descriptionMsg{request: m.description.request, text: "old description"})
		m = updated.(Model)
		if cmd != nil || m.prompt != promptNone || inlineRow(m.View()) != "old description" || strings.Contains(m.View(), "e edit  esc hide") {
			t.Fatal("the fetch should reveal just the description without opening the editor")
		}
		updated, cmd = m.Update(edit)
		m = updated.(Model)
		if cmd != nil || m.prompt != promptDescription || m.input != "old description" || inlineRow(m.View()) != "Description: old description█" {
			t.Fatal("second e should edit the fetched description in place")
		}
		if got := len(m.layout().description); got != 1 {
			t.Fatalf("description editor takes %d rows, want 1", got)
		}
		m, _ = m.update(tea.KeyMsg{Type: tea.KeyCtrlU})
		m, _ = m.update(runeKey("new"))
		m, _ = m.update(tea.KeyMsg{Type: tea.KeySpace})
		m, _ = m.update(runeKey("description"))
		if m.input != "new description" {
			t.Fatalf("description input = %q", m.input)
		}
		updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m = updated.(Model)
		if cmd == nil || m.prompt != promptDescription || !strings.Contains(m.View(), "Updating description") {
			t.Fatal("Enter should submit the edit and keep the draft until the server confirms it")
		}
		updated, _ = m.Update(descriptionSavedMsg{request: m.description.request, repo: m.description.repo, text: "new description"})
		m = updated.(Model)
		if m.prompt != promptNone || inlineRow(m.View()) != "new description" {
			t.Fatal("the editor should close and show the saved description")
		}
		assertViewFits(t, m.View(), width, m.height)
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		m = updated.(Model)
		if inlineRow(m.View()) != "" {
			t.Fatal("Esc should collapse the description")
		}
		updated, cmd = m.Update(edit)
		if cmd != nil || inlineRow(updated.(Model).View()) != "new description" {
			t.Fatal("reopening the last description should use the cached value")
		}
	}
}

func TestDescriptionEditsAtCursor(t *testing.T) {
	m := modelWithManyRepositories(2)
	m, _ = m.update(runeKey("e"))
	m, _ = m.update(descriptionMsg{request: m.description.request, text: "éü"})
	m, _ = m.update(runeKey("e"))

	for _, step := range []struct {
		key  tea.KeyMsg
		want string
	}{
		{tea.KeyMsg{Type: tea.KeyRight}, "éü█"},
		{tea.KeyMsg{Type: tea.KeyLeft}, "é█ü"},
		{runeKey("ñ"), "éñ█ü"},
		{tea.KeyMsg{Type: tea.KeyBackspace}, "é█ü"},
		{tea.KeyMsg{Type: tea.KeyDelete}, "é█"},
		{tea.KeyMsg{Type: tea.KeyHome}, "█é"},
		{tea.KeyMsg{Type: tea.KeyBackspace}, "█é"},
		{tea.KeyMsg{Type: tea.KeyLeft}, "█é"},
		{tea.KeyMsg{Type: tea.KeyRight}, "é█"},
		{tea.KeyMsg{Type: tea.KeyDelete}, "é█"},
		{runeKey("ü"), "éü█"},
		{tea.KeyMsg{Type: tea.KeyLeft}, "é█ü"},
		{tea.KeyMsg{Type: tea.KeyCtrlU}, "█"},
	} {
		m, _ = m.update(step.key)
		if got, want := inlineRow(m.View()), "Description: "+step.want; got != want {
			t.Fatalf("after %s, input line = %q, want %q", step.key, got, want)
		}
	}
	m, _ = m.update(tea.KeyMsg{Type: tea.KeyEsc})
	if got := inlineRow(m.View()); got != "éü" {
		t.Fatalf("cancel should restore the original description, got %q", got)
	}
}

func TestDescriptionKeepsCursorVisibleInLongDraft(t *testing.T) {
	m := modelWithManyRepositories(2)
	m.width, m.height = 20, 12
	m, _ = m.update(runeKey("e"))
	m, _ = m.update(descriptionMsg{request: m.description.request, text: "start" + strings.Repeat("café 👩‍💻 description ", 20) + "end"})
	m, _ = m.update(runeKey("e"))

	for _, step := range []struct {
		key  tea.KeyType
		want string
	}{
		{tea.KeyHome, "█start"},
		{tea.KeyEnd, "end█"},
		{tea.KeyLeft, "en█d"},
	} {
		m, _ = m.update(tea.KeyMsg{Type: step.key})
		view := m.View()
		assertViewFits(t, view, m.width, m.height)
		if got := inlineRow(view); !strings.Contains(got, step.want) {
			t.Fatalf("after %s, input line %q does not contain %q", step.key, got, step.want)
		}
	}
}

func TestDescriptionPreservesUnicodeDraftAfterFailedSave(t *testing.T) {
	const text = "\uf41a café 👩‍💻"
	m := modelWithManyRepositories(2)
	m, _ = m.update(runeKey("e"))
	m, _ = m.update(descriptionMsg{request: m.description.request})
	m, _ = m.update(runeKey("e"))
	m, _ = m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true})
	if m.input != text || !strings.Contains(ansi.Strip(m.View()), text) {
		t.Fatal("the inline editor should keep Unicode text as entered")
	}
	m, cmd := m.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("the client should let the server decide whether it accepts Unicode")
	}
	m, cmd = m.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("saving the same draft twice should not start a second request")
	}
	m, _ = m.update(descriptionSavedMsg{request: m.description.request, repo: m.target, text: text, err: errors.New("server rejected the description")})
	if m.prompt != promptDescription || m.input != text || m.description.saving || !strings.Contains(m.View(), "Error: server rejected") {
		t.Fatal("a rejected save should leave the Unicode draft in the editor")
	}
}

func TestDescriptionIgnoresStaleResultsAndCanRetry(t *testing.T) {
	m := modelWithManyRepositories(2)
	m, _ = m.update(runeKey("e"))
	previous := m.description.request
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if cmd != nil || m.description.open || inlineRow(m.View()) != "" {
		t.Fatal("changing selection should collapse the preview without a fetch")
	}
	m, _ = m.update(runeKey("e"))
	m, _ = m.update(descriptionMsg{request: previous, text: "not the selected repo"})
	if !m.description.loading || m.description.text != "" {
		t.Fatal("a stale response should not affect the current preview")
	}
	m, _ = m.update(descriptionMsg{request: m.description.request, err: errors.New("not available")})
	if !strings.Contains(inlineRow(m.View()), "Error: not available") {
		t.Fatal("description load error missing from the preview")
	}
	updated, cmd = m.Update(runeKey("e"))
	if cmd == nil || !updated.(Model).description.loading {
		t.Fatal("e should retry a failed description fetch")
	}
}

func TestLongDescriptionFitsAtBottomAfterResize(t *testing.T) {
	m := modelWithManyRepositories(80)
	m, _ = m.update(runeKey("G"))
	m, _ = m.update(runeKey("e"))
	updated, _ := m.Update(descriptionMsg{request: m.description.request, text: strings.Repeat("café 👩‍💻 description ", 30)})
	m = updated.(Model)
	for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 24}, {Width: 20, Height: 12}} {
		updated, _ = m.Update(size)
		m = updated.(Model)
		view := m.View()
		assertViewFits(t, view, size.Width, size.Height)
		if !strings.Contains(selectedViewLine(view), "repo-079") || inlineRow(view) == "" {
			t.Fatal("resizing should keep the selected repo and its description visible")
		}
	}
}

func inlineRow(view string) string {
	lines := strings.Split(ansi.Strip(view), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, listInset+"› ") && i+1 < len(lines) {
			left, _, _ := strings.Cut(lines[i+1], paneDivider)
			if description, ok := strings.CutPrefix(left, listInset+"  └ "); ok {
				return strings.TrimSpace(description)
			}
		}
	}
	return ""
}

func runeKey(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}
