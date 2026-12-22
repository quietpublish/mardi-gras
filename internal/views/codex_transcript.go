package views

import (
	"encoding/json"
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/matt-wright86/mardi-gras/internal/codexapp"
	"github.com/matt-wright86/mardi-gras/internal/ui"
)

// CodexTranscriptEntry is one rendered row of the live codex transcript.
// Entries are appended as codex/event notifications arrive and rendered in
// arrival order.
type CodexTranscriptEntry struct {
	At    time.Time
	Kind  string // "agent", "user", "exec", "tool", "search", "patch", "task", "error", "info"
	Title string
	Body  string // optional multi-line body (wrapped on render)
	Error bool
}

// CodexTranscriptState is the rendered state for one issue's session.
type CodexTranscriptState struct {
	IssueID  string
	ThreadID string
	Model    string
	Cwd      string
	Status   string // "running", "done", "errored", "canceled"
	Entries  []CodexTranscriptEntry
	StartAt  time.Time
	EndAt    time.Time
	// TurnStartAt is the start time of the current turn (initial or reply).
	// Reset on each codex-reply dispatch so the status-line elapsed timer
	// reflects per-turn duration rather than total session lifetime.
	TurnStartAt time.Time
}

// maxTranscriptEntries caps Entries to prevent unbounded growth over long
// codex sessions. The view only renders a screen-height tail, so older
// entries are not visible — we drop them rather than retain forever.
const maxTranscriptEntries = 500

// AppendEntry appends e and trims Entries to the most recent
// maxTranscriptEntries by dropping the oldest in batches. Exported because
// codexDoneMsg handling in internal/app appends synthesized "final" /
// "error" entries that also need bounded growth.
func (s *CodexTranscriptState) AppendEntry(e CodexTranscriptEntry) {
	s.Entries = append(s.Entries, e)
	if overflow := len(s.Entries) - maxTranscriptEntries; overflow > 0 {
		s.Entries = append(s.Entries[:0], s.Entries[overflow:]...)
	}
}

// CodexTranscript renders the right-pane overlay showing live agent state.
type CodexTranscript struct {
	width  int
	height int
	state  *CodexTranscriptState
	// With no state: the selected issue, and why codex cannot start (empty
	// when it can), for the "how to start one" placeholder.
	idleIssue        string
	codexUnavailable string
	// A saved session offered for resume (empty when there is none), and a
	// one-line note about the last attempt to use it.
	resumeThread  string
	resumeStarted time.Time
	notice        string
}

// NewCodexTranscript constructs a transcript view with the given dimensions.
func NewCodexTranscript(w, h int) CodexTranscript {
	return CodexTranscript{width: w, height: h}
}

// SetSize updates dimensions.
func (c *CodexTranscript) SetSize(w, h int) {
	c.width = w
	c.height = h
}

// SetState swaps the underlying transcript state pointer. Passing nil renders
// an empty "no active session" placeholder.
func (c *CodexTranscript) SetState(s *CodexTranscriptState) { c.state = s }

// SetIdle describes the placeholder shown when the selected issue has no
// session: which issue, and why codex cannot start ("" when it can).
func (c *CodexTranscript) SetIdle(issueID, unavailable string) {
	c.idleIssue = issueID
	c.codexUnavailable = unavailable
	c.resumeThread = ""
	c.notice = ""
}

// SetResumable describes the placeholder shown when the selected issue has no
// live session but a saved one: the transcript offers to resume it.
func (c *CodexTranscript) SetResumable(issueID, threadID string, startedAt time.Time) {
	c.idleIssue = issueID
	c.codexUnavailable = ""
	c.resumeThread = threadID
	c.resumeStarted = startedAt
	c.notice = ""
}

// SetNotice sets a line shown under the placeholder (why a resume did not
// happen). SetIdle and SetResumable clear it.
func (c *CodexTranscript) SetNotice(s string) { c.notice = s }

// Update is a no-op for now; the transcript view is read-only. Future work
// will add scrolling, copy, and a kill keybind.
func (c CodexTranscript) Update(_ tea.Msg) (CodexTranscript, tea.Cmd) { return c, nil }

// View renders the transcript inside ui.DetailBorder.
func (c CodexTranscript) View() string {
	return ui.DetailBorder.Width(c.width).Height(c.height).Render(c.fitted())
}

// fitted lays the transcript out in the panel's height. The header and the
// key hints stay put; the entries between them keep their newest lines, the
// live end you are watching. Entry wrapping made it outgrow the screen and
// push the hints off (mg-bfy.8).
func (c CodexTranscript) fitted() string {
	w := max(c.width-2, 1)
	if c.state == nil {
		return fitPanel(strings.Split(c.body(), "\n"), -1, -1, nil, w, c.height)
	}
	head, entries, foot := c.liveParts()
	headRows, footRows := wrapRows(head, w), wrapRows(foot, w)
	room := c.height - len(headRows) - len(footRows)
	if room < 1 {
		all := append(append(head, entries...), foot...)
		return fitPanel(all, len(all)-1, len(all)-1, nil, w, c.height)
	}
	last := len(entries) - 1
	mid := fitPanel(entries, last, last, nil, w, room)
	rows := make([]string, 0, c.height)
	rows = append(rows, headRows...)
	rows = append(rows, strings.Split(mid, "\n")...)
	rows = append(rows, footRows...)
	return strings.Join(rows, "\n")
}

func (c CodexTranscript) body() string {
	header := lipgloss.NewStyle().Bold(true).Foreground(ui.BrightGold).Render("CODEX")

	if c.state == nil {
		dim := lipgloss.NewStyle().Foreground(ui.Dim)
		target := "the selected issue"
		if c.idleIssue != "" {
			target = c.idleIssue
		}
		note := ""
		if c.notice != "" {
			note = "\n\n" + lipgloss.NewStyle().Foreground(ui.Muted).Render(c.notice)
		}
		if c.resumeThread != "" {
			short := c.resumeThread
			if len(short) > 8 {
				short = short[:8]
			}
			when := ""
			if !c.resumeStarted.IsZero() {
				when = ", started " + c.resumeStarted.Format("Jan 2 15:04")
			}
			return header + "\n\n" + dim.Render("Saved Codex session for "+target+" (thread "+short+when+").\nResuming shows the earlier conversation; replies continue\nthe same thread. Nothing runs until you press enter.") +
				note + "\n\n" + dim.Render("  enter resume  n new session  K forget  M close  esc back")
		}
		if c.codexUnavailable != "" {
			return header + "\n\n" + dim.Render("No Codex session for "+target+".\nCannot start one: "+c.codexUnavailable+".") +
				note + "\n\n" + dim.Render("  M close  esc back")
		}
		return header + "\n\n" + dim.Render("No Codex session for "+target+".\nStarting one runs codex app-server on this issue in the\nproject directory; it asks here before running commands.") +
			note + "\n\n" + dim.Render("  enter start session  M close  esc back")
	}

	head, entries, foot := c.liveParts()
	return strings.Join(append(append(head, entries...), foot...), "\n")
}

// liveParts is a live session's transcript: the header lines, the entries,
// and the key hints.
func (c CodexTranscript) liveParts() (head, entries, foot []string) {
	header := lipgloss.NewStyle().Bold(true).Foreground(ui.BrightGold).Render("CODEX")
	head = []string{header, c.metaLine(), c.statusLine(), ""}

	if len(c.state.Entries) == 0 {
		entries = []string{lipgloss.NewStyle().Foreground(ui.Dim).Render("waiting for first event...")}
	} else {
		// Render only the newest entries that could fit; fitted() trims
		// the rest once wrapping is known.
		entries = c.renderEntries(max(c.height-6, 5))
	}

	hint := lipgloss.NewStyle().Foreground(ui.Dim).Render(c.hint())
	return head, entries, []string{"", hint}
}

// hint lists the keys that act on the session in its current state.
func (c CodexTranscript) hint() string {
	switch c.state.Status {
	case "errored", "canceled":
		return "  enter new session  M close  esc back"
	case "done":
		return "  r reply  K stop session  M close  esc back"
	default:
		return "  K stop session  M close  esc back"
	}
}

func (c CodexTranscript) metaLine() string {
	st := c.state
	parts := []string{}
	if st.IssueID != "" {
		parts = append(parts, lipgloss.NewStyle().Foreground(ui.Light).Render(st.IssueID))
	}
	if st.Model != "" {
		parts = append(parts, lipgloss.NewStyle().Foreground(ui.Muted).Render(st.Model))
	}
	if st.ThreadID != "" {
		short := st.ThreadID
		if len(short) > 8 {
			short = short[:8]
		}
		parts = append(parts, lipgloss.NewStyle().Foreground(ui.Dim).Render("thread "+short))
	}
	return strings.Join(parts, "  ")
}

func (c CodexTranscript) statusLine() string {
	st := c.state
	var sym, label string
	var style lipgloss.Style
	switch st.Status {
	case "done":
		sym = ui.SymWorking
		label = "complete"
		style = lipgloss.NewStyle().Foreground(ui.BrightGreen)
	case "errored":
		sym = ui.SymStalled
		label = "errored"
		style = lipgloss.NewStyle().Foreground(ui.StatusStalled)
	case "canceled":
		sym = ui.SymStalled
		label = "canceled"
		style = lipgloss.NewStyle().Foreground(ui.Muted)
	default:
		sym = ui.SymWorking
		label = "running"
		style = lipgloss.NewStyle().Foreground(ui.BrightGold)
	}
	elapsed := ""
	// Prefer per-turn timing when a reply is in flight; fall back to total
	// session lifetime otherwise.
	startRef := st.StartAt
	if !st.TurnStartAt.IsZero() && st.Status == "running" {
		startRef = st.TurnStartAt
	}
	if !startRef.IsZero() {
		end := st.EndAt
		if end.IsZero() || st.Status == "running" {
			end = time.Now()
		}
		elapsed = fmt.Sprintf("  (%s)", end.Sub(startRef).Truncate(time.Second))
	}
	return style.Render(sym+" "+label) + lipgloss.NewStyle().Foreground(ui.Dim).Render(elapsed)
}

func (c CodexTranscript) renderEntries(budget int) []string {
	entries := c.state.Entries
	// Take last `budget` entries — naive line budget; entries may take more
	// than one line each but this is close enough until we add a viewport.
	start := 0
	if len(entries) > budget {
		start = len(entries) - budget
	}
	var lines []string
	for _, e := range entries[start:] {
		lines = append(lines, c.renderEntry(e)...)
	}
	return lines
}

func (c CodexTranscript) renderEntry(e CodexTranscriptEntry) []string {
	ts := lipgloss.NewStyle().Foreground(ui.Dim).Render(e.At.Format("15:04:05"))
	icon, fg := iconFor(e.Kind, e.Error)
	titleStyle := lipgloss.NewStyle().Foreground(fg)
	line := fmt.Sprintf("%s %s %s", ts, titleStyle.Render(icon), e.Title)
	out := []string{line}
	if e.Body != "" {
		bodyStyle := lipgloss.NewStyle().Foreground(ui.Light)
		body := e.Body
		// Truncate very long bodies — full body is in transcript state but
		// rendering 10k lines kills the TUI.
		if len(body) > 800 {
			body = body[:800] + "…"
		}
		for ln := range strings.SplitSeq(body, "\n") {
			out = append(out, "    "+bodyStyle.Render(ln))
		}
	}
	return out
}

func iconFor(kind string, isError bool) (string, color.Color) {
	if isError {
		return ui.SymStalled, ui.StatusStalled
	}
	switch kind {
	case "agent":
		return "▶", ui.BrightGold
	case "user":
		return "◀", ui.Muted
	case "exec":
		return "$", ui.Light
	case "tool":
		return "→", ui.BrightGold
	case "search":
		return "?", ui.Muted
	case "patch":
		return "±", ui.BrightGreen
	case "task":
		return "─", ui.Dim
	case "info":
		return "·", ui.Dim
	default:
		return "·", ui.Dim
	}
}

// AppendEvent converts a CodexEvent into a transcript entry, mutating state.
// Returns true if the event was actually appended (i.e. it was one of the
// display-relevant kinds). Unrecognized events are dropped — they remain
// available via the raw stream for future expansion.
func (s *CodexTranscriptState) AppendEvent(ev codexapp.CodexEvent) bool {
	now := time.Now()
	if !ev.At.IsZero() {
		now = ev.At // replayed from a saved thread: when it happened
	}
	switch ev.EventType() {
	case "session_configured":
		var sc codexapp.SessionConfiguredEvent
		_ = json.Unmarshal(ev.Msg, &sc)
		if s.ThreadID == "" {
			s.ThreadID = sc.ThreadID
		}
		s.Model = sc.Model
		s.Cwd = sc.Cwd
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "info",
			Title: fmt.Sprintf("session ready  %s  %s", sc.Model, sc.ApprovalPolicy),
		})
		return true
	case "task_started":
		var ts codexapp.TaskStartedEvent
		_ = json.Unmarshal(ev.Msg, &ts)
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "task",
			Title: "turn " + ts.TurnID + " started",
		})
		return true
	case "task_complete":
		var tc codexapp.TaskCompleteEvent
		_ = json.Unmarshal(ev.Msg, &tc)
		title := "turn complete"
		switch tc.Status {
		case "interrupted":
			title = "turn interrupted"
		case "failed":
			title = "turn failed"
		}
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "task",
			Title: title,
			Error: tc.Status == "failed",
		})
		return true
	case "agent_message":
		var am codexapp.AgentMessageEvent
		_ = json.Unmarshal(ev.Msg, &am)
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "agent",
			Title: firstLine(am.Message),
			Body:  remainder(am.Message),
		})
		return true
	case "user_message":
		var um codexapp.UserMessageEvent
		_ = json.Unmarshal(ev.Msg, &um)
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "user",
			Title: firstLine(um.Message),
		})
		return true
	case "exec_command_begin":
		var ec codexapp.ExecCommandBeginEvent
		_ = json.Unmarshal(ev.Msg, &ec)
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "exec",
			Title: strings.Join(ec.Command, " "),
		})
		return true
	case "exec_command_end":
		var ec codexapp.ExecCommandEndEvent
		_ = json.Unmarshal(ev.Msg, &ec)
		// A declined or failed command has no exit code.
		title, failed := ec.Status, ec.Status != "completed"
		if ec.ExitCode != nil {
			title, failed = fmt.Sprintf("exit %d", *ec.ExitCode), *ec.ExitCode != 0
		}
		if title == "" {
			title = "done"
		}
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "exec",
			Title: title,
			Error: failed,
		})
		return true
	case "patch":
		var pe codexapp.PatchEvent
		_ = json.Unmarshal(ev.Msg, &pe)
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "patch",
			Title: fmt.Sprintf("%s: %s", pe.Status, strings.Join(pe.Paths, ", ")),
			Error: pe.Status == "failed" || pe.Status == "declined",
		})
		return true
	case "mcp_tool_call_begin":
		var mc codexapp.MCPToolCallBeginEvent
		_ = json.Unmarshal(ev.Msg, &mc)
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "tool",
			Title: mc.Invocation.Server + "/" + mc.Invocation.Tool,
		})
		return true
	case "mcp_tool_call_end":
		var mc codexapp.MCPToolCallEndEvent
		_ = json.Unmarshal(ev.Msg, &mc)
		title := "tool done"
		if mc.IsError {
			title = "tool errored"
		}
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "tool",
			Title: title,
			Error: mc.IsError,
		})
		return true
	case "error":
		var er codexapp.ErrorEvent
		_ = json.Unmarshal(ev.Msg, &er)
		s.AppendEntry(CodexTranscriptEntry{
			At:    now,
			Kind:  "agent",
			Title: er.Message,
			Error: true,
		})
		return true
	}
	return false
}

// firstLine returns the first non-empty line of s.
func firstLine(s string) string {
	for ln := range strings.SplitSeq(s, "\n") {
		if strings.TrimSpace(ln) != "" {
			return ln
		}
	}
	return ""
}

// remainder returns everything after the first line of s, or "" if there
// is only one line.
func remainder(s string) string {
	if _, rest, ok := strings.Cut(s, "\n"); ok {
		return rest
	}
	return ""
}
