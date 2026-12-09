package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestFooterExpiresWithoutMovingTheList(t *testing.T) {
	m := modelWithManyRepositories(30)
	updated, timer := m.Update(statusMsg{text: "Clone URL copied"})
	m = updated.(Model)
	if timer == nil || !strings.Contains(m.View(), "Clone URL copied") {
		t.Fatal("a result should appear and schedule its expiry")
	}
	first := footerExpiredMsg(m.footerRevision)
	updated, timer = m.Update(statusMsg{text: "Clone URL copied"})
	m = updated.(Model)
	if timer == nil || first == footerExpiredMsg(m.footerRevision) {
		t.Fatal("repeating the action should renew the timeout")
	}
	updated, _ = m.Update(first)
	m = updated.(Model)
	if m.status == "" {
		t.Fatal("an earlier timer cleared a newer message")
	}
	rows := m.layout().listRows
	updated, _ = m.Update(footerExpiredMsg(m.footerRevision))
	m = updated.(Model)
	if m.status != "" || !strings.HasSuffix(m.View(), "\n") || m.layout().listRows != rows {
		t.Fatal("the message should clear without changing the viewport height")
	}
}

func TestFooterKeepsActivePromptFeedback(t *testing.T) {
	m := modelWithManyRepositories(1)
	updated, timer := m.Update(runeKey("n"))
	m = updated.(Model)
	if timer != nil || m.prompt != promptCreate {
		t.Fatal("prompt feedback should not be given a timer")
	}
	updated, _ = m.Update(footerExpiredMsg(m.footerRevision))
	if updated.(Model).status == "" {
		t.Fatal("a timeout should not clear active prompt instructions")
	}
	_, timer = updated.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if timer == nil {
		t.Fatal("cancelling the prompt should give its result a timeout")
	}
}
