package app

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/matt-wright86/mardi-gras/internal/data"
)

// errGatewayRefusal is bd's gateway-owned schema refusal as prose, which
// data.SchemaSkewHint recognises without a structured payload.
var errGatewayRefusal = errors.New("bd update: database schema v66 is behind this bd (v74) and the gateway server owns its schema")

// A write bd refuses over a schema change points at D, and D shows bd's
// options; the toast's one row used to carry only the first line of the error
// (mg-bfy.10).
func TestSchemaRefusalOnWriteGoesToDoctor(t *testing.T) {
	m := New([]data.Issue{testIssue("mg-1", data.StatusOpen)}, data.Source{}, data.DefaultBlockingTypes)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	model, _ = model.(Model).Update(mutateResultMsg{issueID: "mg-1", action: "claimed", err: errGatewayRefusal})
	got := model.(Model)
	if !strings.Contains(got.toast.Message, "press D") {
		t.Fatalf("toast %q, want it to point at D", got.toast.Message)
	}
	view := ansi.Strip(got.doctor.View())
	if !strings.Contains(view, "BD REFUSED A SCHEMA CHANGE") || !strings.Contains(view, "Choose one") {
		t.Fatalf("doctor panel lacks the refusal and its options:\n%s", view)
	}
	if got.refusalFromLoad {
		t.Fatal("a write refusal must not be cleared by the next load")
	}
}

// A load bd refuses does the same, on any failure of the streak, and the next
// successful load clears it.
func TestSchemaRefusalOnLoadClearsWhenBdReadsAgain(t *testing.T) {
	m := newJSONLRefreshModel(t, []data.Issue{testIssue("a", data.StatusOpen)})
	m.requestRefresh()
	model, _ := m.Update(refreshResultMsg{gen: m.refresh.fetchGen, msg: data.FileWatchErrorMsg{Err: errors.New("dolt is down")}})
	m = model.(Model)
	m.requestRefresh()
	model, _ = m.Update(refreshResultMsg{gen: m.refresh.fetchGen, msg: data.FileWatchErrorMsg{Err: errGatewayRefusal}})
	m = model.(Model)
	if !m.doctor.HasRefusal() || !m.refusalFromLoad {
		t.Fatal("a refusal after an earlier failure must still reach the doctor panel")
	}
	m.requestRefresh()
	model, _ = m.Update(refreshResultMsg{gen: m.refresh.fetchGen, msg: data.FileChangedMsg{Issues: []data.Issue{testIssue("a", data.StatusOpen)}}})
	if model.(Model).doctor.HasRefusal() {
		t.Fatal("a successful load should clear the load refusal")
	}
}
