package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/gucheng01/gitolite-tui/internal/gitolite"
)

func TestRepositoryTreeGroupsPathsAndFocusesFolders(t *testing.T) {
	m := modelWithManyRepositories(0)
	updated, _ := m.Update(reposMsg{repos: []gitolite.Repository{
		{Name: "mirror/neovim", Access: "R"},
		{Name: "team/api", Access: "R"},
		{Name: "mirror/tools/rg", Access: "R"},
		{Name: "mirror/tools/fd", Access: "R"},
		{Name: "mirror/git", Access: "R"},
	}})
	m = updated.(Model)
	view := ansi.Strip(m.View())
	lines := strings.Split(view, "\n")
	start := len(m.layout().header) + 1
	want := []string{"› mirror/", "  ├─ neovim", "  ├─ tools/", "  │  ├─ rg", "  │  └─ fd", "  └─ git", "  team/", "  └─ api"}
	for i, prefix := range want {
		if !strings.HasPrefix(lines[start+i], " "+prefix) {
			t.Fatalf("row %d is %q, want prefix %q", i, lines[start+i], prefix)
		}
	}
	if _, cmd := m.Update(runeKey("e")); cmd != nil {
		t.Fatal("focusing a folder must not run repository actions")
	}
	for _, row := range []string{"› ├─ neovim", "› ├─ tools/", "› │  ├─ rg"} {
		updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = updated.(Model)
		if cmd != nil || !strings.HasPrefix(selectedViewLine(m.View()), row) {
			t.Fatalf("expected to focus %q, got %q", row, selectedViewLine(m.View()))
		}
	}
	selected, ok := m.selected()
	if !ok || selected.Name != "mirror/tools/rg" {
		t.Fatal("the selected repository should retain its full path")
	}
	var cmd tea.Cmd
	updated, cmd = m.Update(runeKey("e"))
	m = updated.(Model)
	if cmd == nil || m.description.repo != "mirror/tools/rg" {
		t.Fatal("description lookup should use the full repository path")
	}
	updated, _ = m.Update(descriptionMsg{request: m.description.request, text: "Ripgrep mirror"})
	m = updated.(Model)
	if !strings.Contains(ansi.Strip(m.View()), "  │  │  └ Ripgrep mirror") {
		t.Fatal("the inline preview should follow its repository branch")
	}

	updated, _ = m.Update(runeKey("/"))
	updated, _ = updated.Update(runeKey("tools/fd"))
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	view = ansi.Strip(m.View())
	selected, ok = m.selected()
	if !ok || selected.Name != "mirror/tools/fd" || !strings.Contains(view, "  / tools/fd") ||
		!strings.Contains(view, "mirror/") || !strings.Contains(view, "tools/") || strings.Contains(view, "neovim") || strings.Contains(view, "team/") {
		t.Fatalf("a filter should preserve only the matched repos and their ancestors:\n%s", view)
	}
}

func TestEnterFoldsFocusedFolderAndKeepsItsSelection(t *testing.T) {
	m := modelWithManyRepositories(0)
	m.repos = []gitolite.Repository{
		{Name: "mirror/community/neovim", Access: "R"},
		{Name: "mirror/zsh", Access: "R"},
		{Name: "team/community/app", Access: "R"},
	}
	m.applyFilter()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	updated, cmd := updated.Update(enter)
	m = updated.(Model)
	view := ansi.Strip(m.View())
	if cmd != nil || m.cursor != 1 || !strings.HasPrefix(selectedViewLine(view), "› ├─ community/ ▸") ||
		strings.Contains(view, "neovim") || !strings.Contains(view, "└─ app") || !strings.Contains(view, "└─ zsh") {
		t.Fatalf("expected just mirror/community to fold without moving focus:\n%s", view)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	updated, cmd = updated.Update(enter)
	if cmd != nil || !strings.HasPrefix(selectedViewLine(updated.View()), "› mirror/ ▸") || strings.Contains(updated.View(), "zsh") {
		t.Fatal("Enter should fold a top-level folder without fetching anything")
	}
	updated, cmd = updated.Update(enter)
	m = updated.(Model)
	view = ansi.Strip(m.View())
	if cmd != nil || !strings.HasPrefix(selectedViewLine(view), "› mirror/ ▾") ||
		!strings.Contains(view, "└─ zsh") || strings.Contains(view, "neovim") {
		t.Fatal("reopening a folder should preserve the fold state of its descendants")
	}

	updated, _ = m.Update(runeKey("/"))
	updated, _ = updated.Update(runeKey("neovim"))
	if !strings.Contains(updated.View(), "└─ neovim") {
		t.Fatal("search should find repositories inside folded folders")
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if !strings.Contains(updated.View(), "community/ ▸") || strings.Contains(updated.View(), "neovim") {
		t.Fatal("clearing the query should restore the normal tree folds")
	}
}

func TestPageNavigationUsesVisualTreeRows(t *testing.T) {
	m := modelWithManyRepositories(0)
	m.width, m.height = 120, 11
	for i := range 12 {
		m.repos = append(m.repos, gitolite.Repository{Name: fmt.Sprintf("group-%02d/repo", i), Access: "R"})
	}
	m.applyFilter()
	// Start on the first repository. Seven visual rows down is a folder.
	m.cursor = 1
	rows := m.layout().listRows
	if rows != 7 {
		t.Fatalf("test expects a seven-row viewport, got %d", rows)
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = updated.(Model)
	if cmd != nil || m.cursor != 8 || !strings.HasPrefix(selectedViewLine(m.View()), "› group-04/") {
		t.Fatal("page down should cover one page of screen rows, including folders")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = updated.(Model)
	if m.cursor != 1 {
		t.Fatal("page up should return exactly one page")
	}
}
