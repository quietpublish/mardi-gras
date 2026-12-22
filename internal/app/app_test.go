package app

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

func testIssue(id string, status data.Status) data.Issue {
	now := time.Now()
	return data.Issue{
		ID:        id,
		Title:     id,
		Status:    status,
		Priority:  data.PriorityMedium,
		IssueType: data.TypeTask,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestFileChangedMsgPreservesSelectionAndClosedState(t *testing.T) {
	issues := []data.Issue{
		testIssue("open-1", data.StatusOpen),
		testIssue("open-2", data.StatusOpen),
		testIssue("closed-1", data.StatusClosed),
	}

	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second) // bypass startup guard
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	// Move selection to second open issue.
	model, _ = got.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	got = model.(Model)
	if got.parade.SelectedIssue == nil || got.parade.SelectedIssue.ID != "open-2" {
		t.Fatalf("expected selected issue open-2 before refresh, got %+v", got.parade.SelectedIssue)
	}

	// Expand closed section.
	model, _ = got.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	got = model.(Model)
	if !got.parade.ShowClosed {
		t.Fatal("expected closed section expanded before refresh")
	}

	// Simulate file refresh with same issues.
	model, _ = got.Update(data.FileChangedMsg{Issues: issues})
	got = model.(Model)

	if !got.parade.ShowClosed {
		t.Fatal("expected closed section to remain expanded after refresh")
	}
	if got.parade.SelectedIssue == nil || got.parade.SelectedIssue.ID != "open-2" {
		t.Fatalf("expected selected issue open-2 after refresh, got %+v", got.parade.SelectedIssue)
	}
}

func TestFileChangedMsgAppliesPendingSelectionOverride(t *testing.T) {
	issues := []data.Issue{
		testIssue("open-1", data.StatusOpen),
		testIssue("open-2", data.StatusOpen),
	}

	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	if got.parade.SelectedIssue == nil || got.parade.SelectedIssue.ID != "open-1" {
		t.Fatalf("expected initial selection open-1, got %+v", got.parade.SelectedIssue)
	}

	got.pendingSelectID = "open-3"
	refreshed := []data.Issue{
		testIssue("open-2", data.StatusOpen),
		testIssue("open-3", data.StatusOpen),
	}
	model, _ = got.Update(data.FileChangedMsg{Issues: refreshed})
	got = model.(Model)

	if got.parade.SelectedIssue == nil || got.parade.SelectedIssue.ID != "open-3" {
		t.Fatalf("expected pending selection open-3 after refresh, got %+v", got.parade.SelectedIssue)
	}
	if got.pendingSelectID != "" {
		t.Fatalf("expected pendingSelectID to be cleared, got %q", got.pendingSelectID)
	}
}

func TestInitialLayoutExcludesHiddenTypesButKeepsDetailIssueMap(t *testing.T) {
	issues := []data.Issue{
		testIssue("open-1", data.StatusOpen),
		testIssue("epic-1", data.StatusOpen),
	}
	issues[1].IssueType = data.TypeEpic

	m := New(issues, data.Source{}, data.DefaultBlockingTypes, Filters{ExcludeTypes: map[string]bool{"epic": true}})
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	for _, item := range got.parade.Items {
		if item.Issue != nil && item.Issue.ID == "epic-1" {
			t.Fatal("expected excluded epic to be hidden from parade")
		}
	}
	if _, ok := got.detail.IssueMap["epic-1"]; !ok {
		t.Fatal("expected excluded epic to remain in detail issue map")
	}
}

func TestFileChangedMsgQueuesDetailRefetchesForPendingSelection(t *testing.T) {
	issues := []data.Issue{
		testIssue("open-1", data.StatusOpen),
		testIssue("open-2", data.StatusOpen),
	}

	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	got.pendingSelectID = "open-2"
	got.inTmux = false // no agent pane capture, whatever terminal the tests run in
	got.gtEnv.Available = true
	// Pin Gas Town: with gc on PATH New() picks Gas City, which has no
	// molecules and so (rightly) skips that refetch.
	got.driver = gastown.NewGTDriver()
	got.gtPollInFlight = true     // suppress gt status polling
	got.patrolScanInFlight = true // suppress patrol scan polling
	// Suppress the formula-list fetch too: whether the first resize started
	// one depends on whether the host has an orchestrator (gc on PATH).
	got.jevFormula.fetching = true
	got.activeAgents["open-2"] = "Toast"
	got.detail.CommentsIssueID = "open-1"
	got.detail.Comments = []gastown.Comment{{Author: "alpha", Body: "cached"}}
	got.detail.MoleculeIssueID = "open-1"
	got.detail.MoleculeDAG = &gastown.DAGInfo{}
	got.detail.MoleculeProgress = &gastown.MoleculeProgress{}
	got.detail.RichIssueID = "open-1"

	model, cmd := got.Update(data.FileChangedMsg{Issues: issues})
	got = model.(Model)

	if got.parade.SelectedIssue == nil || got.parade.SelectedIssue.ID != "open-2" {
		t.Fatalf("expected selection open-2 after refresh, got %+v", got.parade.SelectedIssue)
	}
	if got.detail.CommentsIssueID != "" {
		t.Fatalf("expected CommentsIssueID to be cleared on selection change, got %q", got.detail.CommentsIssueID)
	}
	if got.detail.MoleculeIssueID != "" {
		t.Fatalf("expected MoleculeIssueID to be cleared on selection change, got %q", got.detail.MoleculeIssueID)
	}
	if got.detail.RichIssueID != "" {
		t.Fatalf("expected RichIssueID to be cleared on selection change, got %q", got.detail.RichIssueID)
	}
	if cmd == nil {
		t.Fatal("expected reload command batch")
	}

	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("expected tea.BatchMsg, got %T", msg)
	}

	nonNil := 0
	for _, subcmd := range batch {
		if subcmd != nil {
			nonNil++
		}
	}
	if nonNil != 3 {
		t.Fatalf("expected 3 detail refetch commands, got %d", nonNil)
	}
}

func TestFilteringModeAcceptsTypedInput(t *testing.T) {
	issues := []data.Issue{
		testIssue("alpha-1", data.StatusOpen),
		testIssue("beta-1", data.StatusOpen),
	}

	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second) // bypass startup guard
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, _ = got.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	got = model.(Model)
	if !got.filtering {
		t.Fatal("expected filtering mode to be active after pressing /")
	}

	model, _ = got.Update(tea.KeyPressMsg{Code: 'b', Text: "b"})
	got = model.(Model)
	if got.filterInput.Value() != "b" {
		t.Fatalf("expected filter input value %q, got %q", "b", got.filterInput.Value())
	}
}

// startFiltering builds a ready model and opens the filter input.
func startFiltering(t *testing.T) Model {
	t.Helper()
	issues := []data.Issue{
		testIssue("alpha-1", data.StatusOpen),
	}

	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second) // bypass startup guard
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	model, _ = got.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	got = model.(Model)
	if !got.filtering {
		t.Fatal("expected filtering mode to be active after pressing /")
	}
	return got
}

// Issue #91: q must be a literal while the filter input has focus, not a quit.
func TestFilteringModeQIsLiteral(t *testing.T) {
	got := startFiltering(t)

	model, cmd := got.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	got = model.(Model)

	if cmd != nil {
		if _, ok := cmd().(tea.QuitMsg); ok {
			t.Fatal("q must not quit while the filter input has focus")
		}
	}
	if !got.filtering {
		t.Fatal("expected filtering mode to stay active after typing q")
	}
	if got.filterInput.Value() != "q" {
		t.Fatalf("expected filter input value %q, got %q", "q", got.filterInput.Value())
	}
}

// Issue #91: the reporter's exact case — a query ending in q must survive intact.
func TestFilteringModeTypedQueryWithQ(t *testing.T) {
	got := startFiltering(t)

	const want = "label:asdq"
	for _, r := range want {
		model, _ := got.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		got = model.(Model)
		if !got.filtering {
			t.Fatalf("filtering mode exited while typing %q", r)
		}
	}

	if got.filterInput.Value() != want {
		t.Fatalf("expected filter input value %q, got %q", want, got.filterInput.Value())
	}
}

// ctrl+c stays the escape hatch while filtering, since q no longer quits.
func TestFilteringModeCtrlCQuits(t *testing.T) {
	got := startFiltering(t)

	_, cmd := got.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("expected quit command when pressing ctrl+c in filtering mode")
	}
	if msg := cmd(); !isQuitMsg(msg) {
		t.Fatalf("expected tea.QuitMsg from ctrl+c, got %T", msg)
	}
}

// isQuitMsg reports whether a message is a quit, unwrapping tea.Batch results.
func isQuitMsg(msg tea.Msg) bool {
	if _, ok := msg.(tea.QuitMsg); ok {
		return true
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c != nil && isQuitMsg(c()) {
				return true
			}
		}
	}
	return false
}

func TestFileChangedMsgDeletedSelectedIssue(t *testing.T) {
	issues := []data.Issue{
		testIssue("alpha-1", data.StatusOpen),
		testIssue("alpha-2", data.StatusOpen),
		testIssue("alpha-3", data.StatusOpen),
	}

	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second) // bypass startup guard
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	got := model.(Model)

	// Move to alpha-2.
	model, _ = got.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	got = model.(Model)
	if got.parade.SelectedIssue == nil || got.parade.SelectedIssue.ID != "alpha-2" {
		t.Fatalf("expected selected issue alpha-2 before refresh, got %+v", got.parade.SelectedIssue)
	}

	// Simulate a file refresh that removes alpha-2.
	reduced := []data.Issue{
		testIssue("alpha-1", data.StatusOpen),
		testIssue("alpha-3", data.StatusOpen),
	}
	model, _ = got.Update(data.FileChangedMsg{Issues: reduced})
	got = model.(Model)

	// Selection must have moved to a valid, non-nil issue that is not alpha-2.
	if got.parade.SelectedIssue == nil {
		t.Fatal("expected non-nil selection after deleted-issue refresh")
	}
	if got.parade.SelectedIssue.ID == "alpha-2" {
		t.Fatal("expected selection to move away from deleted alpha-2")
	}

	// The transient flag must be cleared after the handler fires the toast.
	if got.selectionLost {
		t.Fatal("expected selectionLost to be cleared after FileChangedMsg handling")
	}
	if got.lostIssueID != "" {
		t.Fatalf("expected lostIssueID to be cleared, got %q", got.lostIssueID)
	}
}

// Issue #91: ? is a literal in the filter input too — help is reachable from
// the parade or the command palette instead.
func TestFilteringModeQuestionMarkIsLiteral(t *testing.T) {
	got := startFiltering(t)

	model, _ := got.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	got = model.(Model)

	if got.showHelp {
		t.Fatal("? must not open help while the filter input has focus")
	}
	if !got.filtering {
		t.Fatal("expected filtering mode to stay active after typing ?")
	}
	if got.filterInput.Value() != "?" {
		t.Fatalf("expected filter input value %q, got %q", "?", got.filterInput.Value())
	}
}

// esc leaves the filter and clears the query; help still opens from the parade.
func TestHelpOpensAfterLeavingFilteringMode(t *testing.T) {
	got := startFiltering(t)

	model, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got = model.(Model)
	if got.filtering {
		t.Fatal("expected esc to exit filtering mode")
	}

	model, _ = got.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	got = model.(Model)
	if !got.showHelp {
		t.Fatal("expected help overlay to open from the parade")
	}

	model, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got = model.(Model)
	if got.showHelp {
		t.Fatal("expected help overlay to close on esc")
	}
}

// filterModel is a ready model over two issues with the filter open.
func filterModel(t *testing.T) Model {
	t.Helper()
	issues := []data.Issue{testIssue("alpha-1", data.StatusOpen), testIssue("beta-1", data.StatusOpen)}
	issues[0].Title = "Deploy authentication service"
	issues[1].Title = "Fix CI pipeline timeout"
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second) // bypass startup guard
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	model, _ = model.(Model).Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	return model.(Model)
}

func TestFilteringModePasteReachesInput(t *testing.T) {
	// A paste is its own message, not a key press, and used to be dropped
	// in the filter bar while it worked in forms and prompts (mg-svx).
	got := filterModel(t)
	model, _ := got.Update(tea.PasteMsg{Content: "auth"})
	got = model.(Model)
	if got.filterInput.Value() != "auth" || got.filterMatched != 1 {
		t.Fatalf("value %q matched %d, want the pasted query applied", got.filterInput.Value(), got.filterMatched)
	}
}

func TestFilterCounterAndEscClearAfterApply(t *testing.T) {
	// The counter said "visible/matched" (10/11) when 11 of 21 matched, and
	// once applied with enter, esc no longer cleared the filter (mg-9ik).
	got := filterModel(t)
	for _, r := range "auth" {
		model, _ := got.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		got = model.(Model)
	}
	model, _ := got.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	got = model.(Model)
	if got.filtering || got.filterInput.Value() != "auth" {
		t.Fatalf("enter should apply the filter: filtering %v value %q", got.filtering, got.filterInput.Value())
	}
	if view := got.View().Content; !strings.Contains(view, "1 of 2 · esc clear") {
		t.Fatal("applied filter should show '1 of 2 · esc clear'")
	}
	model, _ = got.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got = model.(Model)
	if got.filterInput.Value() != "" || got.filterMatched != 2 {
		t.Fatalf("esc should clear the applied filter: value %q matched %d", got.filterInput.Value(), got.filterMatched)
	}
}

func TestParadeWidthNarrowTerminals(t *testing.T) {
	// At 80 columns the parade got 32 and titles ~9 characters (mg-o6v).
	for _, tc := range []struct{ width, want int }{
		{60, 36}, {80, 48}, {100, 48}, {120, 48}, {160, 64}, {220, 88},
	} {
		if got := paradeWidth(tc.width); got != tc.want {
			t.Errorf("paradeWidth(%d) = %d, want %d", tc.width, got, tc.want)
		}
	}
	for w := 40; w < 300; w++ {
		if paradeWidth(w+1) < paradeWidth(w) {
			t.Fatalf("parade shrinks as the terminal grows at %d", w)
		}
	}
}
