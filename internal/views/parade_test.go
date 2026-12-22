package views

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/ui"
)

// paradeIssues returns a mix of open, in_progress, and closed issues for testing.
func paradeIssues() []data.Issue {
	return []data.Issue{
		{ID: "mg-001", Title: "Rolling issue", Status: data.StatusInProgress, Priority: data.PriorityHigh, IssueType: data.TypeTask},
		{ID: "mg-002", Title: "Lined up issue", Status: data.StatusOpen, Priority: data.PriorityMedium, IssueType: data.TypeFeature},
		{ID: "mg-003", Title: "Another open issue", Status: data.StatusOpen, Priority: data.PriorityLow, IssueType: data.TypeBug},
		{ID: "mg-004", Title: "Closed issue", Status: data.StatusClosed, Priority: data.PriorityMedium, IssueType: data.TypeTask},
		{ID: "mg-005", Title: "Another closed", Status: data.StatusClosed, Priority: data.PriorityBacklog, IssueType: data.TypeChore},
	}
}

func newTestParade() Parade {
	return NewParade(paradeIssues(), 80, 20, data.DefaultBlockingTypes)
}

func TestNewParadeInitialCursor(t *testing.T) {
	p := newTestParade()

	if len(p.Items) == 0 {
		t.Fatal("expected items, got none")
	}

	item := p.Items[p.Cursor]
	if item.IsHeader || item.IsFooter {
		t.Fatalf("cursor at %d is on a non-selectable item (header=%v, footer=%v)", p.Cursor, item.IsHeader, item.IsFooter)
	}
	if item.Issue == nil {
		t.Fatal("cursor item has nil issue")
	}
}

func TestMoveDownUp(t *testing.T) {
	p := newTestParade()
	startCursor := p.Cursor
	startIssue := p.SelectedIssue

	p.MoveDown()
	if p.Cursor == startCursor {
		t.Fatal("MoveDown did not advance cursor")
	}
	if p.Items[p.Cursor].IsHeader || p.Items[p.Cursor].IsFooter {
		t.Fatal("MoveDown landed on non-selectable item")
	}
	if p.SelectedIssue == startIssue {
		t.Fatal("MoveDown did not update SelectedIssue")
	}

	downIssue := p.SelectedIssue
	p.MoveUp()
	if p.SelectedIssue == downIssue {
		t.Fatal("MoveUp did not change SelectedIssue")
	}
	if p.SelectedIssue.ID != startIssue.ID {
		t.Fatalf("MoveUp did not return to original issue: got %s, want %s", p.SelectedIssue.ID, startIssue.ID)
	}
}

func TestMoveDownClampsAtEnd(t *testing.T) {
	p := newTestParade()

	// Move to the very end
	for i := 0; i < len(p.Items)+10; i++ {
		p.MoveDown()
	}
	lastCursor := p.Cursor
	lastIssue := p.SelectedIssue

	p.MoveDown()
	if p.Cursor != lastCursor {
		t.Fatalf("MoveDown past end changed cursor: got %d, want %d", p.Cursor, lastCursor)
	}
	if p.SelectedIssue.ID != lastIssue.ID {
		t.Fatal("MoveDown past end changed SelectedIssue")
	}
}

func TestMoveUpClampsAtTop(t *testing.T) {
	p := newTestParade()
	firstCursor := p.Cursor
	firstIssue := p.SelectedIssue

	p.MoveUp()
	if p.Cursor != firstCursor {
		t.Fatalf("MoveUp past top changed cursor: got %d, want %d", p.Cursor, firstCursor)
	}
	if p.SelectedIssue.ID != firstIssue.ID {
		t.Fatal("MoveUp past top changed SelectedIssue")
	}
}

func TestToggleClosed(t *testing.T) {
	p := newTestParade()
	if p.ShowClosed {
		t.Fatal("ShowClosed should default to false")
	}

	// Count items before toggle (closed section collapsed)
	countBefore := len(p.Items)

	p.ToggleClosed()
	if !p.ShowClosed {
		t.Fatal("ToggleClosed did not flip ShowClosed to true")
	}
	if len(p.Items) <= countBefore {
		t.Fatalf("toggling closed on should add items: before=%d, after=%d", countBefore, len(p.Items))
	}

	p.ToggleClosed()
	if p.ShowClosed {
		t.Fatal("second ToggleClosed did not flip ShowClosed back to false")
	}
	if len(p.Items) != countBefore {
		t.Fatalf("toggling closed off should restore count: got=%d, want=%d", len(p.Items), countBefore)
	}
}

func TestToggleClosedPreservesSelection(t *testing.T) {
	p := newTestParade()

	// Select second issue
	p.MoveDown()
	selectedID := p.SelectedIssue.ID

	p.ToggleClosed()
	if p.SelectedIssue == nil || p.SelectedIssue.ID != selectedID {
		got := "<nil>"
		if p.SelectedIssue != nil {
			got = p.SelectedIssue.ID
		}
		t.Fatalf("ToggleClosed changed selection: got %s, want %s", got, selectedID)
	}
}

func TestToggleSelect(t *testing.T) {
	p := newTestParade()
	issueID := p.SelectedIssue.ID

	p.ToggleSelect()
	if !p.Selected[issueID] {
		t.Fatalf("ToggleSelect did not add %s to Selected", issueID)
	}
}

func TestToggleSelectDeselects(t *testing.T) {
	p := newTestParade()
	issueID := p.SelectedIssue.ID

	p.ToggleSelect()
	p.ToggleSelect()
	if p.Selected[issueID] {
		t.Fatalf("second ToggleSelect did not remove %s from Selected", issueID)
	}
}

func TestClearSelection(t *testing.T) {
	p := newTestParade()

	p.ToggleSelect()
	p.MoveDown()
	p.ToggleSelect()

	if len(p.Selected) != 2 {
		t.Fatalf("expected 2 selected, got %d", len(p.Selected))
	}

	p.ClearSelection()
	if len(p.Selected) != 0 {
		t.Fatalf("ClearSelection did not empty Selected: got %d", len(p.Selected))
	}
}

func TestSelectedIssues(t *testing.T) {
	p := newTestParade()
	firstID := p.SelectedIssue.ID
	p.ToggleSelect()

	p.MoveDown()
	secondID := p.SelectedIssue.ID
	p.ToggleSelect()

	result := p.SelectedIssues()
	if len(result) != 2 {
		t.Fatalf("expected 2 selected issues, got %d", len(result))
	}

	ids := map[string]bool{}
	for _, iss := range result {
		ids[iss.ID] = true
	}
	if !ids[firstID] || !ids[secondID] {
		t.Fatalf("SelectedIssues missing expected IDs: want %s and %s, got %v", firstID, secondID, ids)
	}
}

func TestSelectionCount(t *testing.T) {
	p := newTestParade()

	if p.SelectionCount() != 0 {
		t.Fatalf("expected 0, got %d", p.SelectionCount())
	}

	p.ToggleSelect()
	if p.SelectionCount() != 1 {
		t.Fatalf("expected 1, got %d", p.SelectionCount())
	}

	p.MoveDown()
	p.ToggleSelect()
	if p.SelectionCount() != 2 {
		t.Fatalf("expected 2, got %d", p.SelectionCount())
	}
}

func TestEnsureVisible(t *testing.T) {
	// Use a very small viewport height so scrolling is triggered
	issues := paradeIssues()
	p := NewParade(issues, 80, 3, data.DefaultBlockingTypes)

	// Move down enough to go past the viewport
	for i := 0; i < 10; i++ {
		p.MoveDown()
	}

	// Cursor should be visible: within [ScrollOffset, ScrollOffset+Height)
	if p.Cursor < p.ScrollOffset || p.Cursor >= p.ScrollOffset+p.Height {
		t.Fatalf("cursor %d not visible in viewport [%d, %d)", p.Cursor, p.ScrollOffset, p.ScrollOffset+p.Height)
	}
}

func TestParadeIndentUsesParentRelationships(t *testing.T) {
	issues := []data.Issue{
		{ID: "root-001", Title: "Root", Status: data.StatusOpen, Priority: data.PriorityMedium, IssueType: data.TypeTask},
		{ID: "child001", Title: "Child", Status: data.StatusOpen, Priority: data.PriorityMedium, IssueType: data.TypeTask, Dependencies: []data.Dependency{{IssueID: "child001", DependsOnID: "root-001", Type: "parent-child"}}},
		{ID: "past.001", Title: "Former child", Status: data.StatusOpen, Priority: data.PriorityMedium, IssueType: data.TypeTask},
	}
	p := NewParade(issues, 80, 20, data.DefaultBlockingTypes)
	positions := make(map[string]int)
	for _, item := range p.Items {
		if item.Issue == nil {
			continue
		}
		row := ansi.Strip(p.renderIssue(item, false, 0))
		positions[item.Issue.ID] = strings.Index(row, item.Issue.ID)
	}

	if got, want := positions["child001"], positions["root-001"]+2; got != want {
		t.Errorf("actual child ID starts at column %d, want %d", got, want)
	}
	if got, want := positions["past.001"], positions["root-001"]; got != want {
		t.Errorf("dotted top-level ID starts at column %d, want %d", got, want)
	}
}

// ---------------------------------------------------------------------------
// Comment count badge
// ---------------------------------------------------------------------------

// comment_count rides along on `bd list --json`, so the parade can show that an
// issue carries discussion without the extra `bd comments` call the detail
// panel makes.
func TestParadeCommentBadge(t *testing.T) {
	issues := []data.Issue{testIssue("mg-1", data.StatusOpen)}
	issues[0].CommentCount = 3
	p := NewParade(issues, 80, 20, data.DefaultBlockingTypes)
	out := ansi.Strip(p.View())

	if !strings.Contains(out, ui.SymComment+"3") {
		t.Errorf("expected comment badge %q in parade output:\n%s", ui.SymComment+"3", out)
	}
}

func TestParadeCommentBadgeAbsentWhenZero(t *testing.T) {
	// The overwhelmingly common case: no comments, no badge, no wasted width.
	issues := []data.Issue{testIssue("mg-1", data.StatusOpen)}
	p := NewParade(issues, 80, 20, data.DefaultBlockingTypes)
	out := ansi.Strip(p.View())

	if strings.Contains(out, ui.SymComment) {
		t.Errorf("expected no comment badge for CommentCount=0:\n%s", out)
	}
}

// The badge is width-budgeted like the due/deferred badges, so adding it must
// not push a row past the parade width.
func TestParadeCommentBadgeRespectsWidth(t *testing.T) {
	for _, width := range []int{40, 60, 80, 120} {
		issues := []data.Issue{testIssue("mg-1", data.StatusOpen)}
		issues[0].Title = strings.Repeat("long title ", 12)
		issues[0].CommentCount = 42
		p := NewParade(issues, width, 20, data.DefaultBlockingTypes)
		for _, line := range strings.Split(ansi.Strip(p.View()), "\n") {
			if got := lipgloss.Width(line); got > width {
				t.Errorf("width %d: row overflows to %d cells: %q", width, got, line)
			}
		}
	}
}

func TestParadeRankBadge(t *testing.T) {
	issues := []data.Issue{testIssue("mg-1", data.StatusOpen), testIssue("mg-2", data.StatusOpen)}
	p := NewParade(issues, 80, 20, data.DefaultBlockingTypes)
	if out := ansi.Strip(p.View()); strings.Contains(out, ui.SymRank) {
		t.Fatalf("no badge without ranks:\n%s", out)
	}
	p.Ranks = map[string]float64{"mg-1": 2.8}
	out := ansi.Strip(p.View())
	if !strings.Contains(out, ui.SymRank+" mg-1") {
		t.Fatalf("ranked issue should carry the badge before its id:\n%s", out)
	}
	if strings.Contains(out, ui.SymRank+" mg-2") {
		t.Fatalf("unranked issue must not carry the badge:\n%s", out)
	}
}

func TestParadeRankBadgeRespectsWidth(t *testing.T) {
	issues := []data.Issue{testIssue("mg-1", data.StatusOpen)}
	issues[0].Title = strings.Repeat("a long title ", 10)
	p := NewParade(issues, 60, 20, data.DefaultBlockingTypes)
	p.Ranks = map[string]float64{"mg-1": 1}
	for _, line := range strings.Split(ansi.Strip(p.View()), "\n") {
		if w := lipgloss.Width(line); w > 60 {
			t.Fatalf("row wider than the parade (%d): %q", w, line)
		}
	}
}

func TestRenderBorderTopCountInCornerFitsWidth(t *testing.T) {
	// The count moved from a superscript on the title into the right corner,
	// and at narrow widths the line used to overrun its box by a column
	// (mg-3n0).
	p := NewParade(paradeIssues(), 80, 20, data.DefaultBlockingTypes)
	for _, w := range []int{12, 20, 30, 46, 48, 80, 120} {
		p.Width = w
		for _, sec := range sections() {
			line := ansi.Strip(p.renderBorderTop(sec))
			if got := lipgloss.Width(line); got != w {
				t.Fatalf("width %d, %s: border is %d wide: %q", w, sec.Title, got, line)
			}
			want := fmt.Sprintf(" %d %s", len(p.Groups[sec.Status]), ui.BoxTopRight)
			if !strings.HasSuffix(line, want) {
				t.Fatalf("width %d, %s: %q should end with the count %q", w, sec.Title, line, want)
			}
			if strings.ContainsAny(line, "⁰¹²³⁴⁵⁶⁷⁸⁹") {
				t.Fatalf("superscript count left in %q", line)
			}
		}
	}
}

// setOrchestrator flips Parade.OrchestratorAvailable by reflection so a missing
// field fails the test by assertion rather than by a compile error.
func setOrchestrator(t *testing.T, p *Parade, on bool) {
	t.Helper()
	f := reflect.ValueOf(p).Elem().FieldByName("OrchestratorAvailable")
	if !f.IsValid() || f.Kind() != reflect.Bool {
		t.Fatal("Parade has no OrchestratorAvailable bool")
	}
	f.SetBool(on)
}

func sectionHeader(p *Parade, title string) string {
	for _, sec := range sections() {
		if sec.Title == title {
			return ansi.Strip(p.renderBorderTop(sec))
		}
	}
	return ""
}

func TestSectionHintsOrchestrator(t *testing.T) {
	p := NewParade(paradeIssues(), 120, 20, data.DefaultBlockingTypes)
	setOrchestrator(t, &p, true)
	p.CanUnsling = true
	want := map[string][]string{
		"Rolling":  {"n nudge", "A unsling", "3 close"},
		"Lined Up": {"a sling", "s formula", "1 claim"},
		"Stalled":  {"a sling", "s formula", "2 open"},
	}
	for title, hints := range want {
		line := sectionHeader(&p, title)
		for _, h := range hints {
			if !strings.Contains(line, h) {
				t.Fatalf("%s header %q lacks hint %q", title, line, h)
			}
		}
	}
}

func TestSectionHintsBeadsOnly(t *testing.T) {
	p := NewParade(paradeIssues(), 120, 20, data.DefaultBlockingTypes)
	setOrchestrator(t, &p, false)
	for _, title := range []string{"Rolling", "Lined Up", "Stalled"} {
		line := sectionHeader(&p, title)
		for _, h := range []string{"sling", "formula", "nudge", "unsling"} {
			if strings.Contains(line, h) {
				t.Fatalf("%s header %q shows orchestrator hint %q without an orchestrator", title, line, h)
			}
		}
	}
	if line := sectionHeader(&p, "Lined Up"); !strings.Contains(line, "1 claim") {
		t.Fatalf("Lined Up header %q should keep the claim hint", line)
	}
}

func TestSectionHintsDirectAgentWithoutOrchestrator(t *testing.T) {
	p := NewParade(paradeIssues(), 120, 20, data.DefaultBlockingTypes)
	setOrchestrator(t, &p, false)
	if line := sectionHeader(&p, "Lined Up"); strings.Contains(line, "a agent") {
		t.Fatalf("Lined Up header %q hints a launch with no agent runtime", line)
	}
	if line := sectionHeader(&p, "Rolling"); strings.Contains(line, "A stop") {
		t.Fatalf("Rolling header %q hints a stop outside tmux", line)
	}
	p.DirectAgent, p.InTmux = true, true
	for _, title := range []string{"Lined Up", "Stalled"} {
		if line := sectionHeader(&p, title); !strings.Contains(line, "a agent") {
			t.Fatalf("%s header %q lacks the direct launch hint", title, line)
		}
	}
	if line := sectionHeader(&p, "Rolling"); !strings.Contains(line, "A stop") {
		t.Fatalf("Rolling header %q lacks the tmux stop hint", line)
	}
	setOrchestrator(t, &p, true)
	if line := sectionHeader(&p, "Rolling"); strings.Contains(line, "A stop") {
		t.Fatalf("Rolling header %q shows the tmux stop hint under an orchestrator", line)
	}
}

func TestSectionHintsPastTheStandKeepsPressC(t *testing.T) {
	p := NewParade(paradeIssues(), 120, 20, data.DefaultBlockingTypes)
	setOrchestrator(t, &p, true)
	if line := sectionHeader(&p, "Past the Stand"); !strings.Contains(line, "press c") {
		t.Fatalf("Past the Stand header %q lost press c", line)
	}
}

func TestSectionHintsNarrowWidths(t *testing.T) {
	p := NewParade(paradeIssues(), 120, 20, data.DefaultBlockingTypes)
	setOrchestrator(t, &p, true)
	for w := 12; w <= 120; w++ {
		p.Width = w
		for _, sec := range sections() {
			line := ansi.Strip(p.renderBorderTop(sec))
			if got := lipgloss.Width(line); got != w {
				t.Fatalf("width %d, %s: border is %d wide: %q", w, sec.Title, got, line)
			}
			want := fmt.Sprintf(" %d %s", len(p.Groups[sec.Status]), ui.BoxTopRight)
			if !strings.HasSuffix(line, want) {
				t.Fatalf("width %d, %s: %q should end with count %q", w, sec.Title, line, want)
			}
		}
	}
}

// Gas City cannot unsling, so its Rolling header does not offer `A`
// (mg-bfy.15).
func TestSectionHintsOrchestratorWithoutUnsling(t *testing.T) {
	p := NewParade(paradeIssues(), 120, 20, data.DefaultBlockingTypes)
	setOrchestrator(t, &p, true)
	line := sectionHeader(&p, "Rolling")
	if strings.Contains(line, "unsling") || !strings.Contains(line, "n nudge") {
		t.Fatalf("Rolling header = %q, want nudge but no unsling", line)
	}
}
