package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/components"
)

// The right-hand pane draws one panel at a time, so every way of opening the
// orchestrator panel has to close whichever one is there.
func TestOpeningGasTownReplacesTheOpenPanel(t *testing.T) {
	panels := map[string]tea.KeyPressMsg{
		"Problems": {Code: 'p', Text: "p"},
		"Doctor":   {Code: 'D', Text: "D"},
		"Changes":  {Code: 'E', Text: "E"},
		"Codex":    {Code: 'M', Text: "M"},
	}
	openers := map[string]func(Model) (tea.Model, tea.Cmd){
		"ctrl+g": func(m Model) (tea.Model, tea.Cmd) {
			return m.Update(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
		},
		"palette toggle": func(m Model) (tea.Model, tea.Cmd) {
			return m.Update(components.PaletteResult{Action: components.ActionToggleGasTown})
		},
		"palette layout": func(m Model) (tea.Model, tea.Cmd) {
			return m.Update(components.PaletteResult{Action: components.ActionCycleLayout})
		},
	}

	for panel, key := range panels {
		for opener, open := range openers {
			t.Run(panel+"/"+opener, func(t *testing.T) {
				m := initModel(t)
				m.gtEnv.Available = true
				model, _ := m.Update(key)
				m = model.(Model)
				if !m.showProblems && !m.showDoctor && !m.showChanges && !m.showCodex {
					t.Fatalf("%s did not open", panel)
				}

				model, cmd := open(m)
				m = model.(Model)
				if got, want := m.View().Content, gasTownOnly(t, m).View().Content; got != want {
					t.Errorf("Gas Town is not the panel on screen:\n%s", got)
				}
				if m.showProblems || m.showDoctor || m.showChanges || m.showCodex {
					t.Errorf("%s is still open under Gas Town", panel)
				}
				if cmd == nil {
					t.Error("Gas Town opened without fetching its data")
				}
			})
		}
	}
}

// gasTownOnly is m with every other panel closed.
func gasTownOnly(t *testing.T, m Model) Model {
	t.Helper()
	if !m.showGasTown {
		t.Fatal("Gas Town did not open")
	}
	m.showProblems, m.showDoctor, m.showChanges, m.showCodex = false, false, false, false
	return m
}

func TestPaletteTogglesGasTownClosed(t *testing.T) {
	m := initModel(t)
	m.gtEnv.Available = true
	toggle := components.PaletteResult{Action: components.ActionToggleGasTown}
	model, _ := m.Update(toggle)
	model, _ = model.Update(toggle)
	if model.(Model).showGasTown {
		t.Error("the second toggle should close Gas Town")
	}
}
