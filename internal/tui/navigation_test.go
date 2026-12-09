package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/gucheng01/gitolite-tui/internal/gitolite"
)

func TestVimNavigation(t *testing.T) {
	for _, trash := range []bool{false, true} {
		t.Run(fmt.Sprintf("trash=%t", trash), func(t *testing.T) {
			m := modelWithManyRepositories(120)
			m.width, m.height, m.showTrash = 120, 25, trash
			page := m.layout().listRows
			for _, step := range []struct {
				key  tea.KeyMsg
				want int
			}{
				{tea.KeyMsg{Type: tea.KeyCtrlF}, page},
				{tea.KeyMsg{Type: tea.KeyCtrlD}, page + page/2},
				{tea.KeyMsg{Type: tea.KeyCtrlU}, page},
				{tea.KeyMsg{Type: tea.KeyCtrlB}, 0},
				{runeKey("G"), 119},
				{runeKey("g"), 119},
				{runeKey("k"), 118}, // Any other key interrupts gg.
				{runeKey("g"), 118},
				{runeKey("g"), 0},
				{runeKey("G"), 119},
				{runeKey("gg"), 0}, // Bubble Tea can deliver adjacent runes together.
			} {
				updated, cmd := m.Update(step.key)
				m = updated.(Model)
				if got := *m.listState().cursor; got != step.want || cmd != nil {
					t.Fatalf("%q: cursor = %d, want %d (command: %t)", step.key.String(), got, step.want, cmd != nil)
				}
			}
		})
	}
}

func TestSearchKeys(t *testing.T) {
	const query = "repo-003"
	for _, tt := range []struct {
		name      string
		keys      []tea.KeyType
		wantQuery string
		wantOpen  bool
		wantRows  int
	}{
		{"clear", []tea.KeyType{tea.KeyCtrlU}, "", true, 10},
		{"cancel", []tea.KeyType{tea.KeyEsc}, "", false, 10},
		{"keep filter", []tea.KeyType{tea.KeyEnter}, query, false, 1},
		{"clear applied filter", []tea.KeyType{tea.KeyEnter, tea.KeyEsc}, "", false, 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := modelWithManyRepositories(10)
			m, _ = m.update(runeKey("/"))
			m, _ = m.update(runeKey(query))
			for _, key := range tt.keys {
				var cmd tea.Cmd
				m, cmd = m.update(tea.KeyMsg{Type: key})
				if cmd != nil {
					t.Fatalf("unexpected command after %v", key)
				}
			}
			if m.query != tt.wantQuery || m.search != tt.wantOpen || len(m.repoRows) != tt.wantRows || m.cursor != 0 {
				t.Fatalf("query = %q, search open = %t, rows = %d, cursor = %d", m.query, m.search, len(m.repoRows), m.cursor)
			}
		})
	}
}

func TestScrolloffKeepsViewportSteady(t *testing.T) {
	for _, trash := range []bool{false, true} {
		t.Run(fmt.Sprintf("trash=%t", trash), func(t *testing.T) {
			m := modelWithManyRepositories(80)
			m.width, m.height, m.showTrash = 120, 24, trash
			updated, _ := m.Update(runeKey("G"))
			m = updated.(Model)
			bottomStart := *m.listState().offset
			first := firstVisibleRepo(m.View())
			for *m.listState().cursor > bottomStart+scrolloff {
				updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
				m = updated.(Model)
				if firstVisibleRepo(m.View()) != first {
					t.Fatal("moving up from the bottom should not scroll until the top margin")
				}
			}
			updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
			m = updated.(Model)
			if *m.listState().offset != bottomStart-1 || firstVisibleRepo(m.View()) == first {
				t.Fatal("crossing the top margin should scroll up one row")
			}
			updated, _ = m.Update(runeKey("gg"))
			m = updated.(Model)
			for range m.layout().listRows - scrolloff - 1 {
				updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
				m = updated.(Model)
			}
			if *m.listState().offset != 0 {
				t.Fatal("moving down from the top should not scroll until the bottom margin")
			}
			updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
			m = updated.(Model)
			if *m.listState().offset != 1 {
				t.Fatal("crossing the bottom margin should scroll down one row")
			}
		})
	}
}

func firstVisibleRepo(view string) string {
	for _, line := range strings.Split(ansi.Strip(view), "\n") {
		line = strings.TrimPrefix(line, listInset)
		if strings.HasPrefix(line, "  repo-") || strings.HasPrefix(line, "› repo-") {
			left, _, _ := strings.Cut(line, paneDivider)
			return strings.TrimSpace(strings.TrimPrefix(left, "› "))
		}
	}
	return ""
}

func TestRepoListHidesRules(t *testing.T) {
	m := modelWithManyRepositories(0)
	updated, _ := m.Update(reposMsg{repos: []gitolite.Repository{
		{Name: "creator/.*", Access: "R W", Wildcard: true},
		{Name: "access-rule", Access: "rule"},
		{Name: "team/repo-001", Access: "R"},
	}})
	m = updated.(Model)
	view := m.View()
	if len(m.repos) != 1 || !strings.Contains(view, "1 repo") || !strings.Contains(view, "└─ repo-001") ||
		strings.Contains(view, "creator/.*") || strings.Contains(view, "access-rule") {
		t.Fatal("rule entries must not appear or count as repositories")
	}
	m.query = "rule"
	m.applyFilter()
	if len(m.repoRows) != 0 {
		t.Fatal("search must not reveal hidden rules")
	}
}
