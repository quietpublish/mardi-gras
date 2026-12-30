package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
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
	status   *gastown.TownStatus
	slung    []string
}

func (*resultDriver) Backend() string               { return gastown.BackendGasTown }
func (*resultDriver) Supports(gastown.Feature) bool { return true }

func (d *resultDriver) Status(context.Context) (*gastown.TownStatus, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.status, nil
}
func (*resultDriver) Formulas(context.Context) ([]string, error) { return []string{"shiny"}, nil }
func (d *resultDriver) Sling(_ context.Context, req gastown.SlingRequest) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.slung = append(d.slung, req.IssueIDs...)
	return nil
}
func (d *resultDriver) slungIDs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.slung
}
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
func runCmd(cmd tea.Cmd) []tea.Msg { return runCmdFor(cmd, 150*time.Millisecond) }

// waitCmd is runCmd for reads that start a program.
func waitCmd(cmd tea.Cmd) []tea.Msg { return runCmdFor(cmd, 3*time.Second) }

func runCmdFor(cmd tea.Cmd, limit time.Duration) []tea.Msg {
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
				out = append(out, runCmdFor(c, limit)...)
			}
			return out
		}
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	case <-time.After(limit):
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

// barInputs opens each input that draws in the bottom bar.
var barInputs = map[string]func(*Model){
	"filter":       func(m *Model) { m.filtering = true },
	"quick action": func(m *Model) { m.qaMode, m.qaID = "comment", "open-1" },
	"nudge":        func(m *Model) { m.nudging = true },
	"sling target": func(m *Model) { m.slingTargeting = true },
	"convoy name":  func(m *Model) { m.convoyCreating = true },
	"mail reply":   func(m *Model) { m.mailReplying = true },
	"mail compose": func(m *Model) { m.mailComposing = true },
	"codex reply":  func(m *Model) { m.codexReplying = true },
}

func tapKey(t *testing.T, m Model, s string) (Model, tea.Cmd) {
	t.Helper()
	k := tea.KeyPressMsg{}
	switch s {
	case "esc":
		k.Code = tea.KeyEscape
	case "enter":
		k.Code = tea.KeyEnter
	default:
		k.Code, k.Text = []rune(s)[0], s
	}
	model, cmd := m.Update(k)
	return model.(Model), cmd
}

func screenText(m Model) string {
	return strings.Join(strings.Fields(ansi.Strip(m.View().Content)), " ")
}

// A refusal from bd that lands while something is open used to vanish: the
// modal took the message and dropped it, and the modal covers the toast row.
func TestResultToastShowsOverEveryModal(t *testing.T) {
	dialogs := map[string]func(*Model){
		"palette": func(m *Model) { *m, _ = tapKey(t, *m, ":") },
		"create":  func(m *Model) { *m, _ = tapKey(t, *m, "N") },
		"edit":    func(m *Model) { *m, _ = tapKey(t, *m, "e") },
		"help":    func(m *Model) { *m, _ = tapKey(t, *m, "?") },
		"approval": func(m *Model) {
			m.approving = true
			m.approvalDialog = components.NewApprovalDialog("exec", "m", []string{"ls"}, "/", "r", nil, 80, 20)
		},
		"recovery": func(m *Model) {
			m.recovering = true
			m.recoveryDialog = components.NewRecoveryDialog("rig", nil, 100, 20)
		},
		"duplicate": func(m *Model) {
			m.dupDialogOpen = true
			m.dupDialog = components.NewDuplicateDialog("T", []components.DuplicateCandidate{{ID: "open-1", Title: "x"}}, 60)
		},
	}
	for name, open := range dialogs {
		t.Run(name, func(t *testing.T) {
			m, _ := newResultModel(t)
			open(&m)
			top := m.topModal()
			if top == modalNone {
				t.Fatal("the dialog did not open")
			}
			model, _ := m.Update(mutateResultMsg{issueID: "open-1", action: "closed", err: errors.New("bd refused the write")})
			got := model.(Model)
			if !strings.Contains(screenText(got), "bd refused the write") {
				t.Errorf("the refusal is not on screen:\n%s", ansi.Strip(got.View().Content))
			}
			if h := strings.Count(got.View().Content, "\n") + 1; h > got.height {
				t.Errorf("the toast pushed the screen to %d rows, want at most %d", h, got.height)
			}
			if got.topModal() != top {
				t.Errorf("the result closed the dialog")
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

// The duplicate warning and a Codex approval open from background results, so
// they wait for the input someone is typing in: its next key would otherwise
// answer a question nobody saw.
func TestDialogsWaitForTextInput(t *testing.T) {
	dup := dupCheckMsg{
		create:   components.CreateFormResult{Title: "T"},
		verdicts: []dupVerdict{{issue: testIssue("open-1", data.StatusOpen), prob: .99, confidence: .99}},
	}
	opens := map[string]struct {
		land func(Model) Model
		want modalKind
	}{
		"duplicate": {func(m Model) Model {
			model, _ := m.Update(dup)
			return model.(Model)
		}, modalDup},
		"approval": {func(m Model) Model {
			m.openApprovalDialog(codexApprovalRequestMsg{issueID: "open-1", ok: true})
			return m
		}, modalApproval},
	}
	for dialog, d := range opens {
		for input, open := range barInputs {
			t.Run(dialog+" over "+input, func(t *testing.T) {
				m, _ := newResultModel(t)
				open(&m)
				m = d.land(m)
				if top := m.topModal(); top != modalNone {
					t.Fatalf("modal %v opened over the input", top)
				}
				m, _ = tapKey(t, m, "esc")
				if m.typingInBar() {
					t.Fatal("esc never reached the input")
				}
				if top := m.topModal(); top != d.want {
					t.Fatalf("modal = %v after the input closed, want %v", top, d.want)
				}
			})
		}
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

// A formula list never opens the picker over a dialog or a prompt, and opens
// it for the same issue once that closes.
func TestFormulaListWaitsForModal(t *testing.T) {
	inputs := map[string]func(*Model){
		"palette":     withModal["palette"],
		"create form": withModal["create form"],
		"edit form":   withModal["edit form"],
		"help":        func(m *Model) { m.showHelp = true },
	}
	maps.Copy(inputs, barInputs)
	for name, open := range inputs {
		t.Run(name, func(t *testing.T) {
			m, _ := newResultModel(t)
			m, cmd := tapKey(t, m, "s")
			list := runCmd(cmd)
			if len(list) != 1 {
				t.Fatalf("s started %d reads, want the formula list", len(list))
			}
			open(&m)
			before := m.showPalette
			model, _ := m.Update(list[0])
			m = model.(Model)
			if m.formulaPicking || m.showPalette != before {
				t.Fatal("the picker opened over it")
			}
			m.showPalette, m.creating, m.editing, m.showHelp = false, false, false, false
			if m.typingInBar() {
				m, _ = tapKey(t, m, "esc")
			} else {
				model, _ = m.Update(changeIndicatorExpiredMsg{})
				m = model.(Model)
			}
			if !m.formulaPicking || !m.showPalette || m.formulaTarget != "open-1" {
				t.Fatalf("picking=%v palette=%v target=%q: want the picker for open-1", m.formulaPicking, m.showPalette, m.formulaTarget)
			}
		})
	}
}

// Pressing s on a second issue before the first list arrives opens one
// picker, for the second issue, whichever list lands first.
func TestSlingTwiceOpensOnePickerForTheLastIssue(t *testing.T) {
	for _, newestFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("newestFirst=%v", newestFirst), func(t *testing.T) {
			m, drv := newResultModel(t)
			m, cmd := tapKey(t, m, "s")
			lists := runCmd(cmd)
			m, _ = tapKey(t, m, "j")
			want := m.parade.SelectedIssue.ID
			m, cmd = tapKey(t, m, "s")
			lists = append(lists, runCmd(cmd)...)
			if len(lists) != 2 || want == "open-1" {
				t.Fatalf("lists = %d, second issue = %s", len(lists), want)
			}
			if newestFirst {
				slices.Reverse(lists)
			}
			for _, msg := range lists {
				model, _ := m.Update(msg)
				m = model.(Model)
			}
			if !m.formulaPicking {
				t.Fatal("no picker")
			}
			model, cmd := m.Update(components.PaletteResult{})
			m = model.(Model)
			runCmd(cmd)
			if m.showPalette || m.formulaPicking {
				t.Error("the picker is still open after the choice")
			}
			if got := drv.slungIDs(); !reflect.DeepEqual(got, []string{want}) {
				t.Errorf("slung %q, want %s once", got, want)
			}
		})
	}
}

// The status, doctor and agent polls are ordered like the other reads.
func TestStalePollsDoNotReplaceNewer(t *testing.T) {
	dir := t.TempDir()
	version := func(v string) {
		if err := os.WriteFile(filepath.Join(dir, "v"), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"bd":   `printf '{"summary":"%s","diagnostics":[]}' "$(cat "${0%/*}/v")"`,
		"tmux": `printf 'mg-open-1\t%%%s\n' "$(cat "${0%/*}/v")"`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // a test stand-in must be executable
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	polls := map[string]struct {
		run   func(tea.Cmd) []tea.Msg
		start func(*Model) tea.Cmd
		shown func(Model) string
	}{
		"status": {
			runCmd,
			// The poll a recovery starts does not wait for one already running.
			func(m *Model) tea.Cmd {
				model, cmd := m.Update(recoveryResultMsg{rigName: "r"})
				*m = model.(Model)
				return cmd
			},
			func(m Model) string { return m.townStatus.Agents[0].Name },
		},
		"doctor": {
			waitCmd,
			func(m *Model) tea.Cmd {
				m.showDoctor = false
				next, cmd := tapKey(t, *m, "D")
				*m = next
				return cmd
			},
			func(m Model) string { return m.doctorResult.Summary },
		},
		"tmux agents": {
			waitCmd,
			func(m *Model) tea.Cmd {
				m.gtEnv.Available, m.inTmux = false, true
				return m.gatedPollAgentState()
			},
			func(m Model) string { return strings.TrimPrefix(m.activeAgents["open-1"], "%") },
		},
	}
	for name, p := range polls {
		t.Run(name, func(t *testing.T) {
			m, drv := newResultModel(t)
			m.lastPatrolScan = time.Now()
			drv.status = &gastown.TownStatus{Agents: []gastown.AgentRuntime{{Name: "1"}}}
			version("1")
			slow := p.run(p.start(&m))
			drv.status = &gastown.TownStatus{Agents: []gastown.AgentRuntime{{Name: "2"}}}
			version("2")
			fresh := p.run(p.start(&m))
			if len(slow) == 0 || len(fresh) == 0 {
				t.Fatalf("reads started: %d then %d", len(slow), len(fresh))
			}
			for _, msg := range append(fresh, slow...) {
				model, _ := m.Update(msg)
				m = model.(Model)
			}
			if got := p.shown(m); got != "2" {
				t.Fatalf("shows reading %s, want 2: an older poll replaced the newer one", got)
			}
		})
	}
}

// A status poll that was overtaken still releases the gate, or no poll would
// start again; and its failure does not hide the newer reading.
func TestOvertakenStatusPollReleasesTheGate(t *testing.T) {
	m, _ := newResultModel(t)
	old, latest := m.reads.next(readStatus), m.reads.next(readStatus)
	model, _ := m.Update(townStatusMsg{seq: latest, status: &gastown.TownStatus{}})
	m = model.(Model)
	m.gtPollInFlight = true
	model, _ = m.Update(townStatusMsg{seq: old, err: errors.New("gt status: timeout")})
	m = model.(Model)
	if m.gtPollInFlight || m.townStatusErr != nil || m.townStatus == nil {
		t.Fatalf("inFlight=%v err=%v", m.gtPollInFlight, m.townStatusErr)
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
