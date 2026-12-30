package app

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

// updateBackground handles the results of background work before anything
// else sees them. While a modal (palette, form, dialog, text input) is open,
// Update forwards every other message to it, and a modal drops what it does
// not understand. Each message here closes an in-flight gate or re-arms a
// timer, so losing one would stall its loop for the rest of the session: no
// more reloads, agent captures, journal probes, status polls or animation.
func (m Model) updateBackground(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	var model tea.Model
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case refreshTickMsg:
		model, cmd = m.handleRefreshTick(msg)
	case refreshResultMsg:
		model, cmd = m.handleRefreshResult(msg)
	case data.FileChangedMsg:
		model, cmd = m.handleIssuesLoaded(msg)
	case data.FileUnchangedMsg:
		model, cmd = m.handleIssuesUnchanged(msg)
	case data.FileWatchErrorMsg:
		model, cmd = m.handleLoadError(msg)
	case data.CLIHealthCheckMsg:
		model, cmd = m.handleHealthCheck(msg)
	case townStatusMsg:
		model, cmd = m.handleTownStatus(msg)
	case patrolScanMsg:
		model, cmd = m.handlePatrolScan(msg)
	case gasTownTickMsg:
		model, cmd = m.handleGasTownTick()
	case headerShimmerMsg:
		model, cmd = m.handleHeaderShimmer()
	case components.ToastDismissMsg:
		model, cmd = m.handleToastDismiss()
	case changeIndicatorExpiredMsg:
		model, cmd = m.handleChangeIndicatorExpired()
	case agentStatusMsg:
		model, cmd = m.handleAgentStatus(msg)
	case agentOutputMsg:
		model, cmd = m.handleAgentOutput(msg)
	case journalTickMsg:
		model, cmd = m.handleJournalTick(msg)
	case journalEnabledMsg:
		model, cmd = m.handleJournalEnabled(msg)
	case journalHeadMsg:
		model, cmd = m.handleJournalHead(msg)
	case journalProbeMsg:
		model, cmd = m.handleJournalProbe(msg)
	case journalBackfillMsg:
		model, cmd = m.handleJournalBackfill(msg)
	case beadStreamStartedMsg:
		model, cmd = m.handleBeadStreamStarted(msg)
	case beadStreamMsg:
		model, cmd = m.handleBeadStream(msg)
	case serveMsg:
		model, cmd = m.handleServe(msg)
	case jevProbeMsg:
		model, cmd = m.handleJevProbe(msg)
	case jevVerdictsMsg:
		model, cmd = m.handleJevVerdicts(msg)
	case dupCheckMsg:
		model, cmd = m.handleDupCheck(msg)
	case formulaCacheMsg:
		model, cmd = m.handleFormulaCache(msg)
	case formulaAskMsg:
		model, cmd = m.handleFormulaAsk(msg)
	case formulaVerdictMsg:
		model, cmd = m.handleFormulaVerdict(msg)
	case jevApprovalMsg:
		model, cmd = m.handleJevApproval(msg)
	case tea.WindowSizeMsg, confettiTickMsg, spinner.TickMsg,
		codexLaunchedMsg, codexResumeFailedMsg, codexLaunchErrorMsg,
		codexEventMsg, codexDoneMsg, codexReplyDispatchedMsg, codexReplyErrorMsg,
		codexApprovalRequestMsg, codexApprovalResolvedMsg:
		model, cmd = m.updateLoop(msg)
	default:
		if !isResultMsg(msg) {
			return m, nil, false
		}
		model, cmd = m.handleResult(msg)
	}
	return m.holdToastBehindModal(model, cmd), cmd, true
}

// coversToast reports whether something full-screen is open, so a toast set
// now would expire before the user could see it. The text inputs are not
// among these: they draw in the bottom bar and leave the toast row showing.
func (m Model) coversToast() bool {
	return m.topModal() != modalNone
}

// maxPendingToasts bounds what is held for a modal that stays open.
const maxPendingToasts = 8

// holdToastBehindModal keeps what a result had to say until it can be seen.
// A handler that raised a toast while a full-screen modal was open gets the
// toast moved to a queue and the one that was showing put back; the queue is
// shown, one at a time, once the modal closes (showHeldToast).
func (m Model) holdToastBehindModal(model tea.Model, _ tea.Cmd) tea.Model {
	after, ok := model.(Model)
	if !ok || !m.coversToast() {
		return model
	}
	t := after.toast
	if t.Message == "" || (t.Message == m.toast.Message && t.ExpiresAt.Equal(m.toast.ExpiresAt)) {
		return model
	}
	after.toast = m.toast
	if len(after.pendingToasts) < maxPendingToasts {
		after.pendingToasts = append(append([]components.Toast(nil), after.pendingToasts...), t)
	}
	return after
}

// showHeldToast shows the oldest held toast once nothing covers the toast row
// and the one showing has gone. The dismiss timer comes with it.
func (m Model) showHeldToast() (Model, tea.Cmd) {
	if len(m.pendingToasts) == 0 || m.coversToast() || m.toast.Active() {
		return m, nil
	}
	held := m.pendingToasts[0]
	m.pendingToasts = append([]components.Toast(nil), m.pendingToasts[1:]...)
	toast, cmd := components.ShowToast(held.Message, held.Level, toastDuration)
	m.toast = toast
	return m, cmd
}

// handleTownStatus absorbs an orchestrator status poll.
func (m Model) handleTownStatus(msg townStatusMsg) (tea.Model, tea.Cmd) {
	m.gtPollInFlight = false
	if msg.err != nil {
		// Record the failure so the panel can report it. Previously this
		// error was dropped on the floor, and with no status to fall back
		// on the panel showed its loading line forever — an unreachable
		// orchestrator was indistinguishable from a slow one. A successful
		// poll that already populated townStatus keeps its data; the error
		// only surfaces when there is nothing to show.
		m.townStatusErr = msg.err
		m.gasTown.SetStatusError(msg.err, m.driver.Backend())
		return m, nil
	}
	if msg.status != nil {
		m.townStatusErr = nil
		m.gasTown.SetStatusError(nil, "")
		m.townStatus = msg.status
		m.setActiveAgents(msg.status.ActiveAgentMap())
		if m.showGasTown {
			m.gasTown.SetStatus(m.townStatus, m.gtEnv)
			m.recomputeVelocity()
		}
		if m.showProblems {
			m.problems.SetProblems(m.allProblems())
		}
		// Check if selected issue now has an agent → fetch molecule
		if cmd := m.maybeFetchMolecule(); cmd != nil {
			return m, cmd
		}
	}
	return m, nil
}

// handlePatrolScan absorbs a gt patrol scan.
func (m Model) handlePatrolScan(msg patrolScanMsg) (tea.Model, tea.Cmd) {
	m.patrolScanInFlight = false
	if msg.err != nil {
		// Clear stale patrol data and update TTL to prevent hot-loop retries
		m.patrolScan = nil
		m.lastPatrolScan = time.Now()
		m.header.ProblemCount = len(m.allProblems())
		if m.showProblems {
			m.problems.SetProblems(m.allProblems())
		}
		return m, nil
	}
	if msg.scan != nil {
		m.patrolScan = msg.scan
		m.lastPatrolScan = time.Now()
		m.header.ProblemCount = len(m.allProblems())
		if m.showProblems {
			m.problems.SetProblems(m.allProblems())
		}
	}
	return m, nil
}

// handleGasTownTick advances the Gas Town panel while it is visible.
func (m Model) handleGasTownTick() (tea.Model, tea.Cmd) {
	m.gasTown.Tick()
	// Keep ticking while panel is visible
	if m.showGasTown {
		return m, gasTownTickCmd()
	}
	m.gasTownTicking = false
	return m, nil
}

// handleHeaderShimmer advances the header shimmer animation.
func (m Model) handleHeaderShimmer() (tea.Model, tea.Cmd) {
	m.beadOffset++
	return m, headerShimmerCmd()
}

// handleToastDismiss clears the toast when its timer ends.
func (m Model) handleToastDismiss() (tea.Model, tea.Cmd) {
	m.toast = components.Toast{}
	return m, nil
}

// handleChangeIndicatorExpired clears change indicators that have reached
// their lifetime.
func (m Model) handleChangeIndicatorExpired() (tea.Model, tea.Cmd) {
	cutoff := time.Now().Add(-changeIndicatorDuration)
	for id, at := range m.changedIDs {
		if !at.After(cutoff) {
			delete(m.changedIDs, id)
		}
	}
	m.parade.ChangedIDs = m.changedSet()
	return m, nil
}

// handleAgentStatus absorbs a tmux agent poll.
func (m Model) handleAgentStatus(msg agentStatusMsg) (tea.Model, tea.Cmd) {
	m.setActiveAgents(msg.activeAgents)
	return m, nil
}

// handleAgentOutput shows a finished pane capture. A capture that lands after
// the selection moved on or the agent went away is dropped; Update issues a
// fresh one if one is still wanted.
func (m Model) handleAgentOutput(msg agentOutputMsg) (tea.Model, tea.Cmd) {
	m.captureInFlight = false
	if sel := m.parade.SelectedIssue; sel != nil && sel.ID == msg.issueID && m.capturable(msg.issueID) {
		m.detail.SetAgentOutput(msg.issueID, msg.lines)
	}
	return m, nil
}

// isResultMsg reports whether msg is the finished result of work mg started
// (a bd write, an orchestrator action or read), as opposed to input for the
// open modal.
func isResultMsg(msg tea.Msg) bool {
	switch msg.(type) {
	case skippedLinesMsg,
		agentLaunchedMsg,
		agentLaunchErrorMsg,
		slingResultMsg,
		formulaListMsg,
		unslingResultMsg,
		multiSlingResultMsg,
		nudgeResultMsg,
		handoffResultMsg,
		decommissionResultMsg,
		convoyListMsg,
		convoyCreateResultMsg,
		convoyLandResultMsg,
		convoyCloseResultMsg,
		mailInboxMsg,
		mailReplyResultMsg,
		mailArchiveResultMsg,
		mailSendResultMsg,
		mailMarkReadResultMsg,
		mailMarkAllReadResultMsg,
		convoyWatchResultMsg,
		convoyUnwatchResultMsg,
		moleculeDAGMsg,
		moleculeStepDoneMsg,
		commentsMsg,
		issueDetailMsg,
		costsMsg,
		activityMsg,
		vitalsMsg,
		recoveryResultMsg,
		pruneResultMsg,
		claimNextReadyMsg,
		mutateResultMsg,
		currentIssueMsg,
		doctorResultMsg,
		beadsContextMsg,
		agentFinishedMsg:
		return true
	}
	return false
}

// handleResult applies the result of work mg started. Each one tells the user
// what happened and starts whatever should follow, so none may be lost
// because a dialog or input happens to be open.
func (m Model) handleResult(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case skippedLinesMsg:
		toast, cmd := components.ShowToast(fmt.Sprintf("Skipped %d malformed issue(s)", msg.n), components.ToastWarn, toastDuration)
		m.toast = toast
		return m, cmd

	case agentLaunchedMsg:
		agents := make(map[string]string, len(m.activeAgents)+1)
		maps.Copy(agents, m.activeAgents)
		agents[msg.issueID] = msg.windowName
		m.setActiveAgents(agents)
		toast, cmd := components.ShowToast(
			fmt.Sprintf("Agent launched for %s", msg.issueID),
			components.ToastSuccess, toastDuration,
		)
		m.toast = toast
		return m, cmd

	case agentLaunchErrorMsg:
		toast, cmd := components.ShowToast(
			fmt.Sprintf("Agent launch failed: %s", msg.err),
			components.ToastError, toastDuration,
		)
		m.toast = toast
		return m, cmd

	case slingResultMsg:
		label := fmt.Sprintf("Slung %s to polecat", msg.issueID)
		if msg.formula != "" {
			label = fmt.Sprintf("Slung %s with %s formula", msg.issueID, msg.formula)
		}
		return m.toastResult(msg.err,
			fmt.Sprintf("Sling failed for %s", msg.issueID),
			label, m.gatedPollAgentState())

	case formulaListMsg:
		if msg.err != nil || len(msg.formulas) == 0 {
			var slingCmd tea.Cmd
			runtime := m.agentRuntime
			driver := m.driver
			if m.formulaMulti != nil {
				ids := m.formulaMulti
				slingCmd = func() tea.Msg {
					err := slingMultipleWithRuntime(driver, ids, runtime)
					return multiSlingResultMsg{count: len(ids), err: err}
				}
			} else {
				issueID := m.formulaTarget
				slingCmd = func() tea.Msg {
					err := slingWithRuntime(driver, issueID, runtime)
					return slingResultMsg{issueID: issueID, err: err}
				}
			}
			m.formulaPicking = false
			m.formulaTarget = ""
			m.formulaMulti = nil
			toast, toastCmd := components.ShowToast(
				"No formulas available \u2014 using plain sling",
				components.ToastInfo, toastDuration,
			)
			m.toast = toast
			return m, tea.Batch(toastCmd, slingCmd)
		}
		// The picker's list is also the freshest installed-formula list.
		m.jevFormula.formulas = msg.formulas
		m.jevFormula.fetchedAt = m.jev.now()
		// The list is not a reason to take the screen: with a dialog or a
		// prompt open the user is typing there, and a picker opened over it
		// would take their keys. Say so instead.
		if m.coversToast() || m.inTextEntry() {
			m.formulaTarget = ""
			m.formulaMulti = nil
			toast, toastCmd := components.ShowToast(
				"Formula list ready \u2014 finish what you are doing, then pick again",
				components.ToastInfo, toastDuration,
			)
			m.toast = toast
			return m, toastCmd
		}
		cmds := m.formulaPickerCommands(msg.formulas, m.formulaTarget)
		m.formulaPicking = true
		m.showPalette = true
		m.palette = components.NewPalette(m.width, m.height, cmds)
		return m, m.palette.Init()

	case unslingResultMsg:
		return m.toastResult(msg.err,
			fmt.Sprintf("Unsling failed for %s", msg.issueID),
			fmt.Sprintf("Unslung %s", msg.issueID),
			m.gatedPollAgentState())

	case multiSlingResultMsg:
		label := fmt.Sprintf("Slung %d issues", msg.count)
		if msg.formula != "" {
			label = fmt.Sprintf("Slung %d issues with %s formula", msg.count, msg.formula)
		}
		return m.toastResult(msg.err, "Multi-sling failed", label, m.gatedPollAgentState())

	case nudgeResultMsg:
		label := fmt.Sprintf("Nudged %s", msg.target)
		if msg.message != "" {
			display := msg.message
			if len(display) > 30 {
				display = display[:27] + "..."
			}
			label = fmt.Sprintf("Nudged %s: %s", msg.target, display)
		}
		return m.toastResult(msg.err,
			fmt.Sprintf("Nudge failed for %s", msg.target), label)

	case handoffResultMsg:
		return m.toastResult(msg.err,
			fmt.Sprintf("Handoff failed for %s", msg.target),
			fmt.Sprintf("Handoff initiated for %s", msg.target),
			m.gatedPollAgentState())

	case decommissionResultMsg:
		return m.toastResult(msg.err,
			fmt.Sprintf("Decommission failed for %s", msg.address),
			fmt.Sprintf("Decommissioned %s", msg.address),
			m.gatedPollAgentState())

	case convoyListMsg:
		if msg.err == nil && m.reads.accept(msg.seq, readConvoys) {
			m.gasTown.SetConvoyDetails(msg.convoys)
		}
		return m, nil

	case convoyCreateResultMsg:
		return m.toastResult(msg.err,
			"Convoy create failed",
			fmt.Sprintf("Convoy %q created", msg.name),
			m.fetchConvoyList())

	case convoyLandResultMsg:
		return m.toastResult(msg.err,
			"Convoy land failed",
			fmt.Sprintf("Convoy %s landed", msg.convoyID),
			m.fetchConvoyList(), m.gatedPollAgentState())

	case convoyCloseResultMsg:
		return m.toastResult(msg.err,
			"Convoy close failed",
			fmt.Sprintf("Convoy %s closed", msg.convoyID),
			m.fetchConvoyList())

	case mailInboxMsg:
		if msg.err == nil && m.reads.accept(msg.seq, readInbox) {
			m.gasTown.SetMailMessages(msg.messages)
		}
		return m, nil

	case mailReplyResultMsg:
		return m.toastResult(msg.err, "Reply failed", "Reply sent", m.fetchMailInbox())

	case mailArchiveResultMsg:
		return m.toastResult(msg.err,
			"Archive failed",
			fmt.Sprintf("Archived %s", msg.messageID),
			m.fetchMailInbox())

	case mailSendResultMsg:
		display := msg.subject
		if len(display) > 30 {
			display = display[:27] + "..."
		}
		return m.toastResult(msg.err,
			"Send failed",
			fmt.Sprintf("Sent to %s: %s", msg.address, display),
			m.fetchMailInbox())

	case mailMarkReadResultMsg:
		if msg.err == nil {
			return m, m.fetchMailInbox()
		}
		return m, nil

	case mailMarkAllReadResultMsg:
		return m.toastResult(msg.err, "Mark all read failed", "All messages marked read", m.fetchMailInbox())

	case convoyWatchResultMsg:
		return m.toastResult(msg.err,
			"Watch failed",
			fmt.Sprintf("Watching convoy %s", msg.convoyID))

	case convoyUnwatchResultMsg:
		return m.toastResult(msg.err,
			"Unwatch failed",
			fmt.Sprintf("Unwatched convoy %s", msg.convoyID))

	case moleculeDAGMsg:
		if msg.err == nil && msg.dag != nil {
			// Only apply if still viewing the same issue
			if m.detail.Issue != nil && m.detail.Issue.ID == msg.issueID && m.reads.accept(msg.seq, readMolecule, msg.issueID) {
				m.detail.SetMolecule(msg.issueID, msg.dag, msg.progress)
			}
		}
		return m, nil

	case moleculeStepDoneMsg:
		if msg.err != nil {
			toast, cmd := components.ShowToast(
				fmt.Sprintf("Step done failed: %s", msg.err),
				components.ToastError, toastDuration,
			)
			m.toast = toast
			return m, cmd
		}
		label := fmt.Sprintf("Step %s done", msg.result.StepID)
		if msg.result.Complete {
			label = "Molecule complete!"
		} else if msg.result.NextStepTitle != "" {
			label = fmt.Sprintf("Step done, next: %s", msg.result.NextStepTitle)
		}
		toast, cmd := components.ShowToast(label, components.ToastSuccess, toastDuration)
		m.toast = toast
		// Re-fetch molecule data to reflect the change
		cmds := []tea.Cmd{cmd}
		if m.detail.Issue != nil && m.detail.MoleculeIssueID != "" {
			issueID := m.detail.Issue.ID
			cmds = append(cmds, m.fetchMoleculeDAG(issueID))
		}
		return m, tea.Batch(cmds...)

	case commentsMsg:
		if msg.err == nil {
			if m.detail.Issue != nil && m.detail.Issue.ID == msg.issueID && m.reads.accept(msg.seq, readComments, msg.issueID) {
				m.detail.SetComments(msg.issueID, msg.comments)
			}
		}
		return m, nil

	case issueDetailMsg:
		if msg.err == nil && msg.issue != nil {
			if m.detail.Issue != nil && m.detail.Issue.ID == msg.issueID && m.reads.accept(msg.seq, readDetail, msg.issueID) {
				m.detail.SetRichDetail(msg.issueID, msg.issue)
			}
		}
		return m, nil

	case costsMsg:
		if msg.err == nil && msg.costs != nil && m.reads.accept(msg.seq, readCosts) {
			m.gasTown.SetCosts(msg.costs)
			m.recomputeVelocity()
		}
		return m, nil

	case activityMsg:
		if msg.err == nil && len(msg.events) > 0 && m.reads.accept(msg.seq, readActivity) {
			m.gasTown.SetEvents(msg.events)
		}
		return m, nil

	case vitalsMsg:
		if msg.err == nil && msg.vitals != nil && m.reads.accept(msg.seq, readVitals) {
			m.gasTown.SetVitals(msg.vitals)
		}
		return m, nil

	case recoveryResultMsg:
		return m.handleRecoveryResult(msg)

	case pruneResultMsg:
		if msg.err != nil {
			prefix := "bd prune"
			if msg.dryRun {
				prefix = "bd prune --dry-run"
			}
			toast, cmd := components.ShowToast(
				fmt.Sprintf("%s: %s", prefix, msg.err),
				components.ToastError, toastDuration,
			)
			m.toast = toast
			return m, cmd
		}
		label := "Pruned"
		if msg.dryRun {
			label = "Prune preview"
		}
		summary := msg.summary
		if summary == "" {
			summary = "(no output)"
		}
		toast, cmd := components.ShowToast(
			fmt.Sprintf("%s: %s", label, summary),
			components.ToastSuccess, toastDuration,
		)
		m.toast = toast
		if !msg.dryRun {
			// Force refresh so the parade drops any pruned issues.
			m.lastFileMod = time.Time{}
			refresh := m.refreshAfterMutation("")
			return m, tea.Batch(cmd, refresh)
		}
		return m, cmd

	case claimNextReadyMsg:
		if msg.err != nil {
			toast, cmd := components.ShowToast(
				fmt.Sprintf("bd ready --claim: %s", msg.err),
				components.ToastError, toastDuration,
			)
			m.toast = toast
			return m, cmd
		}
		if msg.issue == nil {
			text, level := "No ready work to claim", components.ToastInfo
			if msg.stale != "" {
				text, level = "bd found no ready work, but "+msg.stale, components.ToastWarn
			}
			toast, cmd := components.ShowToast(text, level, toastDuration)
			m.toast = toast
			return m, cmd
		}
		toast, toastCmd := components.ShowToast(
			fmt.Sprintf("Claimed %s — %s", msg.issue.ID, msg.issue.Title),
			components.ToastSuccess, toastDuration,
		)
		m.toast = toast
		m.pendingSelectID = msg.issue.ID
		m.detail.RichIssueID = ""
		m.lastFileMod = time.Time{}
		refresh := m.refreshAfterMutation(msg.issue.ID)
		return m, tea.Batch(toastCmd, refresh)

	case mutateResultMsg:
		if errors.Is(msg.err, data.ErrChangedElsewhere) {
			// bd's guard caught a change mg never saw, so nothing was written.
			// Show the issue as it is now rather than an error to retry.
			toast, toastCmd := components.ShowToast(
				fmt.Sprintf("%s changed elsewhere \u2014 %s not saved, reloaded", msg.issueID, msg.action),
				components.ToastWarn, toastDuration,
			)
			m.toast = toast
			m.lastFileMod = time.Time{}
			return m, tea.Batch(toastCmd, m.refreshAfterMutation(msg.issueID))
		}
		if msg.err != nil {
			text := fmt.Sprintf("Failed: %s %s \u2014 %s", msg.action, msg.issueID, msg.err)
			if m.noteSchemaRefusal(msg.err, false) {
				text = fmt.Sprintf("bd refused %s %s: a schema change needs your decision \u2014 press D", msg.action, msg.issueID)
			}
			toast, cmd := components.ShowToast(text, components.ToastError, toastDuration)
			m.toast = toast
			return m, cmd
		}
		text, level := fmt.Sprintf("%s \u2192 %s", msg.issueID, msg.action), components.ToastSuccess
		if msg.warn != "" {
			text, level = text+" ("+msg.warn+")", components.ToastWarn
		}
		toast, toastCmd := components.ShowToast(text, level, toastDuration)
		m.toast = toast
		if msg.action == "noted" {
			m.detail.RichIssueID = ""
		}
		// Refetch the COMMENTS list with the reload below, rather than
		// leaving mg's own comment out until the selection changes.
		if msg.action == "comment added" && m.detail.CommentsIssueID == msg.issueID {
			m.detail.CommentsIssueID = ""
		}
		if msg.claimedID != "" {
			m.pendingSelectID = msg.claimedID
			m.detail.RichIssueID = ""
		}
		if msg.createdID != "" {
			m.pendingSelectID = msg.createdID
		}
		// Force reload: reset lastFileMod for JSONL, or immediate fetch for CLI
		m.lastFileMod = time.Time{}
		cmds := []tea.Cmd{toastCmd, m.refreshAfterMutation(msg.issueID)}
		// Trigger confetti on close
		isClose := strings.HasPrefix(msg.action, "closed")
		if !m.noAnimations && isClose && m.width > 0 && m.height > 0 {
			m.confetti = NewConfetti(m.width, m.height)
			cmds = append(cmds, m.confetti.Tick())
		}
		return m, tea.Batch(cmds...)

	case currentIssueMsg:
		if msg.issueID == "" {
			return m, nil
		}
		m.currentIssueID = msg.issueID
		if len(m.parade.Items) > 0 {
			m.restoreParadeSelection(msg.issueID)
			m.syncSelection()
		} else {
			m.pendingCurrentID = msg.issueID
		}
		return m, nil

	case doctorResultMsg:
		if msg.result == nil {
			return m, nil
		}
		m.doctorResult = msg.result
		// Convert data.DoctorDiagnostic to gastown.DoctorDiagnostic
		var diags []gastown.DoctorDiagnostic
		for _, d := range msg.result.Diagnostics {
			diags = append(diags, gastown.DoctorDiagnostic{
				Name:        d.Name,
				Status:      d.Status,
				Category:    d.Category,
				Explanation: d.Explanation,
				Commands:    d.Commands,
			})
		}
		m.doctorProblems = gastown.DoctorProblems(diags)
		if m.showProblems {
			m.problems.SetProblems(m.allProblems())
		}
		if m.showDoctor {
			m.doctor.SetResult(msg.result)
		}
		return m, nil

	case beadsContextMsg:
		m.beadsContext = msg.ctx
		// bd reports its own version here, so a known-bad install is caught
		// without spawning `bd --version` on top of the context fetch.
		if msg.ctx != nil {
			if warning := data.BdVersionWarning(msg.ctx.BdVersion); warning != "" {
				toast, toastCmd := components.ShowToast(warning, components.ToastWarn, criticalToastDuration)
				m.toast = toast
				return m, toastCmd
			}
		}
		return m, nil

	case agentFinishedMsg:
		// Reset lastFileMod to force reload on next poll cycle.
		m.lastFileMod = time.Time{}
		refresh := m.requestRefresh()
		return m, tea.Batch(refresh, m.gatedPollAgentState())
	}
	return m, nil
}
