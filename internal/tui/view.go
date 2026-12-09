package tui

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/gucheng01/gitolite-tui/internal/repository"
)

const (
	minViewWidth = 20
	splitWidth   = 100
	headerInset  = 2
	listInset    = " "
	paneDivider  = " │ "
)

// Fixed colors keep the first frame from waiting for a terminal background-color query.
var (
	heading     = lipgloss.NewStyle().Bold(true)
	frame       = lipgloss.NewStyle().Foreground(lipgloss.Color("#535B65"))
	selectedRow = lipgloss.NewStyle().Foreground(lipgloss.Color("#F0F3F6")).Background(lipgloss.Color("#303640"))
	errorText   = lipgloss.NewStyle().Foreground(lipgloss.Color("#C34B58"))
	commitMeta  = lipgloss.NewStyle().Faint(true)
)

type viewLayout struct {
	width, height        int
	listWidth, listRows  int
	detailWidth, commits int
	header, detail       []string
	prompt               []string
	description          []string
	split                bool
}

func (m Model) dimensions() (width, height int) {
	width, height = m.width, m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	return
}

func (m Model) layout() viewLayout {
	width, height := m.dimensions()
	l := viewLayout{width: width, height: height, listWidth: width, detailWidth: width}
	l.prompt = m.promptLines(width)
	l.split = width >= splitWidth && !m.showTrash
	l.header = m.headerLines(width, height)
	available := height - len(l.header) - 3 // Top rule, bottom rule, and status line.
	if l.split {
		l.listWidth = width * 45 / 100
		l.detailWidth = width - l.listWidth - ansi.StringWidth(paneDivider)
	}
	l.detail, l.commits = m.details(l.split)
	if !l.split {
		available -= len(l.detail)
	}
	if width >= minViewWidth && m.descriptionVisible() {
		inlineEdit := m.prompt == promptDescription && m.target == m.description.repo && available >= 2
		if inlineEdit {
			l.prompt = nil
		}
		// Leave at least one row for the selected repository.
		if budget := min(4, available-len(l.prompt)-1); budget > 0 {
			leftWidth := l.listWidth - len(listInset)
			row := m.repoRows[m.cursor]
			continuation := treePrefix(row.continuation, min(leftWidth/3, leftWidth-minViewWidth))
			l.description = m.descriptionLines(leftWidth, budget, inlineEdit, continuation)
		}
	}
	available = max(0, available-len(l.prompt))
	l.listRows = available - len(l.description)
	if l.split {
		l.commits = min(l.commits, max(0, available-len(l.detail)))
	} else {
		l.commits = min(l.commits, l.listRows/3)
		l.listRows -= l.commits
	}
	return l
}

func (m Model) details(split bool) (lines []string, commits int) {
	repo, ok := m.selected()
	if m.showTrash || !ok {
		return nil, 0
	}
	if split {
		lines = []string{repo.Name, "Clone: " + m.client.CloneURL(repo.Name), ""}
	} else if repo.Wildcard || m.active == repo.Name {
		lines = []string{""}
	}
	switch {
	case repo.Wildcard:
		lines = append(lines, "Wildcard rule — no commit history")
	case m.active == repo.Name:
		lines = append(lines, "Recent commits")
		if len(m.commits) == 0 {
			lines = append(lines, "No commits found")
		}
		return lines, len(m.commits)
	case split:
		lines = append(lines, "Enter to show recent commits")
	}
	return lines, 0
}

func (l viewLayout) rule(joint string) string {
	if !l.split {
		return frame.Render(strings.Repeat("─", l.width))
	}
	// The pane divider has a space before its vertical stroke.
	col := l.listWidth + 1
	return frame.Render(strings.Repeat("─", col) + joint + strings.Repeat("─", l.width-col-1))
}

func (m Model) View() string {
	if m.showHelp {
		return m.helpView()
	}
	l := m.layout()
	if l.width < minViewWidth || l.listRows == 0 {
		return smallView(l.width, l.height)
	}

	lines := append(l.header, l.rule("┬"))
	bodyStart := len(lines)
	detail := make([]string, 0, len(l.detail)+l.commits)
	for i, line := range l.detail {
		line = truncate(line, l.detailWidth)
		if (l.split && i == 0) || line == "Recent commits" {
			line = heading.Render(line)
		}
		detail = append(detail, line)
	}
	for _, commit := range m.commits[:l.commits] {
		detail = append(detail, commitLine(commit, l.detailWidth))
	}

	list := m.listState()
	selectedRow := *list.cursor
	start := viewportStart(*list.offset, selectedRow, list.rows, l.listRows)
	appendRow := func(line string) {
		line = listInset + line
		if l.split {
			line = padRight(line, l.listWidth) + frame.Render(paneDivider)
			if i := len(lines) - bodyStart; i < len(detail) {
				line += detail[i]
			}
		}
		lines = append(lines, line)
	}
	for row := start; row < start+l.listRows; row++ {
		selected := row == selectedRow
		appendRow(m.listLine(row, list.rows, selected, l.listWidth-len(listInset)))
		if selected {
			for _, line := range l.description {
				appendRow(line)
			}
		}
	}
	if !l.split {
		lines = append(lines, detail...)
	}
	lines = append(lines, l.rule("┴"))

	for _, line := range l.prompt {
		lines = append(lines, truncate(line, l.width))
	}
	status := truncate(m.footerState().text, l.width)
	if m.err != nil {
		status = errorText.Render(status)
	}
	return strings.Join(append(lines, status), "\n")
}

func (m Model) headerLines(width, height int) []string {
	title := "  Trash"
	if !m.showTrash {
		total := 0
		for _, repo := range m.repos {
			if !repo.Wildcard {
				total++
			}
		}
		title = "  Repositories · " + strconv.Itoa(total)
	}
	var lines []string
	if height >= 16 {
		lines = append(lines, "")
	}
	lines = append(lines, heading.Render(truncate(title, width)))

	// Show the filter only while it is being entered or applied.
	const prefix = "  / "
	fieldWidth := max(1, width-headerInset)
	switch {
	case !m.showTrash && m.search:
		lines = append(lines, inputLine(prefix+m.query, fieldWidth))
	case !m.showTrash && m.query != "":
		lines = append(lines, truncate(prefix+m.query, fieldWidth))
	}
	return lines
}

func (m Model) listLine(row, count int, selected bool, width int) string {
	if row >= count {
		if count != 0 || row != 0 {
			return ""
		}
		text := "No repositories found"
		if m.loading {
			text = "Loading…"
		} else if m.showTrash {
			text = "Trash is empty"
		}
		return truncate("  "+text, width)
	}
	prefix := "  "
	if selected {
		prefix = "› "
	}
	name, label := "", ""
	if m.showTrash {
		name = m.trash[row]
	} else {
		entry := m.repoRows[row]
		branch := treePrefix(entry.branch, width/3)
		if !selected {
			branch = frame.Render(branch)
		}
		prefix += branch
		name = entry.name
		if entry.repoIndex >= 0 {
			label = m.repos[entry.repoIndex].Access
		} else {
			suffix := "/ ▾"
			if entry.folded {
				suffix = "/ ▸"
			}
			folder := truncate(name, width-ansi.StringWidth(prefix)-ansi.StringWidth(suffix)) + suffix
			if selected {
				return selectedRow.Render(padRight(prefix+folder, width))
			}
			return prefix + heading.Render(folder)
		}
	}
	prefixWidth := ansi.StringWidth(prefix)
	line := prefix + truncate(name, width-prefixWidth)
	if label != "" {
		label = truncate(label, min(14, width/3))
		labelWidth := ansi.StringWidth(label) + 1
		line = padRight(prefix+truncate(name, width-prefixWidth-labelWidth-1), width-labelWidth) // Keep a gap before the label.
		line += label + " "
	}
	if selected {
		return selectedRow.Render(padRight(line, width))
	}
	return line
}

func commitLine(commit repository.Commit, width int) string {
	hash := truncate(commit.Hash, 12)
	prefix := ansi.StringWidth(hash) + 2
	meta := truncate(strings.TrimSpace(commit.Date+"  "+commit.Author), 23)
	left := commitMeta.Render(hash) + "  "
	if metaWidth := ansi.StringWidth(meta); metaWidth > 0 && width-prefix-metaWidth >= 20 {
		leftWidth := width - metaWidth
		subject := heading.Render(truncate(commit.Subject, leftWidth-prefix-2))
		return padRight(left+subject, leftWidth) + commitMeta.Render(meta)
	}
	return left + heading.Render(truncate(commit.Subject, width-prefix))
}

func (m Model) promptLines(width int) []string {
	switch m.prompt {
	case promptCreate:
		return []string{"", "Create wildcard repository", inputLine("Repository: "+m.input, width), "enter create  esc cancel"}
	case promptDescription:
		return []string{"", "Edit description — " + m.target, m.descriptionInputLine(width)}
	case promptTrash:
		return []string{"", "Move " + m.target + " to trash?", inputLine("Type the full repository name: "+m.input, width), "enter trash  esc cancel"}
	case promptRestore:
		return []string{"", "Restore " + m.target + "?", "enter restore  esc cancel"}
	}
	return nil
}

func smallView(width, height int) string {
	lines := []string{truncate("Terminal too small; enlarge to continue.", width), truncate("ctrl+c quit", width)}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

func padRight(value string, width int) string {
	return value + strings.Repeat(" ", max(0, width-ansi.StringWidth(value)))
}

func inputLine(value string, width int) string {
	value = singleLine(value) + "█"
	if cells := ansi.StringWidth(value); cells > width {
		return "…" + ansi.Cut(value, cells-width+1, cells)
	}
	return value
}

func truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(singleLine(value), width, "…")
}

func singleLine(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}
