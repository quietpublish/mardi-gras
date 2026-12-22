package views

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
	"github.com/matt-wright86/mardi-gras/internal/ui"
)

// GasTownSection tracks which section of the panel has focus.
type GasTownSection int

const (
	SectionAgents GasTownSection = iota
	SectionConvoys
	SectionMail
)

// ActionType identifies a user action from the Gas Town panel.
type ActionType string

const (
	ActionNudge           ActionType = "nudge"
	ActionHandoff         ActionType = "handoff"
	ActionDecommission    ActionType = "decommission"
	ActionConvoyLand      ActionType = "convoy_land"
	ActionConvoyClose     ActionType = "convoy_close"
	ActionConvoyWatch     ActionType = "convoy_watch"
	ActionConvoyUnwatch   ActionType = "convoy_unwatch"
	ActionMailReply       ActionType = "mail_reply"
	ActionMailArchive     ActionType = "mail_archive"
	ActionMailRead        ActionType = "mail_read"
	ActionMailMarkAllRead ActionType = "mail_mark_all_read"
	ActionMailCompose     ActionType = "mail_compose"
)

// GasTownActionMsg carries user intent from the Gas Town panel back to app.go.
type GasTownActionMsg struct {
	Type     ActionType
	Agent    gastown.AgentRuntime
	ConvoyID string
	Mail     gastown.MailMessage
}

// GasTown renders the Gas Town control surface panel in place of the detail pane.
type GasTown struct {
	name     string                     // backend display name ("Gas Town" / "Gas City"); "" reads as Gas Town
	supports func(gastown.Feature) bool // the driver's Supports; nil offers everything
	width    int
	height   int
	// selFrom and selTo are the selected item's first and last lines within
	// the section being rendered; renderContent turns them into body lines
	// for fitPanel. Render scratch, not state.
	selFrom, selTo int
	status         *gastown.TownStatus
	env            gastown.Env
	agentCursor    int            // cursor index within the agent list
	section        GasTownSection // which section has focus

	// Convoy state
	convoyCursor   int                    // cursor within convoy list
	convoyDetails  []gastown.ConvoyDetail // rich convoy data from gt convoy list
	expandedConvoy int                    // index of expanded convoy, -1 = none

	// Mail state
	mailCursor   int                   // cursor within mail list
	mailMessages []gastown.MailMessage // messages from gt mail inbox
	expandedMail int                   // index of expanded message, -1 = none

	// Costs data
	costs *gastown.CostsOutput

	// Activity feed
	events []gastown.Event

	// Vitals data (server health + backups)
	vitals *gastown.Vitals

	// Velocity metrics
	velocity *gastown.VelocityMetrics

	// Agent scorecards (HOP quality aggregates)
	scorecards []gastown.AgentScorecard

	// Convoy predictions
	predictions []gastown.ConvoyPrediction

	// Liveness tick state
	tickCount      int                  // incremented every tick for animations
	workStartTimes map[string]time.Time // agent name -> when they started working

	// loadingFrame holds the current spinner glyph while the orchestrator
	// status is being fetched (empty when not loading). The app feeds it a
	// fresh frame each spinner tick; renderContent shows the animated loading
	// line whenever it is set.
	loadingFrame string

	// statusErr is the last orchestrator status failure, shown when there is no
	// status to fall back on. statusErrBackend selects the remediation hint.
	statusErr        error
	statusErrBackend string

	// Activity sparkline data (computed from events)
	agentHistograms map[string][]int // agent name -> bucketed event counts
	agentEventCount map[string]int   // agent name -> total event count
	maxEventCount   int              // max event count across all agents (for heat scaling)
}

// NewGasTown creates a Gas Town panel.
func NewGasTown(width, height int) GasTown {
	return GasTown{
		width:          width,
		height:         height,
		expandedConvoy: -1,
		expandedMail:   -1,
		workStartTimes: make(map[string]time.Time),
	}
}

// SetSize updates dimensions.
func (g *GasTown) SetSize(width, height int) {
	g.width = width
	g.height = height
}

// SetStatus updates the panel with fresh Gas Town state.
func (g *GasTown) SetStatus(status *gastown.TownStatus, env gastown.Env) {
	// Track work start times: record when agents transition to "working"
	if status != nil {
		if g.workStartTimes == nil {
			g.workStartTimes = make(map[string]time.Time)
		}
		currentWorking := make(map[string]bool)
		for _, a := range status.Agents {
			if a.State == "working" {
				currentWorking[a.Name] = true
				if _, tracked := g.workStartTimes[a.Name]; !tracked {
					g.workStartTimes[a.Name] = time.Now()
				}
			}
		}
		// Clean up agents that stopped working
		for name := range g.workStartTimes {
			if !currentWorking[name] {
				delete(g.workStartTimes, name)
			}
		}
	}

	g.status = status
	g.env = env
	// Clamp cursor to valid range when agent list changes
	if status != nil && g.agentCursor >= len(status.Agents) {
		g.agentCursor = max(len(status.Agents)-1, 0)
	}
}

// Tick advances the liveness animation state.
func (g *GasTown) Tick() {
	g.tickCount++
}

// TickCount returns the current tick for external use.
func (g *GasTown) TickCount() int {
	return g.tickCount
}

// SetStatusError records why the last orchestrator status fetch failed, so the
// panel can say so instead of showing a loading line forever. backend is the
// Driver.Backend() name, used only to pick the remediation hint. Pass a nil err
// to clear (on success, or when a retry starts).
// SetBackendName names the orchestrator in the panel's text (mg-enb).
func (g *GasTown) SetBackendName(name string) { g.name = name }

// SetSupports hands the panel the driver's Supports, so its key hints leave
// out what this backend cannot do (mg-bfy.15).
func (g *GasTown) SetSupports(supports func(gastown.Feature) bool) { g.supports = supports }

// offers reports whether the backend can do f; with no driver wired, it can.
func (g GasTown) offers(f gastown.Feature) bool { return g.supports == nil || g.supports(f) }

// displayName is the backend name for the panel's text.
func (g GasTown) displayName() string {
	if g.name == "" {
		return "Gas Town"
	}
	return g.name
}

func (g *GasTown) SetStatusError(err error, backend string) {
	g.statusErr = err
	g.statusErrBackend = backend
}

// renderStatusError explains an unreachable orchestrator and what to check.
// The hint is backend-specific because the two failure modes look nothing alike:
// a missing `gt` binary versus a supervisor that is not listening.
func (g *GasTown) renderStatusError(contentWidth int) string {
	title := lipgloss.NewStyle().
		Foreground(ui.BrightGold).
		Bold(true).
		Render(ui.SymTown + " " + g.displayName() + " status unavailable")

	detail := lipgloss.NewStyle().
		Width(contentWidth).
		Foreground(ui.Muted).
		Render(g.statusErr.Error())

	hint := "Check the orchestrator is reachable, then press ctrl+g again to retry."
	switch g.statusErrBackend {
	case gastown.BackendGasCity:
		hint = "The Gas City supervisor did not answer. Check it is running, or point\n" +
			"mg at it with MG_GC_API=<url> (MG_GC_API=auto reads ~/.gc/supervisor.log).\n" +
			"Press ctrl+g again to retry."
	case gastown.BackendGasTown:
		hint = "The `gt` CLI did not answer. Check gt is installed and on PATH, and that\n" +
			"this directory is inside a Gas Town workspace.\n" +
			"Press ctrl+g again to retry."
	}
	hintBlock := lipgloss.NewStyle().
		Width(contentWidth).
		Foreground(ui.Muted).
		Render(hint)

	return lipgloss.JoinVertical(lipgloss.Left, title, "", detail, "", hintBlock)
}

// SetLoadingFrame sets the spinner glyph shown on the loading line while the
// orchestrator status is being fetched. Pass "" when not loading.
func (g *GasTown) SetLoadingFrame(frame string) {
	g.loadingFrame = frame
}

// SetConvoyDetails updates the convoy detail list from gt convoy list --json.
func (g *GasTown) SetConvoyDetails(convoys []gastown.ConvoyDetail) {
	g.convoyDetails = convoys
	if g.convoyCursor >= len(convoys) {
		g.convoyCursor = max(len(convoys)-1, 0)
	}
}

// SelectedAgent returns the currently selected agent, or nil if none.
func (g *GasTown) SelectedAgent() *gastown.AgentRuntime {
	if g.section != SectionAgents {
		return nil
	}
	if g.status == nil || len(g.status.Agents) == 0 {
		return nil
	}
	if g.agentCursor >= 0 && g.agentCursor < len(g.status.Agents) {
		return &g.status.Agents[g.agentCursor]
	}
	return nil
}

// SelectedConvoy returns the currently selected convoy, or nil if none.
func (g *GasTown) SelectedConvoy() *gastown.ConvoyDetail {
	if g.section != SectionConvoys {
		return nil
	}
	if len(g.convoyDetails) == 0 {
		return nil
	}
	if g.convoyCursor >= 0 && g.convoyCursor < len(g.convoyDetails) {
		return &g.convoyDetails[g.convoyCursor]
	}
	return nil
}

// SetMailMessages updates the mail list from gt mail inbox --json.
func (g *GasTown) SetMailMessages(msgs []gastown.MailMessage) {
	g.mailMessages = msgs
	if g.mailCursor >= len(msgs) {
		g.mailCursor = max(len(msgs)-1, 0)
	}
}

// SetCosts updates the cost data from gt costs --json.
func (g *GasTown) SetCosts(costs *gastown.CostsOutput) {
	g.costs = costs
}

// GetCosts returns the current cost data for velocity computation.
func (g *GasTown) GetCosts() *gastown.CostsOutput {
	return g.costs
}

// GetConvoys returns the current convoy details for predictions.
func (g *GasTown) GetConvoys() []gastown.ConvoyDetail {
	return g.convoyDetails
}

// SetEvents updates the activity event feed and recomputes sparkline data.
func (g *GasTown) SetEvents(events []gastown.Event) {
	g.events = events

	// Compute per-agent histograms (8 buckets over last 24h)
	g.agentHistograms = gastown.AgentActivityHistogram(events, 8, 24*time.Hour)
	g.agentEventCount = gastown.AgentEventCount(events)
	g.maxEventCount = 0
	for _, c := range g.agentEventCount {
		if c > g.maxEventCount {
			g.maxEventCount = c
		}
	}
}

// SetVitals updates the server health and backup data.
func (g *GasTown) SetVitals(v *gastown.Vitals) {
	g.vitals = v
}

// SetVelocity updates the velocity metrics.
func (g *GasTown) SetVelocity(v *gastown.VelocityMetrics) {
	g.velocity = v
}

// SetScorecards updates the agent quality scorecards.
func (g *GasTown) SetScorecards(cards []gastown.AgentScorecard) {
	g.scorecards = cards
}

// SetPredictions updates the convoy completion predictions.
func (g *GasTown) SetPredictions(preds []gastown.ConvoyPrediction) {
	g.predictions = preds
}

// SelectedMail returns the currently selected mail message, or nil if none.
func (g *GasTown) SelectedMail() *gastown.MailMessage {
	if g.section != SectionMail {
		return nil
	}
	if len(g.mailMessages) == 0 {
		return nil
	}
	if g.mailCursor >= 0 && g.mailCursor < len(g.mailMessages) {
		return &g.mailMessages[g.mailCursor]
	}
	return nil
}

// AgentCount returns the number of agents in the current status.
func (g *GasTown) AgentCount() int {
	if g.status == nil {
		return 0
	}
	return len(g.status.Agents)
}

// Section returns the currently focused section.
func (g *GasTown) Section() GasTownSection {
	return g.section
}

// Update handles key messages for the Gas Town panel.
// Returns a tea.Cmd when the panel wants to emit an action back to app.go.
func (g GasTown) Update(msg tea.Msg) (GasTown, tea.Cmd) {
	km, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return g, nil
	}

	switch km.String() {
	case "tab":
		// Cycle through sections: Agents → Convoys → Mail → Agents
		switch g.section {
		case SectionAgents:
			if len(g.convoyDetails) > 0 {
				g.section = SectionConvoys
			} else if len(g.mailMessages) > 0 {
				g.section = SectionMail
			}
		case SectionConvoys:
			if len(g.mailMessages) > 0 {
				g.section = SectionMail
			} else {
				g.section = SectionAgents
			}
		case SectionMail:
			g.section = SectionAgents
		}
		return g, nil

	case "j", "down":
		g.moveCursorDown()
		return g, nil

	case "k", "up":
		g.moveCursorUp()
		return g, nil

	case "g":
		g.jumpTop()
		return g, nil

	case "G":
		g.jumpBottom()
		return g, nil

	case "enter":
		switch g.section {
		case SectionConvoys:
			if g.expandedConvoy == g.convoyCursor {
				g.expandedConvoy = -1
			} else {
				g.expandedConvoy = g.convoyCursor
			}
		case SectionMail:
			if g.expandedMail == g.mailCursor {
				g.expandedMail = -1
			} else {
				g.expandedMail = g.mailCursor
				// Emit mark-read action when expanding
				if m := g.SelectedMail(); m != nil && !m.Read {
					mail := *m
					return g, func() tea.Msg {
						return GasTownActionMsg{Type: ActionMailRead, Mail: mail}
					}
				}
			}
		}
		return g, nil

	case "n":
		if g.section == SectionAgents {
			if a := g.SelectedAgent(); a != nil {
				agent := *a
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionNudge, Agent: agent}
				}
			}
		}

	case "h":
		if g.section == SectionAgents {
			if a := g.SelectedAgent(); a != nil {
				agent := *a
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionHandoff, Agent: agent}
				}
			}
		}

	case "K":
		if g.section == SectionAgents {
			if a := g.SelectedAgent(); a != nil && a.Role == "polecat" {
				agent := *a
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionDecommission, Agent: agent}
				}
			}
		}

	case "l":
		if g.section == SectionConvoys {
			if c := g.SelectedConvoy(); c != nil {
				convoyID := c.ID
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionConvoyLand, ConvoyID: convoyID}
				}
			}
		}

	case "x":
		if g.section == SectionConvoys {
			if c := g.SelectedConvoy(); c != nil {
				convoyID := c.ID
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionConvoyClose, ConvoyID: convoyID}
				}
			}
		}

	case "r":
		if g.section == SectionMail {
			if m := g.SelectedMail(); m != nil {
				mail := *m
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionMailReply, Mail: mail}
				}
			}
		}

	case "d":
		if g.section == SectionMail {
			if m := g.SelectedMail(); m != nil {
				mail := *m
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionMailArchive, Mail: mail}
				}
			}
		}

	case "R":
		if g.section == SectionMail {
			return g, func() tea.Msg {
				return GasTownActionMsg{Type: ActionMailMarkAllRead}
			}
		}

	case "W":
		if g.section == SectionConvoys {
			if c := g.SelectedConvoy(); c != nil {
				convoyID := c.ID
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionConvoyUnwatch, ConvoyID: convoyID}
				}
			}
		}

	case "w":
		switch g.section {
		case SectionConvoys:
			if c := g.SelectedConvoy(); c != nil {
				convoyID := c.ID
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionConvoyWatch, ConvoyID: convoyID}
				}
			}
		case SectionAgents:
			if a := g.SelectedAgent(); a != nil {
				agent := *a
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionMailCompose, Agent: agent}
				}
			}
		case SectionMail:
			if m := g.SelectedMail(); m != nil {
				// Compose a new message to the sender of the selected mail
				agent := gastown.AgentRuntime{
					Name:    m.From,
					Address: m.From,
				}
				return g, func() tea.Msg {
					return GasTownActionMsg{Type: ActionMailCompose, Agent: agent}
				}
			}
		}
	}

	return g, nil
}

func (g *GasTown) moveCursorDown() {
	switch g.section {
	case SectionAgents:
		count := g.AgentCount()
		if count > 0 && g.agentCursor < count-1 {
			g.agentCursor++
		}
	case SectionConvoys:
		count := len(g.convoyDetails)
		if count > 0 && g.convoyCursor < count-1 {
			g.convoyCursor++
		}
	case SectionMail:
		count := len(g.mailMessages)
		if count > 0 && g.mailCursor < count-1 {
			g.mailCursor++
		}
	}
}

func (g *GasTown) moveCursorUp() {
	switch g.section {
	case SectionAgents:
		if g.agentCursor > 0 {
			g.agentCursor--
		}
	case SectionConvoys:
		if g.convoyCursor > 0 {
			g.convoyCursor--
		}
	case SectionMail:
		if g.mailCursor > 0 {
			g.mailCursor--
		}
	}
}

func (g *GasTown) jumpTop() {
	switch g.section {
	case SectionAgents:
		g.agentCursor = 0
	case SectionConvoys:
		g.convoyCursor = 0
	case SectionMail:
		g.mailCursor = 0
	}
}

func (g *GasTown) jumpBottom() {
	switch g.section {
	case SectionAgents:
		count := g.AgentCount()
		if count > 0 {
			g.agentCursor = count - 1
		}
	case SectionConvoys:
		count := len(g.convoyDetails)
		if count > 0 {
			g.convoyCursor = count - 1
		}
	case SectionMail:
		count := len(g.mailMessages)
		if count > 0 {
			g.mailCursor = count - 1
		}
	}
}

// View renders the Gas Town panel with border, fitted to its height with the
// selected agent, convoy or message on screen and the key hints pinned below
// (mg-bfy.8). It used to scroll only the agent list, by a guessed row count,
// and let everything else run off the bottom.
func (g GasTown) View() string {
	body, from, to := g.renderContent()
	footer := strings.Split(g.renderHints(), "\n")
	if g.status == nil {
		footer = nil
	}
	return ui.GasTownBorder.Height(g.height).
		Render(fitPanel(body, from, to, footer, max(g.width-2, 1), g.height))
}

// markSel records which lines of the section being rendered belong to item
// cursor, given the section's entries and the entry each item starts at.
// Entries can hold several lines, so they are counted, not indexed.
func (g *GasTown) markSel(lines []string, starts []int, cursor int) {
	if cursor < 0 || cursor >= len(starts) {
		return
	}
	lineOf := func(entry int) int {
		n := 0
		for _, l := range lines[:entry] {
			n += strings.Count(l, "\n") + 1
		}
		return n
	}
	end := len(lines)
	if cursor+1 < len(starts) {
		end = starts[cursor+1]
	}
	g.selFrom, g.selTo = lineOf(starts[cursor]), lineOf(end)-1
}

// renderContent returns the panel's body lines (without the hint footer) and
// the selected item's first and last line in them; from is -1 when nothing in
// the body is selected.
func (g *GasTown) renderContent() (body []string, from, to int) {
	contentWidth := max(g.width-3, 20) // border (1) + padding (1) + right margin (1)

	if g.status == nil {
		// While a fetch is in flight the app feeds us a spinner frame; show an
		// animated loading line so the slow `gt`/`gc` status poll (seconds to
		// tens of seconds) doesn't read as frozen.
		if g.loadingFrame != "" {
			spin := lipgloss.NewStyle().Foreground(ui.Gold).Render(g.loadingFrame)
			return []string{lipgloss.NewStyle().
				Width(contentWidth).
				Foreground(ui.Muted).
				Render(spin + " Loading " + g.displayName() + " status…")}, -1, -1
		}
		// A failed fetch with no data to fall back on. Without this the panel
		// dropped back to the loading/unavailable line and sat there forever,
		// so an unreachable orchestrator was indistinguishable from a slow one.
		if g.statusErr != nil {
			return []string{g.renderStatusError(contentWidth)}, -1, -1
		}
		msg := ui.SymTown + " " + g.displayName() + " not available"
		if g.env.Available {
			msg = ui.SymTown + " Loading " + g.displayName() + " status..."
		}
		return []string{lipgloss.NewStyle().
			Width(contentWidth).
			Foreground(ui.Muted).
			Render(msg)}, -1, -1
	}

	from, to = -1, -1
	var sections []string
	// add appends a section; focused says it holds the cursor, so the lines
	// markSel recorded while rendering it are offset into the body.
	add := func(section string, focused bool) {
		if focused {
			base := 0
			for _, s := range sections {
				base += strings.Count(s, "\n") + 1
			}
			from, to = base+g.selFrom, base+g.selTo
		}
		sections = append(sections, section)
	}

	g.selFrom, g.selTo = -1, -1
	add(renderTownHeader(g.displayName(), g.env, g.status), false)
	roster := g.renderAgentRoster(contentWidth) // sets selFrom/selTo first
	add(roster, g.section == SectionAgents && g.selFrom >= 0)

	if len(g.status.Rigs) > 0 {
		sections = append(sections, renderRigs(g.status.Rigs, contentWidth))
	}

	if len(g.convoyDetails) > 0 {
		g.selFrom = -1
		convoys := g.renderConvoyDetails(contentWidth)
		add(convoys, g.section == SectionConvoys && g.selFrom >= 0)
	} else if len(g.status.Convoys) > 0 {
		sections = append(sections, renderConvoys(g.status.Convoys, contentWidth))
	}

	if len(g.mailMessages) > 0 {
		g.selFrom = -1
		mail := g.renderMail(contentWidth)
		add(mail, g.section == SectionMail && g.selFrom >= 0)
	}

	if g.costs != nil {
		sections = append(sections, g.renderCosts(contentWidth))
	}

	if g.vitals != nil {
		sections = append(sections, g.renderVitals(contentWidth))
	}

	if len(g.events) > 0 {
		sections = append(sections, g.renderActivity(contentWidth))
	}

	if g.velocity != nil {
		sections = append(sections, g.renderVelocity(contentWidth))
	}

	if len(g.scorecards) > 0 {
		sections = append(sections, g.renderScorecards(contentWidth))
	}

	return strings.Split(strings.Join(sections, "\n"), "\n"), from, to
}

func renderTownHeader(name string, env gastown.Env, status *gastown.TownStatus) string {
	var lines []string

	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(ui.BrightGold).
		Render(ui.SymTown + " " + strings.ToUpper(name))
	lines = append(lines, title)
	lines = append(lines, "")

	if env.Role != "" {
		lines = append(lines, ui.GasTownLabel.Render("Role: ")+ui.RoleBadge(env.Role))
	}
	if env.Rig != "" {
		lines = append(lines, ui.GasTownLabel.Render("Rig:  ")+ui.GasTownValue.Render(env.Rig))
	}
	if env.Scope != "" {
		lines = append(lines, ui.GasTownLabel.Render("Scope: ")+ui.GasTownValue.Render(env.Scope))
	}

	// Summary counts
	working := status.WorkingCount()
	total := len(status.Agents)
	mail := status.UnreadMail()

	summary := fmt.Sprintf("%d/%d agents working", working, total)
	if mail > 0 {
		// Town-wide; the MAIL section below is your inbox. Unlabelled, the
		// two counts (4 vs 2) read as a contradiction (mg-6ia).
		summary += fmt.Sprintf("  %s %d unread across agents", ui.SymMail, mail)
	}
	lines = append(lines, "")
	lines = append(lines, ui.GasTownValue.Render(summary))

	return strings.Join(lines, "\n")
}

// renderAgentRoster renders the agent list with a selectable cursor.
func (g *GasTown) renderAgentRoster(width int) string {
	agents := g.status.Agents
	var lines []string

	agentTitle := "AGENTS" + ui.Superscript(len(agents))
	lines = append(lines, ui.SectionDivider(agentTitle, width, g.section == SectionAgents))

	if len(agents) == 0 {
		lines = append(lines, ui.GasTownLabel.Render("  No agents registered"))
		return strings.Join(lines, "\n")
	}

	// Column widths, with narrow-pane breakpoints: shrink Role, then drop
	// the sparkline and the Work column, so rows never overflow (audit #3).
	nameW := 14
	roleW := 14
	stateW := 16 // extra room for "● working 15m"
	if width < 90 {
		roleW = 9
	}
	sparkW := 8
	const minWork = 12
	showSpark := width >= nameW+roleW+stateW+sparkW+9+minWork
	if !showSpark {
		sparkW = 0
	}
	showWork := width >= nameW+roleW+stateW+9+minWork
	showTag := width >= 80 // bracketed session tag is the first thing to go

	// The name column fits the widest "name [tag]", so a runtime tag such
	// as [claude/haiku] sits inside it instead of shoving the row right
	// (mg-6ia).
	for _, a := range agents {
		if w := ansi.StringWidth(agentNameLabel(a, showTag)); w > nameW {
			nameW = min(w, 30)
		}
	}

	// Header row (extra space for heat indicator column)
	headerStyle := lipgloss.NewStyle().Foreground(ui.Dim).Bold(true)
	workHeader := "Work"
	if !showWork {
		workHeader = ""
	}
	header := fmt.Sprintf("   %-*s %-*s %-*s %s",
		nameW, "Name", roleW, "Role", stateW, "State", workHeader)
	lines = append(lines, headerStyle.Render(header))
	lines = append(lines, lipgloss.NewStyle().Foreground(ui.Dim).Render(
		"  "+strings.Repeat("─", width-4)))

	var starts []int
	for i, a := range agents {
		starts = append(starts, len(lines))
		isSelected := g.section == SectionAgents && i == g.agentCursor

		// State symbol + color (with breathing dot for working agents)
		stateSym := ui.AgentStateSymbol(a.State)

		stateColor := ui.AgentStateColor(a.State)
		// Breathing effect: working agents alternate bright/dim on tick
		if a.State == "working" && g.tickCount%2 == 1 {
			stateColor = ui.DimGreen
		}
		stateStyle := lipgloss.NewStyle().Foreground(stateColor)

		// Append work duration for working agents
		stateLabel := stateSym + " " + a.State
		if a.State == "working" {
			if started, ok := g.workStartTimes[a.Name]; ok {
				stateLabel += " " + formatDuration(time.Since(started))
			}
		}
		// Cells are padded by display width: an emoji state symbol (🔧) is
		// two columns but one rune, and %-*s misaligned the row (mg-6ia).
		stateStr := stateStyle.Render(fitCell(stateLabel, stateW))

		// Role with color
		roleStyle := lipgloss.NewStyle().Foreground(ui.RoleColor(a.Role))
		roleStr := roleStyle.Render(fitCell(a.Role, roleW))

		// Name (with agent info tag and dog symbol)
		nameStyle := lipgloss.NewStyle().Foreground(ui.Light)
		if isSelected {
			nameStyle = nameStyle.Bold(true).Foreground(ui.White)
		}
		label := agentNameLabel(a, showTag)
		var nameStr string
		if tag := agentTag(a, showTag); tag != "" && ansi.StringWidth(label) <= nameW {
			plain := agentNameLabel(a, false)
			nameStr = nameStyle.Render(plain) +
				lipgloss.NewStyle().Foreground(ui.Dim).Render(" ["+tag+"]") +
				strings.Repeat(" ", nameW-ansi.StringWidth(label))
		} else {
			nameStr = nameStyle.Render(fitCell(label, nameW))
		}

		// Heat indicator (single char showing activity level)
		heat := ui.HeatChar(g.agentEventCount[a.Name], g.maxEventCount)

		// Work title (truncated) — leave room for sparkline
		workWidth := max(width-nameW-roleW-stateW-sparkW-9, 4) // 9 = spaces + heat + mail padding
		work := a.WorkTitle
		if work == "" && a.HookBead != "" {
			work = a.HookBead
		}
		if work == "" && a.FirstSubject != "" {
			work = ui.SymMail + " " + a.FirstSubject
		}
		if work == "" {
			work = "-"
		}
		work = truncateGT(work, workWidth)
		if !showWork {
			work = ""
		}
		workStyle := lipgloss.NewStyle().Foreground(ui.Muted)

		// Activity sparkline (8-char mini graph)
		sparkline := ""
		if hist, ok := g.agentHistograms[a.Name]; ok && showSpark {
			sparkline = " " + ui.RenderSparkline(hist, sparkW)
		}

		// Mail indicator
		mailStr := ""
		if a.Mail > 0 {
			mailStr = lipgloss.NewStyle().Foreground(ui.StatusMail).Render(
				fmt.Sprintf(" %s%d", ui.SymMail, a.Mail))
		}

		// Cursor indicator
		prefix := "  "
		if isSelected {
			prefix = ui.ItemCursor.Render(ui.Cursor+" ") + ""
		}

		row := fmt.Sprintf("%s%s%s %s %s %s%s%s",
			prefix, heat, nameStr, roleStr, stateStr, workStyle.Render(work), sparkline, mailStr)

		if isSelected {
			row = ui.SelectedRow(row, width)
		}

		lines = append(lines, row)
	}
	g.markSel(lines, starts, g.agentCursor)

	return strings.Join(lines, "\n")
}

func renderRigs(rigs []gastown.RigStatus, width int) string {
	var lines []string

	lines = append(lines, ui.SectionDivider("RIGS", width, false))

	for _, r := range rigs {
		var badges []string
		badges = append(badges, fmt.Sprintf("%d polecats", r.PolecatCount))
		if r.CrewCount > 0 {
			badges = append(badges, fmt.Sprintf("%d crew", r.CrewCount))
		}
		if r.HasWitness {
			badges = append(badges, "witness")
		}
		if r.HasRefinery {
			badges = append(badges, "refinery")
		}

		nameStyle := lipgloss.NewStyle().Foreground(ui.Light).Bold(true)
		infoStyle := lipgloss.NewStyle().Foreground(ui.Muted)

		// Dead rig indicator: 0 polecats = skull prefix
		prefix := "  "
		if r.PolecatCount == 0 {
			prefix = "  " + lipgloss.NewStyle().Foreground(ui.StatusStalled).Render(ui.SymDeadRig) + " "
			nameStyle = nameStyle.Foreground(ui.StatusStalled)
		}

		line := fmt.Sprintf("%s%s  %s",
			prefix,
			nameStyle.Render(r.Name),
			infoStyle.Render(strings.Join(badges, " | ")))
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

// renderConvoyDetails renders the rich convoy section with cursor and expand/collapse.
func (g *GasTown) renderConvoyDetails(width int) string {
	var lines []string

	convoyTitle := "CONVOYS" + ui.Superscript(len(g.convoyDetails))
	lines = append(lines, ui.SectionDivider(convoyTitle, width, g.section == SectionConvoys))

	var starts []int
	for i, c := range g.convoyDetails {
		starts = append(starts, len(lines))
		isSelected := g.section == SectionConvoys && i == g.convoyCursor
		isExpanded := i == g.expandedConvoy

		// Status badge
		statusColor := ui.Muted
		if c.Status == "open" {
			statusColor = ui.BrightGreen
		}
		statusStyle := lipgloss.NewStyle().Foreground(statusColor)

		// Expand/collapse indicator
		expandSym := "+"
		if isExpanded {
			expandSym = "-"
		}

		// Cursor
		prefix := "  "
		if isSelected {
			prefix = ui.ItemCursor.Render(ui.Cursor+" ") + ""
		}

		// Count label: use server-computed ProgressPct if available
		countLabel := fmt.Sprintf("%d/%d", c.Completed, c.Total)
		if c.ProgressPct > 0 {
			countLabel = fmt.Sprintf("%d/%d (%.0f%%)", c.Completed, c.Total, c.ProgressPct)
		}

		titleLine := fmt.Sprintf("%s%s %s  %s  %s",
			prefix,
			lipgloss.NewStyle().Foreground(ui.Dim).Render(expandSym),
			ui.GasTownValue.Render(truncateGT(c.Title, width-20)),
			statusStyle.Render("["+c.Status+"]"),
			countLabel)

		if isSelected {
			titleLine = ui.SelectedRow(titleLine, width)
		}
		lines = append(lines, titleLine)

		// Ready/active counts + assignees (from gt v0.11.0+)
		if c.ReadyCount > 0 || c.ActiveCount > 0 || len(c.Assignees) > 0 {
			dimStyle := lipgloss.NewStyle().Foreground(ui.Dim)
			var chips []string
			if c.ReadyCount > 0 {
				chips = append(chips, fmt.Sprintf("%d ready", c.ReadyCount))
			}
			if c.ActiveCount > 0 {
				chips = append(chips, fmt.Sprintf("%d active", c.ActiveCount))
			}
			if len(c.Assignees) > 0 {
				chips = append(chips, strings.Join(c.Assignees, ", "))
			}
			lines = append(lines, dimStyle.Render("    "+strings.Join(chips, "  ")))
		}

		// Progress bar + ETA prediction
		barWidth := max(width-16, 10)
		bar := progressBar(c.Completed, c.Total, barWidth)
		barLine := fmt.Sprintf("    %s", bar)

		// Append ETA if prediction exists for this convoy
		for _, pred := range g.predictions {
			if pred.ConvoyID == c.ID && pred.ETALabel != "" && pred.ETALabel != "unknown" {
				etaStyle := lipgloss.NewStyle().Foreground(ui.Dim)
				barLine += etaStyle.Render(fmt.Sprintf("  ETA ~%s", pred.ETALabel))
				break
			}
		}
		lines = append(lines, barLine)

		// Compact pipeline visualization (when collapsed)
		if !isExpanded && len(c.Tracked) > 0 {
			statuses := make([]string, len(c.Tracked))
			for j, t := range c.Tracked {
				statuses[j] = t.Status
			}
			pipeWidth := max(width-8, 10)
			lines = append(lines, "    "+ui.ConvoyPipeline(statuses, pipeWidth))
		}

		// Expanded: show tracked issues
		if isExpanded && len(c.Tracked) > 0 {
			for _, t := range c.Tracked {
				sym := ui.SymIdle
				issueColor := ui.Muted
				switch t.Status {
				case "closed":
					sym = ui.SymResolved
					issueColor = ui.BrightGreen
				case "in_progress", "hooked":
					sym = ui.SymWorking
					issueColor = ui.BrightGold
				case "open":
					sym = ui.SymLinedUp
				}
				style := lipgloss.NewStyle().Foreground(issueColor)

				issueLine := fmt.Sprintf("      %s %s",
					style.Render(sym),
					style.Render(truncateGT(t.ID+" "+t.Title, width-10)))

				if t.Worker != "" {
					workerStyle := lipgloss.NewStyle().Foreground(ui.Dim)
					issueLine += workerStyle.Render(fmt.Sprintf(" [%s]", t.Worker))
				}

				lines = append(lines, issueLine)
			}
		}
	}
	g.markSel(lines, starts, g.convoyCursor)

	return strings.Join(lines, "\n")
}

// renderMail renders the mail section with cursor and expand/collapse.
func (g *GasTown) renderMail(width int) string {
	var lines []string

	// Count unread
	unread := 0
	for _, m := range g.mailMessages {
		if !m.Read {
			unread++
		}
	}

	titleStr := "MAIL" + ui.Superscript(len(g.mailMessages))
	if unread > 0 {
		titleStr = fmt.Sprintf("MAIL%s (%d unread in your inbox)", ui.Superscript(len(g.mailMessages)), unread)
	}
	lines = append(lines, ui.SectionDivider(titleStr, width, g.section == SectionMail))

	var starts []int
	for i, m := range g.mailMessages {
		starts = append(starts, len(lines))
		isSelected := g.section == SectionMail && i == g.mailCursor
		isExpanded := i == g.expandedMail

		// Unread indicator
		unreadSym := " "
		if !m.Read {
			unreadSym = lipgloss.NewStyle().Foreground(ui.StatusMail).Render(ui.SymMail)
		}

		// Priority indicator
		prioStyle := lipgloss.NewStyle().Foreground(ui.Muted)
		switch m.Priority {
		case "urgent":
			prioStyle = lipgloss.NewStyle().Foreground(ui.PrioP0)
		case "high":
			prioStyle = lipgloss.NewStyle().Foreground(ui.PrioP1)
		}

		// From (truncated)
		from := m.From
		if len(from) > 18 {
			from = from[:15] + "..."
		}
		fromStyle := lipgloss.NewStyle().Foreground(ui.Light)
		if !m.Read {
			fromStyle = fromStyle.Bold(true)
		}

		// Subject (truncated)
		subjectWidth := max(width-24, 10)
		subject := truncateGT(m.Subject, subjectWidth)
		subjectStyle := lipgloss.NewStyle().Foreground(ui.Muted)
		if !m.Read {
			subjectStyle = lipgloss.NewStyle().Foreground(ui.White)
		}

		// Cursor
		prefix := "  "
		if isSelected {
			prefix = ui.ItemCursor.Render(ui.Cursor+" ") + ""
		}

		// Type badge
		typeBadge := ""
		switch m.Type {
		case "task":
			typeBadge = prioStyle.Render("[task] ")
		case "scavenge":
			typeBadge = prioStyle.Render("[scav] ")
		}

		row := fmt.Sprintf("%s%s %s %s%s",
			prefix, unreadSym, fromStyle.Render(from), typeBadge, subjectStyle.Render(subject))

		if isSelected {
			row = ui.SelectedRow(row, width)
		}
		lines = append(lines, row)

		// Expanded: show full message body
		if isExpanded {
			bodyWidth := max(width-8, 20)
			body := m.Body
			if body == "" {
				body = "(no body)"
			}
			// Wrap body lines. Meta collapses to a single "from X · 2d ago"
			// line so an expanded message doesn't dominate the pane (audit #18).
			bodyStyle := lipgloss.NewStyle().Foreground(ui.Light).Width(bodyWidth)
			dimStyle := lipgloss.NewStyle().Foreground(ui.Dim)
			meta := dimStyle.Render("from ") + fromStyle.Render(m.From)
			if m.Time != "" {
				mailAge := m.Time
				if t, err := time.Parse(time.RFC3339, m.Time); err == nil {
					mailAge = data.RelativeAge(time.Since(t))
				}
				meta += dimStyle.Render(" · ") + lipgloss.NewStyle().Foreground(ui.Muted).Render(mailAge)
			}
			lines = append(lines, "      "+meta)
			for _, bline := range strings.Split(bodyStyle.Render(body), "\n") {
				lines = append(lines, "      "+bline)
			}
			lines = append(lines, "")
		}
	}
	g.markSel(lines, starts, g.mailCursor)

	return strings.Join(lines, "\n")
}

// renderConvoys renders the basic convoy section (fallback when no detail data).
func renderConvoys(convoys []gastown.ConvoyInfo, width int) string {
	var lines []string

	lines = append(lines, ui.SectionDivider("CONVOYS", width, false))

	for _, c := range convoys {
		statusStyle := lipgloss.NewStyle().Foreground(ui.Muted)
		if c.Status == "rolling" || c.Status == "active" || c.Status == "open" {
			statusStyle = lipgloss.NewStyle().Foreground(ui.BrightGreen)
		}
		titleLine := fmt.Sprintf("  %s  %s",
			ui.GasTownValue.Render(c.Title),
			statusStyle.Render("["+c.Status+"]"))
		lines = append(lines, titleLine)

		barWidth := max(width-16, 10)
		bar := progressBar(c.Done, c.Total, barWidth)
		label := fmt.Sprintf("%d/%d", c.Done, c.Total)
		lines = append(lines, fmt.Sprintf("  %s %s", bar, ui.GasTownLabel.Render(label)))
	}

	return strings.Join(lines, "\n")
}

// renderCosts renders the costs section with per-role breakdown.
func (g *GasTown) renderCosts(width int) string {
	c := g.costs
	var lines []string

	totalLabel := fmt.Sprintf("$%.2f", c.Total.Cost)
	if c.Period != "" {
		totalLabel = fmt.Sprintf("%s: $%.2f", c.Period, c.Total.Cost)
	}
	lines = append(lines, ui.SectionDivider("COSTS", width, false))
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(ui.Muted).Render(totalLabel))

	if len(c.ByRole) > 0 {
		for _, rc := range c.ByRole {
			roleStyle := lipgloss.NewStyle().Foreground(ui.RoleColor(rc.Role))
			costStyle := lipgloss.NewStyle().Foreground(ui.Muted)
			line := fmt.Sprintf("  %-12s %d sessions  %s",
				roleStyle.Render(rc.Role),
				rc.Sessions,
				costStyle.Render(fmt.Sprintf("$%.2f", rc.Cost)))
			lines = append(lines, line)
		}
	}

	if c.Total.InputTokens > 0 || c.Total.OutputTokens > 0 {
		tokenStyle := lipgloss.NewStyle().Foreground(ui.Dim)
		lines = append(lines, tokenStyle.Render(
			fmt.Sprintf("  tokens: %dk in / %dk out",
				c.Total.InputTokens/1000, c.Total.OutputTokens/1000)))
	}

	return strings.Join(lines, "\n")
}

// renderVitals renders the server health and backup freshness section.
func (g *GasTown) renderVitals(width int) string {
	v := g.vitals
	var lines []string

	lines = append(lines, ui.SectionDivider("VITALS", width, false))

	// Fallback: if structured parse failed, render raw text dimmed
	if v.Raw != "" {
		dimStyle := lipgloss.NewStyle().Foreground(ui.Dim)
		for _, rawLine := range strings.Split(v.Raw, "\n") {
			lines = append(lines, dimStyle.Render("  "+rawLine))
		}
		return strings.Join(lines, "\n")
	}

	greenStyle := lipgloss.NewStyle().Foreground(ui.BrightGreen)
	redStyle := lipgloss.NewStyle().Foreground(ui.StateBackoff)
	dimStyle := lipgloss.NewStyle().Foreground(ui.Dim)

	// Servers
	for _, s := range v.Servers {
		indicator := greenStyle.Render("*")
		if !s.Running {
			indicator = redStyle.Render("*")
		}
		serverLine := fmt.Sprintf("  %s %s", indicator, s.Port)
		if s.Label != "" {
			serverLine += "  " + s.Label
		}
		if s.PID > 0 {
			serverLine += dimStyle.Render(fmt.Sprintf("  PID %d", s.PID))
		}
		if !s.Running {
			serverLine += "  " + redStyle.Render("stopped")
		}
		lines = append(lines, serverLine)

		// Detail line (disk, connections, latency)
		var details []string
		if s.DiskUsage != "" {
			details = append(details, s.DiskUsage)
		}
		if s.Connections != "" {
			details = append(details, s.Connections)
		}
		if s.Latency != "" {
			details = append(details, s.Latency)
		}
		if len(details) > 0 {
			lines = append(lines, dimStyle.Render("    "+strings.Join(details, "  ")))
		}
	}

	// Backups
	if v.Backups.LocalLabel != "" || v.Backups.JSONLLabel != "" {
		if v.Backups.LocalLabel != "" {
			label := dimStyle.Render(v.Backups.LocalLabel)
			if v.Backups.LocalOK {
				label = greenStyle.Render(v.Backups.LocalLabel)
			}
			lines = append(lines, fmt.Sprintf("  %s  %s", dimStyle.Render("Local:"), label))
		}
		if v.Backups.JSONLLabel != "" {
			label := dimStyle.Render(v.Backups.JSONLLabel)
			if v.Backups.JSONLOK {
				label = greenStyle.Render(v.Backups.JSONLLabel)
			}
			lines = append(lines, fmt.Sprintf("  %s  %s", dimStyle.Render("JSONL:"), label))
		}
	}

	if len(lines) == 1 {
		lines = append(lines, dimStyle.Render("  no data"))
	}

	return strings.Join(lines, "\n")
}

// renderVelocity renders the workflow velocity metrics section.
func (g *GasTown) renderVelocity(width int) string {
	v := g.velocity
	var lines []string

	lines = append(lines, ui.SectionDivider("VELOCITY", width, false))

	// Issues line
	labelStyle := lipgloss.NewStyle().Foreground(ui.Dim)
	valStyle := lipgloss.NewStyle().Foreground(ui.Light)
	greenStyle := lipgloss.NewStyle().Foreground(ui.BrightGreen)

	issuesLine := fmt.Sprintf("  %s +%d today (+%d week)   %s %d today (%d week)   %s %d open",
		labelStyle.Render("Issues"),
		v.CreatedToday, v.CreatedWeek,
		greenStyle.Render("closed"),
		v.ClosedToday, v.ClosedWeek,
		valStyle.Render(""),
		v.OpenCount)
	lines = append(lines, issuesLine)

	// Agents line
	if v.TotalAgents > 0 {
		pct := 0
		if v.TotalAgents > 0 {
			pct = v.WorkingAgents * 100 / v.TotalAgents
		}
		agentsLine := fmt.Sprintf("  %s %d/%d working (%d%%)",
			labelStyle.Render("Agents"),
			v.WorkingAgents, v.TotalAgents, pct)
		lines = append(lines, agentsLine)
	}

	// Cost line
	if v.TodayCost > 0 || v.TodaySessions > 0 {
		costLine := fmt.Sprintf("  %s $%.2f today   %d sessions",
			labelStyle.Render("Cost  "),
			v.TodayCost, v.TodaySessions)
		lines = append(lines, costLine)
	}

	// Dual sparkline: created (top) vs closed (bottom) by day
	if len(v.CreatedByDay) > 0 || len(v.ClosedByDay) > 0 {
		sparkW := min(width-12, 14)
		topStyle := lipgloss.NewStyle().Foreground(ui.BrightGold)
		botStyle := lipgloss.NewStyle().Foreground(ui.BrightGreen)
		spark := ui.DualSparkline(v.CreatedByDay, v.ClosedByDay, sparkW, topStyle, botStyle)
		sparkLine := fmt.Sprintf("  %s %s  %s/%s",
			labelStyle.Render("7 day"),
			spark,
			topStyle.Render("created"),
			botStyle.Render("closed"))
		lines = append(lines, sparkLine)
	}

	return strings.Join(lines, "\n")
}

// renderActivity renders the activity feed section.
func (g *GasTown) renderActivity(width int) string {
	var lines []string

	lines = append(lines, ui.SectionDivider("ACTIVITY", width, false))
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(ui.Muted).Render(
		fmt.Sprintf("last %d events", len(g.events))))

	for _, ev := range g.events {
		ts := formatEventTime(ev.Timestamp)
		label := eventLabel(ev)
		detail := eventDetail(ev, width-24)

		tsStyle := lipgloss.NewStyle().Foreground(ui.Dim)
		labelStyle := lipgloss.NewStyle().Foreground(eventColor(ev))
		detailStyle := lipgloss.NewStyle().Foreground(ui.Light)

		line := fmt.Sprintf("  %s  %s  %s",
			tsStyle.Render(fmt.Sprintf("%-8s", ts)),
			labelStyle.Render(fmt.Sprintf("%-10s", label)),
			detailStyle.Render(truncateGT(detail, width-24)))
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

// eventLabel returns a short label for an event type.
func eventLabel(ev gastown.Event) string {
	switch ev.Type {
	case "session_start":
		return "session"
	case "session_death":
		return "death"
	case "sling":
		return "sling"
	case "nudge":
		return "nudge"
	case "handoff":
		return "handoff"
	case "spawn":
		return "spawn"
	case "patrol_started":
		return "patrol"
	default:
		return ev.Type
	}
}

// eventColor returns a theme color for an event type.
func eventColor(ev gastown.Event) color.Color {
	switch ev.Type {
	case "sling":
		return ui.BrightGreen // dispatch = forward motion
	case "session_death":
		return ui.StateBackoff // death = red
	case "nudge":
		return ui.BrightGold
	case "handoff":
		return ui.BrightPurple
	case "session_start", "spawn":
		return ui.StateSpawn // start = cyan
	case "patrol_started":
		return ui.RoleDeacon // patrol = blue (deacon activity)
	default:
		return ui.Muted
	}
}

// eventDetail extracts a human-readable detail from the event payload.
func eventDetail(ev gastown.Event, _ int) string {
	actor := shortenActor(ev.Actor)
	switch ev.Type {
	case "sling":
		target := gastown.EventPayloadString(ev, "target")
		bead := gastown.EventPayloadString(ev, "bead")
		if target != "" {
			detail := actor + " -> " + shortenActor(target)
			if bead != "" {
				detail += "  " + bead
			}
			return detail
		}
	case "nudge":
		target := gastown.EventPayloadString(ev, "target")
		reason := gastown.EventPayloadString(ev, "reason")
		if target != "" {
			detail := actor + " -> " + shortenActor(target)
			if reason != "" {
				if len(reason) > 30 {
					reason = reason[:27] + "..."
				}
				detail += "  \"" + reason + "\""
			}
			return detail
		}
	case "session_start":
		topic := gastown.EventPayloadString(ev, "topic")
		if topic != "" {
			return actor + " started (" + topic + ")"
		}
		return actor + " started"
	case "session_death":
		reason := gastown.EventPayloadString(ev, "reason")
		if reason != "" {
			return actor + " (" + reason + ")"
		}
		return actor
	case "handoff":
		subject := gastown.EventPayloadString(ev, "subject")
		if subject != "" {
			return actor + ": " + subject
		}
		return actor
	case "spawn":
		polecat := gastown.EventPayloadString(ev, "polecat")
		if polecat != "" {
			return actor + " -> " + polecat
		}
		return actor
	}
	return actor
}

// shortenActor strips common prefixes for compact display.
func shortenActor(s string) string {
	// Already short
	if len(s) <= 16 {
		return s
	}
	return s
}

// formatDuration renders a duration as a compact human-readable label.
func formatDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	}
}

// formatEventTime formats an RFC3339 timestamp as a relative time string.
func formatEventTime(ts string) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return ts
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

// renderScorecards renders the agent scorecards section.
func (g *GasTown) renderScorecards(width int) string {
	var lines []string

	lines = append(lines, ui.SectionDivider("SCORECARDS", width, false))
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(ui.Muted).Render(
		fmt.Sprintf("%d agents", len(g.scorecards))))

	labelStyle := lipgloss.NewStyle().Foreground(ui.Dim)
	nameStyle := lipgloss.NewStyle().Foreground(ui.Light)

	for _, sc := range g.scorecards {
		line := fmt.Sprintf("  %-12s %s%s",
			nameStyle.Render(sc.Name),
			labelStyle.Render(fmt.Sprintf("%d", sc.IssuesClosed)),
			labelStyle.Render(" closed"))
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

func (g *GasTown) renderHints() string {
	var hint string
	switch g.section {
	case SectionAgents:
		hint = "n nudge  w mail  "
		if g.offers(gastown.FeatureHandoff) {
			hint += "h handoff  "
		}
		hint += "K decommission  j/k navigate  tab section"
	case SectionConvoys:
		hint = "enter expand  "
		if g.offers(gastown.FeatureConvoyLand) {
			hint += "l land  "
		}
		hint += "x close  "
		if g.offers(gastown.FeatureConvoyWatch) {
			hint += "w watch  W unwatch  "
		}
		hint += "j/k navigate  tab section"
	case SectionMail:
		hint = "enter read  r reply  w compose  d archive  R mark-all-read  j/k navigate  tab section"
	}
	return "\n" + ui.GasTownHint.Render(hint)
}

// progressBar renders a unicode block progress bar with per-block gradient coloring.
func progressBar(done, total, width int) string {
	if total <= 0 || width <= 0 {
		return strings.Repeat(ui.SymProgressEmpty, width)
	}
	pct := float64(done) * 100.0 / float64(total)
	return ui.GradientBar(pct, width, ui.GradientProgress)
}

// truncateGT truncates a string for the Gas Town panel.
// agentTag is the bracketed runtime tag shown after an agent's name, or ""
// (none, the pane is narrow, or it just restates the name; audit #5).
func agentTag(a gastown.AgentRuntime, show bool) string {
	tag := ""
	switch {
	case a.AgentAlias != "" && a.AgentInfo != "":
		tag = a.AgentAlias
	case a.AgentInfo != "":
		tag = a.AgentInfo
	}
	if !show || tag == "" || strings.EqualFold(tag, a.Name) {
		return ""
	}
	return tag
}

// agentNameLabel is an agent's name column as plain text: the dog symbol
// for dogs, the name, and the runtime tag when shown.
func agentNameLabel(a gastown.AgentRuntime, showTag bool) string {
	name := a.Name
	if a.Role == "dog" {
		name = ui.SymDog + " " + name
	}
	if tag := agentTag(a, showTag); tag != "" {
		name += " [" + tag + "]"
	}
	return name
}

// fitCell truncates s to width display columns (with "…") and pads it to
// exactly width, counting wide characters as two columns.
func fitCell(s string, width int) string {
	if ansi.StringWidth(s) > width {
		s = ansi.Truncate(s, width, "…")
	}
	return s + strings.Repeat(" ", max(width-ansi.StringWidth(s), 0))
}

func truncateGT(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-3]) + "..."
}
