package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// modalKind names a modal that takes over the screen and the keyboard.
type modalKind int

const (
	modalNone modalKind = iota
	modalPalette
	modalEdit
	modalCreate
	modalApproval
	modalRecovery
	modalDup
	modalHelp
)

// topModal is the modal that is drawn and gets the keys when several are
// open at once. update and View both ask it, so they cannot disagree. They
// did: View drew help above a Codex approval that arrived while help was
// open, while update sent the keys to the approval, so esc denied it and
// enter approved it unseen (mg-bfy.4). Help comes last because its keys are
// handled only after every other modal's; it reappears when the dialog on
// top of it closes.
//
// An approval and the duplicate warning open from background results, so they
// wait while the user types in the bottom bar: the next key would answer a
// question nobody saw.
func (m Model) topModal() modalKind {
	switch {
	case m.showPalette:
		return modalPalette
	case m.editing:
		return modalEdit
	case m.creating:
		return modalCreate
	case m.approving && !m.typingInBar():
		return modalApproval
	case m.recovering:
		return modalRecovery
	case m.dupDialogOpen && !m.typingInBar():
		return modalDup
	case m.showHelp:
		return modalHelp
	}
	return modalNone
}

// modalView draws a modal over the whole screen. The toast row is under it, so
// a toast takes the screen's last line instead: a refused write must be seen
// while a form is open too. A form can be taller than the terminal, which cuts
// off the rest, so the line is counted from the top.
func (m Model) modalView(s string) tea.View {
	if m.toast.Active() {
		lines := strings.Split(s, "\n")
		for len(lines) < m.height {
			lines = append(lines, "")
		}
		lines = lines[:max(m.height, 1)]
		lines[len(lines)-1] = m.toast.View(m.width)
		s = strings.Join(lines, "\n")
	}
	return altView(s)
}
