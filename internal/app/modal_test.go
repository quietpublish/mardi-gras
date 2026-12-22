package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/components"
)

// A dialog that opens while help is up is drawn on top of help, because it
// is the one update sends the keys to. Help drawn over an approval let esc
// deny it, and enter approve it, unseen (mg-bfy.4).
func TestTopModalDialogDrawnOverHelp(t *testing.T) {
	cases := map[string]struct {
		open  func(*Model)
		title string
	}{
		"approval":  {func(m *Model) { m.approving = true }, "[ CODEX APPROVAL ]"},
		"duplicate": {func(m *Model) { m.dupDialogOpen = true }, "[ POSSIBLE DUPLICATE ]"},
		"recovery":  {func(m *Model) { m.recovering = true }, "[ RIG RECOVERY ]"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := setupModel(t)
			model, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
			m = model.(Model)
			m.showHelp = true
			c.open(&m) // arrives while help is open
			view := m.View().Content
			if !strings.Contains(view, c.title) {
				t.Fatalf("the %s dialog gets the keys but is not drawn", name)
			}
			if strings.Contains(view, "[ MARDI GRAS HELP ]") {
				t.Fatalf("help is drawn over the %s dialog", name)
			}
		})
	}
}

// The keys go to the dialog drawn on top, and help comes back after it.
func TestTopModalKeysFollowTheDrawnDialog(t *testing.T) {
	m := setupModel(t)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = model.(Model)
	m.showHelp = true
	m.dupDialogOpen = true
	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got := model.(Model)
	if !got.showHelp {
		t.Fatal("esc closed help, which was not drawn, instead of the dialog")
	}
	if cmd == nil {
		t.Fatal("esc should answer the dialog")
	}
	model, _ = got.Update(cmd()) // the dialog's result closes it
	got = model.(Model)
	if got.topModal() != modalHelp {
		t.Fatalf("after the dialog closes help should be on top again, got %v", got.topModal())
	}
}

// Two dialogs at once: View draws the one update sends the keys to.
func TestTopModalRecoveryAndDuplicateAgree(t *testing.T) {
	m := setupModel(t)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = model.(Model)
	m.recovering, m.dupDialogOpen = true, true
	if m.topModal() != modalRecovery || !strings.Contains(m.View().Content, "[ RIG RECOVERY ]") {
		t.Fatal("View and update disagree on which dialog is on top")
	}
}

// A palette command runs its global binding even when a panel that claims
// the same key has focus (mg-bfy.5): Add dependency is "l", which the Gas
// Town panel takes for landing a convoy.
func TestPaletteActionIgnoresPanelFocus(t *testing.T) {
	m := setupModel(t)
	m.showGasTown = true
	m.activPane = PaneDetail
	model, _ := m.executePaletteAction(components.ActionAddDependency)
	if got := model.(Model); got.qaMode != "link" {
		t.Fatalf("qaMode = %q: the palette's Add dependency reached the Gas Town panel instead of the link prompt", got.qaMode)
	}
	// Typing l with the panel focused is still the panel's.
	model, _ = m.handleKey(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if got := model.(Model); got.qaMode != "" {
		t.Fatal("a typed key on a focused panel should still go to the panel")
	}
}
