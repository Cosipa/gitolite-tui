package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const footerLifetime = 2 * time.Second

type footerExpiredMsg uint64

type footerState struct {
	text   string
	pinned bool
}

func (m Model) footerPinned() bool {
	return m.loading || m.pendingLog != "" || m.description.saving || m.prompt != promptNone
}

func (m Model) footerState() footerState {
	text := m.status
	if m.err != nil {
		text = "Error: " + m.err.Error()
	}
	return footerState{text: text, pinned: m.footerPinned()}
}

func (m *Model) scheduleFooterExpiry(message tea.Msg, previous footerState, cmd tea.Cmd) tea.Cmd {
	next := m.footerState()
	if next == previous {
		switch message.(type) {
		case statusMsg, reposMsg, trashMsg, logMsg:
			// A repeated result (e.g. copying twice) gets a fresh timeout.
		default:
			return cmd
		}
	}
	m.footerRevision++
	if next.pinned || next.text == "" {
		return cmd
	}
	revision := footerExpiredMsg(m.footerRevision)
	return tea.Batch(cmd, tea.Tick(footerLifetime, func(time.Time) tea.Msg { return revision }))
}
