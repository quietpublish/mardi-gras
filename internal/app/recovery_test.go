package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/gastown"
	"github.com/matt-wright86/mardi-gras/internal/views"
)

// openRecovery opens the dialog the way R on a dead rig does, with a gt on
// PATH that only records what it is asked. calls returns those requests.
func openRecovery(t *testing.T) (m Model, calls func() []string) {
	t.Helper()
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "gt.log")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "gt"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	m, _ = newResultModel(t)
	model, _ := m.Update(views.RecoveryActionMsg{RigName: "beads", Orphans: []gastown.OrphanedIssue{
		{IssueID: "open-1", Title: "Fix auth", AgentName: "obsidian"},
	}})
	m = model.(Model)
	if m.topModal() != modalRecovery {
		t.Fatal("the recovery dialog did not open")
	}
	return m, func() []string {
		out, err := os.ReadFile(log)
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimSpace(string(out)), "\n")
	}
}

// deliver hands what a Cmd produced back to the model, as the program loop
// does. The Cmds in a batch run together and the first answer is taken, so a
// toast's timer is not waited for.
func deliver(t *testing.T, m Model, cmd tea.Cmd) (Model, tea.Cmd) {
	t.Helper()
	msgs := make(chan tea.Msg, 8)
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			go func() { msgs <- c() }()
		}
	} else {
		msgs <- msg
	}
	select {
	case msg := <-msgs:
		model, next := m.Update(msg)
		return model.(Model), next
	case <-time.After(toastDuration):
		t.Fatal("nothing answered")
		return m, nil
	}
}

// The dialog's own answer went back to the dialog, which dropped it, so
// neither esc nor enter ever closed it.
func TestRecoveryDialogCancelCloses(t *testing.T) {
	for _, key := range []string{"esc", "q"} {
		t.Run(key, func(t *testing.T) {
			m, calls := openRecovery(t)
			m, cmd := tapKey(t, m, key)
			m, cmd = deliver(t, m, cmd)
			if m.topModal() != modalNone {
				t.Fatalf("%s left the dialog open", key)
			}
			if got := calls(); cmd != nil || got != nil {
				t.Fatalf("cancelling started something; gt was asked %q", got)
			}
		})
	}
}

func TestRecoveryDialogConfirmRecovers(t *testing.T) {
	const release = "release open-1 --reason rig recovery: agent obsidian died"
	cases := map[string]struct {
		keys  string
		calls []string
		toast string
	}{
		"release and re-sling": {"", []string{release, "sling open-1"}, "Rig beads recovered: 1 issues released + reslung"},
		"release only":         {"j", []string{release}, "Rig beads recovered: 1 issues released"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m, calls := openRecovery(t)
			for _, k := range c.keys {
				m, _ = tapKey(t, m, string(k))
			}
			m, cmd := tapKey(t, m, "enter")
			m, cmd = deliver(t, m, cmd)
			if m.topModal() != modalNone {
				t.Fatal("enter left the dialog open")
			}
			m, _ = deliver(t, m, cmd)
			if got := calls(); strings.Join(got, "\n") != strings.Join(c.calls, "\n") {
				t.Errorf("gt was asked %q, want %q", got, c.calls)
			}
			if got := m.toast.Message; got != c.toast {
				t.Errorf("toast = %q, want %q", got, c.toast)
			}
		})
	}
}

// A second enter can arrive before the first one's answer closes the dialog.
// It must not release and sling the issues twice.
func TestRecoveryDialogDoubleEnterRecoversOnce(t *testing.T) {
	m, calls := openRecovery(t)
	m, first := tapKey(t, m, "enter")
	m, second := tapKey(t, m, "enter")
	m, recovery := deliver(t, m, first)
	m, again := deliver(t, m, second)
	if again != nil {
		t.Error("the second enter started something")
	}
	deliver(t, m, recovery)
	if got := calls(); len(got) != 2 {
		t.Fatalf("gt was asked %q, want one release and one sling", got)
	}
}

// An approval can arrive between the key and the dialog's answer. The answer
// still belongs to the recovery dialog, and the approval stays open.
func TestRecoveryDialogClosesUnderApproval(t *testing.T) {
	m, _ := openRecovery(t)
	m, cmd := tapKey(t, m, "esc")
	m.approving = true
	m, _ = deliver(t, m, cmd)
	if m.recovering || m.topModal() != modalApproval {
		t.Fatalf("recovering = %v, top = %v; want only the approval open", m.recovering, m.topModal())
	}
}
