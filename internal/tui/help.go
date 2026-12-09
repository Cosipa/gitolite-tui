package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type shortcut struct{ keys, action string }

var navigationHelp = []shortcut{
	{"↑↓ / j k", "Move selection"},
	{"pgup/pgdn", "Move one page"},
	{"ctrl+b/f", "Move one page up / down"},
	{"ctrl+u/d", "Move half a page up / down"},
	{"home/end", "Jump to first / last item"},
	{"gg / G", "Jump to first / last item"},
}

var repoHelp = []shortcut{
	{"/", "Filter repositories (Ctrl+U clears the query)"},
	{"enter", "Toggle folder or show recent commits"},
	{"esc", "Clear and exit search, or hide preview"},
	{"n", "Create a wildcard repository"},
	{"e", "Show description; press again to edit"},
	{"d", "Move repository to trash"},
	{"T", "Open trash"},
	{"c", "Copy clone URL"},
	{"l", "Clone repository"},
	{"r", "Refresh cached repository"},
	{"R", "Reload repository list"},
	{"t", "Open in tig"},
	{"s", "Open in serie"},
}

var trashHelp = []shortcut{
	{"enter / r", "Restore selected repository"},
	{"R", "Reload trash"},
	{"T / esc", "Return to repositories"},
}

func (m Model) helpRows(width int) []string {
	const keyWidth = 12
	context := repoHelp
	if m.showTrash {
		context = trashHelp
	}
	var rows []string
	for _, group := range [][]shortcut{navigationHelp, context, {{"q / ctrl+c", "Quit"}}} {
		for _, shortcut := range group {
			keys := padRight(heading.Render(shortcut.keys), keyWidth)
			for _, line := range strings.Split(ansi.Wrap(shortcut.action, width-keyWidth, ""), "\n") {
				rows = append(rows, keys+line)
				keys = strings.Repeat(" ", keyWidth)
			}
		}
	}
	return rows
}

func (m Model) updateHelp(msg tea.KeyMsg) (Model, tea.Cmd) {
	width, height := m.dimensions()
	page := max(1, height-3)
	limit := max(0, len(m.helpRows(max(minViewWidth, width)))-page)
	m.helpOffset = min(m.helpOffset, limit)
	key := msg.String()
	if m.moveCursor(key, &m.helpOffset, limit, func() int { return page }) {
		return m, nil
	}
	switch key {
	case "?", "esc":
		m.showHelp = false
	case "q", "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) helpView() string {
	width, height := m.dimensions()
	if width < minViewWidth || height < 4 {
		return smallView(width, height)
	}
	title := "  Repository shortcuts"
	if m.showTrash {
		title = "  Trash shortcuts"
	}
	lines := []string{heading.Render(truncate(title, width)), frame.Render(strings.Repeat("─", width))}
	rows := m.helpRows(width)
	page := height - 3
	start := min(m.helpOffset, max(0, len(rows)-page))
	lines = append(lines, rows[start:min(start+page, len(rows))]...)
	for len(lines) < height-1 {
		lines = append(lines, "")
	}
	closeHint := "?/esc close"
	if len(rows) > page {
		closeHint += "  ↑↓ scroll"
	}
	lines = append(lines, truncate(closeHint, width))
	return strings.Join(lines, "\n")
}
