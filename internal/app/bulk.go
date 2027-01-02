package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

// A key pressed over a multi-selection (status, priority, close, sling) tries
// every selected issue on its own. The ones that fail are reported together in
// one message that names them, and are selected again so the same key retries
// just them.

// bulkFailure is one issue of a selection that a key press did not get done.
type bulkFailure struct {
	id  string
	err error
}

func (f bulkFailure) changedElsewhere() bool {
	return errors.Is(f.err, data.ErrChangedElsewhere)
}

// bulkIssue is a selected issue as mg showed it when the key was pressed. The
// work runs later, off the update loop, and must not read the live issue.
type bulkIssue struct {
	id       string
	status   data.Status
	priority data.Priority
}

func snapshotSelection(selected []*data.Issue) []bulkIssue {
	out := make([]bulkIssue, len(selected))
	for i, iss := range selected {
		out[i] = bulkIssue{id: iss.ID, status: iss.Status, priority: iss.Priority}
	}
	return out
}

func issueIDs(issues []bulkIssue) []string {
	ids := make([]string, len(issues))
	for i, iss := range issues {
		ids[i] = iss.id
	}
	return ids
}

// bulkMutateCmd runs do on every selected issue that skip does not pass over
// (one mg already shows as asked counts as done), whatever happens to the ones
// before it. With nothing failed it answers as it always has, for "N issues".
func bulkMutateCmd(action string, issues []bulkIssue, skip func(bulkIssue) bool, do func(bulkIssue) error) tea.Cmd {
	return func() tea.Msg {
		var failed []bulkFailure
		for _, iss := range issues {
			if skip(iss) {
				continue
			}
			if err := do(iss); err != nil {
				failed = append(failed, bulkFailure{id: iss.id, err: err})
			}
		}
		msg := mutateResultMsg{issueID: fmt.Sprintf("%d issues", len(issues)), action: action}
		if len(failed) > 0 {
			msg.ids = issueIDs(issues)
			msg.failed = failed
		}
		return msg
	}
}

// slingEach dispatches each issue in its own request, so one that fails does
// not stop the ones after it, and returns the ones that failed.
func slingEach(driver gastown.Driver, ids []string, base gastown.SlingRequest) []bulkFailure {
	var failed []bulkFailure
	for _, id := range ids {
		req := base
		req.IssueIDs = []string{id}
		if err := driver.Sling(context.Background(), req); err != nil {
			failed = append(failed, bulkFailure{id: id, err: err})
		}
	}
	return failed
}

// bulkReport is what a multi-selection key press did not get done.
type bulkReport struct {
	action string   // what was asked, e.g. "in_progress"
	ids    []string // the whole selection
	failed []bulkFailure
	sling  bool // a dispatch, not a bd write
}

// bulkFailureText is the one message for a partly or wholly failed selection.
// It leads with how many were not done and which, because the toast is one
// row and cuts what does not fit; the reason follows.
func bulkFailureText(r bulkReport, refused bool) string {
	var elsewhere, other []bulkFailure
	names := make([]string, len(r.failed))
	for i, f := range r.failed {
		names[i] = f.id
		if f.changedElsewhere() {
			elsewhere = append(elsewhere, f)
		} else {
			other = append(other, f)
		}
	}
	text := fmt.Sprintf("%d of %d not done", len(r.failed), len(r.ids))
	if refused {
		text += " (press D: schema change)"
	}
	text += ": " + strings.Join(names, ", ")
	switch {
	case len(other) == 0:
		return text + fmt.Sprintf(" — changed elsewhere, %s not saved, reloaded", r.action)
	case len(elsewhere) == 0:
		return text + " — " + bulkReason(other[0].err)
	}
	ids := make([]string, len(elsewhere))
	for i, f := range elsewhere {
		ids[i] = f.id
	}
	return text + " — " + strings.Join(ids, ", ") + " changed elsewhere, reloaded; " + bulkReason(other[0].err)
}

func bulkReason(err error) string {
	if data.SchemaSkewHint(err) != "" {
		return "bd refused: a schema change needs your decision"
	}
	return err.Error()
}

// bulkFailed reports a selection that did not all go through: one toast, the
// failed issues selected again (unless the user has selected something else
// since), and whatever did go through shown as it is when nothing fails.
func (m Model) bulkFailed(r bulkReport) (tea.Model, tea.Cmd) {
	refused, anyOther := false, false
	for _, f := range r.failed {
		if !f.changedElsewhere() {
			anyOther = true
		}
		// D shows one refusal; the first is the one it keeps.
		if !refused && m.noteSchemaRefusal(f.err, false) {
			refused = true
		}
	}
	level := components.ToastWarn
	if anyOther {
		level = components.ToastError
	}
	toast, toastCmd := components.ShowToast(bulkFailureText(r, refused), level, toastDuration)
	m.toast = toast
	m.reselect(r.failed)

	failedSet := make(map[string]bool, len(r.failed))
	elsewhere := 0
	for _, f := range r.failed {
		failedSet[f.id] = true
		if f.changedElsewhere() {
			elsewhere++
		}
	}
	var done []string
	for _, id := range r.ids {
		if !failedSet[id] {
			done = append(done, id)
		}
	}

	cmds := []tea.Cmd{toastCmd}
	if r.sling {
		if len(done) > 0 {
			cmds = append(cmds, m.gatedPollAgentState())
		}
		return m, tea.Batch(cmds...)
	}
	if len(done) > 0 || elsewhere > 0 {
		m.lastFileMod = time.Time{}
		cmds = append(cmds, m.refreshAfterBulk(done))
	}
	return m, tea.Batch(cmds...)
}

// reselect selects the failed issues again so the same key retries them. It
// leaves a selection the user made in the meantime alone.
func (m *Model) reselect(failed []bulkFailure) {
	if m.parade.SelectionCount() > 0 {
		return
	}
	ids := make(map[string]bool, len(failed))
	for _, f := range failed {
		ids[f.id] = true
	}
	m.parade.SelectListed(ids)
}
