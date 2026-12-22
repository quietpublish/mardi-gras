package app

import (
	"encoding/json"
	"fmt"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/codexapp"
	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/views"
)

// updateLoop handles the messages that keep a loop alive or carry the
// result of work already started: Codex session results and events, window
// resizes, and the confetti and spinner ticks. updateBackground routes them
// here before any modal sees them. A modal drops what it does not
// understand, so one of these lost behind the palette or a dialog stalled
// its loop for good: an event swallowed stopped that Codex session's pump,
// leaving the transcript on "running" and its approvals unseen (mg-bfy.2).
func (m Model) updateLoop(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.layout()
		var cmd tea.Cmd
		if !m.ready {
			cmd = m.maybeFetchFormulas() // filters the heuristic from the start
		}
		m.ready = true
		return m, cmd

	case codexResumeFailedMsg:
		return m.handleCodexResumeFailed(msg)

	case codexLaunchedMsg:
		m.codexSessions[msg.issueID] = msg.sess
		if m.isCodexShownFor(msg.issueID) {
			m.codexTranscript.SetState(msg.sess.state)
		}
		if msg.resumed {
			// A resumed thread has no session to pump until its first reply.
			toast, cmd := components.ShowToast(
				fmt.Sprintf("Codex session resumed for %s", msg.issueID),
				components.ToastSuccess, toastDuration,
			)
			m.toast = toast
			return m, cmd
		}
		msg.sess.pumping = true
		m.saveCodexSession(msg.issueID, msg.sess.handle)
		toast, cmd := components.ShowToast(
			fmt.Sprintf("Codex launched for %s", msg.issueID),
			components.ToastSuccess, toastDuration,
		)
		m.toast = toast
		return m, tea.Batch(cmd, codexNextEventCmd(msg.issueID, msg.sess.handle.Session(), msg.sess.handle.ServerRequests()))

	case codexLaunchErrorMsg:
		// Mark the launch placeholder errored so the transcript stops
		// claiming "running" for a session that never started (mg-ney).
		if sess := m.codexSessions[msg.issueID]; sess != nil && sess.launching {
			sess.launching = false
			now := time.Now()
			sess.state.Status = "errored"
			sess.state.EndAt = now
			sess.state.AppendEntry(views.CodexTranscriptEntry{At: now, Kind: "error", Title: "launch failed: " + msg.err.Error(), Error: true})
			if m.isCodexShownFor(msg.issueID) {
				m.codexTranscript.SetState(sess.state)
			}
		}
		toast, cmd := components.ShowToast(
			fmt.Sprintf("Codex launch failed: %s", msg.err),
			components.ToastError, toastDuration,
		)
		m.toast = toast
		return m, cmd

	case codexEventMsg:
		sess := m.codexSessions[msg.issueID]
		if sess == nil {
			return m, nil
		}
		if msg.ev.EventType() == "server_request_resolved" {
			var advise tea.Cmd
			var r codexapp.RequestResolvedEvent
			if json.Unmarshal(msg.ev.Msg, &r) == nil {
				advise = m.dropResolvedApproval(msg.issueID, r.RequestID)
			}
			if sess.handle == nil {
				return m, advise
			}
			return m, tea.Batch(advise, codexNextEventCmd(msg.issueID, sess.handle.Session(), sess.handle.ServerRequests()))
		}
		// Only re-render when the event is display-worthy. Codex emits many
		// noisy event types (raw_response_item, agent_message_content_delta,
		// mcp_startup_update) that AppendEvent drops; without this guard a
		// long session triggers hundreds of no-op transcript re-renders.
		appended := applyCodexEvent(sess, msg.ev)
		if appended && m.isCodexShownFor(msg.issueID) {
			m.codexTranscript.SetState(sess.state)
		}
		if sess.handle == nil {
			return m, nil
		}
		return m, codexNextEventCmd(msg.issueID, sess.handle.Session(), sess.handle.ServerRequests())

	case codexDoneMsg:
		sess := m.codexSessions[msg.issueID]
		if sess == nil {
			return m, nil
		}
		sess.pumping = false
		if sess.closed {
			// K already marked it canceled and toasted; this is the
			// drained pump, which now makes a restart safe.
			return m, nil
		}
		finalizeCodexSession(sess, msg.result)
		if m.isCodexShownFor(msg.issueID) {
			m.codexTranscript.SetState(sess.state)
		}
		var msgText string
		var kind components.ToastLevel
		if msg.result.Err != nil {
			msgText = fmt.Sprintf("Codex errored for %s", msg.issueID)
			kind = components.ToastError
		} else {
			msgText = fmt.Sprintf("Codex done for %s", msg.issueID)
			kind = components.ToastSuccess
		}
		toast, cmd := components.ShowToast(msgText, kind, toastDuration)
		m.toast = toast
		return m, cmd

	case codexReplyDispatchedMsg:
		// Handle.Reply rotated the underlying session pointer; the
		// transcript state pointer is unchanged so no SetState is needed.
		// Just schedule a fresh codexNextEventCmd against the new session.
		sess := m.codexSessions[msg.issueID]
		if sess == nil || sess.handle == nil {
			return m, nil
		}
		sess.pumping = true
		return m, codexNextEventCmd(msg.issueID, msg.sess, sess.handle.ServerRequests())

	case codexReplyErrorMsg:
		toast, cmd := components.ShowToast(
			fmt.Sprintf("Codex reply failed: %s", msg.err),
			components.ToastError, toastDuration,
		)
		m.toast = toast
		// Revert the status flip we did in the input-enter handler so the
		// transcript doesn't get stuck at "running".
		if sess := m.codexSessions[msg.issueID]; sess != nil && sess.state != nil {
			sess.state.Status = "done"
			sess.state.TurnStartAt = time.Time{}
			if m.isCodexShownFor(msg.issueID) {
				m.codexTranscript.SetState(sess.state)
			}
		}
		return m, cmd

	case codexApprovalRequestMsg:
		return m.handleCodexApprovalRequest(msg)

	case codexApprovalResolvedMsg:
		if msg.err != nil {
			toast, cmd := components.ShowToast(
				fmt.Sprintf("Codex approval reply failed: %s", msg.err),
				components.ToastError, toastDuration,
			)
			m.toast = toast
			return m, cmd
		}
		return m, nil

	case confettiTickMsg:
		m.confetti.Update()
		if m.confetti.Active() {
			return m, m.confetti.Tick()
		}
		return m, nil

	case spinner.TickMsg:
		// Spin during the boot splash, and again whenever the Gas Town panel is
		// waiting on a status fetch. Otherwise let the loop die.
		if m.ready && !m.gasTownLoading() {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}
	return m, nil
}
