package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/matt-wright86/mardi-gras/internal/agent"
	"github.com/matt-wright86/mardi-gras/internal/codexapp"
	"github.com/matt-wright86/mardi-gras/internal/codexstore"
	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/ui"
	"github.com/matt-wright86/mardi-gras/internal/views"
)

// codexSession is one in-flight (or terminated) codex session attached
// to a specific issue. State holds the transcript surface; handle owns the
// subprocess.
type codexSession struct {
	handle *agent.CodexAppHandle
	state  *views.CodexTranscriptState
	// launching is set while codex app-server is starting (handle is nil);
	// pumping while an event command is outstanding; closed once K stopped
	// the session. A new session for the same issue may start only when the
	// old one is closed or errored and no event can still arrive for it:
	// messages carry only the issue ID.
	launching bool
	pumping   bool
	closed    bool
}

// Codex message types. They are scoped to the codex feature so app.go's
// existing message dispatch stays uncluttered.

// codexLaunchedMsg lands when LaunchCodexApp has returned successfully and
// the session is ready to stream events.
type codexLaunchedMsg struct {
	issueID string
	sess    *codexSession
	// resumed marks a saved thread picked back up: it has no session (and so
	// no event pump) until its first reply.
	resumed bool
}

// codexResumeFailedMsg lands when resuming a saved session fails. gone is set
// when codex has no such thread or cannot resume at all, so the record is
// stale; any other failure (a safety refusal, a spawn error) keeps it.
type codexResumeFailedMsg struct {
	issueID string
	err     error
	gone    bool
}

// codexLaunchErrorMsg lands when LaunchCodexApp fails.
type codexLaunchErrorMsg struct {
	issueID string
	err     error
}

// codexEventMsg carries one streamed event for the given issue's session.
// The handler appends to state and re-issues codexNextEventCmd.
type codexEventMsg struct {
	issueID string
	ev      codexapp.CodexEvent
}

// codexDoneMsg carries the terminal SessionResult.
type codexDoneMsg struct {
	issueID string
	result  codexapp.SessionResult
}

type codexReplyDispatchedMsg struct {
	issueID string
	sess    *codexapp.Session
}

// codexApprovalRequestMsg lands when codex sends a server-initiated approval
// request (exec or patch). ok is false when the request isn't a supported
// exec/patch approval, in which case the handler auto-denies.
type codexApprovalRequestMsg struct {
	issueID  string
	req      codexapp.ServerRequest
	approval codexapp.Approval
	ok       bool
}

// codexApprovalResolvedMsg lands after mg has written an approval response back
// to codex (or failed to).
type codexApprovalResolvedMsg struct {
	issueID string
	err     error
}

type codexReplyErrorMsg struct {
	issueID string
	err     error
}

// codexEventSource is what the event pump reads from a session.
// *codexapp.Session satisfies it.
type codexEventSource interface {
	Events() <-chan codexapp.CodexEvent
	Done() <-chan codexapp.SessionResult
}

// codexNextEventCmd returns a tea.Cmd that reads the next event or terminal
// result from the session.
//
// Done is read only after Events has closed. A turn's end closes Events and
// then sends on Done, so both can be ready while events are still buffered;
// a select that also listened on Done could take it first and drop the
// turn's last events, such as a command's end or task_complete, leaving the
// transcript showing a command still running (mg-bfy.3). Events stays
// readable until drained, and only the turn's end closes it, so waiting on
// it first loses nothing.
func codexNextEventCmd(issueID string, sess codexEventSource, serverReqCh <-chan codexapp.ServerRequest) tea.Cmd {
	return func() tea.Msg {
		select {
		case ev, ok := <-sess.Events():
			if !ok {
				return codexDoneMsg{issueID: issueID, result: <-sess.Done()}
			}
			return codexEventMsg{issueID: issueID, ev: ev}
		case req, ok := <-serverReqCh:
			if !ok {
				// Client shut down — serverReqCh closes with the transport, at
				// which point the session is terminating and Done() has a result.
				return codexDoneMsg{issueID: issueID, result: <-sess.Done()}
			}
			// The client parsed the approval and answers every other kind
			// of server request itself.
			return codexApprovalRequestMsg{issueID: issueID, req: req, approval: req.Approval, ok: req.Approval.Kind != ""}
		}
	}
}

// codexApprovalDecisionResult builds the result for an approval reply. The
// dialog speaks mg's decision values; app-server's are accept,
// acceptForSession, decline (deny, the turn goes on) and cancel (deny and
// interrupt the turn). Anything unknown declines.
func codexApprovalDecisionResult(decision string) map[string]any {
	wire := "decline"
	switch decision {
	case "approved":
		wire = "accept"
	case "approved_for_session":
		wire = "acceptForSession"
	case "abort":
		wire = "cancel"
	}
	return map[string]any{"decision": wire}
}

// dropResolvedApproval closes the modal, or removes the queued request, for
// an approval the server no longer waits on: answered elsewhere, or its turn
// was interrupted; answering it after that would be refused. It returns the
// Jev advice for the next queued approval when one opens.
func (m *Model) dropResolvedApproval(issueID string, rawID json.RawMessage) tea.Cmd {
	if m.approving && m.currentApproval.issueID == issueID && codexapp.SameRequestID(m.currentApproval.req.RawID, rawID) {
		if len(m.pendingApprovals) > 0 {
			next := m.pendingApprovals[0]
			m.pendingApprovals = m.pendingApprovals[1:]
			return m.openApprovalDialog(next)
		}
		m.approving = false
		m.currentApproval = codexApprovalRequestMsg{}
		return nil
	}
	for i, p := range m.pendingApprovals {
		if p.issueID == issueID && codexapp.SameRequestID(p.req.RawID, rawID) {
			m.pendingApprovals = append(m.pendingApprovals[:i], m.pendingApprovals[i+1:]...)
			break
		}
	}
	return nil
}

// codexRespondCmd writes an approval decision back to codex on the request's
// RawID, in a goroutine, surfacing the outcome as codexApprovalResolvedMsg.
func codexRespondCmd(issueID string, handle *agent.CodexAppHandle, req codexapp.ServerRequest, decision string) tea.Cmd {
	return func() tea.Msg {
		err := handle.Respond(req.RawID, codexApprovalDecisionResult(decision))
		return codexApprovalResolvedMsg{issueID: issueID, err: err}
	}
}

// handleCodexApprovalRequest routes an inbound exec/patch approval request. It
// always re-issues the event pump so the transcript keeps streaming while a modal
// is up (codex emits events while waiting on the approval). Unsupported requests
// are auto-denied; a second request that arrives while a modal is open is queued.
func (m Model) handleCodexApprovalRequest(msg codexApprovalRequestMsg) (tea.Model, tea.Cmd) {
	sess := m.codexSessions[msg.issueID]
	if sess == nil || sess.handle == nil {
		// Session gone — nothing to reply on, and re-pumping would be pointless.
		return m, nil
	}
	rePump := codexNextEventCmd(msg.issueID, sess.handle.Session(), sess.handle.ServerRequests())

	// Unknown / unsupported elicitation: deny so the agent loop doesn't stall.
	if !msg.ok {
		deny := codexRespondCmd(msg.issueID, sess.handle, msg.req, "denied")
		toast, tcmd := components.ShowToast(
			"Codex sent an unsupported approval request — auto-denied.",
			components.ToastWarn, toastDuration,
		)
		m.toast = toast
		return m, tea.Batch(rePump, deny, tcmd)
	}

	// A modal is already up — queue this one behind it.
	if m.approving {
		m.pendingApprovals = append(m.pendingApprovals, msg)
		return m, rePump
	}

	advise := m.openApprovalDialog(msg)
	return m, tea.Batch(rePump, advise)
}

// handleApprovalDialogResult replies to codex with the chosen decision (cancel is
// treated as a denial), then opens the next queued approval or closes the modal.
func (m Model) handleApprovalDialogResult(res components.ApprovalDialogResult) (tea.Model, tea.Cmd) {
	decision := res.Decision
	if res.Cancelled || decision == "" {
		decision = "denied"
	}

	cur := m.currentApproval
	sess := m.codexSessions[cur.issueID]
	var respond tea.Cmd
	if sess != nil && sess.handle != nil {
		respond = codexRespondCmd(cur.issueID, sess.handle, cur.req, decision)
	}

	var advise tea.Cmd
	if len(m.pendingApprovals) > 0 {
		next := m.pendingApprovals[0]
		m.pendingApprovals = m.pendingApprovals[1:]
		advise = m.openApprovalDialog(next)
	} else {
		m.approving = false
		m.currentApproval = codexApprovalRequestMsg{}
	}
	return m, tea.Batch(respond, advise)
}

// openApprovalDialog builds the modal for an approval request and marks the model
// as approving. Pointer receiver — mutates dialog state in place. It returns
// the advisory Cmd (the judge's reading of the request), or nil.
func (m *Model) openApprovalDialog(msg codexApprovalRequestMsg) tea.Cmd {
	a := msg.approval
	var files []string
	if a.Kind == "patch" {
		files = make([]string, 0, len(a.Changes))
		for p := range a.Changes {
			files = append(files, p)
		}
		sort.Strings(files)
	}
	m.approving = true
	m.currentApproval = msg
	m.approvalDialog = components.NewApprovalDialog(
		// The dialog lays out to the box's content width (app.go boxes it at m.width-8).
		a.Kind, a.Message, a.Command, a.Cwd, a.Reason, files, ui.OverlayInnerWidth(m.width-8), m.height,
	)
	return m.adviseApproval(msg)
}

// codexReplyCmd invokes Handle.Reply in a goroutine and returns the
// resulting tea.Msg (either codexReplyDispatchedMsg with the new session
// or codexReplyErrorMsg).
func codexReplyCmd(issueID, prompt string, handle *agent.CodexAppHandle) tea.Cmd {
	return func() tea.Msg {
		// Use a generous context for the reply tools/call. Like the initial
		// launch, the session itself uses context.Background() internally so
		// this ctx only bounds the request setup, not the session lifetime.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sess, err := handle.Reply(ctx, prompt)
		if err != nil {
			return codexReplyErrorMsg{issueID: issueID, err: err}
		}
		return codexReplyDispatchedMsg{issueID: issueID, sess: sess}
	}
}

// codexLaunchCmd kicks off the LaunchCodexApp call in a goroutine. Codex's
// initial handshake (the mcp_startup of sub-MCP servers) can take many
// seconds — return codexLaunchedMsg only after the session is ready to
// stream events.
func codexLaunchCmd(issueID, prompt, projectDir, clientVersion, approvalPolicy string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		handle, err := agent.LaunchCodexApp(ctx, agent.LaunchCodexAppOptions{
			Prompt:         prompt,
			ProjectDir:     projectDir,
			ClientVersion:  clientVersion,
			ApprovalPolicy: approvalPolicy,
		})
		if err != nil {
			return codexLaunchErrorMsg{issueID: issueID, err: err}
		}
		return codexLaunchedMsg{
			issueID: issueID,
			sess: &codexSession{
				handle: handle,
				state: &views.CodexTranscriptState{
					IssueID: issueID,
					Status:  "running",
					StartAt: time.Now(),
				},
			},
		}
	}
}

// codexResumeCmd re-attaches to a saved thread in a goroutine and replays its
// earlier turns into a transcript. The thread's own safety checks (reviewer,
// policy) run inside LaunchCodexApp; a refusal arrives as a failure.
func codexResumeCmd(issueID, threadID, projectDir, clientVersion, approvalPolicy string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		handle, err := agent.LaunchCodexApp(ctx, agent.LaunchCodexAppOptions{
			ResumeThreadID: threadID,
			ProjectDir:     projectDir,
			ClientVersion:  clientVersion,
			ApprovalPolicy: approvalPolicy,
		})
		if err != nil {
			gone := errors.Is(err, codexapp.ErrThreadNotFound) || errors.Is(err, codexapp.ErrResumeUnsupported)
			return codexResumeFailedMsg{issueID: issueID, err: err, gone: gone}
		}
		now := time.Now()
		state := &views.CodexTranscriptState{
			IssueID:  issueID,
			ThreadID: handle.ThreadID(),
			Status:   "done", // resumed threads are idle, never running
			StartAt:  now,
			EndAt:    now,
		}
		for _, ev := range handle.History() {
			state.AppendEvent(ev)
		}
		state.AppendEntry(views.CodexTranscriptEntry{At: now, Kind: "info", Title: "resumed saved session"})
		return codexLaunchedMsg{
			issueID: issueID,
			sess:    &codexSession{handle: handle, state: state},
			resumed: true,
		}
	}
}

// savedCodexSession is the record saved for issueID in this project.
func (m Model) savedCodexSession(issueID string) (codexstore.Record, bool) {
	if m.codexStore == nil {
		return codexstore.Record{}, false
	}
	rec, ok := m.codexStore.Lookup(issueID)
	return rec, ok && rec.ThreadID != ""
}

// saveCodexSession records a freshly launched session's thread so a later mg
// can offer to resume it.
func (m Model) saveCodexSession(issueID string, handle *agent.CodexAppHandle) {
	if m.codexStore == nil || handle == nil || handle.ThreadID() == "" {
		return
	}
	err := m.codexStore.Save(codexstore.Record{
		IssueID:        issueID,
		ThreadID:       handle.ThreadID(),
		Cwd:            m.projectDir,
		StartedAt:      time.Now(),
		ApprovalPolicy: "on-request",
		Sandbox:        "workspace-write",
	})
	if err != nil {
		logAction("codex session not saved: %v", err)
	}
}

func (m Model) forgetCodexSession(issueID string) {
	if m.codexStore == nil {
		return
	}
	if err := m.codexStore.Forget(issueID); err != nil {
		logAction("codex session not forgotten: %v", err)
	}
}

// showCodexIdle points the transcript at the placeholder for an issue with no
// session: the resume offer when a session is saved, else the start hint.
func (m *Model) showCodexIdle(issueID string) {
	m.codexTranscript.SetState(nil)
	if rec, ok := m.savedCodexSession(issueID); ok {
		m.codexTranscript.SetResumable(issueID, rec.ThreadID, rec.StartedAt)
		if reason := codexUnavailableReason(); reason != "" {
			m.codexTranscript.SetNotice("Cannot resume: " + reason + ".")
		}
		return
	}
	m.codexTranscript.SetIdle(issueID, codexUnavailableReason())
}

// handleCodexResumeFailed drops the resume placeholder and says why. A thread
// codex cannot find is forgotten; a refusal keeps the record.
func (m Model) handleCodexResumeFailed(msg codexResumeFailedMsg) (tea.Model, tea.Cmd) {
	if sess := m.codexSessions[msg.issueID]; sess != nil && sess.launching {
		delete(m.codexSessions, msg.issueID)
	}
	var text string
	var level components.ToastLevel
	if msg.gone {
		m.forgetCodexSession(msg.issueID)
		text = fmt.Sprintf("Codex no longer has the saved session for %s; forgot it. Press enter to start a new one.", msg.issueID)
		level = components.ToastWarn
	} else {
		text = fmt.Sprintf("Not resuming the saved session for %s: %s", msg.issueID, msg.err)
		level = components.ToastError
	}
	if m.isCodexShownFor(msg.issueID) {
		m.showCodexIdle(msg.issueID)
		if !msg.gone {
			m.codexTranscript.SetNotice("Not resumed: " + msg.err.Error())
		}
	}
	toast, cmd := components.ShowToast(text, level, toastDuration)
	m.toast = toast
	return m, cmd
}

// canStartFreshCodex reports whether n applies: the selected issue shows a
// resume offer, so n starts a new session instead of resuming.
func (m Model) canStartFreshCodex() bool {
	issue := m.parade.SelectedIssue
	if issue == nil || m.codexSessions[issue.ID] != nil {
		return false
	}
	_, ok := m.savedCodexSession(issue.ID)
	return ok
}

// isCodexShownFor returns true when the codex transcript overlay is visible
// and currently showing the session for issueID. Used as a guard before
// updating the displayed transcript state.
func (m *Model) isCodexShownFor(issueID string) bool {
	return m.showCodex &&
		m.parade.SelectedIssue != nil &&
		m.parade.SelectedIssue.ID == issueID
}

// dismissCodexReply clears any in-flight reply input state. Called whenever
// the overlay closes or a sibling overlay opens, so a stranded codexReplying
// flag can't intercept all keypresses after the user has moved on.
func (m *Model) dismissCodexReply() {
	m.codexReplying = false
	m.codexReplyID = ""
}

// startCodexReply initializes the reply input bar for the given session's
// issue. Returns a textinput.Blink cmd to start the cursor blinking.
// Mirrors the mail-reply setup pattern from views.ActionMailReply handling.
func (m *Model) startCodexReply(issueID string) tea.Cmd {
	m.codexReplying = true
	m.codexReplyID = issueID
	m.codexReplyInput = textinput.New()
	m.codexReplyInput.Prompt = ui.InputPrompt.Render("reply> ")
	m.codexReplyInput.Placeholder = "Send a follow-up to codex..."
	m.codexReplyInput.SetWidth(50)
	m.codexReplyInput.Focus()
	return textinput.Blink
}

// openCodexReply is the `r`-key handler when the codex overlay is visible.
// It validates that a session exists, is terminal (not mid-turn), and has
// a usable threadID, then opens the reply input. On gate failure it surfaces
// a toast and leaves state untouched.
func (m Model) openCodexReply() (tea.Model, tea.Cmd) {
	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	reason := codexReplyGateReason(m.codexSessions[issue.ID])
	if reason != "" {
		cmd := m.codexReplyToast(reason)
		return m, cmd
	}
	cmd := m.startCodexReply(issue.ID)
	return m, cmd
}

// codexReplyGateReason returns a user-facing message explaining why the
// reply gate is blocking, or "" if the reply is allowed.
func codexReplyGateReason(sess *codexSession) string {
	if sess == nil {
		return "No codex session for this issue."
	}
	if sess.state == nil || sess.state.ThreadID == "" {
		return "Codex session not ready yet."
	}
	if sess.state.Status == "running" {
		return "Codex turn still running."
	}
	if sess.handle == nil || sess.closed {
		return "Session stopped — press enter to start a new one."
	}
	return ""
}

func (m *Model) codexReplyToast(text string) tea.Cmd {
	toast, cmd := components.ShowToast(text, components.ToastWarn, toastDuration)
	m.toast = toast
	return cmd
}

// applyCodexEvent updates a session's transcript state when an event lands.
// Returns true if the event was actually consumed (display-worthy).
func applyCodexEvent(sess *codexSession, ev codexapp.CodexEvent) bool {
	if sess == nil || sess.state == nil {
		return false
	}
	return sess.state.AppendEvent(ev)
}

// finalizeCodexSession marks a session as terminated and copies relevant
// fields from the SessionResult into the transcript state.
func finalizeCodexSession(sess *codexSession, res codexapp.SessionResult) {
	if sess == nil || sess.state == nil {
		return
	}
	now := time.Now()
	sess.state.EndAt = now
	if res.Err != nil {
		sess.state.Status = "errored"
		sess.state.AppendEntry(views.CodexTranscriptEntry{
			At:    now,
			Kind:  "agent",
			Title: "session error: " + res.Err.Error(),
			Error: true,
		})
		return
	}
	sess.state.Status = "done"
	if res.Content != "" {
		sess.state.AppendEntry(views.CodexTranscriptEntry{
			At:    now,
			Kind:  "agent",
			Title: "final",
			Body:  res.Content,
		})
	}
	if res.ThreadID != "" && sess.state.ThreadID == "" {
		sess.state.ThreadID = res.ThreadID
	}
}

// closeAllCodexSessions terminates every active codex app-server subprocess. Called
// on app quit so we don't leak background processes. Each close can wait
// seconds for codex to exit, so they run side by side.
func closeAllCodexSessions(sessions map[string]*codexSession) {
	var wg sync.WaitGroup
	for _, sess := range sessions {
		if sess == nil || sess.handle == nil {
			continue
		}
		wg.Go(func() { _ = sess.handle.Close() })
	}
	wg.Wait()
}

// closeCodexHandleCmd closes a Codex session off the UI loop. Close waits up
// to 3s for the subprocess to exit, which froze the TUI when it ran inside
// Update (mg-bfy.12).
func closeCodexHandleCmd(h *agent.CodexAppHandle) tea.Cmd {
	return func() tea.Msg {
		_ = h.Close()
		return nil
	}
}

// Cleanup terminates all codex app-server subprocesses owned by this model. Safe to
// call after tea.Program.Run returns. Idempotent.
func (m *Model) Cleanup() {
	closeAllCodexSessions(m.codexSessions)
	m.stopBeadStream()
	m.stopServe()
}

// toggleCodexTranscript is the M-key handler. It shows or hides the codex
// transcript for the selected issue. It never starts a session: that is
// enter inside the transcript (mg-ney), so one keystroke cannot set an agent
// working on the repo.
func (m Model) toggleCodexTranscript() (tea.Model, tea.Cmd) {
	if m.showCodex {
		m.showCodex = false
		m.dismissCodexReply()
		return m, nil
	}

	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}

	m.showCodex = true
	m.showGasTown = false
	m.showProblems = false
	m.showDoctor = false
	m.showChanges = false

	if sess, ok := m.codexSessions[issue.ID]; ok && sess != nil {
		m.codexTranscript.SetState(sess.state)
		return m, nil
	}
	m.showCodexIdle(issue.ID)
	return m, nil
}

// codexUnavailableReason says why a codex session cannot start, or "" if it
// can. ErrCodexUnavailable reads as an internal error, so it gets a plain
// sentence; a misconfigured MG_AGENT_CMD keeps its own message.
func codexUnavailableReason() string {
	err := agent.CodexLaunchable()
	switch {
	case err == nil:
		return ""
	case errors.Is(err, agent.ErrCodexUnavailable):
		return "codex is not on PATH"
	default:
		return err.Error()
	}
}

// codexRestartable reports whether a new session may replace sess.
func codexRestartable(sess *codexSession) bool {
	if sess == nil {
		return true
	}
	if sess.launching || sess.pumping {
		return false
	}
	return sess.closed || sess.state == nil || sess.state.Status == "errored"
}

// startCodexSession is enter in the transcript: it resumes the issue's saved
// session when the transcript is offering one, else launches codex
// app-server on the selected issue.
func (m Model) startCodexSession() (tea.Model, tea.Cmd) { return m.beginCodexSession(false) }

// startFreshCodexSession is n on a resume offer: a new session, leaving the
// saved one in place until the new thread replaces it.
func (m Model) startFreshCodexSession() (tea.Model, tea.Cmd) { return m.beginCodexSession(true) }

func (m Model) beginCodexSession(fresh bool) (tea.Model, tea.Cmd) {
	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	old := m.codexSessions[issue.ID]
	if !codexRestartable(old) {
		return m, nil
	}
	if reason := codexUnavailableReason(); reason != "" {
		toast, cmd := components.ShowToast("Cannot start codex: "+reason, components.ToastError, toastDuration)
		m.toast = toast
		return m, cmd
	}
	var closeOld tea.Cmd
	if old != nil && old.handle != nil {
		closeOld = closeCodexHandleCmd(old.handle)
	}

	if old == nil && !fresh {
		if rec, ok := m.savedCodexSession(issue.ID); ok {
			placeholder := &codexSession{
				state: &views.CodexTranscriptState{
					IssueID:  issue.ID,
					ThreadID: rec.ThreadID,
					Status:   "running",
					StartAt:  time.Now(),
				},
				launching: true,
			}
			m.codexSessions[issue.ID] = placeholder
			m.codexTranscript.SetState(placeholder.state)
			return m, tea.Batch(closeOld, codexResumeCmd(issue.ID, rec.ThreadID, m.projectDir, "", "on-request"))
		}
	}

	deps := issue.EvaluateDependencies(m.detail.IssueMap, m.blockingTypes)
	prompt := agent.BuildPrompt(*issue, deps, m.detail.IssueMap)
	placeholder := &codexSession{
		state: &views.CodexTranscriptState{
			IssueID: issue.ID,
			Status:  "running",
			StartAt: time.Now(),
		},
		launching: true,
	}
	m.codexSessions[issue.ID] = placeholder
	m.codexTranscript.SetState(placeholder.state)
	// Human-present launches use on-request so codex surfaces exec and
	// apply-patch approvals through mg's modal instead of auto-approving.
	// Polecat/gt-sling and tmux launches keep "never" (no human at the terminal).
	return m, tea.Batch(closeOld, codexLaunchCmd(issue.ID, prompt, m.projectDir, "", "on-request"))
}

// stopCodexSession is K in the transcript: it shuts down the selected
// issue's codex app-server.
func (m Model) stopCodexSession() (tea.Model, tea.Cmd) {
	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	sess := m.codexSessions[issue.ID]
	if sess == nil {
		// Nothing live: K forgets a saved session the transcript is offering.
		if _, ok := m.savedCodexSession(issue.ID); !ok {
			return m, nil
		}
		m.forgetCodexSession(issue.ID)
		if m.isCodexShownFor(issue.ID) {
			m.showCodexIdle(issue.ID)
		}
		toast, cmd := components.ShowToast(fmt.Sprintf("Forgot the saved Codex session for %s", issue.ID), components.ToastInfo, toastDuration)
		m.toast = toast
		return m, cmd
	}
	if sess.handle == nil || sess.closed {
		return m, nil
	}
	closeCmd := closeCodexHandleCmd(sess.handle)
	sess.closed = true
	m.forgetCodexSession(issue.ID)
	now := time.Now()
	sess.state.Status = "canceled"
	sess.state.EndAt = now
	sess.state.AppendEntry(views.CodexTranscriptEntry{At: now, Kind: "info", Title: "session stopped"})
	m.dismissCodexReply()
	if m.isCodexShownFor(issue.ID) {
		m.codexTranscript.SetState(sess.state)
	}
	toast, cmd := components.ShowToast(fmt.Sprintf("Codex session for %s stopped", issue.ID), components.ToastInfo, toastDuration)
	m.toast = toast
	return m, tea.Batch(closeCmd, cmd)
}
