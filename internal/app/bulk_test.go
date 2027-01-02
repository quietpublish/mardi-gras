package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

// fakeBulkBD puts a bd on PATH that fails by issue ID: mg-2 and mg-6 with a
// plain error, mg-3 as a changed-elsewhere guard mismatch (exit 13), mg-4 as a
// schema refusal, and mg-7 only while the file "fail7" exists. Every call is
// appended to the returned log.
func fakeBulkBD(t *testing.T) (logPath, dir string) {
	t.Helper()
	dir = t.TempDir()
	logPath = filepath.Join(dir, "calls.log")
	script := `#!/bin/sh
echo "$@" >> "` + logPath + `"
case "$2" in
mg-2|mg-6) echo "boom on $2" >&2; exit 1;;
mg-3) echo "guard mismatch" >&2; exit 13;;
mg-4) echo "database schema v66 is behind this bd (v74) and the gateway server owns its schema" >&2; exit 1;;
mg-7) if [ -f "` + filepath.Join(dir, "fail7") + `" ]; then echo "boom on $2" >&2; exit 1; fi;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "bd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return logPath, dir
}

func bulkModel(t *testing.T, ids ...string) Model {
	t.Helper()
	issues := make([]data.Issue, len(ids))
	for i, id := range ids {
		issues[i] = testIssue(id, data.StatusOpen)
	}
	m := New(issues, data.Source{}, data.DefaultBlockingTypes)
	m.startedAt = time.Now().Add(-time.Second) // bypass startup guard
	m.driver = gastown.NewGTDriver()
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return model.(Model)
}

func selectIDs(m *Model, ids ...string) {
	m.parade.Selected = map[string]bool{}
	for _, id := range ids {
		m.parade.Selected[id] = true
	}
}

func selectedIDs(m Model) []string {
	var out []string
	for id := range m.parade.Selected {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func bulkKey(m Model, s string) (Model, tea.Cmd) {
	r := []rune(s)[0]
	model, cmd := m.Update(tea.KeyPressMsg{Code: r, Text: s})
	return model.(Model), cmd
}

// answer runs what a key press started and delivers what came back. It waits
// as long as a read that starts a program: on a busy machine five stand-in bd
// calls outlast runCmd's limit, and the answer would be taken for a timer.
func answer(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for _, msg := range waitCmd(cmd) {
		if !isResultMsg(msg) {
			continue
		}
		model, _ := m.Update(msg)
		m = model.(Model)
	}
	return m
}

func calls(t *testing.T, logPath string) []string {
	t.Helper()
	b, err := os.ReadFile(logPath)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestBulkStatusNamesEveryFailure(t *testing.T) {
	logPath, _ := fakeBulkBD(t)
	m := bulkModel(t, "mg-1", "mg-2", "mg-3", "mg-4", "mg-5")
	selectIDs(&m, "mg-1", "mg-2", "mg-3", "mg-4", "mg-5")

	m, cmd := bulkKey(m, "1")
	m = answer(t, m, cmd)

	if n := len(calls(t, logPath)); n != 5 {
		t.Fatalf("bd was called %d times, want every issue tried", n)
	}
	msg := m.toast.Message
	for _, want := range []string{"3 of 5", "mg-2", "mg-3", "mg-4", "press D", "mg-3 changed elsewhere"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("toast %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, "mg-2 changed elsewhere") || strings.Contains(msg, "mg-4 changed elsewhere") {
		t.Fatalf("toast %q blames changed-elsewhere on an issue that failed otherwise", msg)
	}
	if strings.Contains(msg, "mg-1") || strings.Contains(msg, "mg-5") {
		t.Fatalf("toast %q names an issue that was saved", msg)
	}
	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-2", "mg-3", "mg-4"}) {
		t.Fatalf("selection after the answer = %v, want the three that failed", got)
	}
	if view := ansi.Strip(m.doctor.View()); !strings.Contains(view, "BD REFUSED A SCHEMA CHANGE") {
		t.Fatalf("D does not show the refusal:\n%s", view)
	}
}

func TestBulkLastFailureChangedElsewhereDoesNotBlameTheRest(t *testing.T) {
	fakeBulkBD(t)
	m := bulkModel(t, "mg-1", "mg-2", "mg-4", "mg-5", "mg-3")
	selectIDs(&m, "mg-1", "mg-2", "mg-4", "mg-5", "mg-3")

	m, cmd := bulkKey(m, "1")
	m = answer(t, m, cmd)

	msg := m.toast.Message
	if strings.Contains(msg, "5 issues changed elsewhere") {
		t.Fatalf("toast %q says all five changed elsewhere", msg)
	}
	if !strings.Contains(msg, "3 of 5") || !strings.Contains(msg, "mg-3 changed elsewhere") {
		t.Fatalf("toast %q should count three and name mg-3 as changed elsewhere", msg)
	}
}

func TestBulkToastReadableAt80Columns(t *testing.T) {
	fakeBulkBD(t)
	// mg-2, mg-3 and mg-4 fail; pad the ID width like real ones.
	m := bulkModel(t, "mg-1", "mg-2", "mg-3", "mg-4", "mg-5")
	selectIDs(&m, "mg-1", "mg-2", "mg-3", "mg-4", "mg-5")
	m, cmd := bulkKey(m, "1")
	m = answer(t, m, cmd)

	row := ansi.Strip(m.toast.View(80))
	for _, want := range []string{"3 of 5", "mg-2", "mg-3", "mg-4", "press D"} {
		if !strings.Contains(row, want) {
			t.Fatalf("80-column toast %q lacks %q", row, want)
		}
	}
}

func TestBulkRetryRunsOnlyTheFailures(t *testing.T) {
	logPath, dir := fakeBulkBD(t)
	m := bulkModel(t, "mg-1", "mg-6", "mg-7")
	selectIDs(&m, "mg-1", "mg-6", "mg-7")
	if err := os.WriteFile(filepath.Join(dir, "fail7"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	m, cmd := bulkKey(m, "!")
	m = answer(t, m, cmd)
	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-6", "mg-7"}) {
		t.Fatalf("selection = %v, want mg-6 and mg-7", got)
	}

	if err := os.Remove(filepath.Join(dir, "fail7")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(logPath); err != nil {
		t.Fatal(err)
	}
	_, cmd = bulkKey(m, "!")
	waitCmd(cmd)
	got := calls(t, logPath)
	if len(got) != 2 || strings.Contains(strings.Join(got, "\n"), "mg-1") {
		t.Fatalf("retry called bd with %q, want only mg-6 and mg-7", got)
	}
}

func TestBulkSelectionOfOneIsStillASelection(t *testing.T) {
	fakeBulkBD(t)
	m := bulkModel(t, "mg-1", "mg-2")
	selectIDs(&m, "mg-2")

	m, cmd := bulkKey(m, "3")
	m = answer(t, m, cmd)

	if !strings.Contains(m.toast.Message, "1 of 1") || !strings.Contains(m.toast.Message, "mg-2") {
		t.Fatalf("toast %q should say 1 of 1 and name mg-2", m.toast.Message)
	}
	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-2"}) {
		t.Fatalf("selection = %v, want mg-2 to be selected again", got)
	}
}

func TestBulkLeavesANewSelectionAlone(t *testing.T) {
	fakeBulkBD(t)
	m := bulkModel(t, "mg-1", "mg-2", "mg-5")
	selectIDs(&m, "mg-1", "mg-2")

	m, cmd := bulkKey(m, "1")
	selectIDs(&m, "mg-5") // the user moved on before the answer
	m = answer(t, m, cmd)

	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-5"}) {
		t.Fatalf("selection = %v, want the user's new selection kept", got)
	}
}

func TestBulkDropsAFailedIssueThatIsGone(t *testing.T) {
	fakeBulkBD(t)
	m := bulkModel(t, "mg-1", "mg-2", "mg-6")
	selectIDs(&m, "mg-1", "mg-2", "mg-6")

	m, cmd := bulkKey(m, "1")
	model, _ := m.Update(data.FileChangedMsg{
		Issues: slices.DeleteFunc(slices.Clone(m.issues), func(i data.Issue) bool { return i.ID == "mg-2" }),
	})
	m = model.(Model)
	m = answer(t, m, cmd)

	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-6"}) {
		t.Fatalf("selection = %v, want only mg-6: mg-2 is no longer listed", got)
	}
	if !strings.Contains(m.toast.Message, "mg-2") {
		t.Fatalf("toast %q should still name mg-2", m.toast.Message)
	}
}

func TestBulkAnswerDoesNotHideAPrompt(t *testing.T) {
	fakeBulkBD(t)
	m := bulkModel(t, "mg-1", "mg-2")
	selectIDs(&m, "mg-1", "mg-2")
	m, cmd := bulkKey(m, "1")
	m.startQuickAction("comment", "mg-1", "comment> ", "text")
	m = answer(t, m, cmd)
	m, _ = bulkKey(m, "h")
	m, _ = bulkKey(m, "i")
	if screen := screenText(m); !strings.Contains(screen, "comment> hi") {
		t.Fatalf("the prompt and what was typed in it are not on screen:\n%s", screen)
	}
	if !strings.Contains(m.toast.Message, "mg-2") {
		t.Fatalf("toast %q should name mg-2", m.toast.Message)
	}
}

// The reload a bulk write asks for used to rebuild the list without its
// selection, so the failures were selected only until it landed and the same
// key then changed the issue under the cursor. Its "removed" toast also
// replaced the one naming the failures when the cursor was on a closed issue.
func TestBulkFailuresOutliveTheReload(t *testing.T) {
	for _, key := range []string{"1", "3", "!"} {
		t.Run(key, func(t *testing.T) {
			dir := t.TempDir()
			logPath, list := filepath.Join(dir, "calls.log"), filepath.Join(dir, "list.json")
			script := "#!/bin/sh\ncase \"$1\" in list) /bin/cat '" + list + "'; exit 0;; update|close) ;; *) exit 1;; esac\n" +
				"echo \"$@\" >> '" + logPath + "'\ncase \"$*\" in *mg-2*) echo boom >&2; exit 1;; esac\n"
			if err := os.WriteFile(filepath.Join(dir, "bd"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			issues := []data.Issue{testIssue("mg-1", data.StatusOpen), testIssue("mg-2", data.StatusOpen), testIssue("mg-3", data.StatusOpen), testIssue("mg-9", data.StatusOpen)}
			m := New(issues, data.Source{Mode: data.SourceCLI, ProjectDir: dir}, data.DefaultBlockingTypes)
			m.startedAt = time.Now().Add(-time.Second)
			m.driver = gastown.NewGTDriver()
			model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			m = model.(Model)
			selectIDs(&m, "mg-1", "mg-2", "mg-3")
			m.restoreParadeSelection("mg-3") // where selecting downwards leaves the cursor

			m, cmd := bulkKey(m, key)
			saved := slices.Clone(issues) // what bd says once mg-1 and mg-3 are written
			for _, i := range []int{0, 2} {
				switch key {
				case "1":
					saved[i].Status = data.StatusInProgress
				case "3":
					saved[i].Status = data.StatusClosed
				default:
					saved[i].Priority = data.PriorityHigh
				}
			}
			b, err := json.Marshal(saved)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(list, b, 0o600); err != nil {
				t.Fatal(err)
			}

			reloaded := false
			for _, msg := range waitCmd(cmd) {
				model, next := m.Update(msg)
				m = model.(Model)
				for _, msg := range runCmdFor(next, time.Second) {
					_, isReload := msg.(refreshResultMsg)
					reloaded = reloaded || isReload
					model, _ := m.Update(msg)
					m = model.(Model)
				}
			}
			if !reloaded {
				t.Fatal("what went through was not reloaded")
			}
			if got := selectedIDs(m); !slices.Equal(got, []string{"mg-2"}) {
				t.Fatalf("selection after the reload = %v, want mg-2", got)
			}
			if !strings.Contains(m.toast.Message, "1 of 3") || !strings.Contains(m.toast.Message, "mg-2") {
				t.Fatalf("toast after the reload = %q, want the failure", m.toast.Message)
			}
			if err := os.Remove(logPath); err != nil {
				t.Fatal(err)
			}
			_, cmd = bulkKey(m, key)
			waitCmd(cmd)
			if got := calls(t, logPath); len(got) != 1 || !strings.Contains(got[0], "mg-2") {
				t.Fatalf("the same key again ran %q, want mg-2 alone", got)
			}
		})
	}
}

// A failed issue that the reload takes out of the list must not stay counted:
// the footer would offer a selection, and the key would change the cursor's.
func TestReloadDropsASelectedIssueThatLeftTheList(t *testing.T) {
	m := bulkModel(t, "mg-1", "mg-2", "mg-3")
	selectIDs(&m, "mg-1", "mg-2")
	closed := slices.Clone(m.issues)
	closed[1].Status = data.StatusClosed
	model, _ := m.Update(data.FileChangedMsg{Issues: closed})
	m = model.(Model)
	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-1"}) || m.parade.SelectionCount() != 1 {
		t.Fatalf("selection = %v (%d counted), want mg-1 alone", got, m.parade.SelectionCount())
	}
}

func TestBulkAllSucceedKeepsTheOldMessage(t *testing.T) {
	fakeBulkBD(t)
	m := bulkModel(t, "mg-1", "mg-5")
	selectIDs(&m, "mg-1", "mg-5")
	m, cmd := bulkKey(m, "@")
	m = answer(t, m, cmd)
	if m.toast.Message != "2 issues → P2" {
		t.Fatalf("toast %q, want the unchanged success message", m.toast.Message)
	}
	if len(m.parade.Selected) != 0 {
		t.Fatalf("selection %v should be empty", m.parade.Selected)
	}
}

// slingDriver fails a sling request that names a failing issue, and records
// every request, so a caller that batches IDs shows up as one big request.
type slingDriver struct {
	resultDriver
	backend string
	fail    map[string]bool
	mu2     sync.Mutex
	reqs    []gastown.SlingRequest
}

func (d *slingDriver) Backend() string {
	if d.backend != "" {
		return d.backend
	}
	return gastown.BackendGasTown
}

func (d *slingDriver) Sling(_ context.Context, req gastown.SlingRequest) error {
	d.mu2.Lock()
	defer d.mu2.Unlock()
	d.reqs = append(d.reqs, req)
	for _, id := range req.IssueIDs {
		if d.fail[id] {
			return fmt.Errorf("no polecat for %s", id)
		}
	}
	return nil
}

func (d *slingDriver) ok() []string {
	d.mu2.Lock()
	defer d.mu2.Unlock()
	var out []string
	for _, r := range d.reqs {
		ok := true
		for _, id := range r.IssueIDs {
			ok = ok && !d.fail[id]
		}
		if ok {
			out = append(out, r.IssueIDs...)
		}
	}
	return out
}

func slingModel(t *testing.T, backend string, fail ...string) (Model, *slingDriver) {
	t.Helper()
	m := bulkModel(t, "mg-1", "mg-2", "mg-3", "mg-4", "mg-5")
	d := &slingDriver{backend: backend, fail: map[string]bool{}}
	for _, id := range fail {
		d.fail[id] = true
	}
	m.driver = d
	m.gtEnv.Available = true
	return m, d
}

func TestBulkSlingTriesEveryIssueAndNamesFailures(t *testing.T) {
	m, d := slingModel(t, "", "mg-2", "mg-4")
	selectIDs(&m, "mg-1", "mg-2", "mg-3", "mg-4", "mg-5")

	m, cmd := bulkKey(m, "a")
	m = answer(t, m, cmd)

	if got := d.ok(); !slices.Equal(got, []string{"mg-1", "mg-3", "mg-5"}) {
		t.Fatalf("dispatched %v, want mg-1, mg-3 and mg-5 to go out", got)
	}
	msg := m.toast.Message
	for _, want := range []string{"2 of 5", "mg-2", "mg-4", "no polecat"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("toast %q lacks %q", msg, want)
		}
	}
	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-2", "mg-4"}) {
		t.Fatalf("selection = %v, want mg-2 and mg-4", got)
	}
}

func TestBulkSlingOnGasCityTargetPrompt(t *testing.T) {
	m, d := slingModel(t, gastown.BackendGasCity, "mg-2")
	selectIDs(&m, "mg-2")

	m, _ = bulkKey(m, "a")
	if !m.slingTargeting {
		t.Fatal("expected the target prompt")
	}
	m.slingTargetInput.SetValue("mayor")
	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = answer(t, model.(Model), cmd)

	if len(d.reqs) != 1 {
		t.Fatalf("slung %d times, want 1", len(d.reqs))
	}
	if !strings.Contains(m.toast.Message, "1 of 1") || !strings.Contains(m.toast.Message, "mg-2") {
		t.Fatalf("toast %q should say 1 of 1 and name mg-2", m.toast.Message)
	}
	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-2"}) {
		t.Fatalf("selection = %v, want mg-2", got)
	}
}

func TestBulkSlingWithFormulaTriesEveryIssue(t *testing.T) {
	m, d := slingModel(t, "", "mg-1")
	selectIDs(&m, "mg-1", "mg-2", "mg-3")

	m, cmd := bulkKey(m, "s")
	m = answer(t, m, cmd) // the formula list opens the picker
	if !m.formulaPicking {
		t.Fatal("expected the formula picker")
	}
	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = model.(Model)
	for _, msg := range runCmd(cmd) {
		model, cmd = m.Update(msg)
		m = model.(Model)
		m = answer(t, m, cmd)
	}

	if got := d.ok(); !slices.Equal(got, []string{"mg-2", "mg-3"}) {
		t.Fatalf("dispatched %v, want mg-2 and mg-3 after mg-1 failed", got)
	}
	if !strings.Contains(m.toast.Message, "1 of 3") || !strings.Contains(m.toast.Message, "mg-1") {
		t.Fatalf("toast %q should say 1 of 3 and name mg-1", m.toast.Message)
	}
	if got := selectedIDs(m); !slices.Equal(got, []string{"mg-1"}) {
		t.Fatalf("selection = %v, want mg-1", got)
	}
}
