package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

// ---------------------------------------------------------------------------
// TestToastDismissMsg
// ---------------------------------------------------------------------------

func TestToastDismissMsg(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	// Set up a toast so there's something to dismiss.
	got.toast.Message = "hello"

	model, _ = got.Update(components.ToastDismissMsg{})
	got = model.(Model)

	if got.toast.Message != "" {
		t.Fatalf("expected toast.Message to be empty after ToastDismissMsg, got %q", got.toast.Message)
	}
}

// ---------------------------------------------------------------------------
// TestMutateResultSuccess
// ---------------------------------------------------------------------------

// TestStaleBlockedHint: when bd finds nothing to claim but mg, judging
// dependencies itself, sees claimable work, point at bd recompute-blocked
// (beads #7037) — but only on a bd that has the command.
func TestStaleBlockedHint(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	if got := m.staleBlockedHint(m.issues); got != "" {
		t.Errorf("no bd version known: hint = %q, want none", got)
	}
	m.beadsContext = &data.BeadsContext{BdVersion: "1.1.0"}
	if got := m.staleBlockedHint(m.issues); got != "" {
		t.Errorf("bd 1.1.0 has no recompute-blocked: hint = %q, want none", got)
	}
	m.beadsContext = &data.BeadsContext{BdVersion: "1.3.1"}
	if got := m.staleBlockedHint(m.issues); !strings.Contains(got, "1 look ready") || !strings.Contains(got, "bd recompute-blocked") {
		t.Errorf("bd 1.3.1: hint = %q, want the recompute-blocked advice", got)
	}

	model, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 20})
	m = model.(Model)
	model, _ = m.Update(claimNextReadyMsg{stale: m.staleBlockedHint(m.issues)})
	if got := model.(Model).toast; got.Level != components.ToastWarn || !strings.Contains(got.Message, "recompute-blocked") {
		t.Errorf("toast = %q (level %v), want the warning", got.Message, got.Level)
	}
	model, _ = m.Update(claimNextReadyMsg{})
	if got := model.(Model).toast; got.Level != components.ToastInfo || got.Message != "No ready work to claim" {
		t.Errorf("toast = %q, want the plain info", got.Message)
	}
}

func TestMutateResultSuccess(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, _ = got.Update(mutateResultMsg{issueID: "open-1", action: "in_progress"})
	got = model.(Model)

	if got.toast.Message == "" {
		t.Fatal("expected toast.Message to be non-empty after successful mutateResultMsg")
	}
}

// TestMutateResultChangedElsewhere: when bd's guard refuses a write because the
// issue moved on, mg warns (not an error to retry) and reloads to show it.
func TestMutateResultChangedElsewhere(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	err := fmt.Errorf("%w: bd update: status mismatch", data.ErrChangedElsewhere)
	model, cmd := got.Update(mutateResultMsg{issueID: "open-1", action: "in_progress", err: err})
	got = model.(Model)

	if !strings.Contains(got.toast.Message, "open-1 changed elsewhere") || strings.Contains(got.toast.Message, "Failed") {
		t.Errorf("toast = %q, want the changed-elsewhere warning", got.toast.Message)
	}
	if got.toast.Level != components.ToastWarn {
		t.Errorf("toast level = %v, want a warning", got.toast.Level)
	}
	if cmd == nil {
		t.Error("want a reload command after a refused write")
	}
}

// ---------------------------------------------------------------------------
// TestMutateResultClosed
// ---------------------------------------------------------------------------

func TestMutateResultClosed(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, _ = got.Update(mutateResultMsg{issueID: "open-1", action: "closed"})
	got = model.(Model)

	if !got.confetti.Active() {
		t.Fatal("expected confetti to be active after closing an issue")
	}
}

func TestMutateResultClosedNoAnimations(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := NewWithGuard(issues, data.Source{}, data.DefaultBlockingTypes, nil, true)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, _ = got.Update(mutateResultMsg{issueID: "open-1", action: "closed"})
	got = model.(Model)

	if got.confetti.Active() {
		t.Fatal("expected confetti to be inactive when noAnimations is true")
	}
	if got.toast.Message == "" {
		t.Fatal("expected toast notification after closing an issue with noAnimations")
	}
}

func TestMutateClaimNextResultSuccess(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)
	got.detail.RichIssueID = "open-1"

	model, _ = got.Update(mutateResultMsg{issueID: "open-1", action: "closed → claimed open-2", claimedID: "open-2"})
	got = model.(Model)

	if got.pendingSelectID != "open-2" {
		t.Fatalf("pendingSelectID = %q, want %q", got.pendingSelectID, "open-2")
	}
	if got.detail.RichIssueID != "" {
		t.Fatalf("RichIssueID = %q, want empty string", got.detail.RichIssueID)
	}
	if !got.confetti.Active() {
		t.Fatal("expected confetti to be active after claim-next close")
	}
	if !strings.Contains(got.toast.Message, "open-1") || !strings.Contains(got.toast.Message, "claimed open-2") {
		t.Fatalf("unexpected toast message: %q", got.toast.Message)
	}
}

func TestMutateClaimNextResultNoReadyWork(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, _ = got.Update(mutateResultMsg{issueID: "open-1", action: "closed (no ready work)"})
	got = model.(Model)

	if got.pendingSelectID != "" {
		t.Fatalf("pendingSelectID = %q, want empty string", got.pendingSelectID)
	}
	if !strings.Contains(got.toast.Message, "no ready work") {
		t.Fatalf("unexpected toast message: %q", got.toast.Message)
	}
}

// ---------------------------------------------------------------------------
// TestMutateResultError
// ---------------------------------------------------------------------------

func TestMutateResultError(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, _ = got.Update(mutateResultMsg{issueID: "open-1", action: "test", err: fmt.Errorf("fail")})
	got = model.(Model)

	if got.toast.Level != components.ToastError {
		t.Fatalf("expected toast.Level to be ToastError, got %d", got.toast.Level)
	}
}

// ---------------------------------------------------------------------------
// TestChangeIndicatorExpired
// ---------------------------------------------------------------------------

func TestChangeIndicatorExpired(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	// A change exactly one indicator lifetime old has expired.
	got.changedIDs["open-1"] = time.Now().Add(-changeIndicatorDuration)

	model, _ = got.Update(changeIndicatorExpiredMsg{})
	got = model.(Model)

	if len(got.changedIDs) != 0 {
		t.Fatalf("expected changedIDs to be empty after changeIndicatorExpiredMsg, got %d entries", len(got.changedIDs))
	}
	if got.parade.ChangedIDs != nil {
		t.Fatalf("expected no parade change dots, got %v", got.parade.ChangedIDs)
	}
}

func TestChangeIndicatorExpiredKeepsRecent(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen), testIssue("open-2", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	// open-1 changed a full lifetime ago; open-2 changed a moment ago. The
	// timer from open-1's change must not take open-2's dot with it.
	got.changedIDs["open-1"] = time.Now().Add(-changeIndicatorDuration)
	got.changedIDs["open-2"] = time.Now()

	model, _ = got.Update(changeIndicatorExpiredMsg{})
	got = model.(Model)

	if _, ok := got.changedIDs["open-1"]; ok {
		t.Fatal("expected open-1's indicator to expire")
	}
	if !got.parade.ChangedIDs["open-2"] {
		t.Fatal("expected open-2's recent indicator to survive")
	}
}

// ---------------------------------------------------------------------------
// TestCreateFormResultCancelled
// ---------------------------------------------------------------------------

func TestCreateFormResultCancelled(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, _ = got.Update(components.CreateFormResult{Cancelled: true})
	got = model.(Model)

	if got.creating {
		t.Fatal("expected creating to be false after cancelled CreateFormResult")
	}
}

// ---------------------------------------------------------------------------
// TestCreateFormResultSubmit
// ---------------------------------------------------------------------------

func TestCreateFormResultSubmit(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	got.creating = true

	model, cmd := got.Update(components.CreateFormResult{Title: "T"})
	got = model.(Model)

	if got.creating {
		t.Fatal("expected creating to be false after submitted CreateFormResult")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd after submitted CreateFormResult")
	}
}

// ---------------------------------------------------------------------------
// TestViewNotReady
// ---------------------------------------------------------------------------

func TestViewNotReady(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)

	// Do NOT send WindowSizeMsg, so ready remains false.
	output := m.View()
	if !strings.Contains(output.Content, "MARDI GRAS") {
		t.Fatalf("expected branded loading splash when not ready, got %q", output.Content)
	}
}

// ---------------------------------------------------------------------------
// TestViewReady
// ---------------------------------------------------------------------------

func TestViewReady(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	output := got.View()
	if output.Content == "" {
		t.Fatal("expected View() to return non-empty output when ready")
	}
	if strings.Contains(output.Content, "Loading...") {
		t.Fatal("expected View() NOT to contain \"Loading...\" when ready")
	}
}

// ---------------------------------------------------------------------------
// TestViewWithHelp
// ---------------------------------------------------------------------------

func TestViewWithHelp(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	normalView := got.View()

	got.showHelp = true
	helpView := got.View()

	if normalView.Content == helpView.Content {
		t.Fatal("expected View() output to differ when showHelp is true")
	}
}

// ---------------------------------------------------------------------------
// TestBuildPaletteCommandsGasTown
// ---------------------------------------------------------------------------

func TestBuildPaletteCommandsGasTown(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	// Pin the Gas Town driver explicitly. New() picks a driver from the ambient
	// environment, so on a host with gc installed and no gt this model would
	// otherwise carry a Gas City driver, which correctly gates the gt-only
	// commands off and makes the assertion below fail for the wrong reason.
	got.driver = gastown.NewGTDriver()

	// Baseline without Gas Town.
	got.gtEnv.Available = false
	got.agentAvail = false
	baseCmds := got.buildPaletteCommands()
	baseLen := len(baseCmds)

	// Enable Gas Town.
	got.gtEnv.Available = true
	gtCmds := got.buildPaletteCommands()

	if len(gtCmds) <= baseLen {
		t.Fatalf("expected more palette commands with gastown (got %d, base %d)", len(gtCmds), baseLen)
	}

	// Verify sling/nudge actions are present.
	foundSling := false
	foundNudge := false
	foundAssign := false
	for _, cmd := range gtCmds {
		if cmd.Action == components.ActionSlingFormula {
			foundSling = true
		}
		if cmd.Action == components.ActionNudgeAgent {
			foundNudge = true
		}
		if cmd.Action == components.ActionAssign {
			foundAssign = true
		}
	}
	if !foundSling {
		t.Error("expected ActionSlingFormula in gastown palette commands")
	}
	if !foundNudge {
		t.Error("expected ActionNudgeAgent in gastown palette commands")
	}
	if !foundAssign {
		t.Error("expected ActionAssign in gastown palette commands")
	}
}

// ---------------------------------------------------------------------------
// TestExecutePaletteActions
// ---------------------------------------------------------------------------

func TestExecutePaletteActions(t *testing.T) {
	tests := []struct {
		name   string
		action components.PaletteAction
		check  func(t *testing.T, m Model, cmd tea.Cmd)
	}{
		{
			name:   "ActionHelp sets showHelp",
			action: components.ActionHelp,
			check: func(t *testing.T, m Model, cmd tea.Cmd) {
				if !m.showHelp {
					t.Fatal("expected showHelp to be true after ActionHelp")
				}
			},
		},
		{
			name:   "ActionFilter sets filtering",
			action: components.ActionFilter,
			check: func(t *testing.T, m Model, cmd tea.Cmd) {
				if !m.filtering {
					t.Fatal("expected filtering to be true after ActionFilter")
				}
			},
		},
		{
			name:   "ActionToggleFocus flips focusMode",
			action: components.ActionToggleFocus,
			check: func(t *testing.T, m Model, cmd tea.Cmd) {
				if !m.focusMode {
					t.Fatal("expected focusMode to be true after ActionToggleFocus (was false)")
				}
			},
		},
		{
			name:   "ActionQuit produces QuitMsg",
			action: components.ActionQuit,
			check: func(t *testing.T, m Model, cmd tea.Cmd) {
				if cmd == nil {
					t.Fatal("expected non-nil cmd from ActionQuit")
				}
				msg := cmd()
				if _, ok := msg.(tea.QuitMsg); !ok {
					t.Fatalf("expected tea.QuitMsg, got %T", msg)
				}
			},
		},
		{
			name:   "ActionNewIssue sets creating",
			action: components.ActionNewIssue,
			check: func(t *testing.T, m Model, cmd tea.Cmd) {
				if !m.creating {
					t.Fatal("expected creating to be true after ActionNewIssue")
				}
			},
		},
		{
			name:   "ActionAddNote sets quick action mode",
			action: components.ActionAddNote,
			check: func(t *testing.T, m Model, cmd tea.Cmd) {
				if m.qaMode != "note" {
					t.Fatalf("expected qaMode %q after ActionAddNote, got %q", "note", m.qaMode)
				}
			},
		},
		{
			name:   "ActionAssign sets creating",
			action: components.ActionAssign,
			check: func(t *testing.T, m Model, cmd tea.Cmd) {
				if !m.creating {
					t.Fatal("expected creating to be true after ActionAssign")
				}
			},
		},
		{
			name:   "ActionToggleClosed flips ShowClosed",
			action: components.ActionToggleClosed,
			check: func(t *testing.T, m Model, cmd tea.Cmd) {
				if !m.parade.ShowClosed {
					t.Fatal("expected parade.ShowClosed to be true after ActionToggleClosed (was false)")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
			m := New(issues, data.Source{}, data.DefaultBlockingTypes)
			model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
			got := model.(Model)
			if tt.action == components.ActionAssign {
				got.gtEnv.Available = true
			}

			result, cmd := got.executePaletteAction(tt.action)
			got = result.(Model)

			tt.check(t, got, cmd)
		})
	}
}

// ---------------------------------------------------------------------------
// TestConvoyCreateFromEpic
// ---------------------------------------------------------------------------

func TestConvoyCreateFromEpic(t *testing.T) {
	epic := testIssue("mg-100", data.StatusOpen)
	epic.IssueType = data.TypeEpic
	issues := []data.Issue{epic, testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)
	got.gtEnv.Available = true

	// Simulate pressing C on the epic
	got.parade.SelectedIssue = &issues[0]
	result, _ := got.handleKey(tea.KeyPressMsg{Code: 'C', Text: "C"})
	got = result.(Model)

	if !got.convoyCreating {
		t.Fatal("expected convoyCreating to be true")
	}
	if got.convoyEpicID != "mg-100" {
		t.Fatalf("expected convoyEpicID = %q, got %q", "mg-100", got.convoyEpicID)
	}
	if len(got.convoyIssueIDs) != 0 {
		t.Fatalf("expected empty convoyIssueIDs for epic, got %v", got.convoyIssueIDs)
	}
	if !strings.Contains(got.convoyInput.Placeholder, "epic") {
		t.Fatalf("expected placeholder to mention epic, got %q", got.convoyInput.Placeholder)
	}
}

func TestConvoyCreateFromNonEpic(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)
	got.gtEnv.Available = true

	// Simulate pressing C on a regular issue
	got.parade.SelectedIssue = &issues[0]
	result, _ := got.handleKey(tea.KeyPressMsg{Code: 'C', Text: "C"})
	got = result.(Model)

	if !got.convoyCreating {
		t.Fatal("expected convoyCreating to be true")
	}
	if got.convoyEpicID != "" {
		t.Fatalf("expected empty convoyEpicID for non-epic, got %q", got.convoyEpicID)
	}
	if len(got.convoyIssueIDs) != 1 || got.convoyIssueIDs[0] != "open-1" {
		t.Fatalf("expected convoyIssueIDs = [open-1], got %v", got.convoyIssueIDs)
	}
}

// ---------------------------------------------------------------------------
// TestBeadsContextMsgVersionWarning
// ---------------------------------------------------------------------------

// The accidental bd v1.2.0/v1.2.1 releases migrate the Beads schema out from
// under every other bd version, so mg must surface them. The version arrives on
// the existing `bd context --json` fetch, which is why this is wired to
// beadsContextMsg rather than a second subprocess.
func TestBeadsContextMsgVersionWarning(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, cmd := got.Update(beadsContextMsg{ctx: &data.BeadsContext{BdVersion: "1.2.1"}})
	got = model.(Model)

	if got.toast.Message == "" {
		t.Fatal("expected a toast warning for bd v1.2.1, got none")
	}
	if !strings.Contains(got.toast.Message, "1.2.1") {
		t.Errorf("toast should name the installed version, got %q", got.toast.Message)
	}
	if !strings.Contains(got.toast.Message, "v1.2.2+") {
		t.Errorf("toast should name the fixed version, got %q", got.toast.Message)
	}
	if got.toast.Level != components.ToastWarn {
		t.Errorf("expected ToastWarn, got %v", got.toast.Level)
	}
	if cmd == nil {
		t.Error("expected a dismiss command alongside the toast")
	}
	if got.beadsContext == nil || got.beadsContext.BdVersion != "1.2.1" {
		t.Error("beadsContext should still be stored when a warning fires")
	}
}

func TestBeadsContextMsgVersionWarningSafeVersion(t *testing.T) {
	issues := []data.Issue{testIssue("open-1", data.StatusOpen)}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	// v1.2.2 is the recovery release and must stay silent, as must a nil ctx.
	for _, ctx := range []*data.BeadsContext{{BdVersion: "1.2.2"}, {BdVersion: "1.1.0"}, nil} {
		model, _ = got.Update(beadsContextMsg{ctx: ctx})
		after := model.(Model)
		if after.toast.Message != "" {
			t.Errorf("expected no toast for %+v, got %q", ctx, after.toast.Message)
		}
	}
}

// The toast renders into the single divider row (see Model.View), so a warning
// long enough to wrap would push the layout down a line. 80 columns is the
// width to hold: the message fit on one line there when it was written.
func TestBdVersionWarningFitsToastRow(t *testing.T) {
	toast := components.Toast{Message: data.BdVersionWarning("1.2.1"), Level: components.ToastWarn}
	if got := strings.Count(toast.View(80), "\n") + 1; got != 1 {
		t.Errorf("bd version warning renders %d lines at width 80, want 1: %q", got, toast.Message)
	}
}

// TestTownStatusErrorStopsLoadingForever pins the root cause of the panel that
// span indefinitely: gasTownLoading() only checked that townStatus was nil, so
// a backend that had already failed kept animating its loading line and the
// error was never shown. A failed poll must end the loading state.
func TestTownStatusErrorStopsLoadingForever(t *testing.T) {
	m := initModel(t)
	m.showGasTown = true
	m.gtEnv.Available = true // make orchestratorAvailable() true

	if !m.gasTownLoading() {
		t.Fatal("expected the panel to be loading before any poll result")
	}

	model, _ := m.Update(townStatusMsg{err: errors.New("connection refused")})
	got := model.(Model)

	if got.townStatusErr == nil {
		t.Error("townStatusMsg.err was discarded; the panel can never report it")
	}
	if got.gasTownLoading() {
		t.Error("still loading after a failed poll — this is the spin-forever bug")
	}
	if got.gtPollInFlight {
		t.Error("poll should no longer be in flight")
	}
}

// TestTownStatusErrorClearedByNextPoll ensures a retry returns to the spinner
// rather than showing a stale error while it runs.
func TestTownStatusErrorClearedByNextPoll(t *testing.T) {
	m := initModel(t)
	m.showGasTown = true
	m.gtEnv.Available = true

	model, _ := m.Update(townStatusMsg{err: errors.New("connection refused")})
	got := model.(Model)
	if got.townStatusErr == nil {
		t.Fatal("expected an error to be recorded")
	}

	got.gatedPollAgentState()
	if got.townStatusErr != nil {
		t.Error("a fresh poll should clear the previous failure")
	}
	if !got.gasTownLoading() {
		t.Error("expected the loading state to resume while retrying")
	}
}

// TestTownStatusSuccessClearsError covers recovery: good data must replace the
// error, not sit behind it.
func TestTownStatusSuccessClearsError(t *testing.T) {
	m := initModel(t)
	m.showGasTown = true
	m.gtEnv.Available = true

	model, _ := m.Update(townStatusMsg{err: errors.New("connection refused")})
	got := model.(Model)

	model2, _ := got.Update(townStatusMsg{status: &gastown.TownStatus{
		Agents: []gastown.AgentRuntime{{Name: "obsidian", Role: "polecat", State: "working", Rig: "r"}},
	}})
	got2 := model2.(Model)

	if got2.townStatusErr != nil {
		t.Error("a successful poll must clear the recorded error")
	}
	if got2.townStatus == nil {
		t.Error("expected the status to be stored")
	}
}

func TestStartupSkippedLinesToast(t *testing.T) {
	// The initial load's skipped-line warning went to stderr, which the
	// TUI covers at once (mg-bmb).
	m := New([]data.Issue{testIssue("a", data.StatusOpen)}, data.Source{}, data.DefaultBlockingTypes).WithSkippedLines(2)
	model, _ := m.Update(skippedLinesMsg{n: 2})
	if msg := model.(Model).toast.Message; msg != "Skipped 2 malformed issue(s)" {
		t.Fatalf("toast = %q", msg)
	}
}

func TestEmptyParadeSaysWhatToDo(t *testing.T) {
	// An empty workspace said only "No issues found" (mg-9f5); the next step
	// depends on why it is empty.
	m := New(nil, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m = model.(Model)
	if !strings.Contains(m.parade.View(), "Press N to create the first issue") {
		t.Fatal("an empty workspace should say how to create an issue")
	}

	m = New([]data.Issue{testIssue("a", data.StatusOpen)}, data.Source{}, data.DefaultBlockingTypes)
	model, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m = model.(Model)
	m.filterInput.SetValue("zzzz-nothing")
	m.rebuildParade()
	if !strings.Contains(m.parade.View(), "esc clears it") {
		t.Fatal("an empty filter result should say how to clear the filter")
	}
}
