package app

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
func (m Model) topModal() modalKind {
	switch {
	case m.showPalette:
		return modalPalette
	case m.editing:
		return modalEdit
	case m.creating:
		return modalCreate
	case m.approving:
		return modalApproval
	case m.recovering:
		return modalRecovery
	case m.dupDialogOpen:
		return modalDup
	case m.showHelp:
		return modalHelp
	}
	return modalNone
}
