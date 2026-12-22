package app

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/codexapp"
	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/views"
)

// withModal opens each kind of modal that captures all messages.
var withModal = map[string]func(*Model){
	"palette":      func(m *Model) { m.showPalette = true },
	"create form":  func(m *Model) { m.creating = true },
	"quick action": func(m *Model) { m.qaMode = "comment" },
	"nudge":        func(m *Model) { m.nudging = true },
	"dup dialog":   func(m *Model) { m.dupDialogOpen = true },
	"edit form":    func(m *Model) { m.editing = true },
	"approval":     func(m *Model) { m.approving = true },
	"recovery":     func(m *Model) { m.recovering = true },
	"codex reply":  func(m *Model) { m.codexReplying = true },
	"mail compose": func(m *Model) { m.mailComposing = true },
}

func TestUpdateBackgroundWhileModalOpen(t *testing.T) {
	issues := []data.Issue{testIssue("a", data.StatusOpen)}
	for name, open := range withModal {
		t.Run(name, func(t *testing.T) {
			m := newJSONLRefreshModel(t, issues)
			m.requestRefresh()
			open(&m)

			// The fetch lands while the modal has the keyboard.
			model, cmd := m.Update(refreshResultMsg{gen: m.refresh.fetchGen, msg: data.FileUnchangedMsg{}})
			got := model.(Model)
			if got.refresh.inFlight || cmd == nil {
				t.Fatalf("inFlight %v: a result swallowed by the modal would stop reloads for good", got.refresh.inFlight)
			}

			// And the next tick still starts a fetch.
			model, cmd = got.Update(refreshTickMsg{gen: got.refresh.tickGen})
			if cmd == nil || !model.(Model).refresh.inFlight {
				t.Fatal("expected the refresh timer to keep working behind the modal")
			}
		})
	}
}

func TestUpdateBackgroundTownStatusWhileModalOpen(t *testing.T) {
	m := New(nil, data.Source{}, data.DefaultBlockingTypes)
	m.gtPollInFlight = true
	m.showPalette = true
	model, _ := m.Update(townStatusMsg{err: errors.New("gt status: timeout")})
	if model.(Model).gtPollInFlight {
		t.Fatal("a status poll swallowed by the palette would block every later poll")
	}
}

func TestUpdateBackgroundToastWhileModalOpen(t *testing.T) {
	m := New(nil, data.Source{}, data.DefaultBlockingTypes)
	m.toast, _ = components.ShowToast("hello", components.ToastInfo, toastDuration)
	m.creating = true
	model, _ := m.Update(components.ToastDismissMsg{})
	if model.(Model).toast.Active() {
		t.Fatal("expected the toast to be dismissed behind the form")
	}
}

// A Codex event must reach its session behind any modal: its handler is the
// only thing that re-arms the session's event pump, so an event a modal
// swallowed left the transcript on "running" for good (mg-bfy.2).
func TestUpdateLoopCodexEventWhileModalOpen(t *testing.T) {
	raw, _ := json.Marshal(map[string]string{"type": "agent_message", "message": "still streaming"})
	for name, open := range withModal {
		t.Run(name, func(t *testing.T) {
			m := setupModel(t)
			issueID := m.parade.SelectedIssue.ID
			m.codexSessions[issueID] = &codexSession{state: &views.CodexTranscriptState{IssueID: issueID, Status: "running", StartAt: time.Now()}}
			open(&m)
			model, _ := m.Update(codexEventMsg{issueID: issueID, ev: codexapp.CodexEvent{Msg: raw}})
			if n := len(model.(Model).codexSessions[issueID].state.Entries); n != 1 {
				t.Fatalf("entries = %d: the %s swallowed the event, which stops the pump", n, name)
			}
		})
	}
}

// A resize behind a modal must still lay the screen out.
func TestUpdateLoopResizeWhileModalOpen(t *testing.T) {
	for name, open := range withModal {
		t.Run(name, func(t *testing.T) {
			m := setupModel(t)
			open(&m)
			model, _ := m.Update(tea.WindowSizeMsg{Width: 151, Height: 47})
			if got := model.(Model); got.width != 151 || got.height != 47 {
				t.Fatalf("size = %dx%d: the %s swallowed the resize", got.width, got.height, name)
			}
		})
	}
}
