package tui

import (
	"context"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Keep only the last requested description so collapsing and reopening it is instant.
type descriptionPreview struct {
	request               uint64
	repo, text            string
	err                   error
	open, loading, saving bool
}

type descriptionMsg struct {
	request uint64
	text    string
	err     error
}

type descriptionSavedMsg struct {
	request    uint64
	repo, text string
	err        error
}

func (m Model) descriptionVisible() bool {
	if !m.description.open || m.showTrash {
		return false
	}
	repo, ok := m.selected()
	return ok && repo.Name == m.description.repo
}

func (m Model) openOrEditDescription() (Model, tea.Cmd) {
	repo, ok := m.selected()
	if !ok {
		return m, nil
	}
	if repo.Wildcard {
		m.err, m.status = nil, "Wildcard repository rules do not have descriptions"
		return m, nil
	}

	d := &m.description
	if d.repo != repo.Name || (d.open && d.err != nil) {
		request := d.request + 1
		*d = descriptionPreview{repo: repo.Name, request: request, open: true, loading: true}
		return m, func() tea.Msg {
			text, err := m.client.Description(context.Background(), repo.Name)
			return descriptionMsg{request: request, text: text, err: err}
		}
	}
	if !d.open {
		d.open = true
		return m, nil
	}
	if !d.loading && !d.saving {
		m.prompt, m.input, m.target = promptDescription, d.text, repo.Name
		m.inputCursor = len(m.input)
		m.err, m.status = nil, "Editing description for "+repo.Name
	}
	return m, nil
}

func (m Model) setDescriptionCmd(repo, text string) tea.Cmd {
	return func() tea.Msg {
		err := m.client.SetDescription(context.Background(), repo, text)
		return descriptionSavedMsg{request: m.description.request, repo: repo, text: text, err: err}
	}
}

func (m *Model) editDescriptionInput(msg tea.KeyMsg) {
	before, after := m.input[:m.inputCursor], m.input[m.inputCursor:]
	switch msg.Type {
	case tea.KeyCtrlU:
		m.input, m.inputCursor = "", 0
	case tea.KeyLeft, tea.KeyBackspace:
		_, size := utf8.DecodeLastRuneInString(before)
		m.inputCursor -= size
		if msg.Type == tea.KeyBackspace {
			m.input = before[:len(before)-size] + after
		}
	case tea.KeyRight, tea.KeyDelete:
		_, size := utf8.DecodeRuneInString(after)
		if msg.Type == tea.KeyRight {
			m.inputCursor += size
		} else {
			m.input = before + after[size:]
		}
	case tea.KeyHome:
		m.inputCursor = 0
	case tea.KeyEnd:
		m.inputCursor = len(m.input)
	case tea.KeyRunes, tea.KeySpace:
		insert := string(msg.Runes)
		if msg.Type == tea.KeySpace {
			insert = " "
		}
		m.input = before + insert + after
		m.inputCursor += len(insert)
	}
}

func (m Model) descriptionInputLine(width int) string {
	if width <= 0 {
		return ""
	}
	if width == 1 {
		return "█"
	}
	before := "Description: " + m.input[:m.inputCursor]
	after := singleLine(m.input[m.inputCursor:])
	// Reserve room after the cursor so it doesn't hide the text being edited.
	rightWidth := min(ansi.StringWidth(after), width/2, width-2)
	left := inputLine(before, width-rightWidth)
	return left + truncate(after, width-ansi.StringWidth(left))
}

func (m Model) descriptionLines(width, budget int, editing bool, continuation string) []string {
	indent := "  " + continuation + "  "
	branch := "  " + continuation + "└ "
	width -= ansi.StringWidth(indent)
	if editing {
		return []string{branch + m.descriptionInputLine(width)}
	}

	d := m.description
	text := d.text
	switch {
	case d.loading:
		text = "Loading description…"
	case d.err != nil:
		text = "Error: " + d.err.Error()
	case text == "":
		text = "No description yet"
	}
	lines := strings.Split(ansi.Wrap(singleLine(text), width, ""), "\n")
	if len(lines) > budget {
		lines = lines[:budget]
		lines[budget-1] += "…"
	}
	for i, line := range lines {
		prefix := indent
		if i == 0 {
			prefix = branch
		}
		lines[i] = prefix + truncate(line, width)
	}
	return lines
}
