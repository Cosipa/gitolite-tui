package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/gucheng01/gitolite-tui/internal/gitolite"
	"github.com/gucheng01/gitolite-tui/internal/repository"
)

func TestBrowserHeaderAdaptsToTerminal(t *testing.T) {
	m := modelWithManyRepositories(24)
	const title = "  Repositories · 24"
	m.width, m.height = 80, 24
	view := m.View()
	assertViewFits(t, view, m.width, m.height)
	plain := ansi.Strip(view)
	want := "\n" + title + "\n" + strings.Repeat("─", m.width) + "\n"
	if !strings.HasPrefix(plain, want) {
		t.Fatalf("expected the total on the title row:\n%s", plain)
	}

	m.width, m.height = 40, 14
	view = m.View()
	assertViewFits(t, view, m.width, m.height)
	lines := strings.Split(ansi.Strip(view), "\n")
	if lines[0] != title || lines[1] != strings.Repeat("─", m.width) {
		t.Fatalf("short header should omit the spacers: %q", lines[:2])
	}

	m.showTrash = true
	view = m.View()
	assertViewFits(t, view, m.width, m.height)
	lines = strings.Split(ansi.Strip(view), "\n")
	if lines[0] != "  Trash" || lines[1] != strings.Repeat("─", m.width) {
		t.Fatalf("unexpected trash header: %q", lines[:2])
	}
}

func TestBrowserHeaderCountsAllConcreteRepos(t *testing.T) {
	m := modelWithManyRepositories(24)
	m.repos[0].Name = "projects/repo-000"
	m.repos = append(m.repos, gitolite.Repository{Name: "CREATOR/..*", Wildcard: true})
	m.applyFilter()
	m.width, m.height = 20, 14

	checkTitle := func() {
		t.Helper()
		view := m.View()
		assertViewFits(t, view, m.width, m.height)
		if got, _, _ := strings.Cut(ansi.Strip(view), "\n"); got != "  Repositories · 24" {
			t.Fatalf("title = %q, want the total concrete repo count", got)
		}
	}

	checkTitle()
	m, _ = m.update(runeKey("/"))
	m, _ = m.update(runeKey("repo-003"))
	if len(m.repoRows) != 1 {
		t.Fatal("expected filter to narrow the list")
	}
	checkTitle()
	m, _ = m.update(tea.KeyMsg{Type: tea.KeyEnter})
	checkTitle()
}

func TestBrowserFooterShowsOnlyStatus(t *testing.T) {
	m := modelWithManyRepositories(30)
	m.width, m.height = 120, 24
	for _, trash := range []bool{false, true} {
		m.showTrash = trash
		view := m.View()
		assertViewFits(t, view, m.width, m.height)
		lines := strings.Split(ansi.Strip(view), "\n")
		if len(lines) != m.height || lines[len(lines)-1] != "Ready" || !strings.HasPrefix(lines[len(lines)-2], "─") {
			t.Fatalf("expected the status directly below the bottom rule, got %q", lines[len(lines)-2:])
		}
	}
}

func TestSplitHighlightHasAnUnstyledLeftGutter(t *testing.T) {
	m := modelWithManyRepositories(3)
	m.width, m.height = 120, 24
	l := m.layout()
	row := strings.Split(m.View(), "\n")[len(l.header)+1]
	left, _, ok := strings.Cut(ansi.Strip(row), paneDivider)
	if !ok || !strings.HasPrefix(row, " ") || !strings.HasPrefix(left, " › repo-000") ||
		ansi.StringWidth(left) != l.listWidth {
		t.Fatalf("expected a one-column gutter outside the highlight, got %q", row)
	}
}

func TestSplitDividerJoinsBothRules(t *testing.T) {
	m := modelWithManyRepositories(24)
	m.width, m.height = 121, 24
	m.repos[0].Name = "café"
	m.applyFilter()
	for _, prompt := range []promptKind{promptNone, promptCreate} {
		m.prompt = prompt
		view := m.View()
		assertViewFits(t, view, m.width, m.height)
		lines := strings.Split(ansi.Strip(view), "\n")
		firstBody := len(m.layout().header) + 1
		lastBody := firstBody + m.layout().listRows - 1
		left, _, ok := strings.Cut(lines[firstBody-1], "┬")
		if !ok {
			t.Fatal("missing upper junction")
		}
		column := ansi.StringWidth(left)
		for row := firstBody; row <= lastBody+1; row++ {
			stroke := "│"
			if row == lastBody+1 {
				stroke = "┴"
			}
			left, _, ok := strings.Cut(lines[row], stroke)
			if !ok || ansi.StringWidth(left) != column {
				t.Fatalf("divider disconnected at row %d: %q", row, lines[row])
			}
		}
	}
}

func TestCloneURLOnlyAppearsInSidePane(t *testing.T) {
	m := modelWithManyRepositories(3)
	m.height = 24
	for _, width := range []int{80, 120} {
		m.width = width
		for _, preview := range []bool{false, true} {
			m.active = ""
			if preview {
				m.active = m.repos[0].Name
				m.commits = []repository.Commit{{Hash: "abc123", Subject: "A change"}}
			}
			view := m.View()
			assertViewFits(t, view, m.width, m.height)
			if got, want := strings.Contains(view, "Clone: "), width >= splitWidth; got != want {
				t.Fatalf("width %d, preview %v: clone URL visible = %v, want %v", width, preview, got, want)
			}
			if preview && !strings.Contains(view, "abc123") {
				t.Fatal("commit preview should remain visible")
			}
			if width < splitWidth && !preview && len(m.layout().detail) != 0 {
				t.Fatal("hidden clone URL should not reserve rows below the list")
			}
		}
	}
}

func TestWideViewKeepsListHeightWithCommitPreview(t *testing.T) {
	m := modelWithManyRepositories(100)
	m.width, m.height = 120, 24
	view := m.View()
	rows := visibleRepositoryRows(view)
	selected, detail, split := strings.Cut(selectedViewLine(view), paneDivider)
	if !split || !strings.HasPrefix(selected, "› repo-000") || !strings.HasSuffix(strings.TrimSpace(selected), "R W") || detail != "repo-000" {
		t.Fatalf("expected repo name and access next to the detail pane, got %q | %q", selected, detail)
	}
	if strings.Contains(view, "Recent commits") || !strings.Contains(view, "Enter to show recent commits") {
		t.Fatal("preview should be opt-in")
	}

	m.active = m.repos[0].Name
	m.commits = []repository.Commit{{Hash: "abc123", Subject: "A change"}}
	view = m.View()
	assertViewFits(t, view, m.width, m.height)
	if !strings.Contains(view, "abc123") || visibleRepositoryRows(view) != rows {
		t.Fatal("a wide preview should show commits without shrinking the repo list")
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	view = updated.(Model).View()
	if cmd != nil || strings.Contains(view, "abc123") || !strings.Contains(ansi.Strip(view), paneDivider+"repo-001") {
		t.Fatal("moving selection should update local details without fetching anything")
	}
	updated, cmd = updated.Update(tea.KeyMsg{Type: tea.KeyUp})
	view = ansi.Strip(updated.(Model).View())
	if cmd != nil || strings.Contains(view, "abc123") || !strings.Contains(view, "Enter to show recent commits") {
		t.Fatal("returning to the previous repo should not reopen its commits")
	}
}

func TestCommitPreviewIgnoresResultsAfterLeaving(t *testing.T) {
	m := modelWithManyRepositories(2)
	m.width, m.height = 120, 24
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	updated, cmd := m.Update(enter)
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("Enter should request commits")
	}
	oldResult := logMsg{
		request: m.logRequest,
		repo:    m.repos[0].Name,
		commits: []repository.Commit{{Hash: "old123"}},
	}
	for _, key := range []tea.KeyType{tea.KeyDown, tea.KeyUp} {
		updated, _ = updated.Update(tea.KeyMsg{Type: key})
	}
	updated, _ = updated.Update(oldResult)
	if got := updated.(Model); got.active != "" || got.pendingLog != "" {
		t.Fatal("a response after leaving should not open the preview")
	}

	updated, cmd = updated.Update(enter)
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("Enter should request commits again")
	}
	updated, _ = updated.Update(oldResult)
	if got := updated.(Model); got.active != "" || got.pendingLog != oldResult.repo {
		t.Fatal("the old result must not replace the new request")
	}
	updated, _ = updated.Update(logMsg{
		request: m.logRequest,
		repo:    oldResult.repo,
		commits: []repository.Commit{{Hash: "new123"}},
	})
	if view := updated.(Model).View(); !strings.Contains(view, "new123") {
		t.Fatal("the fresh request should show commits")
	}
}

func TestCommitLineFitsNarrowAndWideWidths(t *testing.T) {
	commit := repository.Commit{
		Hash:    "abc123",
		Subject: "Fixé " + strings.Repeat("long subject ", 20),
		Date:    "2026-08-28",
		Author:  "Author",
	}
	const metadata = "2026-08-28  Author"
	for _, tt := range []struct {
		width    int
		wantMeta bool
	}{
		{minViewWidth, false},
		{60, true},
	} {
		line := commitLine(commit, tt.width)
		assertViewFits(t, line, tt.width, 1)
		plain := ansi.Strip(line)
		if !strings.HasPrefix(plain, "abc123  Fixé") || strings.HasSuffix(plain, metadata) != tt.wantMeta {
			t.Errorf("unexpected commit at width %d: %q", tt.width, plain)
		}
	}
}

func TestHelpIsContextualAndDoesNotChangeSelection(t *testing.T) {
	question := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}}
	for _, trash := range []bool{false, true} {
		m := modelWithManyRepositories(10)
		m.width, m.height = 40, 8
		m.showTrash, m.cursor, m.trashCursor = trash, 3, 5
		updated, cmd := m.Update(question)
		help := updated.(Model)
		if cmd != nil || !help.showHelp {
			t.Fatal("? should open help without issuing a command")
		}
		view := help.View()
		title := "Repository shortcuts"
		if trash {
			title = "Trash shortcuts"
		}
		assertViewFits(t, view, m.width, m.height)
		if !strings.Contains(view, title) || !strings.Contains(view, "?/esc close") {
			t.Fatal("help title or close hint missing")
		}
		narrow, _ := help.Update(tea.WindowSizeMsg{Width: 20, Height: 6})
		assertViewFits(t, narrow.(Model).View(), 20, 6)
		updated, _ = help.Update(tea.KeyMsg{Type: tea.KeyEnd})
		help = updated.(Model)
		if help.helpOffset == 0 || !strings.Contains(help.View(), "Quit") {
			t.Fatal("End should show the last help entries")
		}
		updated, cmd = help.Update(tea.KeyMsg{Type: tea.KeyEsc})
		closed := updated.(Model)
		if cmd != nil || closed.showHelp || closed.showTrash != trash || closed.cursor != 3 || closed.trashCursor != 5 {
			t.Fatal("closing help should return to the same selection and mode")
		}
	}

	m := modelWithManyRepositories(10)
	m.search = true
	updated, cmd := m.Update(question)
	m = updated.(Model)
	if cmd != nil || m.showHelp || m.query != "?" {
		t.Fatal("? should be literal while filtering")
	}
}

func TestViewSanitizesTerminalControlsBeforeStyling(t *testing.T) {
	m := modelWithManyRepositories(1)
	m.width = 120
	m.repos[0].Name = "repo\x1b[31m\nextra"
	m.applyFilter()
	m.client.Host = "bad\x07host"
	view := m.View()
	assertViewFits(t, view, 120, 24)
	if strings.Contains(view, "\x1b[31m") || strings.ContainsRune(view, '\x07') || !strings.Contains(ansi.Strip(view), "repo [31m extra") {
		t.Fatal("repository and host text should be rendered without terminal control characters")
	}
}
