package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
	"github.com/matt-wright86/mardi-gras/internal/views"
)

func gasCityModel(t *testing.T) Model {
	t.Helper()
	m := setupModel(t)
	gc, err := gastown.NewGCDriver("http://127.0.0.1:1", "c")
	if err != nil {
		t.Fatalf("NewGCDriver: %v", err)
	}
	m.driver = gc
	return m
}

func wantUnavailableToast(t *testing.T, what string, m Model) {
	t.Helper()
	if m.toast.Level != components.ToastWarn || !strings.Contains(m.toast.Message, "isn't available on Gas City") {
		t.Fatalf("%s: toast %q (level %v), want a warning that Gas City can't", what, m.toast.Message, m.toast.Level)
	}
}

// Gas City answers these with ErrUnsupported. mg now says so up front
// instead of sending the request and showing the error (mg-bfy.15).
func TestGasCityRefusesUnsupportedOps(t *testing.T) {
	m := gasCityModel(t)
	m.activeAgents[m.parade.SelectedIssue.ID] = "Toast"
	model, _ := m.Update(tea.KeyPressMsg{Code: 'A', Text: "A"})
	wantUnavailableToast(t, "A (unsling)", model.(Model))

	model, _ = gasCityModel(t).cascadeCloseIssue()
	wantUnavailableToast(t, "cascade close", model.(Model))

	for _, a := range []views.ActionType{views.ActionConvoyLand, views.ActionConvoyWatch, views.ActionConvoyUnwatch, views.ActionHandoff} {
		model, _ = gasCityModel(t).handleGasTownAction(views.GasTownActionMsg{Type: a, ConvoyID: "cv-1"})
		wantUnavailableToast(t, string(a), model.(Model))
	}

	if cmd := gasCityModel(t).fetchMoleculeDAG("open-1"); cmd != nil {
		t.Fatal("fetchMoleculeDAG on Gas City returned a fetch; want none")
	}
}

// Gas Town still runs them: the gate must not catch a backend that can.
func TestGasTownRunsGatedOps(t *testing.T) {
	m := setupModel(t)
	m.driver = gastown.NewGTDriver()
	for _, a := range []views.ActionType{views.ActionConvoyLand, views.ActionConvoyWatch, views.ActionConvoyUnwatch} {
		model, cmd := m.handleGasTownAction(views.GasTownActionMsg{Type: a, ConvoyID: "cv-1"})
		if cmd == nil || strings.Contains(model.(Model).toast.Message, "isn't available") {
			t.Fatalf("%s on Gas Town: cmd=%v toast=%q, want the request sent", a, cmd != nil, model.(Model).toast.Message)
		}
	}
	if m.fetchMoleculeDAG("open-1") == nil {
		t.Fatal("fetchMoleculeDAG on Gas Town returned nil; want a fetch")
	}
}

// Init launches the first orchestrator poll whenever orchestratorAvailable(),
// so New must close the in-flight gate on the same condition. It keyed on
// MG_GC_API alone, so Gas City picked from evidence (gc on PATH, no gt)
// started with the gate open and a tick could poll on top of Init's
// (mg-bfy.15).
func TestNewGatesFirstPollForGasCityByEvidence(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gc"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir()) // no ~/.gc/supervisor.log to discover
	for _, k := range []string{"MG_GC_API", "MG_GC_CITY", "GT_ROLE", "GT_RIG", "GT_SCOPE", "GT_POLECAT", "GT_CREW"} {
		t.Setenv(k, "")
	}
	t.Chdir(t.TempDir()) // no city.toml above

	m := New([]data.Issue{testIssue("open-1", data.StatusOpen)}, data.Source{}, data.DefaultBlockingTypes)
	if m.driver.Backend() != gastown.BackendGasCity {
		t.Fatalf("driver is %q; want Gas City from a gc-only PATH", m.driver.Backend())
	}
	if !m.gtPollInFlight {
		t.Fatal("gtPollInFlight = false on Gas City picked by evidence; Init's poll is ungated")
	}
}
