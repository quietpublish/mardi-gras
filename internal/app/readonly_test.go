package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
)

// With issues read from a JSONL file, every write entry point refuses: a write would land in
// whatever workspace the process sits in, not the file on screen (mg-bfy.7).
func TestReadOnlySourceRefusesWrites(t *testing.T) {
	issues := []data.Issue{testIssue("mg-1", data.StatusOpen)}
	src := data.Source{Mode: data.SourceJSONL, Path: "/elsewhere/.beads/issues.jsonl", Explicit: true}
	base := New(issues, src, data.DefaultBlockingTypes)
	model, _ := base.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	base = model.(Model)

	writes := map[string]func(m Model) (tea.Model, tea.Cmd){
		"claim (1)":       func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: '1', Text: "1"}) },
		"reopen (2)":      func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: '2', Text: "2"}) },
		"close (3)":       func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: '3', Text: "3"}) },
		"priority (!)":    func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: '!', Text: "!"}) },
		"new (N)":         func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: 'N', Text: "N"}) },
		"edit (e)":        func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: 'e', Text: "e"}) },
		"comment (r)":     func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: 'r', Text: "r"}) },
		"assign (y)":      func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: 'y', Text: "y"}) },
		"label (t)":       func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: 't', Text: "t"}) },
		"link (l)":        func(m Model) (tea.Model, tea.Cmd) { return m.handleKey(tea.KeyPressMsg{Code: 'l', Text: "l"}) },
		"palette new":     func(m Model) (tea.Model, tea.Cmd) { return m.executePaletteAction(components.ActionNewIssue) },
		"palette note":    func(m Model) (tea.Model, tea.Cmd) { return m.executePaletteAction(components.ActionAddNote) },
		"palette cascade": func(m Model) (tea.Model, tea.Cmd) { return m.executePaletteAction(components.ActionCascadeClose) },
		"palette prune":   func(m Model) (tea.Model, tea.Cmd) { return m.executePaletteAction(components.ActionPruneClosed) },
	}
	for name, write := range writes {
		model, _ := write(base)
		got := model.(Model)
		if !strings.HasPrefix(got.toast.Message, "Read-only") {
			t.Errorf("%s: toast %q, want a read-only refusal", name, got.toast.Message)
		}
		if got.creating || got.editing || got.qaMode != "" {
			t.Errorf("%s: opened a writer (creating %v, editing %v, prompt %q)", name, got.creating, got.editing, got.qaMode)
		}
	}
}

// After falling back from bd list, the refusal says why.
func TestReadOnlySourceEdgeCaseFallbackSaysWhy(t *testing.T) {
	m := New([]data.Issue{testIssue("mg-1", data.StatusOpen)}, data.Source{Mode: data.SourceJSONL, Path: "/p/.beads/issues.jsonl"}, data.DefaultBlockingTypes)
	if _, ro := m.refuseReadOnly(); !ro || !strings.Contains(m.toast.Message, "bd list is unavailable") {
		t.Fatalf("toast %q, want the fallback reason", m.toast.Message)
	}
	cli := New(nil, data.Source{Mode: data.SourceCLI, ProjectDir: t.TempDir()}, data.DefaultBlockingTypes)
	if _, ro := cli.refuseReadOnly(); ro {
		t.Fatal("a bd list source must stay writable")
	}
}
