package app

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

// resultDriver is an orchestrator whose reads answer from fields the test
// changes between reads, so a read started early and one started late can
// return different readings.
type resultDriver struct {
	gastown.Driver
	mu       sync.Mutex
	inbox    []gastown.MailMessage
	inboxN   int
	costs    *gastown.CostsOutput
	convoys  []gastown.ConvoyDetail
	comments []gastown.Comment
	dag      *gastown.DAGInfo
}

func (*resultDriver) Backend() string               { return gastown.BackendGasTown }
func (*resultDriver) Supports(gastown.Feature) bool { return true }

func (*resultDriver) Status(context.Context) (*gastown.TownStatus, error) { return nil, nil }
func (*resultDriver) Formulas(context.Context) ([]string, error)          { return nil, nil }
func (*resultDriver) PatrolScan(context.Context) (*gastown.PatrolScanResult, error) {
	return nil, nil
}
func (*resultDriver) Vitals(context.Context) (*gastown.Vitals, error) { return nil, nil }

func (d *resultDriver) MailInbox(context.Context, bool) ([]gastown.MailMessage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.inboxN++
	return d.inbox, nil
}
func (d *resultDriver) Costs(context.Context) (*gastown.CostsOutput, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.costs, nil
}
func (d *resultDriver) ConvoyList(context.Context) ([]gastown.ConvoyDetail, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.convoys, nil
}
func (d *resultDriver) Comments(context.Context, string) ([]gastown.Comment, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.comments, nil
}
func (d *resultDriver) MoleculeDAG(context.Context, string) (*gastown.DAGInfo, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dag, nil
}
func (d *resultDriver) MoleculeProgress(context.Context, string) (*gastown.MoleculeProgress, error) {
	return nil, nil
}

func (d *resultDriver) inboxCalls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inboxN
}

func newResultModel(t *testing.T) (Model, *resultDriver) {
	t.Helper()
	m := setupModel(t)
	drv := &resultDriver{}
	m.driver = drv
	m.gtEnv.Available = true
	return m, drv
}

// runCmd runs a Cmd and the Cmds it batches, and returns what they produced.
// Timers (toast, animation) would sleep for seconds, so anything that has not
// answered shortly is left behind.
func runCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		if batch, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			for _, c := range batch {
				out = append(out, runCmd(c)...)
			}
			return out
		}
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	case <-time.After(150 * time.Millisecond):
		return nil
	}
}

func inboxSubjects(m Model) []string {
	v := reflect.ValueOf(m.gasTown).FieldByName("mailMessages")
	var out []string
	for i := 0; i < v.Len(); i++ {
		out = append(out, v.Index(i).FieldByName("Subject").String())
	}
	return out
}

// the same order the other tests open modals in; keyed so a failure names it
func modalNames() []string {
	var names []string
	for name := range withModal {
		names = append(names, name)
	}
	return names
}

// A refusal from bd that lands while something is open used to vanish: the
// modal took the message and dropped it.
func TestResultToastReachesUserBehindModal(t *testing.T) {
	for _, name := range modalNames() {
		t.Run(name, func(t *testing.T) {
			m, _ := newResultModel(t)
			withModal[name](&m)

			model, _ := m.Update(mutateResultMsg{issueID: "open-1", action: "closed", err: errors.New("bd refused the write")})
			got := model.(Model)

			// Close whatever is open; the next update shows what was held.
			got.showPalette, got.creating, got.editing, got.qaMode = false, false, false, ""
			got.nudging, got.dupDialogOpen, got.approving, got.recovering = false, false, false, false
			got.codexReplying, got.mailComposing = false, false
			model, _ = got.Update(changeIndicatorExpiredMsg{})
			got = model.(Model)
			if !got.toast.Active() || !strings.Contains(got.toast.Message, "bd refused the write") {
				t.Fatalf("toast = %q: the refusal never reached the user (modal: %s)", got.toast.Message, name)
			}
		})
	}
}

// With a text input open the toast row is still on screen, so the message
// shows at once and the input keeps what was typed.
func TestResultToastShowsAtOnceOverTextInput(t *testing.T) {
	m, _ := newResultModel(t)
	m.qaMode, m.qaID = "comment", "open-1"
	m.qaInput.SetValue("half a comment")

	model, _ := m.Update(mutateResultMsg{issueID: "open-1", action: "closed", err: errors.New("bd refused the write")})
	got := model.(Model)
	if !strings.Contains(got.toast.Message, "bd refused the write") {
		t.Fatalf("toast = %q, want the refusal while the comment prompt is open", got.toast.Message)
	}
	if got.qaMode != "comment" || got.qaInput.Value() != "half a comment" {
		t.Fatalf("prompt = %q %q: a result must leave the input alone", got.qaMode, got.qaInput.Value())
	}
}

// Several results while a form is open are all told, in order.
func TestResultToastsQueueBehindModal(t *testing.T) {
	m, _ := newResultModel(t)
	m.creating = true
	model, _ := m.Update(unslingResultMsg{issueID: "open-1", err: errors.New("first failure")})
	model, _ = model.(Model).Update(handoffResultMsg{target: "x", err: errors.New("second failure")})
	got := model.(Model)
	got.creating = false
	model, _ = got.Update(changeIndicatorExpiredMsg{})
	got = model.(Model)
	if !strings.Contains(got.toast.Message, "first failure") {
		t.Fatalf("toast = %q, want the first held result", got.toast.Message)
	}
	got.toast = components.Toast{}
	model, _ = got.Update(changeIndicatorExpiredMsg{})
	if !strings.Contains(model.(Model).toast.Message, "second failure") {
		t.Fatalf("toast = %q, want the second held result after the first", model.(Model).toast.Message)
	}
}

// The reload that follows an archive must still happen when the archive's
// result arrives behind a modal.
func TestResultFollowUpReloadBehindModal(t *testing.T) {
	for _, name := range modalNames() {
		t.Run(name, func(t *testing.T) {
			m, drv := newResultModel(t)
			withModal[name](&m)
			_, cmd := m.Update(mailArchiveResultMsg{messageID: "m1"})
			runCmd(cmd)
			if drv.inboxCalls() == 0 {
				t.Fatalf("the inbox was never reloaded after the archive (modal: %s)", name)
			}
		})
	}
}

// Read results land behind a modal too.
func TestReadResultAppliedBehindModal(t *testing.T) {
	for _, name := range modalNames() {
		t.Run(name, func(t *testing.T) {
			m, drv := newResultModel(t)
			drv.costs = &gastown.CostsOutput{Period: "today"}
			cmd := m.activateGasTown()
			var msgs []tea.Msg
			msgs = append(msgs, runCmd(cmd)...)
			withModal[name](&m)
			for _, msg := range msgs {
				model, _ := m.Update(msg)
				m = model.(Model)
			}
			if c := m.gasTown.GetCosts(); c == nil || c.Period != "today" {
				t.Fatalf("costs = %v: the reading was dropped by the %s", c, name)
			}
		})
	}
}

// Opening the panel starts a slow inbox read; the user archives a message and
// the reload shows the right inbox; then the slow read lands.
func TestStaleInboxReadDoesNotReplaceNewer(t *testing.T) {
	m, drv := newResultModel(t)
	drv.inbox = []gastown.MailMessage{{ID: "m1", Subject: "archived one"}, {ID: "m2", Subject: "kept one"}}
	slow := runCmd(m.activateGasTown())

	drv.inbox = []gastown.MailMessage{{ID: "m2", Subject: "kept one"}}
	model, cmd := m.Update(mailArchiveResultMsg{messageID: "m1"})
	m = model.(Model)
	reload := runCmd(cmd)

	for _, msg := range append(reload, slow...) {
		model, _ = m.Update(msg)
		m = model.(Model)
	}
	got := inboxSubjects(m)
	if len(got) != 1 || got[0] != "kept one" {
		t.Fatalf("inbox = %v: an older read brought the archived message back", got)
	}
}

func TestStaleCostsAndConvoysReadsDoNotReplaceNewer(t *testing.T) {
	m, drv := newResultModel(t)
	drv.costs = &gastown.CostsOutput{Period: "old"}
	drv.convoys = []gastown.ConvoyDetail{{ID: "old"}}
	slow := runCmd(m.activateGasTown())

	drv.costs = &gastown.CostsOutput{Period: "new"}
	drv.convoys = []gastown.ConvoyDetail{{ID: "new"}}
	fresh := runCmd(m.activateGasTown())

	for _, msg := range append(fresh, slow...) {
		model, _ := m.Update(msg)
		m = model.(Model)
	}
	if c := m.gasTown.GetCosts(); c == nil || c.Period != "new" {
		t.Fatalf("costs = %v, want the newer reading", c)
	}
	if cv := m.gasTown.GetConvoys(); len(cv) != 1 || cv[0].ID != "new" {
		t.Fatalf("convoys = %v, want the newer reading", cv)
	}
}

func TestStaleCommentsReadDoesNotReplaceNewer(t *testing.T) {
	m, drv := newResultModel(t)
	id := m.parade.SelectedIssue.ID
	drv.comments = []gastown.Comment{{ID: "1", Body: "old"}}
	slow := runCmd(m.maybeFetchComments())
	drv.comments = []gastown.Comment{{ID: "1", Body: "old"}, {ID: "2", Body: "new"}}
	fresh := runCmd(m.maybeFetchComments())

	for _, msg := range append(fresh, slow...) {
		model, _ := m.Update(msg)
		m = model.(Model)
	}
	if m.detail.CommentsIssueID != id || len(m.detail.Comments) != 2 {
		t.Fatalf("comments = %v: an older read replaced the newer one", m.detail.Comments)
	}
}

func TestStaleMoleculeReadDoesNotReplaceNewer(t *testing.T) {
	m, drv := newResultModel(t)
	id := m.parade.SelectedIssue.ID
	m.activeAgents[id] = "Toast"
	oldDAG, newDAG := &gastown.DAGInfo{RootID: "old"}, &gastown.DAGInfo{RootID: "new"}
	drv.dag = oldDAG
	slow := runCmd(m.fetchMoleculeDAG(id))
	drv.dag = newDAG
	fresh := runCmd(m.fetchMoleculeDAG(id))

	for _, msg := range append(fresh, slow...) {
		model, _ := m.Update(msg)
		m = model.(Model)
	}
	if m.detail.MoleculeDAG != newDAG {
		t.Fatalf("molecule = %+v: an older read replaced the newer one", m.detail.MoleculeDAG)
	}
}

// A read that is older than what is on screen is dropped, but the next read
// is still taken: nothing is gated on the one that went missing.
func TestLaterReadAppliesAfterStaleOneDropped(t *testing.T) {
	m, drv := newResultModel(t)
	drv.costs = &gastown.CostsOutput{Period: "first"}
	first := runCmd(m.activateGasTown())
	drv.costs = &gastown.CostsOutput{Period: "second"}
	second := runCmd(m.activateGasTown())
	drv.costs = &gastown.CostsOutput{Period: "third"}
	third := runCmd(m.activateGasTown())

	for _, set := range [][]tea.Msg{second, first, third} {
		for _, msg := range set {
			model, _ := m.Update(msg)
			m = model.(Model)
		}
	}
	if c := m.gasTown.GetCosts(); c == nil || c.Period != "third" {
		t.Fatalf("costs = %v, want the last reading", c)
	}
}

// A formula list is not a reason to open a picker over a prompt the user is
// typing in.
func TestFormulaListDoesNotOpenOverModal(t *testing.T) {
	for _, name := range modalNames() {
		t.Run(name, func(t *testing.T) {
			m, _ := newResultModel(t)
			withModal[name](&m)
			before := m.showPalette
			model, _ := m.Update(formulaListMsg{formulas: []string{"shiny"}})
			got := model.(Model)
			if got.formulaPicking || got.showPalette != before {
				t.Fatalf("picking=%v palette=%v: a result opened over the %s", got.formulaPicking, got.showPalette, name)
			}
		})
	}
}

func TestFormulaListOpensPickerWhenNothingOpen(t *testing.T) {
	m, _ := newResultModel(t)
	m.formulaTarget = "open-1"
	model, _ := m.Update(formulaListMsg{formulas: []string{"shiny"}})
	if got := model.(Model); !got.formulaPicking || !got.showPalette {
		t.Fatal("expected the picker to open with nothing else open")
	}
}
