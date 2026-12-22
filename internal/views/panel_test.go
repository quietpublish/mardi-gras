package views

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

// Fixtures with more content than any panel size below can hold, and lines
// long enough to wrap.

func tallTownStatus() *gastown.TownStatus {
	st := &gastown.TownStatus{}
	for i := range 24 {
		st.Agents = append(st.Agents, gastown.AgentRuntime{
			Name: fmt.Sprintf("agent%02d", i), Role: "polecat", State: "working", HasWork: true,
			WorkTitle: "a long piece of work whose title runs well past the edge of a narrow panel",
		})
	}
	return st
}

func tallGasTown(w, h int) GasTown {
	g := NewGasTown(w, h)
	g.SetStatus(tallTownStatus(), gastown.Env{Available: true})
	var convoys []gastown.ConvoyDetail
	for i := range 6 {
		convoys = append(convoys, gastown.ConvoyDetail{ID: fmt.Sprintf("cv-%d", i), Title: fmt.Sprintf("Convoy %d", i), Status: "open", Total: 4, Completed: 1})
	}
	g.SetConvoyDetails(convoys)
	var mail []gastown.MailMessage
	for i := range 8 {
		mail = append(mail, gastown.MailMessage{ID: fmt.Sprintf("m-%d", i), From: "witness", Subject: fmt.Sprintf("Subject number %d", i), Body: "body text that is long enough to need wrapping in a narrow panel, surely"})
	}
	g.SetMailMessages(mail)
	return g
}

func tallProblems(w, h int) Problems {
	p := NewProblems(w, h)
	var probs []gastown.Problem
	for i := range 14 {
		probs = append(probs, gastown.Problem{Type: "stalled", Severity: "warn", Agent: gastown.AgentRuntime{Name: fmt.Sprintf("agent%02d", i)},
			Detail: fmt.Sprintf("problem %02d: an agent has been stalled on its issue for a very long time indeed", i)})
	}
	p.SetProblems(probs)
	return p
}

func tallDoctor(w, h int) Doctor {
	d := NewDoctor(w, h)
	res := &data.DoctorResult{Summary: "3 errors"}
	for i := range 16 {
		res.Diagnostics = append(res.Diagnostics, data.DoctorDiagnostic{Name: fmt.Sprintf("check-%02d", i), Status: "error", Category: "Core System",
			Explanation: "an explanation long enough that it wraps across more than one row of the panel", Commands: []string{"bd doctor --fix"}})
	}
	d.SetResult(res)
	return d
}

func tallTranscript(w, h int) CodexTranscript {
	c := NewCodexTranscript(w, h)
	st := &CodexTranscriptState{IssueID: "mg-001", Status: "running", StartAt: time.Now()}
	for i := range 60 {
		st.AppendEntry(CodexTranscriptEntry{At: time.Now(), Kind: "agent", Title: fmt.Sprintf("entry %02d", i),
			Body: "a body that is long enough to wrap onto a second row in a narrow transcript panel"})
	}
	c.SetState(st)
	return c
}

// Every right-hand panel renders exactly its height and no wider than its
// width, however much it has to show. They used to grow to fit their
// content (mg-bfy.8: at height 20, Problems was 48 rows and the Codex
// transcript 90), pushing the footer off the screen.
func TestRightPanelsFitTheirSize(t *testing.T) {
	panels := map[string]func(w, h int) string{
		"gastown":    func(w, h int) string { return tallGasTown(w, h).View() },
		"problems":   func(w, h int) string { return tallProblems(w, h).View() },
		"doctor":     func(w, h int) string { return tallDoctor(w, h).View() },
		"transcript": func(w, h int) string { return tallTranscript(w, h).View() },
		"changes": func(w, h int) string {
			c := NewChanges(w, h)
			var recs []data.JournalRecord
			for i := range 40 {
				recs = append(recs, data.JournalRecord{Seq: int64(i), Op: "update", IssueID: fmt.Sprintf("mg-%03d", i)})
			}
			c.SetRecords(recs, nil, "")
			return c.View()
		},
		"detail": func(w, h int) string {
			issue := data.Issue{ID: "mg-001", Title: "A title", Status: data.StatusOpen, Description: strings.Repeat("A long description line. ", 80)}
			d := NewDetail(w, h, []data.Issue{issue})
			d.SetIssue(&issue)
			return d.View()
		},
	}
	sizes := []struct{ w, h int }{{40, 8}, {60, 20}, {100, 20}, {140, 45}}
	for name, render := range panels {
		for _, sz := range sizes {
			out := render(sz.w, sz.h)
			if got := lipgloss.Height(out); got != sz.h {
				t.Errorf("%s at %dx%d: %d rows, want %d", name, sz.w, sz.h, got, sz.h)
			}
			for i, line := range strings.Split(out, "\n") {
				if lw := ansi.StringWidth(line); lw > sz.w {
					t.Errorf("%s at %dx%d: row %d is %d wide", name, sz.w, sz.h, i, lw)
					break
				}
			}
		}
	}
}

func visible(out, s string) bool { return strings.Contains(ansi.Strip(out), s) }

// The selected item stays on screen with the key hints below it, in every
// Gas Town section. Only the agent list used to scroll, by a guessed row
// count; a convoy or message cursor could move below the fold (mg-bfy.8).
func TestGasTownKeepsCursorAndHintsOnScreen(t *testing.T) {
	g := tallGasTown(100, 20)

	g.section, g.agentCursor = SectionAgents, 23
	if out := g.View(); !visible(out, "agent23") || !visible(out, "tab section") {
		t.Errorf("agents: last agent or hints off screen:\n%s", ansi.Strip(out))
	}
	g.section, g.convoyCursor = SectionConvoys, 5
	if out := g.View(); !visible(out, "Convoy 5") || !visible(out, "tab section") {
		t.Errorf("convoys: last convoy or hints off screen:\n%s", ansi.Strip(out))
	}
	g.section, g.mailCursor = SectionMail, 7
	if out := g.View(); !visible(out, "Subject number 7") || !visible(out, "tab section") {
		t.Errorf("mail: last message or hints off screen:\n%s", ansi.Strip(out))
	}
	g.section, g.agentCursor = SectionAgents, 0
	if out := g.View(); !visible(out, "GAS TOWN") || !visible(out, "agent00") {
		t.Errorf("agents at the top: header or first agent off screen:\n%s", ansi.Strip(out))
	}
}

func TestProblemsAndDoctorKeepCursorOnScreen(t *testing.T) {
	p := tallProblems(100, 20)
	p.cursor = 13
	if out := p.View(); !visible(out, "problem 13") || !visible(out, "enter go to issue") {
		t.Errorf("problems: last problem or hints off screen:\n%s", ansi.Strip(out))
	}
	d := tallDoctor(100, 20)
	d.cursor = 15
	if out := d.View(); !visible(out, "check-15") || !visible(out, "D close") {
		t.Errorf("doctor: last check or hints off screen:\n%s", ansi.Strip(out))
	}
}

// The transcript keeps its header and hints and shows the newest entry.
func TestTranscriptShowsNewestEntryUnderItsHeader(t *testing.T) {
	out := tallTranscript(100, 20).View()
	for _, want := range []string{"CODEX", "entry 59", "K stop session"} {
		if !visible(out, want) {
			t.Errorf("transcript lacks %q:\n%s", want, ansi.Strip(out))
		}
	}
}

func TestFitPanelWindowsToTheSelection(t *testing.T) {
	body := []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}
	cases := []struct {
		from, to int
		want     string
	}{
		{-1, -1, "0\n1\n2\n3\nhint"}, // nothing selected: the top
		{2, 2, "0\n1\n2\n3\nhint"},   // already on screen: no scroll
		{7, 7, "4\n5\n6\n7\nhint"},   // below the fold: just enough to show it
		{6, 9, "6\n7\n8\n9\nhint"},   // a block: all of it
		{5, 9, "5\n6\n7\n8\nhint"},   // taller than the room: its top wins
	}
	for _, c := range cases {
		if got := fitPanel(body, c.from, c.to, []string{"hint"}, 10, 5); got != c.want {
			t.Errorf("fitPanel(from=%d, to=%d) = %q, want %q", c.from, c.to, got, c.want)
		}
	}
}
