package app

import (
	"github.com/matt-wright86/mardi-gras/internal/views"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

// ---------------------------------------------------------------------------
// Key state-transition tests
// ---------------------------------------------------------------------------

// setupModel creates a standard model with open and closed issues, sized to
// 100x20, ready for key dispatch tests.
func setupModel(t *testing.T) Model {
	t.Helper()
	issues := []data.Issue{
		testIssue("open-1", data.StatusOpen),
		testIssue("open-2", data.StatusOpen),
		testIssue("open-3", data.StatusOpen),
		testIssue("closed-1", data.StatusClosed),
	}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second) // bypass startup guard
	// Pin the Gas Town driver so key handling does not depend on what is
	// installed on the host: New() selects by environment, and a Gas City
	// driver makes orchestrator keys live even with gtEnv.Available false.
	m.driver = gastown.NewGTDriver()
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	return model.(Model)
}

// ---------------------------------------------------------------------------
// 1. q quits
// ---------------------------------------------------------------------------

func TestKeyQQuits(t *testing.T) {
	got := setupModel(t)

	_, cmd := got.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd == nil {
		t.Fatal("expected quit command from pressing q")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", msg)
	}
}

// ---------------------------------------------------------------------------
// 2. ? opens help
// ---------------------------------------------------------------------------

func TestKeyQuestionOpensHelp(t *testing.T) {
	got := setupModel(t)

	model, _ := got.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	got = model.(Model)

	if !got.showHelp {
		t.Fatal("expected showHelp to be true after pressing ?")
	}
}

// ---------------------------------------------------------------------------
// 3. / enters filter mode
// ---------------------------------------------------------------------------

func TestKeySlashEntersFilter(t *testing.T) {
	got := setupModel(t)

	model, _ := got.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	got = model.(Model)

	if !got.filtering {
		t.Fatal("expected filtering to be true after pressing /")
	}
}

// ---------------------------------------------------------------------------
// 4. tab toggles panes
// ---------------------------------------------------------------------------

func TestKeyTabTogglesPanes(t *testing.T) {
	got := setupModel(t)

	if got.activPane != PaneParade {
		t.Fatalf("expected initial activPane to be PaneParade, got %d", got.activPane)
	}

	// Tab: Parade -> Detail
	model, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	got = model.(Model)
	if got.activPane != PaneDetail {
		t.Fatalf("expected activPane PaneDetail after first tab, got %d", got.activPane)
	}

	// Tab: Detail -> Parade
	model, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	got = model.(Model)
	if got.activPane != PaneParade {
		t.Fatalf("expected activPane PaneParade after second tab, got %d", got.activPane)
	}
}

// ---------------------------------------------------------------------------
// 5. esc exits focus mode
// ---------------------------------------------------------------------------

func TestKeyEscExitsFocusMode(t *testing.T) {
	got := setupModel(t)
	got.focusMode = true

	model, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got = model.(Model)

	if got.focusMode {
		t.Fatal("expected focusMode to be false after pressing esc")
	}
}

// ---------------------------------------------------------------------------
// 6. esc moves from detail to parade
// ---------------------------------------------------------------------------

func TestKeyEscDetailToParade(t *testing.T) {
	got := setupModel(t)
	got.activPane = PaneDetail

	model, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got = model.(Model)

	if got.activPane != PaneParade {
		t.Fatalf("expected activPane PaneParade after esc from detail, got %d", got.activPane)
	}
}

// ---------------------------------------------------------------------------
// 7. f toggles focus mode
// ---------------------------------------------------------------------------

func TestKeyFTogglesFocus(t *testing.T) {
	got := setupModel(t)

	if got.focusMode {
		t.Fatal("expected focusMode to be false initially")
	}

	// Toggle ON
	model, cmd := got.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	got = model.(Model)
	if !got.focusMode {
		t.Fatal("expected focusMode to be true after pressing f")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd (toast) after pressing f")
	}

	// Toggle OFF
	model, cmd = got.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	got = model.(Model)
	if got.focusMode {
		t.Fatal("expected focusMode to be false after pressing f again")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd (toast) after pressing f again")
	}
}

// ---------------------------------------------------------------------------
// 8. c toggles closed section
// ---------------------------------------------------------------------------

func TestKeyCTogglesClosed(t *testing.T) {
	got := setupModel(t)

	if got.parade.ShowClosed {
		t.Fatal("expected ShowClosed to be false initially")
	}

	model, _ := got.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	got = model.(Model)
	if !got.parade.ShowClosed {
		t.Fatal("expected ShowClosed to be true after pressing c")
	}

	model, _ = got.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	got = model.(Model)
	if got.parade.ShowClosed {
		t.Fatal("expected ShowClosed to be false after pressing c again")
	}
}

// ---------------------------------------------------------------------------
// 9. N opens create form
// ---------------------------------------------------------------------------

func TestKeyNOpensCreateForm(t *testing.T) {
	got := setupModel(t)

	model, _ := got.Update(tea.KeyPressMsg{Code: 'N', Text: "N"})
	got = model.(Model)

	if !got.creating {
		t.Fatal("expected creating to be true after pressing N")
	}
}

// ---------------------------------------------------------------------------
// 10. enter switches to detail pane
// ---------------------------------------------------------------------------

func TestKeyEnterSwitchesToDetail(t *testing.T) {
	got := setupModel(t)

	if got.activPane != PaneParade {
		t.Fatal("expected activPane to be PaneParade initially")
	}

	model, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got = model.(Model)

	if got.activPane != PaneDetail {
		t.Fatalf("expected activPane PaneDetail after enter, got %d", got.activPane)
	}
}

// ---------------------------------------------------------------------------
// 11. g jumps to top (first selectable item)
// ---------------------------------------------------------------------------

func TestKeyGJumpsToTop(t *testing.T) {
	got := setupModel(t)

	// Move cursor down a few times first
	model, _ := got.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	got = model.(Model)
	model, _ = got.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	got = model.(Model)

	// Press g to jump to top
	model, _ = got.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	got = model.(Model)

	// The cursor should be on the first non-header item
	if got.parade.Cursor >= len(got.parade.Items) {
		t.Fatal("cursor out of range")
	}
	for i := 0; i < got.parade.Cursor; i++ {
		if !got.parade.Items[i].IsHeader {
			t.Fatalf("expected cursor at first non-header item, but item %d is not a header", i)
		}
	}
	if got.parade.Items[got.parade.Cursor].IsHeader {
		t.Fatal("expected cursor to be on a non-header item after pressing g")
	}
	if item := got.parade.Items[got.parade.Cursor]; item.Issue == nil || got.parade.SelectedIssue != item.Issue {
		t.Fatalf("expected the selection to follow the cursor, got %+v", got.parade.SelectedIssue)
	}
}

// ---------------------------------------------------------------------------
// 12. G jumps to bottom (last selectable item)
// ---------------------------------------------------------------------------

func TestKeyGGJumpsToBottom(t *testing.T) {
	got := setupModel(t)

	// First expand closed so we have more items
	model, _ := got.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	got = model.(Model)

	// Press G to jump to bottom
	model, _ = got.Update(tea.KeyPressMsg{Code: 'G', Text: "G"})
	got = model.(Model)

	// The cursor should be on the last issue: not a header, not a section
	// footer, and the selection should follow it.
	if got.parade.Cursor >= len(got.parade.Items) {
		t.Fatal("cursor out of range")
	}
	item := got.parade.Items[got.parade.Cursor]
	if item.IsHeader || item.IsFooter || item.Issue == nil {
		t.Fatalf("expected cursor on an issue after pressing G, got %+v", item)
	}
	if got.parade.SelectedIssue != item.Issue {
		t.Fatalf("expected the selection to follow the cursor, got %+v", got.parade.SelectedIssue)
	}
	for i := got.parade.Cursor + 1; i < len(got.parade.Items); i++ {
		if it := got.parade.Items[i]; !it.IsHeader && !it.IsFooter {
			t.Fatalf("expected no issues after cursor at %d, but item %d is one", got.parade.Cursor, i)
		}
	}
}

// ---------------------------------------------------------------------------
// 13. j/k navigation
// ---------------------------------------------------------------------------

func TestKeyJKNavigation(t *testing.T) {
	got := setupModel(t)

	startCursor := got.parade.Cursor

	// j moves down
	model, _ := got.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	got = model.(Model)
	afterJ := got.parade.Cursor
	if afterJ <= startCursor {
		t.Fatalf("expected cursor to move down with j: start=%d, after=%d", startCursor, afterJ)
	}

	// k moves back up
	model, _ = got.Update(tea.KeyPressMsg{Code: 'k', Text: "k"})
	got = model.(Model)
	afterK := got.parade.Cursor
	if afterK >= afterJ {
		t.Fatalf("expected cursor to move up with k: afterJ=%d, afterK=%d", afterJ, afterK)
	}
}

// ---------------------------------------------------------------------------
// 14. space toggles selection
// ---------------------------------------------------------------------------

func TestKeySpaceTogglesSelect(t *testing.T) {
	got := setupModel(t)

	model, _ := got.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	got = model.(Model)

	if len(got.parade.Selected) == 0 {
		t.Fatal("expected parade.Selected to be non-empty after pressing space")
	}
}

// ---------------------------------------------------------------------------
// 15. X clears selection
// ---------------------------------------------------------------------------

func TestKeyXClearsSelection(t *testing.T) {
	got := setupModel(t)

	// Select an item first
	model, _ := got.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	got = model.(Model)
	if len(got.parade.Selected) == 0 {
		t.Fatal("expected parade.Selected to be non-empty after space")
	}

	// X clears all selections
	model, _ = got.Update(tea.KeyPressMsg{Code: 'X', Text: "X"})
	got = model.(Model)
	if len(got.parade.Selected) != 0 {
		t.Fatalf("expected parade.Selected to be empty after X, got %d", len(got.parade.Selected))
	}
}

// ---------------------------------------------------------------------------
// 16. J (shift+j) select + move down
// ---------------------------------------------------------------------------

func TestKeyJShiftSelectMoves(t *testing.T) {
	got := setupModel(t)

	startCursor := got.parade.Cursor

	model, _ := got.Update(tea.KeyPressMsg{Code: 'J', Text: "J"})
	got = model.(Model)

	if len(got.parade.Selected) == 0 {
		t.Fatal("expected parade.Selected to be non-empty after J")
	}
	if got.parade.Cursor <= startCursor {
		t.Fatalf("expected cursor to move down after J: start=%d, got=%d", startCursor, got.parade.Cursor)
	}
}

// ---------------------------------------------------------------------------
// 17. executePaletteAction returns cmd for valid action
// ---------------------------------------------------------------------------

func TestQuickActionReturnsCmd(t *testing.T) {
	got := setupModel(t)

	// Verify we have a selected issue
	if got.parade.SelectedIssue == nil {
		t.Fatal("expected a selected issue in the parade")
	}

	_, cmd := got.executePaletteAction(components.ActionSetInProgress)
	if cmd == nil {
		t.Fatal("expected non-nil cmd from executePaletteAction(ActionSetInProgress) with selected issue")
	}
}

// ---------------------------------------------------------------------------
// 18. quickAction with no issues is a no-op
// ---------------------------------------------------------------------------

func TestQuickActionNilIssueNoop(t *testing.T) {
	m := New([]data.Issue{}, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	_, cmd := got.quickAction(data.StatusInProgress, "in_progress")
	if cmd != nil {
		t.Fatal("expected nil cmd from quickAction with no issues")
	}
}

func TestQuickActionInProgressSaysClaimed(t *testing.T) {
	// `1` runs bd update --claim, which also takes the assignee; the toast
	// must say so rather than report a bare status change (mg-83g).
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "bd"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	got := setupModel(t)

	_, cmd := got.quickAction(data.StatusInProgress, "in_progress")
	if cmd == nil {
		t.Fatal("expected a claim command")
	}
	msg, ok := cmd().(mutateResultMsg)
	if !ok || msg.err != nil || msg.action != "claimed · in_progress" {
		t.Fatalf("result = %+v, want action %q", msg, "claimed · in_progress")
	}
}

// ---------------------------------------------------------------------------
// 19. closeSelectedIssue returns cmd for open issue
// ---------------------------------------------------------------------------

func TestCloseSelectedIssueReturnsCmd(t *testing.T) {
	got := setupModel(t)

	if got.parade.SelectedIssue == nil {
		t.Fatal("expected a selected issue")
	}
	if got.parade.SelectedIssue.Status == data.StatusClosed {
		t.Fatal("expected selected issue to not already be closed")
	}

	_, cmd := got.closeSelectedIssue()
	if cmd == nil {
		t.Fatal("expected non-nil cmd from closeSelectedIssue with open issue selected")
	}
}

// ---------------------------------------------------------------------------
// 20. setPriority returns cmd when priority differs
// ---------------------------------------------------------------------------

func TestSetPriorityReturnsCmd(t *testing.T) {
	got := setupModel(t)

	if got.parade.SelectedIssue == nil {
		t.Fatal("expected a selected issue")
	}
	// testIssue sets PriorityMedium, so setting High should produce a cmd
	if got.parade.SelectedIssue.Priority != data.PriorityMedium {
		t.Fatalf("expected selected issue priority to be PriorityMedium, got %d", got.parade.SelectedIssue.Priority)
	}

	_, cmd := got.setPriority(data.PriorityHigh)
	if cmd == nil {
		t.Fatal("expected non-nil cmd from setPriority(PriorityHigh) with medium priority issue")
	}
}

// ---------------------------------------------------------------------------
// 21. 's' key with Gas Town spawns formula list fetch
// ---------------------------------------------------------------------------

func TestKeySGasTownFetchesFormulas(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = true

	model, cmd := got.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	got = model.(Model)

	if cmd == nil {
		t.Fatal("expected non-nil cmd from pressing s with Gas Town available")
	}
	// The formulaTarget should be set to the selected issue ID
	if got.formulaTarget == "" {
		t.Fatal("expected formulaTarget to be set after pressing s")
	}
}

// ---------------------------------------------------------------------------
// 22. 's' key without an orchestrator opens nothing, and says why (mg-j87)
// ---------------------------------------------------------------------------

func TestKeySNoGasTownExplains(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = false

	model, _ := got.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	got = model.(Model)
	if got.formulaTarget != "" {
		t.Fatal("s must not open the formula picker without an orchestrator")
	}
	if !strings.Contains(got.toast.Message, "needs an orchestrator") {
		t.Fatalf("toast = %q, want it to say s needs an orchestrator", got.toast.Message)
	}
}

func TestBeadsOnlyHidesOrchestratorUI(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = false
	model, _ := got.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	got = model.(Model)
	if !got.detail.HideFormulas || got.help.Orchestrated {
		t.Fatalf("HideFormulas %v Orchestrated %v, want formulas and orchestrator help hidden", got.detail.HideFormulas, got.help.Orchestrated)
	}
	for _, key := range []tea.KeyPressMsg{{Code: 'g', Mod: tea.ModCtrl}, {Code: 'p', Text: "p"}, {Code: 'C', Text: "C"}} {
		model, _ := got.Update(key)
		if m := model.(Model); m.showGasTown || m.showProblems || !strings.Contains(m.toast.Message, "needs an orchestrator") {
			t.Errorf("%s: want no panel and an explaining toast, got toast %q", key.String(), m.toast.Message)
		}
	}
}

// ---------------------------------------------------------------------------
// 23. 'n' key opens nudge input when agent active
// ---------------------------------------------------------------------------

func TestKeyNOpensNudgeInput(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = true
	issueID := got.parade.SelectedIssue.ID
	got.activeAgents[issueID] = "Toast"

	model, cmd := got.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	got = model.(Model)

	if !got.nudging {
		t.Fatal("expected nudging to be true after pressing n with active agent")
	}
	if got.nudgeTarget != "Toast" {
		t.Fatalf("expected nudgeTarget 'Toast', got %q", got.nudgeTarget)
	}
	if cmd == nil {
		t.Fatal("expected blink cmd from nudge input")
	}
}

// ---------------------------------------------------------------------------
// 24. 'n' key no-op when no active agent
// ---------------------------------------------------------------------------

func TestKeyNNoActiveAgentNoop(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = true

	model, cmd := got.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	got = model.(Model)

	if got.nudging {
		t.Fatal("expected nudging to be false when no active agent")
	}
	if cmd != nil {
		t.Fatal("expected nil cmd when no active agent for nudge")
	}
}

// ---------------------------------------------------------------------------
// 25. 'A' key with Gas Town dispatches unsling
// ---------------------------------------------------------------------------

func TestKeyAGasTownUnsling(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = true
	issueID := got.parade.SelectedIssue.ID
	got.activeAgents[issueID] = "Toast"

	_, cmd := got.Update(tea.KeyPressMsg{Code: 'A', Text: "A"})
	if cmd == nil {
		t.Fatal("expected non-nil cmd from pressing A with Gas Town and active agent")
	}
	// Execute the cmd and verify it returns unslingResultMsg
	msg := cmd()
	if _, ok := msg.(unslingResultMsg); !ok {
		t.Fatalf("expected unslingResultMsg, got %T", msg)
	}
}

// ---------------------------------------------------------------------------
// 26. 'A' key no-op when no active agent
// ---------------------------------------------------------------------------

func TestKeyANoActiveAgentNoop(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = true

	_, cmd := got.Update(tea.KeyPressMsg{Code: 'A', Text: "A"})
	if cmd != nil {
		t.Fatal("expected nil cmd when no active agent for A key")
	}
}

// ---------------------------------------------------------------------------
// 27. formulaListMsg opens formula palette
// ---------------------------------------------------------------------------

func TestFormulaListMsgOpensPalette(t *testing.T) {
	got := setupModel(t)
	got.formulaTarget = "open-1"

	model, cmd := got.Update(formulaListMsg{formulas: []string{"shiny", "basic"}, err: nil})
	got = model.(Model)

	if !got.formulaPicking {
		t.Fatal("expected formulaPicking to be true")
	}
	if !got.showPalette {
		t.Fatal("expected showPalette to be true")
	}
	if cmd == nil {
		t.Fatal("expected palette init cmd")
	}
}

// ---------------------------------------------------------------------------
// 28. formulaListMsg with empty formulas falls back to plain sling
// ---------------------------------------------------------------------------

func TestFormulaListMsgEmptyFallback(t *testing.T) {
	got := setupModel(t)
	got.formulaTarget = "open-1"

	model, cmd := got.Update(formulaListMsg{formulas: nil, err: nil})
	got = model.(Model)

	if got.formulaPicking {
		t.Fatal("expected formulaPicking to be false on fallback")
	}
	if cmd == nil {
		t.Fatal("expected non-nil cmd (toast + sling) on fallback")
	}
}

// ---------------------------------------------------------------------------
// 29. multi-sling 'a' key with Gas Town and selection
// ---------------------------------------------------------------------------

func TestKeyAMultiSlingWithSelection(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = true

	// Select current item
	model, _ := got.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	got = model.(Model)
	if got.parade.SelectionCount() == 0 {
		t.Fatal("expected items to be selected")
	}

	model, cmd := got.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	got = model.(Model)

	if cmd == nil {
		t.Fatal("expected non-nil cmd from multi-sling")
	}
	// Selection should be cleared
	if got.parade.SelectionCount() != 0 {
		t.Fatal("expected selection to be cleared after multi-sling")
	}
}

// TestKeyASlingsWithoutLocalRuntime pins the fix for an asymmetry in the `a`
// handler: the !agentAvail guard sat ahead of the Gas Town sling branch, so on
// a box with gt but no claude/cursor-agent/codex installed, `a` on a SINGLE
// issue did nothing while `a` on a multi-selection dispatched fine. Only direct
// launch needs a local runtime — the orchestrator starts the agent itself.
func TestKeyASlingsWithoutLocalRuntime(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = true
	got.agentAvail = false // no claude/cursor-agent/codex on PATH
	got.inTmux = false

	_, cmd := got.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if cmd == nil {
		t.Fatal("pressing a on a single issue produced no command; sling does not need a local runtime")
	}
}

// TestKeyADirectLaunchStillNeedsRuntime keeps the guard where it belongs: with
// no orchestrator, `a` execs the agent binary itself, so a missing runtime must
// still be a no-op rather than a failed exec.
func TestKeyADirectLaunchStillNeedsRuntime(t *testing.T) {
	got := setupModel(t)
	got.gtEnv.Available = false
	got.driver = gastown.NewGTDriver() // Backend() == "gastown", so no orchestrator
	got.agentAvail = false
	got.inTmux = false

	_, cmd := got.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if cmd != nil {
		t.Error("expected no command: direct launch needs an agent runtime on PATH")
	}
}

// TestKeyASingleAndMultiAgreeWithoutRuntime is the regression in its plainest
// form — the two selection modes must not disagree about whether `a` works.
func TestKeyASingleAndMultiAgreeWithoutRuntime(t *testing.T) {
	single := setupModel(t)
	single.gtEnv.Available = true
	single.agentAvail = false
	single.inTmux = false
	_, singleCmd := single.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})

	multi := setupModel(t)
	multi.gtEnv.Available = true
	multi.agentAvail = false
	multi.inTmux = false
	multi.parade.ToggleSelect() // select the issue under the cursor
	_, multiCmd := multi.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})

	if (singleCmd == nil) != (multiCmd == nil) {
		t.Errorf("single and multi-select disagree: singleCmd nil=%v, multiCmd nil=%v",
			singleCmd == nil, multiCmd == nil)
	}
}

func TestMutateResultWarnIsNotFailure(t *testing.T) {
	// A close whose claim-next output could not be read toasted "Failed:
	// closed …" (mg-299). It is a success with a caveat.
	got := setupModel(t)
	model, _ := got.Update(mutateResultMsg{issueID: "open-1", action: "closed", warn: "couldn't read which issue was claimed next"})
	msg := model.(Model).toast.Message
	if strings.HasPrefix(msg, "Failed") || !strings.Contains(msg, "open-1 → closed (couldn't read") {
		t.Fatalf("toast = %q", msg)
	}
}

func TestProblemJumpSelectsIssue(t *testing.T) {
	got := setupModel(t)
	got.showProblems = true
	model, _ := got.Update(views.ProblemJumpMsg{IssueID: "open-2"})
	got = model.(Model)
	if got.showProblems || got.parade.SelectedIssue == nil || got.parade.SelectedIssue.ID != "open-2" {
		t.Fatalf("problems %v selected %v; want Problems closed and open-2 selected", got.showProblems, got.parade.SelectedIssue)
	}
}

func TestEditWritesOnlyChangedFields(t *testing.T) {
	// One bd update carrying only the changed fields (mg-nd2), as a single
	// write so the edit lands whole or not at all (mg-bfy.11).
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "bd.log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n"
	if err := os.WriteFile(filepath.Join(bin, "bd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	msg := editIssueCmd(components.EditFormResult{IssueID: "mg-1", Type: "bug", Description: "two\nlines", Changed: []string{"type", "description"}})()
	if res := msg.(mutateResultMsg); res.err != nil || res.action != "updated type, description" {
		t.Fatalf("result = %+v", res)
	}
	got, _ := os.ReadFile(log)
	if want := "update mg-1 --type=bug --description=two\nlines --json\n"; string(got) != want {
		t.Fatalf("bd calls:\n%s\nwant:\n%s", got, want)
	}
}

func TestPromptsSuggestFromTheBacklog(t *testing.T) {
	// The assign, label and link prompts were bare inputs: a label or an ID
	// had to be typed from memory (mg-6c8).
	issues := []data.Issue{testIssue("mg-1", data.StatusOpen), testIssue("mg-2", data.StatusOpen)}
	issues[0].Labels = []string{"frontend"}
	issues[0].Assignee = "alice"
	issues[1].Labels = []string{"backend", "frontend"}
	issues[1].Title = "Fix the login loop"
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	m = model.(Model)

	if got := m.promptSuggestions("label", "mg-1"); strings.Join(got, ",") != "backend" {
		t.Fatalf("label suggestions = %v, want the labels mg-1 lacks", got)
	}
	if got := m.promptSuggestions("assign", "mg-2"); strings.Join(got, ",") != "alice" {
		t.Fatalf("assign suggestions = %v", got)
	}
	if got := m.promptSuggestions("link", "mg-1"); strings.Join(got, ",") != "mg-2" {
		t.Fatalf("link suggestions = %v, want other issues", got)
	}

	// The assign prompt remembers who held each issue when it opened, for bd's
	// --if-assignee guard.
	m.startQuickAction("assign", "mg-1", "assign> ", "Assignee name...")
	if m.qaFrom != "alice" {
		t.Fatalf("qaFrom = %q, want mg-1's assignee", m.qaFrom)
	}
	m.startQuickAction("assign", "mg-2", "assign> ", "Assignee name...")
	if m.qaFrom != "" {
		t.Fatalf("qaFrom = %q, want empty for unassigned mg-2", m.qaFrom)
	}

	m.startQuickAction("label", "mg-1", "label> ", "Label name...")
	for _, k := range []tea.KeyPressMsg{{Code: 'b', Text: "b"}, {Code: tea.KeyTab}} {
		model, _ := m.Update(k)
		m = model.(Model)
	}
	if m.qaInput.Value() != "backend" {
		t.Fatalf("tab should complete the label, got %q", m.qaInput.Value())
	}

	m.startQuickAction("link", "mg-1", "link> ", "Issue ID...")
	model, _ = m.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	m = model.(Model)
	if bar := m.promptBar(); !strings.Contains(bar, "→ Fix the login loop") || !strings.Contains(bar, "tab complete") {
		t.Fatalf("link bar = %q, want the target's title and the hints", bar)
	}
}
