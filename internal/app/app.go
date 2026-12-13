// Package app provides the root BubbleTea model for Mardi Gras. It handles
// message routing, keyboard input, and view composition, orchestrating all
// views and components into a unified TUI.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/matt-wright86/mardi-gras/internal/codexapp"
	"github.com/matt-wright86/mardi-gras/internal/codexstore"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"
	"github.com/matt-wright86/mardi-gras/internal/agent"
	"github.com/matt-wright86/mardi-gras/internal/components"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
	"github.com/matt-wright86/mardi-gras/internal/ui"
	"github.com/matt-wright86/mardi-gras/internal/views"
)

// Pane tracks which panel is focused.
type Pane int

const (
	PaneParade Pane = iota
	PaneDetail
)

// LayoutPreset defines panel arrangement modes.
type LayoutPreset int

const (
	LayoutDefault LayoutPreset = iota // parade + detail (2:3 split)
	LayoutGasTown                     // parade + gas town
	LayoutWide                        // full-width parade only
	layoutPresetCount
)

const (
	toastDuration = 4 * time.Second
	// criticalToastDuration is for warnings the user must not miss, such as a
	// bd install that is actively damaging the database it reads.
	criticalToastDuration   = 15 * time.Second
	changeIndicatorDuration = 30 * time.Second
)

// Model is the root BubbleTea model.
type Model struct {
	issues        []data.Issue
	groups        map[data.ParadeStatus][]data.Issue
	parade        views.Parade
	detail        views.Detail
	header        components.Header
	activPane     Pane
	width         int
	height        int
	watchPath     string
	pathExplicit  bool
	lastFileMod   time.Time
	blockingTypes map[string]bool
	excludeTypes  map[string]bool
	excludeLabels map[string]bool
	filterInput   textinput.Model
	// filterMatched of filterTotal searchable issues match the query; set
	// by rebuildParade for the filter bar's counter.
	filterMatched int
	filterTotal   int
	// startupSkipped is the malformed-line count from the initial load,
	// toasted once the TUI is up (see WithSkippedLines).
	startupSkipped int
	filtering      bool
	showHelp       bool
	help           components.Help
	ready          bool
	spinner        spinner.Model // branded loading spinner (shown until ready)
	agentAvail     bool
	agentRuntime   agent.Runtime
	projectDir     string
	inTmux         bool
	activeAgents   map[string]string   // issueID -> tmux window name
	gtEnv          gastown.Env         // Gas Town environment, read once at startup
	driver         gastown.Driver      // Orchestrator seam; GTDriver today (gt CLI)
	townStatus     *gastown.TownStatus // Latest gt status, nil when unavailable
	gasTown        views.GasTown       // Gas Town control surface panel
	showGasTown    bool                // Whether the Gas Town panel replaces detail

	// Toast notification
	toast components.Toast

	// Confetti animation
	confetti Confetti

	// Change indicators: issue ID -> when a reload last saw it change. Each
	// dot expires changeIndicatorDuration after its own change.
	changedIDs map[string]time.Time

	// Focus mode, and who "you" are for it (resolved on first use)
	focusMode     bool
	actor         string
	actorResolved bool

	// Issue creation form
	creating   bool
	createForm components.CreateForm

	// Issue edit form
	editing  bool
	editForm components.EditForm

	// Command palette
	showPalette bool
	palette     components.Palette
	startedAt   time.Time // guards ":" palette trigger during terminal negotiation

	// Formula picker state
	formulaPicking bool
	formulaTarget  string
	formulaMulti   []string

	// Nudge input state
	nudging     bool
	nudgeInput  textinput.Model
	nudgeTarget string

	// Sling target prompt (Gas City dispatch needs an explicit target agent)
	slingTargeting     bool
	slingTargetInput   textinput.Model
	slingTargetIDs     []string
	slingTargetFormula string

	// Quick-action input state (comment, note, assign, label, link)
	qaMode  string // "comment", "note", "assign", "label", "link"
	qaInput textinput.Model
	qaID    string // issue ID for the action
	qaFrom  string // the issue's assignee when an assign prompt opened, for bd's --if-assignee guard

	// Convoy creation state
	convoyCreating bool
	convoyInput    textinput.Model
	convoyIssueIDs []string
	convoyEpicID   string // non-empty when creating from an epic

	// Mail reply state
	mailReplying   bool
	mailReplyID    string
	mailReplyInput textinput.Model

	// Mail compose state (two-step: subject then body)
	mailComposing      bool
	mailComposeStep    int // 0 = subject, 1 = body
	mailComposeAddress string
	mailComposeSubject string
	mailComposeInput   textinput.Model

	// Problems view
	showProblems bool
	problems     views.Problems

	// Doctor diagnostics overlay
	showDoctor bool
	doctor     views.Doctor

	// Recent changes overlay (the bd events journal feed)
	showChanges bool
	changes     views.Changes

	// Codex transcript overlay + per-issue session registry
	showCodex       bool
	codexTranscript views.CodexTranscript
	codexSessions   map[string]*codexSession
	// codexStore remembers each issue's codex thread across runs of mg so the
	// transcript can offer to resume it. Nil when no state directory exists.
	codexStore *codexstore.Store

	// Codex follow-up reply input state. Activated by `r` while the
	// transcript overlay is open and the prior turn is terminal.
	// codexReplyID captures the issue ID at input-open time so submit
	// resolves the session by the captured ID rather than current parade
	// selection — guards against the user scrolling the parade mid-typing.
	codexReplying   bool
	codexReplyID    string
	codexReplyInput textinput.Model

	// Codex approval modal (exec/patch). When approving is true the dialog
	// captures input; currentApproval holds the in-flight request (for its RawID
	// and issue), and pendingApprovals queues any that arrive while one is open.
	approving        bool
	approvalDialog   components.ApprovalDialog
	currentApproval  codexApprovalRequestMsg
	pendingApprovals []codexApprovalRequestMsg

	// Recovery confirmation dialog
	recovering     bool
	recoveryDialog components.RecoveryDialog

	// Duplicate check on create: the dialog, and the create it holds back
	dupDialogOpen bool
	dupDialog     components.DuplicateDialog
	pendingCreate *components.CreateFormResult

	// Data source mode (JSONL file watcher vs bd CLI polling)
	sourceMode data.SourceMode

	// Issue reload loop: the single owner of bd list / JSONL refreshes
	refresh refreshLoop

	// Live updates: the bd events journal as a reload trigger
	journal journalLoop

	// The orchestrator's bead event stream, another reload trigger
	beadStream beadStream

	// Jev, the optional judge: client, verdict cache, circuit breaker
	jev jevLoop
	// Jev's formula ranking for the selected issue (installed list + cache)
	jevFormula jevFormula

	// Dolt resilience state machine
	sourceHealth   data.SourceHealth
	jsonlPath      string // Cached JSONL path resolved on first fallback probe
	healthChecking bool   // True when CLIHealthCheck side-poll is active

	// Startup: issue ID from bd show --current, consumed after first parade build
	pendingCurrentID string
	pendingSelectID  string
	currentIssueID   string // active issue shown in header

	// Single-flight gate for gt status polls
	gtPollInFlight bool

	// Agent pane capture: captureWanted asks Update to capture the selected
	// issue's pane; captureInFlight keeps it to one capture at a time.
	captureWanted   bool
	captureInFlight bool

	// townStatusErr is the last orchestrator status failure. It stops
	// gasTownLoading() spinning forever on a backend that will never answer,
	// and is cleared whenever a fresh poll starts or a poll succeeds.
	townStatusErr error

	// Gas Town panel liveness tick
	gasTownTicking bool

	// Layout preset (cycle with command palette)
	layoutPreset LayoutPreset

	// Bead string shimmer animation
	beadOffset int

	// Metadata schema from .beads/config.yaml
	metadataSchema *data.MetadataSchema

	// Workspace identity from bd context --json (fetched at startup)
	beadsContext *data.BeadsContext

	// Doctor diagnostics from bd doctor --agent --json (fetched at startup)
	doctorResult   *data.DoctorResult
	doctorProblems []gastown.Problem

	// Patrol scan from gt patrol scan --json (background TTL poll)
	patrolScan         *gastown.PatrolScanResult
	patrolScanInFlight bool
	lastPatrolScan     time.Time

	// Shared terminal control-sequence guard (used by both the Bubble Tea
	// filter and app-level deferred key handling).
	oscGuard *OSCGuard

	// Deferred printable key handling for non-text-entry modes.
	pendingKeys  []pendingDeferredKey
	pendingKeyID uint64

	// When true, confetti and header shimmer animations are disabled.
	noAnimations bool

	// Transient flag set by rebuildParade when the previously-selected issue ID
	// was not found in the new issue set. Cleared by the FileChangedMsg handler
	// after firing a toast.
	selectionLost bool
	lostIssueID   string
}

// Filters bundles CLI-level filter inputs so the New/NewWithGuard surface
// area stays small as more filter axes are added.
type Filters struct {
	ExcludeTypes  map[string]bool
	ExcludeLabels map[string]bool
}

// New creates a new app model from loaded issues.
func New(issues []data.Issue, source data.Source, blockingTypes map[string]bool, filters ...Filters) Model {
	return NewWithGuard(issues, source, blockingTypes, nil, false, filters...)
}

// NewWithGuard creates a new app model from loaded issues and attaches a
// shared OSC guard when one is provided. When noAnimations is true, confetti
// and header shimmer animations are disabled.
func NewWithGuard(issues []data.Issue, source data.Source, blockingTypes map[string]bool, guard *OSCGuard, noAnimations bool, filters ...Filters) Model {
	var f Filters
	if len(filters) > 0 {
		f = filters[0]
	}
	groups := data.GroupByParade(data.ExcludeByLabel(data.ExcludeByType(issues, f.ExcludeTypes), f.ExcludeLabels), blockingTypes)

	watchPath := source.Path
	pathExplicit := source.Explicit
	projectDir := source.ProjectDir

	lastFileMod := time.Time{}
	if watchPath != "" {
		if mod, err := data.FileModTime(watchPath); err == nil {
			lastFileMod = mod
		}
	}
	ti := textinput.New()
	ti.Prompt = ui.InputPrompt.Render("/ ")
	ti.Placeholder = "Filter type:bug, label:foo, p1, or fuzzy text..."
	ti.SetWidth(50)

	gtEnv := gastown.Detect()
	metaSchema := data.LoadMetadataSchema(projectDir)

	m := Model{
		issues:         issues,
		groups:         groups,
		activPane:      PaneParade,
		watchPath:      watchPath,
		pathExplicit:   pathExplicit,
		lastFileMod:    lastFileMod,
		blockingTypes:  blockingTypes,
		excludeTypes:   f.ExcludeTypes,
		excludeLabels:  f.ExcludeLabels,
		filterInput:    ti,
		agentAvail:     agent.Available(),
		agentRuntime:   agent.DetectRuntime(),
		projectDir:     projectDir,
		inTmux:         agent.InTmux() && agent.TmuxAvailable(),
		activeAgents:   make(map[string]string),
		gtEnv:          gtEnv,
		driver:         gastown.SelectDriver(),
		gtPollInFlight: gtEnv.Available || gastown.GCEnabled(), // Init() launches the first poll; gate subsequent ones
		changedIDs:     make(map[string]time.Time),
		sourceMode:     source.Mode,
		metadataSchema: metaSchema,
		startedAt:      time.Now(),
		spinner:        newLoadingSpinner(),
		oscGuard:       guard,
		noAnimations:   noAnimations,
		codexSessions:  make(map[string]*codexSession),
	}
	if store, err := codexstore.New("", projectDir); err == nil {
		m.codexStore = store
	}
	m.journal = newJournalLoop(source.Mode, journalOptedOut() || m.orchestratorAvailable())
	m.jev = newJevLoop()
	if m.jev.enabled() {
		// The sweep's question set: focus mode's urgency and actionability
		// for every open issue (jev_focus.go).
		m.jev.questions = focusQuestions
	}
	return m
}

// Init implements tea.Model.
// NOTE: Init is a value receiver (tea.Model interface), so pointer-method mutations
// are lost. We call poll functions directly and pre-set gtPollInFlight in New().
// formBoxWidth is the create and edit forms' box width: content-fit
// rather than full width (audit #8).
func (m Model) formBoxWidth() int { return min(m.width-8, 64) }

// editIssueCmd writes the fields the edit form changed, one bd update each,
// stopping at the first failure.
func editIssueCmd(r components.EditFormResult) tea.Cmd {
	return func() tea.Msg {
		id := r.IssueID
		steps := []struct {
			field string
			write func() error
		}{
			{"title", func() error { return data.UpdateTitle(id, r.Title) }},
			{"type", func() error { return data.SetType(id, data.IssueType(r.Type)) }},
			{"priority", func() error { return data.SetPriority(id, components.ParsePriority(r.Priority)) }},
			{"status", func() error { return data.SetStatus(id, data.Status(r.FromStatus), data.Status(r.Status)) }},
			{"description", func() error { return data.UpdateDescription(id, r.Description) }},
		}
		for _, s := range steps {
			if !r.Has(s.field) {
				continue
			}
			if err := s.write(); err != nil {
				return mutateResultMsg{issueID: id, action: "edit " + s.field, err: err}
			}
		}
		return mutateResultMsg{issueID: id, action: "updated " + strings.Join(r.Changed, ", ")}
	}
}

// skippedLinesMsg reports malformed lines the initial load skipped.
type skippedLinesMsg struct{ n int }

// WithSkippedLines records malformed lines the initial load skipped. main
// also prints them to stderr, but the TUI covers that at once, so the
// TUI says it too, as a reload already does (mg-bmb).
func (m Model) WithSkippedLines(n int) Model {
	m.startupSkipped = n
	return m
}

func (m Model) Init() tea.Cmd {
	var agentPoll tea.Cmd
	if m.orchestratorAvailable() {
		agentPoll = m.pollGTStatus
	} else if m.inTmux {
		agentPoll = pollTmuxAgentState
	}
	cmds := []tea.Cmd{
		m.refreshTimer(m.refresh.tickGen),
		agentPoll,
	}
	if !m.noAnimations {
		cmds = append(cmds, headerShimmerCmd(), m.spinner.Tick)
	}
	if m.sourceMode == data.SourceCLI {
		cmds = append(cmds, fetchCurrentIssue, fetchDoctorDiagnostics, fetchBeadsContext)
	}
	if m.journal.busy {
		cmds = append(cmds, checkJournalEnabled) // New marked the loop busy for this
	}
	if cmd := m.startBeadStream(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if m.jev.enabled() {
		cmds = append(cmds, m.jevProbe())
	}
	if n := m.startupSkipped; n > 0 {
		cmds = append(cmds, func() tea.Msg { return skippedLinesMsg{n: n} })
	}
	return tea.Batch(cmds...)
}

// fetchCurrentIssue asks bd for the active issue ID at startup.
func fetchCurrentIssue() tea.Msg {
	id, _ := data.FetchCurrentIssueID()
	return currentIssueMsg{issueID: id}
}

// fetchDoctorDiagnostics runs bd doctor --agent --json in the background.
func fetchDoctorDiagnostics() tea.Msg {
	result, _ := data.FetchDoctorDiagnostics()
	return doctorResultMsg{result: result}
}

type beadsContextMsg struct {
	ctx *data.BeadsContext
}

// fetchBeadsContext runs bd context --json in the background at startup.
func fetchBeadsContext() tea.Msg {
	ctx, _ := data.FetchContext()
	return beadsContextMsg{ctx: ctx}
}

// focusActor is who focus mode treats as "you" (data.CurrentActor),
// resolved once, on first use: it can shell out to git.
func (m *Model) focusActor() string {
	if !m.actorResolved {
		m.actor = data.CurrentActor(m.projectDir)
		m.actorResolved = true
	}
	return m.actor
}

// orchestratorAvailable reports whether mg has a reachable orchestrator — Gas
// Town (`gt` on PATH) or the Gas City HTTP driver (see SelectDriver for how the
// backend is chosen). It gates the agent control surface. Because it's true
// whenever gtEnv.Available is true, existing Gas Town behavior is unchanged; it
// only additionally lights up the panel on a pure-Gas-City box with no `gt`.
func (m Model) orchestratorAvailable() bool {
	return m.gtEnv.Available || m.driver.Backend() == "gascity"
}

// needsOrchestrator answers an orchestrator-only key on a Beads-only
// machine. It used to do nothing at all, which reads as broken (mg-j87).
func (m Model) needsOrchestrator(key string) (tea.Model, tea.Cmd) {
	toast, cmd := components.ShowToast(key+" needs an orchestrator (Gas Town or Gas City)", components.ToastInfo, toastDuration)
	m.toast = toast
	return m, cmd
}

// gasTownLoading reports whether the Gas Town panel is open and still waiting on
// a status fetch — the window during which the loading spinner runs.
//
// The townStatusErr term matters: without it this is true whenever the panel is
// open with no status, so a backend that already failed kept spinning forever
// rather than ever reaching the error state.
func (m Model) gasTownLoading() bool {
	return m.showGasTown && m.townStatus == nil && m.townStatusErr == nil && m.orchestratorAvailable()
}

// activateGasTown shows the Gas Town panel and schedules its data refreshes.
func (m *Model) activateGasTown() tea.Cmd {
	if !m.orchestratorAvailable() {
		return nil
	}

	m.showGasTown = true
	m.showProblems = false
	m.gasTown.SetStatus(m.townStatus, m.gtEnv)

	cmds := []tea.Cmd{
		m.fetchConvoyList,
		m.fetchMailInbox,
		m.fetchCosts,
		m.fetchActivity,
		m.fetchVitals,
		m.gatedPollAgentState(),
	}
	if !m.gasTownTicking {
		cmds = append(cmds, gasTownTickCmd())
		m.gasTownTicking = true
	}
	// Restart the spinner loop so the loading line animates during the slow
	// status fetch. Safe to kick unconditionally: the spinner's tag mechanism
	// drops duplicate ticks, so this never produces a double-speed spinner.
	if m.townStatus == nil {
		cmds = append(cmds, m.spinner.Tick)
	}
	return tea.Batch(cmds...)
}

// allProblems returns the combined list of Gas Town agent problems, doctor diagnostics,
// and patrol scan findings.
func (m Model) allProblems() []gastown.Problem {
	problems := gastown.DetectProblems(m.townStatus, m.driver.Backend())
	problems = append(problems, m.doctorProblems...)
	problems = append(problems, gastown.PatrolScanProblems(m.patrolScan)...)
	return problems
}

// startQuickAction initializes the quick-action input bar for comment/assign/label/link.
func (m *Model) startQuickAction(mode, issueID, prompt, placeholder string) tea.Cmd {
	m.qaMode = mode
	m.qaID = issueID
	m.qaFrom = ""
	for _, iss := range m.issues {
		if iss.ID == issueID {
			m.qaFrom = iss.Assignee
			break
		}
	}
	m.qaInput = textinput.New()
	m.qaInput.Prompt = ui.InputPrompt.Render(prompt)
	m.qaInput.Placeholder = placeholder
	m.qaInput.SetWidth(50)
	m.qaInput.Focus()
	if sugs := m.promptSuggestions(mode, issueID); len(sugs) > 0 {
		m.qaInput.ShowSuggestions = true
		m.qaInput.SetSuggestions(sugs)
	}
	return textinput.Blink
}

// promptSuggestions are the completions a quick-action prompt offers: the
// people, labels and issue IDs already in the backlog. The prompts used to
// be bare inputs, so a label or an ID had to be typed from memory (mg-6c8).
func (m Model) promptSuggestions(mode, issueID string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		if v = strings.TrimSpace(v); v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	var current *data.Issue
	for i := range m.issues {
		if m.issues[i].ID == issueID {
			current = &m.issues[i]
		}
	}
	for _, iss := range m.issues {
		switch mode {
		case "assign":
			add(iss.Assignee)
			add(iss.Owner)
		case "label":
			for _, l := range iss.Labels {
				if current == nil || !slices.Contains(current.Labels, l) {
					add(l)
				}
			}
		case "link":
			if iss.ID != issueID {
				add(iss.ID)
			}
		}
	}
	sort.Strings(out)
	return out
}

// promptBar renders a quick-action prompt with its key hints, and for link
// the title of the issue it would link to.
func (m Model) promptBar() string {
	line := m.qaInput.View()
	if m.qaMode == "link" {
		target := m.qaInput.CurrentSuggestion()
		if target == "" {
			target = strings.TrimSpace(m.qaInput.Value())
		}
		for _, iss := range m.issues {
			if iss.ID == target {
				line += lipgloss.NewStyle().Foreground(ui.Dim).Render("  → " + iss.Title)
				break
			}
		}
	}
	hint := "enter save · esc cancel"
	if len(m.qaInput.AvailableSuggestions()) > 0 {
		hint = "tab complete · ↓ next · " + hint
	}
	chip := lipgloss.NewStyle().Foreground(ui.Dim).Render(hint)
	if gap := m.width - lipgloss.Width(line) - lipgloss.Width(chip) - 3; gap > 0 {
		line += strings.Repeat(" ", gap) + chip
	}
	return line
}

// agentFinishedMsg is sent when a launched claude session exits.
type agentFinishedMsg struct{ err error }

type agentLaunchedMsg struct {
	issueID    string
	windowName string
}

type agentLaunchErrorMsg struct {
	issueID string
	err     error
}

type agentStatusMsg struct {
	activeAgents map[string]string
}

type townStatusMsg struct {
	status *gastown.TownStatus
	err    error
}

type patrolScanMsg struct {
	scan *gastown.PatrolScanResult
	err  error
}

type slingResultMsg struct {
	issueID string
	formula string
	err     error
}

type formulaListMsg struct {
	formulas []string
	err      error
}

type unslingResultMsg struct {
	issueID string
	err     error
}

type multiSlingResultMsg struct {
	count   int
	formula string
	err     error
}

// slingWithRuntime dispatches via `gt sling`, passing `--agent codex` when
// the active mg runtime is codex so MG_AGENT_RUNTIME=codex propagates into
// Gas Town. Other runtimes keep gt's default agent selection (the v0.19.0
// contract is unchanged for claude/cursor users).
func slingWithRuntime(driver gastown.Driver, id string, runtime agent.Runtime) error {
	req := gastown.SlingRequest{IssueIDs: []string{id}}
	if runtime == agent.RuntimeCodex {
		req.Agent = "codex"
	}
	return driver.Sling(context.Background(), req)
}

// slingMultipleWithRuntime is the bulk variant of slingWithRuntime.
func slingMultipleWithRuntime(driver gastown.Driver, ids []string, runtime agent.Runtime) error {
	req := gastown.SlingRequest{IssueIDs: ids}
	if runtime == agent.RuntimeCodex {
		req.Agent = "codex"
	}
	return driver.Sling(context.Background(), req)
}

// openSlingTarget opens the target-agent prompt for a Gas City sling. Gas City
// requires an explicit target (unlike gt's auto-pick), so dispatch on the `gc`
// backend routes through here to collect one before slinging.
func (m Model) openSlingTarget(ids []string, formula string) (tea.Model, tea.Cmd) {
	m.slingTargeting = true
	m.slingTargetIDs = ids
	m.slingTargetFormula = formula
	m.slingTargetInput = textinput.New()
	m.slingTargetInput.Prompt = ui.InputPrompt.Render("sling to> ")
	m.slingTargetInput.Placeholder = "target agent or pool (e.g. mayor)"
	m.slingTargetInput.SetWidth(50)
	m.slingTargetInput.Focus()
	return m, textinput.Blink
}

type nudgeResultMsg struct {
	target  string
	message string
	err     error
}

type handoffResultMsg struct {
	target string
	err    error
}

type decommissionResultMsg struct {
	address string
	err     error
}

type convoyListMsg struct {
	convoys []gastown.ConvoyDetail
	err     error
}

type convoyLandResultMsg struct {
	convoyID string
	err      error
}

type convoyCloseResultMsg struct {
	convoyID string
	err      error
}

type convoyCreateResultMsg struct {
	name string
	err  error
}

type mailInboxMsg struct {
	messages []gastown.MailMessage
	err      error
}

type mailReplyResultMsg struct {
	messageID string
	err       error
}

type mailArchiveResultMsg struct {
	messageID string
	err       error
}

type mailSendResultMsg struct {
	address string
	subject string
	err     error
}

type mailMarkReadResultMsg struct {
	messageID string
	err       error
}

type mailMarkAllReadResultMsg struct {
	err error
}

type convoyWatchResultMsg struct {
	convoyID string
	err      error
}

type convoyUnwatchResultMsg struct {
	convoyID string
	err      error
}

type moleculeDAGMsg struct {
	issueID  string
	dag      *gastown.DAGInfo
	progress *gastown.MoleculeProgress
	err      error
}

type moleculeStepDoneMsg struct {
	result *gastown.StepDoneResult
	err    error
}

type commentsMsg struct {
	issueID  string
	comments []gastown.Comment
	err      error
}

type issueDetailMsg struct {
	issueID string
	issue   *data.Issue
	err     error
}

type costsMsg struct {
	costs *gastown.CostsOutput
	err   error
}

type activityMsg struct {
	events []gastown.Event
	err    error
}

type vitalsMsg struct {
	vitals *gastown.Vitals
	err    error
}

// mutateResultMsg is sent when a bd CLI mutation completes.
type mutateResultMsg struct {
	issueID   string
	action    string
	err       error
	claimedID string // non-empty when --claim-next claimed a follow-up issue
	createdID string // non-empty when the mutation created this issue
	warn      string // the mutation succeeded, but with this caveat
}

// pruneResultMsg is sent when a bd prune invocation completes.
type pruneResultMsg struct {
	summary string // first line of bd prune output (e.g. "42 beads pruned")
	dryRun  bool
	err     error
}

// claimNextReadyMsg is sent when `bd ready --claim --json` returns.
type claimNextReadyMsg struct {
	issue *data.Issue // nil when nothing was claimable
	err   error
	stale string // set when bd found nothing but mg sees claimable work (staleBlockedHint)
}

// changeIndicatorExpiredMsg clears change indicators after timeout.
type changeIndicatorExpiredMsg struct{}

// currentIssueMsg carries the active issue ID from bd show --current at startup.
type currentIssueMsg struct {
	issueID string
}

// doctorResultMsg carries bd doctor --agent results from a background fetch.
type doctorResultMsg struct {
	result *data.DoctorResult
}

// gasTownTickMsg drives liveness animations (breathing dots, duration timers).
type gasTownTickMsg struct{}

// headerShimmerMsg drives the bead string shimmer animation.
type headerShimmerMsg struct{}

// Update implements tea.Model. It wraps update so that an agent pane
// capture asked for anywhere during the update (a selection change, an agent
// poll) is issued from one place, one at a time.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	nm, ok := next.(Model)
	if ok && nm.oscGuard != nil {
		nm.oscGuard.SetTextEntry(nm.inTextEntry())
	}
	if ok {
		// Orchestrator-only UI follows what this machine can do (mg-j87).
		orch := nm.orchestratorAvailable()
		name := gastown.BackendName(nm.driver.Backend())
		nm.help.Orchestrated = orch
		nm.help.OrchestratorName = name
		nm.gasTown.SetBackendName(name)
		nm.detail.HideFormulas = !orch
		next = nm
	}
	if !ok || !nm.captureWanted || nm.captureInFlight {
		return next, cmd
	}
	capture := nm.startAgentCapture()
	return nm, tea.Batch(cmd, capture)
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	logMsg(msg)

	if model, cmd, ok := m.updateBackground(msg); ok {
		return model, cmd
	}

	skipDeferredKeyBuffer := false
	if deferred, ok := msg.(deferredKeyMsg); ok {
		var key tea.KeyPressMsg
		var resolved bool
		m, key, resolved = m.resolveDeferredKey(deferred)
		if !resolved {
			return m, nil
		}
		msg = key
		skipDeferredKeyBuffer = true
	}

	// Handle create form result
	if result, ok := msg.(components.CreateFormResult); ok {
		m.creating = false
		if result.Cancelled || result.Title == "" {
			return m, nil
		}
		return m.submitCreate(result)
	}
	if result, ok := msg.(components.DuplicateDialogResult); ok {
		return m.handleDupDialogResult(result)
	}

	// Handle edit form result
	if result, ok := msg.(components.EditFormResult); ok {
		m.editing = false
		if result.Cancelled {
			return m, nil
		}
		if len(result.Changed) == 0 {
			return m, nil
		}
		return m, editIssueCmd(result)
	}

	// Handle palette result
	if result, ok := msg.(components.PaletteResult); ok {
		m.showPalette = false
		if m.formulaPicking {
			m.formulaPicking = false
			if result.Cancelled {
				m.formulaTarget = ""
				m.formulaMulti = nil
				return m, nil
			}
			formula := m.palette.SelectedName()
			driver := m.driver
			if m.formulaMulti != nil {
				ids := m.formulaMulti
				m.formulaMulti = nil
				m.formulaTarget = ""
				// Gas City needs a target agent — prompt, carrying the formula.
				if driver.Backend() == "gascity" {
					return m.openSlingTarget(ids, formula)
				}
				return m, func() tea.Msg {
					err := driver.Sling(context.Background(), gastown.SlingRequest{IssueIDs: ids, Formula: formula})
					return multiSlingResultMsg{count: len(ids), formula: formula, err: err}
				}
			}
			issueID := m.formulaTarget
			m.formulaTarget = ""
			if driver.Backend() == "gascity" {
				return m.openSlingTarget([]string{issueID}, formula)
			}
			return m, func() tea.Msg {
				err := driver.Sling(context.Background(), gastown.SlingRequest{IssueIDs: []string{issueID}, Formula: formula})
				return slingResultMsg{issueID: issueID, formula: formula, err: err}
			}
		}
		if !result.Cancelled {
			return m.executePaletteAction(result.Action)
		}
		return m, nil
	}

	// Forward all messages to palette when active
	if m.showPalette {
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "ctrl+c" {
			logRoute("palette ctrl+c -> quit")
			return m, tea.Quit
		}
		logRoute("palette forward")
		var cmd tea.Cmd
		m.palette, cmd = m.palette.Update(msg)
		return m, cmd
	}

	// Forward all messages to edit form when active
	if m.editing {
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "ctrl+c" {
			logRoute("editForm ctrl+c -> quit")
			return m, tea.Quit
		}
		logRoute("editForm forward")
		var cmd tea.Cmd
		m.editForm, cmd = m.editForm.Update(msg)
		return m, cmd
	}

	// Forward all messages to create form when active
	if m.creating {
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "ctrl+c" {
			logRoute("createForm ctrl+c -> quit")
			return m, tea.Quit
		}
		logRoute("createForm forward")
		var cmd tea.Cmd
		m.createForm, cmd = m.createForm.Update(msg)
		return m, cmd
	}

	// The dialog's own result must be handled before the forward below,
	// which would otherwise hand it back to the dialog and leave the modal
	// unclosable.
	if result, ok := msg.(components.ApprovalDialogResult); ok && m.approving {
		return m.handleApprovalDialogResult(result)
	}

	// Forward all messages to the codex approval dialog when active
	if m.approving {
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "ctrl+c" {
			logRoute("approvalDialog ctrl+c -> quit")
			return m, tea.Quit
		}
		logRoute("approvalDialog forward")
		var cmd tea.Cmd
		m.approvalDialog, cmd = m.approvalDialog.Update(msg)
		return m, cmd
	}

	// Forward all messages to recovery dialog when active
	if m.recovering {
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "ctrl+c" {
			logRoute("recoveryDialog ctrl+c -> quit")
			return m, tea.Quit
		}
		logRoute("recoveryDialog forward")
		var cmd tea.Cmd
		m.recoveryDialog, cmd = m.recoveryDialog.Update(msg)
		return m, cmd
	}

	// Forward all messages to the duplicate dialog when active
	if m.dupDialogOpen {
		if km, ok := msg.(tea.KeyPressMsg); ok && km.String() == "ctrl+c" {
			logRoute("dupDialog ctrl+c -> quit")
			return m, tea.Quit
		}
		logRoute("dupDialog forward")
		var cmd tea.Cmd
		m.dupDialog, cmd = m.dupDialog.Update(msg)
		return m, cmd
	}

	// Forward all messages to nudge input when active
	if m.nudging {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.nudging = false
				return m, nil
			case "enter":
				m.nudging = false
				target := m.nudgeTarget
				message := m.nudgeInput.Value()
				driver := m.driver
				return m, func() tea.Msg {
					err := driver.Nudge(context.Background(), target, message)
					return nudgeResultMsg{target: target, message: message, err: err}
				}
			}
		}
		var cmd tea.Cmd
		m.nudgeInput, cmd = m.nudgeInput.Update(msg)
		return m, cmd
	}

	if m.slingTargeting {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.slingTargeting = false
				m.slingTargetIDs = nil
				m.slingTargetFormula = ""
				return m, nil
			case "enter":
				target := strings.TrimSpace(m.slingTargetInput.Value())
				if target == "" {
					return m, nil // a target is required
				}
				m.slingTargeting = false
				ids := m.slingTargetIDs
				formula := m.slingTargetFormula
				m.slingTargetIDs = nil
				m.slingTargetFormula = ""
				driver := m.driver
				return m, func() tea.Msg {
					err := driver.Sling(context.Background(), gastown.SlingRequest{
						IssueIDs: ids, Target: target, Formula: formula,
					})
					if len(ids) == 1 {
						return slingResultMsg{issueID: ids[0], formula: formula, err: err}
					}
					return multiSlingResultMsg{count: len(ids), formula: formula, err: err}
				}
			}
		}
		var cmd tea.Cmd
		m.slingTargetInput, cmd = m.slingTargetInput.Update(msg)
		return m, cmd
	}

	// Forward all messages to quick-action input when active
	// Key presses reach the filter through handleFilteringKey; a paste is
	// its own message and used to be dropped (mg-svx).
	if paste, ok := msg.(tea.PasteMsg); ok && m.filtering {
		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(paste)
		m.rebuildParade()
		return m, cmd
	}

	if m.qaMode != "" {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.qaMode = ""
				return m, nil
			case "enter":
				mode := m.qaMode
				id := m.qaID
				from := m.qaFrom
				value := m.qaInput.Value()
				m.qaMode = ""
				if value == "" {
					return m, nil
				}
				return m, func() tea.Msg {
					var err error
					var action string
					switch mode {
					case "comment":
						err = data.AddComment(id, value)
						action = "comment added"
					case "note":
						err = data.AddNote(id, value)
						action = "noted"
					case "assign":
						err = data.SetAssignee(id, from, value)
						action = "assigned to " + value
					case "label":
						err = data.AddLabel(id, value)
						action = "label: " + value
					case "link":
						err = data.AddDependency(id, value)
						action = "dep: " + value
					}
					return mutateResultMsg{issueID: id, action: action, err: err}
				}
			}
		}
		var cmd tea.Cmd
		m.qaInput, cmd = m.qaInput.Update(msg)
		return m, cmd
	}

	// Forward all messages to codex reply input when active
	if m.codexReplying {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.codexReplying = false
				m.codexReplyID = ""
				return m, nil
			case "enter":
				m.codexReplying = false
				issueID := m.codexReplyID
				body := m.codexReplyInput.Value()
				m.codexReplyID = ""
				if body == "" {
					return m, nil
				}
				sess, ok := m.codexSessions[issueID]
				if !ok || sess == nil || sess.handle == nil {
					return m, nil
				}
				// Flip transcript back to running for the new turn.
				if sess.state != nil {
					sess.state.Status = "running"
					sess.state.TurnStartAt = time.Now()
					if m.isCodexShownFor(issueID) {
						m.codexTranscript.SetState(sess.state)
					}
				}
				return m, codexReplyCmd(issueID, body, sess.handle)
			}
		}
		var cmd tea.Cmd
		m.codexReplyInput, cmd = m.codexReplyInput.Update(msg)
		return m, cmd
	}

	// Forward all messages to mail reply input when active
	if m.mailReplying {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.mailReplying = false
				m.mailReplyID = ""
				return m, nil
			case "enter":
				m.mailReplying = false
				msgID := m.mailReplyID
				body := m.mailReplyInput.Value()
				m.mailReplyID = ""
				if body == "" {
					return m, nil
				}
				driver := m.driver
				return m, func() tea.Msg {
					err := driver.MailReply(context.Background(), msgID, body)
					return mailReplyResultMsg{messageID: msgID, err: err}
				}
			}
		}
		var cmd tea.Cmd
		m.mailReplyInput, cmd = m.mailReplyInput.Update(msg)
		return m, cmd
	}

	// Forward all messages to mail compose input when active
	if m.mailComposing {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.mailComposing = false
				m.mailComposeAddress = ""
				m.mailComposeSubject = ""
				return m, nil
			case "enter":
				if m.mailComposeStep == 0 {
					// Save subject, switch to body input
					subject := m.mailComposeInput.Value()
					if subject == "" {
						return m, nil
					}
					m.mailComposeSubject = subject
					m.mailComposeStep = 1
					m.mailComposeInput = textinput.New()
					m.mailComposeInput.Prompt = ui.InputPrompt.Render("message> ")
					m.mailComposeInput.Placeholder = "Message body..."
					m.mailComposeInput.SetWidth(50)
					m.mailComposeInput.Focus()
					return m, textinput.Blink
				}
				// Step 1: send the message
				m.mailComposing = false
				address := m.mailComposeAddress
				subject := m.mailComposeSubject
				body := m.mailComposeInput.Value()
				m.mailComposeAddress = ""
				m.mailComposeSubject = ""
				if body == "" {
					return m, nil
				}
				driver := m.driver
				return m, func() tea.Msg {
					err := driver.MailSend(context.Background(), address, subject, body)
					return mailSendResultMsg{address: address, subject: subject, err: err}
				}
			}
		}
		var cmd tea.Cmd
		m.mailComposeInput, cmd = m.mailComposeInput.Update(msg)
		return m, cmd
	}

	// Forward all messages to convoy name input when active
	if m.convoyCreating {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.convoyCreating = false
				m.convoyIssueIDs = nil
				m.convoyEpicID = ""
				return m, nil
			case "enter":
				m.convoyCreating = false
				name := m.convoyInput.Value()
				ids := m.convoyIssueIDs
				epicID := m.convoyEpicID
				m.convoyIssueIDs = nil
				m.convoyEpicID = ""
				if name == "" {
					return m, nil
				}
				driver := m.driver
				if epicID != "" {
					return m, func() tea.Msg {
						_, err := driver.ConvoyCreateFromEpic(context.Background(), name, epicID)
						return convoyCreateResultMsg{name: name, err: err}
					}
				}
				return m, func() tea.Msg {
					_, err := driver.ConvoyCreate(context.Background(), name, ids)
					return convoyCreateResultMsg{name: name, err: err}
				}
			}
		}
		var cmd tea.Cmd
		m.convoyInput, cmd = m.convoyInput.Update(msg)
		return m, cmd
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.handleKeyPress(msg, !skipDeferredKeyBuffer)

	case skippedLinesMsg:
		toast, cmd := components.ShowToast(fmt.Sprintf("Skipped %d malformed line(s)", msg.n), components.ToastWarn, toastDuration)
		m.toast = toast
		return m, cmd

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

	case refreshTickMsg:
		return m.handleRefreshTick(msg)

	case refreshResultMsg:
		return m.handleRefreshResult(msg)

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

	case components.ApprovalDialogResult:
		return m.handleApprovalDialogResult(msg)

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
		if msg.err == nil {
			m.gasTown.SetConvoyDetails(msg.convoys)
		}
		return m, nil

	case convoyCreateResultMsg:
		return m.toastResult(msg.err,
			"Convoy create failed",
			fmt.Sprintf("Convoy %q created", msg.name),
			m.fetchConvoyList)

	case convoyLandResultMsg:
		return m.toastResult(msg.err,
			"Convoy land failed",
			fmt.Sprintf("Convoy %s landed", msg.convoyID),
			m.fetchConvoyList, m.gatedPollAgentState())

	case convoyCloseResultMsg:
		return m.toastResult(msg.err,
			"Convoy close failed",
			fmt.Sprintf("Convoy %s closed", msg.convoyID),
			m.fetchConvoyList)

	case mailInboxMsg:
		if msg.err == nil {
			m.gasTown.SetMailMessages(msg.messages)
		}
		return m, nil

	case mailReplyResultMsg:
		return m.toastResult(msg.err, "Reply failed", "Reply sent", m.fetchMailInbox)

	case mailArchiveResultMsg:
		return m.toastResult(msg.err,
			"Archive failed",
			fmt.Sprintf("Archived %s", msg.messageID),
			m.fetchMailInbox)

	case mailSendResultMsg:
		display := msg.subject
		if len(display) > 30 {
			display = display[:27] + "..."
		}
		return m.toastResult(msg.err,
			"Send failed",
			fmt.Sprintf("Sent to %s: %s", msg.address, display),
			m.fetchMailInbox)

	case mailMarkReadResultMsg:
		if msg.err == nil {
			return m, m.fetchMailInbox
		}
		return m, nil

	case mailMarkAllReadResultMsg:
		return m.toastResult(msg.err, "Mark all read failed", "All messages marked read", m.fetchMailInbox)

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
			if m.detail.Issue != nil && m.detail.Issue.ID == msg.issueID {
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
			if m.detail.Issue != nil && m.detail.Issue.ID == msg.issueID {
				m.detail.SetComments(msg.issueID, msg.comments)
			}
		}
		return m, nil

	case issueDetailMsg:
		if msg.err == nil && msg.issue != nil {
			if m.detail.Issue != nil && m.detail.Issue.ID == msg.issueID {
				m.detail.SetRichDetail(msg.issueID, msg.issue)
			}
		}
		return m, nil

	case costsMsg:
		if msg.err == nil && msg.costs != nil {
			m.gasTown.SetCosts(msg.costs)
			m.recomputeVelocity()
		}
		return m, nil

	case activityMsg:
		if msg.err == nil && len(msg.events) > 0 {
			m.gasTown.SetEvents(msg.events)
		}
		return m, nil

	case vitalsMsg:
		if msg.err == nil && msg.vitals != nil {
			m.gasTown.SetVitals(msg.vitals)
		}
		return m, nil

	case views.ProblemJumpMsg:
		// Close Problems and select the issue, so the detail pane shows it.
		if !m.restoreParadeSelection(msg.IssueID) {
			toast, cmd := components.ShowToast(msg.IssueID+" is not in the list (closed or filtered out)", components.ToastWarn, toastDuration)
			m.toast = toast
			return m, cmd
		}
		m.showProblems = false
		m.activPane = PaneParade
		m.detail.Focused = false
		m.syncSelection()
		return m, tea.Batch(m.detailFetchBatch()...)

	case views.GasTownActionMsg:
		return m.handleGasTownAction(msg)

	case views.RecoveryActionMsg:
		return m.handleRecoveryAction(msg)

	case components.RecoveryDialogResult:
		if msg.Cancelled {
			m.recovering = false
			return m, nil
		}
		return m.executeRecovery(msg)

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
			toast, cmd := components.ShowToast(
				fmt.Sprintf("Failed: %s %s \u2014 %s", msg.action, msg.issueID, msg.err),
				components.ToastError, toastDuration,
			)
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

	// Forward to detail viewport (or Gas Town viewport) when focused
	if m.activPane == PaneDetail {
		if m.showGasTown {
			var cmd tea.Cmd
			m.gasTown, cmd = m.gasTown.Update(msg)
			return m, cmd
		}
		var cmd tea.Cmd
		m.detail.Viewport, cmd = m.detail.Viewport.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) handleHelpKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "?":
		m.showHelp = false
		return m, nil
	default:
		// Route page navigation to help component
		var handled bool
		m.help, handled = m.help.Update(msg)
		if handled {
			return m, nil
		}
		return m, nil
	}
}

// handleFilteringKey routes keys while the filter input has focus. Only
// esc/enter are intercepted — every printable key (including "q" and "?")
// must reach the text input as a literal. ctrl+c is handled globally in
// handleKeyPress, so quitting stays reachable.
func (m Model) handleFilteringKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filtering = false
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.rebuildParade()
		return m, nil
	case "enter":
		m.filtering = false
		m.filterInput.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	oldVal := m.filterInput.Value()
	m.filterInput, cmd = m.filterInput.Update(msg)
	if m.filterInput.Value() != oldVal {
		m.rebuildParade()
	}
	return m, cmd
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	str := msg.String()
	ks := msg.Keystroke()
	if str != ks {
		dbg("  handleKey: String=%q Keystroke=%q (DIFFER)", str, ks)
	}

	// When Doctor panel is focused, route its keys before global handlers
	if m.showDoctor && m.activPane == PaneDetail {
		switch msg.String() {
		case "j", "k", "up", "down", "g", "G":
			logAction("doctor panel key: %s", msg.String())
			var cmd tea.Cmd
			m.doctor, cmd = m.doctor.Update(msg)
			return m, cmd
		case "R":
			// Refresh diagnostics
			logAction("doctor panel refresh")
			return m, fetchDoctorDiagnostics
		}
	}

	// When the Recent changes panel is focused, it scrolls
	if m.showChanges && m.activPane == PaneDetail {
		switch msg.String() {
		case "j", "k", "up", "down", "g", "G":
			var cmd tea.Cmd
			m.changes, cmd = m.changes.Update(msg)
			return m, cmd
		}
	}

	// When Problems panel is focused, route its keys before global handlers
	if m.showProblems && m.activPane == PaneDetail {
		switch msg.String() {
		case "j", "k", "up", "down", "g", "G", "n", "h", "K", "R", "enter":
			logAction("problems panel key: %s", msg.String())
			var cmd tea.Cmd
			m.problems, cmd = m.problems.Update(msg)
			return m, cmd
		}
	}

	// When Gas Town panel is focused, route its keys before global handlers
	if m.showGasTown && m.activPane == PaneDetail {
		switch msg.String() {
		case "j", "k", "up", "down", "g", "G", "n", "h", "K", "tab", "enter", "l", "x", "r", "d", "w", "W", "R":
			logAction("gastown panel key: %s", msg.String())
			var cmd tea.Cmd
			m.gasTown, cmd = m.gasTown.Update(msg)
			return m, cmd
		}
	}

	// The codex transcript starts and stops sessions explicitly; M only
	// shows it (mg-ney).
	if m.showCodex {
		switch str {
		case "enter":
			return m.startCodexSession()
		case "K":
			return m.stopCodexSession()
		case "n":
			if m.canStartFreshCodex() {
				return m.startFreshCodexSession()
			}
		}
	}

	switch str {
	case "q":
		logAction("quit")
		return m, tea.Quit

	case "?":
		logAction("help")
		m.showHelp = true
		return m, nil

	case "/":
		m.filtering = true
		m.filterInput.Focus()
		return m, textinput.Blink

	case "tab":
		if m.activPane == PaneParade {
			m.activPane = PaneDetail
			m.detail.Focused = true
		} else {
			m.activPane = PaneParade
			m.detail.Focused = false
		}
		return m, nil

	case "esc":
		// An applied filter clears first: it is the most recent narrowing,
		// and esc used to leave it stuck on screen (mg-9ik).
		if m.filterInput.Value() != "" {
			m.filterInput.SetValue("")
			m.rebuildParade()
			return m, nil
		}
		if m.focusMode {
			m.focusMode = false
			m.rebuildParade()
			return m, nil
		}
		if m.activPane == PaneDetail {
			m.activPane = PaneParade
			m.detail.Focused = false
		}
		return m, nil

	case "f":
		m.focusMode = !m.focusMode
		m.rebuildParade()
		if m.focusMode {
			toast, cmd := components.ShowToast("Focus mode ON", components.ToastInfo, toastDuration)
			m.toast = toast
			return m, cmd
		}
		toast, cmd := components.ShowToast("Focus mode OFF", components.ToastInfo, toastDuration)
		m.toast = toast
		return m, cmd

	case "ctrl+g":
		if !m.orchestratorAvailable() {
			return m.needsOrchestrator("ctrl+g")
		}
		m.showGasTown = !m.showGasTown
		if m.showGasTown {
			m.showDoctor = false
			m.showChanges = false
			m.showCodex = false
			m.dismissCodexReply()
			cmd := m.activateGasTown()
			return m, cmd
		}
		return m, nil

	case "p":
		if !m.orchestratorAvailable() {
			return m.needsOrchestrator("p")
		}
		m.showProblems = !m.showProblems
		if m.showProblems {
			m.showGasTown = false
			m.showDoctor = false
			m.showChanges = false
			m.showCodex = false
			m.dismissCodexReply()
			m.problems.SetProblems(m.allProblems())
		}
		return m, nil

	case "E":
		m.showChanges = !m.showChanges
		if m.showChanges {
			m.showGasTown = false
			m.showProblems = false
			m.showDoctor = false
			m.showCodex = false
			m.dismissCodexReply()
			m.syncRecentChanges()
		}
		return m, nil

	case "D":
		m.showDoctor = !m.showDoctor
		if m.showDoctor {
			m.showGasTown = false
			m.showProblems = false
			m.showChanges = false
			m.showCodex = false
			m.dismissCodexReply()
			// Set existing result if available, then refresh
			if m.doctorResult != nil {
				m.doctor.SetResult(m.doctorResult)
			}
			return m, fetchDoctorDiagnostics
		}
		return m, nil

	case "M":
		return m.toggleCodexTranscript()

	case "c":
		m.parade.ToggleClosed()
		m.syncSelection()
		return m, nil

	case "z":
		return m.toggleFold()
	case "Z":
		return m.toggleAllFolds()

	// Quick actions: status changes (6.1)
	case "1":
		return m.quickAction(data.StatusInProgress, "in_progress")
	case "2":
		return m.quickAction(data.StatusOpen, "open")
	case "3":
		return m.closeSelectedIssue()

	// Quick actions: priority changes (6.1)
	case "!": // Shift+1
		return m.setPriority(data.PriorityHigh)
	case "@": // Shift+2
		return m.setPriority(data.PriorityMedium)
	case "#": // Shift+3
		return m.setPriority(data.PriorityLow)
	case "$": // Shift+4
		return m.setPriority(data.PriorityBacklog)

	// Git branch name copy (5.5)
	case "b":
		return m.copyBranchName()
	case "B":
		return m.createAndSwitchBranch()

	case "a":
		// Gas City dispatch needs an explicit target agent — prompt for it
		// (single or multi), then sling through the target prompt.
		if m.driver.Backend() == "gascity" {
			var ids []string
			if selected := m.parade.SelectedIssues(); len(selected) > 0 {
				ids = make([]string, len(selected))
				for i, iss := range selected {
					ids[i] = iss.ID
				}
				m.parade.ClearSelection()
			} else if issue := m.parade.SelectedIssue; issue != nil {
				ids = []string{issue.ID}
			}
			if len(ids) == 0 {
				return m, nil
			}
			return m.openSlingTarget(ids, "")
		}

		// Multi-sling with Gas Town
		if selected := m.parade.SelectedIssues(); len(selected) > 0 && m.gtEnv.Available {
			ids := make([]string, len(selected))
			for i, iss := range selected {
				ids[i] = iss.ID
			}
			m.parade.ClearSelection()
			runtime := m.agentRuntime
			driver := m.driver
			return m, func() tea.Msg {
				err := slingMultipleWithRuntime(driver, ids, runtime)
				return multiSlingResultMsg{count: len(ids), err: err}
			}
		}

		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		if _, active := m.activeAgents[issue.ID]; active && m.inTmux {
			_ = agent.SelectAgentWindow(issue.ID)
			return m, nil
		}

		if m.gtEnv.Available {
			issueID := issue.ID
			runtime := m.agentRuntime
			driver := m.driver
			return m, func() tea.Msg {
				err := slingWithRuntime(driver, issueID, runtime)
				return slingResultMsg{issueID: issueID, err: err}
			}
		}

		// Only DIRECT launch needs a runtime on this machine — it is mg that
		// execs the binary. Orchestrator dispatch does not: gt and Gas City
		// start the agent themselves, which is why the branches above run
		// without this check. Guarding earlier made `a` inert on a single
		// issue for anyone driving gt without a local agent installed, while
		// the multi-select and Gas City paths dispatched fine.
		if !m.agentAvail {
			return m, nil
		}

		deps := issue.EvaluateDependencies(m.detail.IssueMap, m.blockingTypes)
		prompt := agent.BuildPrompt(*issue, deps, m.detail.IssueMap)

		if m.inTmux {
			issueID := issue.ID
			return m, func() tea.Msg {
				winName, err := agent.LaunchInTmux(prompt, m.projectDir, issueID)
				if err != nil {
					return agentLaunchErrorMsg{issueID: issueID, err: err}
				}
				return agentLaunchedMsg{issueID: issueID, windowName: winName}
			}
		}
		c, err := agent.Command(prompt, m.projectDir)
		if err != nil {
			issueID := issue.ID
			return m, func() tea.Msg {
				return agentLaunchErrorMsg{issueID: issueID, err: err}
			}
		}
		return m, tea.ExecProcess(c, func(err error) tea.Msg {
			return agentFinishedMsg{err: err}
		})

	case "A":
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		if _, active := m.activeAgents[issue.ID]; !active {
			return m, nil
		}
		issueID := issue.ID
		// Any live orchestrator owns the agent's lifecycle, so ask it to
		// unsling — a backend that cannot returns ErrUnsupported, which is a
		// truthful message. Fall back to killing the tmux window only when
		// there is no orchestrator at all.
		if m.orchestratorAvailable() {
			driver := m.driver
			return m, func() tea.Msg {
				err := driver.Unsling(context.Background(), issueID)
				return unslingResultMsg{issueID: issueID, err: err}
			}
		}
		if m.inTmux {
			return m, func() tea.Msg {
				_ = agent.KillAgentWindow(issueID)
				return agentStatusMsg{activeAgents: make(map[string]string)}
			}
		}
		return m, nil

	case "s":
		if !m.orchestratorAvailable() {
			return m.needsOrchestrator("s")
		}
		// Multi-select: collect IDs for formula picking
		if selected := m.parade.SelectedIssues(); len(selected) > 0 {
			ids := make([]string, len(selected))
			for i, iss := range selected {
				ids[i] = iss.ID
			}
			m.parade.ClearSelection()
			m.formulaMulti = ids
			m.formulaTarget = ""
			driver := m.driver
			return m, func() tea.Msg {
				formulas, err := driver.Formulas(context.Background())
				return formulaListMsg{formulas: formulas, err: err}
			}
		}
		// Single issue
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		m.formulaTarget = issue.ID
		m.formulaMulti = nil
		driver := m.driver
		return m, func() tea.Msg {
			formulas, err := driver.Formulas(context.Background())
			return formulaListMsg{formulas: formulas, err: err}
		}

	case "n":
		if !m.orchestratorAvailable() {
			return m.needsOrchestrator("n")
		}
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		agentName, active := m.activeAgents[issue.ID]
		if !active {
			return m, nil
		}
		m.nudging = true
		m.nudgeTarget = agentName
		m.nudgeInput = textinput.New()
		m.nudgeInput.Prompt = ui.InputPrompt.Render("nudge> ")
		m.nudgeInput.Placeholder = "Message for " + agentName + "..."
		m.nudgeInput.SetWidth(50)
		m.nudgeInput.Focus()
		return m, textinput.Blink

	case "N":
		m.creating = true
		m.createForm = m.newCreateForm()
		return m, m.createForm.Init()

	case "e": // Edit selected issue
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		m.editing = true
		m.editForm = components.NewEditForm(ui.OverlayInnerWidth(m.formBoxWidth()), m.height, issue)
		return m, m.editForm.Init()

	case "r": // Reply (codex transcript) OR Comment (remark) on parade
		// When the codex transcript overlay is visible, r opens the reply
		// input bar against the active session instead of the normal
		// parade-level comment action.
		if m.showCodex {
			return m.openCodexReply()
		}
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		cmd := m.startQuickAction("comment", issue.ID, "comment> ", "Add comment to "+issue.ID+"...")
		return m, cmd

	case "y": // Assign (yours)
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		cmd := m.startQuickAction("assign", issue.ID, "assign> ", "Assignee name...")
		return m, cmd

	case "t": // Tag/label
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		cmd := m.startQuickAction("label", issue.ID, "label> ", "Label name...")
		return m, cmd

	case "l": // Link/dependency
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		cmd := m.startQuickAction("link", issue.ID, "link> ", "Issue ID that "+issue.ID+" depends on...")
		return m, cmd

	case "C":
		if !m.orchestratorAvailable() {
			return m.needsOrchestrator("C")
		}
		var ids []string
		var epicID string
		if selected := m.parade.SelectedIssues(); len(selected) > 0 {
			ids = make([]string, len(selected))
			for i, iss := range selected {
				ids[i] = iss.ID
			}
			m.parade.ClearSelection()
		} else if m.parade.SelectedIssue != nil {
			if m.parade.SelectedIssue.IssueType == data.TypeEpic {
				epicID = m.parade.SelectedIssue.ID
			} else {
				ids = []string{m.parade.SelectedIssue.ID}
			}
		}
		if len(ids) == 0 && epicID == "" {
			return m, nil
		}
		m.convoyCreating = true
		m.convoyIssueIDs = ids
		m.convoyEpicID = epicID
		m.convoyInput = textinput.New()
		m.convoyInput.Prompt = ui.InputPrompt.Render("convoy> ")
		if epicID != "" {
			m.convoyInput.Placeholder = fmt.Sprintf("Name for convoy (from epic %s)...", epicID)
		} else {
			m.convoyInput.Placeholder = fmt.Sprintf("Name for convoy (%d issues)...", len(ids))
		}
		m.convoyInput.SetWidth(50)
		m.convoyInput.Focus()
		return m, textinput.Blink

	case "ctrl+k":
		m.showPalette = true
		m.palette = components.NewPalette(m.width, m.height, m.buildPaletteCommands())
		return m, m.palette.Init()
	case ":":
		m.showPalette = true
		m.palette = components.NewPalette(m.width, m.height, m.buildPaletteCommands())
		return m, m.palette.Init()
	}

	// Navigation keys depend on active pane
	if m.activPane == PaneParade {
		logAction("parade nav: %s", str)
		switch str {
		case "j", "down":
			m.parade.MoveDown()
			m.syncSelection()
		case "k", "up":
			m.parade.MoveUp()
			m.syncSelection()
		case "J": // Shift+J: select + move down
			m.parade.ToggleSelect()
			m.parade.MoveDown()
			m.syncSelection()
		case "K": // Shift+K: select + move up
			m.parade.ToggleSelect()
			m.parade.MoveUp()
			m.syncSelection()
		case "space", "x": // Toggle multi-select
			m.parade.ToggleSelect()
		case "X": // Clear all selections
			m.parade.ClearSelection()
		case "g":
			m.parade.MoveToTop()
			m.syncSelection()
		case "G":
			m.parade.MoveToBottom()
			m.syncSelection()
		case "enter":
			m.activPane = PaneDetail
			m.detail.Focused = true
			if cmds := m.detailFetchBatch(); len(cmds) > 0 {
				return m, tea.Batch(cmds...)
			}
		}
		// A selection change may want a formula suggestion for the new issue.
		// Evaluated before the return copies m: the call mutates the model.
		cmd := m.scheduleFormulaSuggest()
		return m, cmd
	}

	// Detail pane navigation (or Gas Town panel when active)
	if m.activPane == PaneDetail {
		logAction("detail nav: %s", str)
		if m.showGasTown {
			var cmd tea.Cmd
			m.gasTown, cmd = m.gasTown.Update(msg)
			return m, cmd
		}
		var cmd tea.Cmd
		switch str {
		case "j", "down":
			m.detail.Viewport.ScrollDown(1)
		case "k", "up":
			m.detail.Viewport.ScrollUp(1)
		case "m":
			// Mark current molecule step as done
			if m.detail.MoleculeDAG != nil {
				stepID := m.detail.MoleculeDAG.ActiveStepID()
				if stepID != "" {
					driver := m.driver
					return m, func() tea.Msg {
						result, err := driver.MoleculeStepDone(context.Background(), stepID)
						return moleculeStepDoneMsg{result: result, err: err}
					}
				}
			}
		default:
			m.detail.Viewport, cmd = m.detail.Viewport.Update(msg)
		}
		return m, cmd
	}

	dbg("  UNHANDLED key: String=%q Keystroke=%q pane=%d", str, ks, m.activPane)
	return m, nil
}

// quickAction runs bd update to change issue status. Works on multi-selection if active.
func (m Model) quickAction(status data.Status, label string) (tea.Model, tea.Cmd) {
	// Bulk mode: apply to all selected issues
	if selected := m.parade.SelectedIssues(); len(selected) > 0 {
		issues := selected
		count := len(issues)
		m.parade.ClearSelection()
		return m, func() tea.Msg {
			var lastErr error
			for _, iss := range issues {
				if iss.Status != status {
					if err := data.SetStatus(iss.ID, iss.Status, status); err != nil {
						lastErr = err
					}
				}
			}
			return mutateResultMsg{
				issueID: fmt.Sprintf("%d issues", count),
				action:  label,
				err:     lastErr,
			}
		}
	}

	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	if issue.Status == status {
		return m, nil
	}
	issueID := issue.ID
	from := issue.Status
	return m, func() tea.Msg {
		var err error
		action := label
		if status == data.StatusInProgress {
			// A claim also takes the assignee; say so (mg-83g).
			err = data.ClaimIssue(issueID)
			action = "claimed · " + label
		} else {
			err = data.SetStatus(issueID, from, status)
		}
		return mutateResultMsg{issueID: issueID, action: action, err: err}
	}
}

// closeSelectedIssue runs bd close on the selected issue(s).
func (m Model) closeSelectedIssue() (tea.Model, tea.Cmd) {
	// Bulk mode
	if selected := m.parade.SelectedIssues(); len(selected) > 0 {
		issues := selected
		count := len(issues)
		m.parade.ClearSelection()
		return m, func() tea.Msg {
			var lastErr error
			for _, iss := range issues {
				if iss.Status != data.StatusClosed {
					if err := data.CloseIssue(iss.ID); err != nil {
						lastErr = err
					}
				}
			}
			return mutateResultMsg{
				issueID: fmt.Sprintf("%d issues", count),
				action:  "closed",
				err:     lastErr,
			}
		}
	}

	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	if issue.Status == data.StatusClosed {
		return m, nil
	}
	issueID := issue.ID
	// Judge what's claimable as it will be after the close: the closed issue
	// drops out, and anything it blocked may come free.
	after := slices.Clone(m.issues)
	for i := range after {
		if after[i].ID == issueID {
			after[i].Status = data.StatusClosed
		}
	}
	stale := m.staleBlockedHint(after)
	return m, func() tea.Msg {
		claimedID, err := data.CloseAndClaimNext(issueID)
		if errors.Is(err, data.ErrClaimUnreadable) {
			// The close went through; only the claim is unknown. It used to
			// toast "Failed: closed mg-007 — … parse" (mg-299).
			return mutateResultMsg{issueID: issueID, action: "closed", warn: "couldn't read which issue was claimed next"}
		}
		action := "closed"
		if claimedID != "" {
			action = fmt.Sprintf("closed → claimed %s", claimedID)
		} else if err == nil {
			action = "closed (no ready work)"
			if stale != "" {
				return mutateResultMsg{issueID: issueID, action: action, warn: stale}
			}
		}
		return mutateResultMsg{issueID: issueID, action: action, claimedID: claimedID, err: err}
	}
}

// cascadeCloseIssue runs gt close --cascade on the selected issue, closing it and all children.
func (m Model) cascadeCloseIssue() (tea.Model, tea.Cmd) {
	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	if issue.Status == data.StatusClosed {
		return m, nil
	}
	issueID := issue.ID
	driver := m.driver
	return m, func() tea.Msg {
		err := driver.CascadeClose(context.Background(), issueID)
		return mutateResultMsg{issueID: issueID, action: "cascade closed", err: err}
	}
}

// runPrune runs `bd prune --older-than 30d` in dry-run or force mode and
// surfaces the first line of output via a toast.
func (m Model) runPrune(dryRun bool) (tea.Model, tea.Cmd) {
	return m, func() tea.Msg {
		var (
			summary string
			err     error
		)
		if dryRun {
			summary, err = data.PrunePreview("30d")
		} else {
			summary, err = data.PruneClosed("30d")
		}
		return pruneResultMsg{summary: summary, dryRun: dryRun, err: err}
	}
}

// runClaimNextReady atomically claims the highest-priority ready issue via
// `bd ready --claim --json` and selects the result in the parade.
func (m Model) runClaimNextReady() (tea.Model, tea.Cmd) {
	stale := m.staleBlockedHint(m.issues)
	return m, func() tea.Msg {
		issue, err := data.ClaimNextReady()
		msg := claimNextReadyMsg{issue: issue, err: err}
		if issue == nil && err == nil {
			msg.stale = stale
		}
		return msg
	}
}

// staleBlockedHint returns a short note for when bd finds nothing to claim
// although mg, judging dependencies itself, sees claimable issues in issues,
// or "" when it doesn't. bd judges by a stored is_blocked flag, which
// migration 0059 (bd 1.3.0 and 1.3.1, on the embedded engine and Dolt servers
// before 2.4.0) can leave set on issues that aren't blocked; they then vanish
// from bd ready until `bd recompute-blocked` repairs the flag (beads #7037).
// mg's own parade is unaffected, so the disagreement is visible here. It is
// worked out when the key is pressed, from the issues mg showed, and only
// offered on a bd that has the command.
func (m Model) staleBlockedHint(issues []data.Issue) string {
	if m.beadsContext == nil || !data.BdHasRecomputeBlocked(m.beadsContext.BdVersion) {
		return ""
	}
	n := data.CountClaimable(issues, m.blockingTypes, time.Now())
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d look ready here — try bd recompute-blocked", n)
}

// resumeCodexSession launches `codex resume --last` in a new tmux pane,
// preserving the active project's prior agent session. Surfaces a toast if no
// codex session is on disk (~/.codex/sessions/YYYY/MM/DD/*.jsonl) so the user
// doesn't get a confusing empty tmux pane from a no-op resume.
func (m Model) resumeCodexSession() (tea.Model, tea.Cmd) {
	if !m.inTmux {
		toast, cmd := components.ShowToast("Codex resume requires tmux", components.ToastInfo, toastDuration)
		m.toast = toast
		return m, cmd
	}
	home, err := os.UserHomeDir()
	if err != nil {
		toast, cmd := components.ShowToast("Codex resume: cannot resolve $HOME", components.ToastError, toastDuration)
		m.toast = toast
		return m, cmd
	}
	sessionsDir := filepath.Join(home, ".codex", "sessions")
	if !agent.CodexHasPriorSession(sessionsDir) {
		toast, cmd := components.ShowToast("No prior Codex session to resume", components.ToastInfo, toastDuration)
		m.toast = toast
		return m, cmd
	}
	if _, err := agent.LaunchCodexResumeInTmux(m.projectDir); err != nil {
		toast, cmd := components.ShowToast("Codex resume: "+err.Error(), components.ToastError, toastDuration)
		m.toast = toast
		return m, cmd
	}
	toast, cmd := components.ShowToast("Resumed last Codex session", components.ToastSuccess, toastDuration)
	m.toast = toast
	return m, cmd
}

// setPriority runs bd update to change issue priority. Works on multi-selection if active.
func (m Model) setPriority(priority data.Priority) (tea.Model, tea.Cmd) {
	// Bulk mode
	if selected := m.parade.SelectedIssues(); len(selected) > 0 {
		issues := selected
		count := len(issues)
		label := fmt.Sprintf("P%d", priority)
		m.parade.ClearSelection()
		return m, func() tea.Msg {
			var lastErr error
			for _, iss := range issues {
				if iss.Priority != priority {
					if err := data.SetPriority(iss.ID, priority); err != nil {
						lastErr = err
					}
				}
			}
			return mutateResultMsg{
				issueID: fmt.Sprintf("%d issues", count),
				action:  label,
				err:     lastErr,
			}
		}
	}

	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	if issue.Priority == priority {
		return m, nil
	}
	issueID := issue.ID
	label := fmt.Sprintf("P%d", priority)
	return m, func() tea.Msg {
		err := data.SetPriority(issueID, priority)
		return mutateResultMsg{issueID: issueID, action: label, err: err}
	}
}

// copyBranchName copies a slugified branch name to the clipboard.
func (m Model) copyBranchName() (tea.Model, tea.Cmd) {
	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	branch := data.BranchName(*issue)
	err := clipboard.WriteAll(branch)
	if err != nil {
		toast, cmd := components.ShowToast(
			fmt.Sprintf("Clipboard error: %s", err),
			components.ToastError, toastDuration,
		)
		m.toast = toast
		return m, cmd
	}
	toast, cmd := components.ShowToast(
		fmt.Sprintf("Copied: %s", branch),
		components.ToastSuccess, toastDuration,
	)
	m.toast = toast
	return m, cmd
}

// createAndSwitchBranch creates a git branch and switches to it.
func (m Model) createAndSwitchBranch() (tea.Model, tea.Cmd) {
	issue := m.parade.SelectedIssue
	if issue == nil {
		return m, nil
	}
	branch := data.BranchName(*issue)
	issueCopy := *issue
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := createBranchCmd(ctx, m.projectDir, branch).Run()
		action := fmt.Sprintf("branch: %s", branch)
		if err != nil {
			return mutateResultMsg{issueID: issueCopy.ID, action: action, err: err}
		}
		return mutateResultMsg{issueID: issueCopy.ID, action: action}
	}
}

func createBranchCmd(ctx context.Context, projectDir, branch string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", "checkout", "-b", branch)
	if projectDir != "" {
		cmd.Dir = projectDir
	}
	return cmd
}

// buildPaletteCommands returns the context-aware list of palette commands.
func (m Model) buildPaletteCommands() []components.PaletteCommand {
	cmds := []components.PaletteCommand{
		{Name: "Claim issue", Desc: "Assign to you and mark in_progress (bd update --claim)", Key: "1", Action: components.ActionSetInProgress},
		{Name: "Set status: open", Desc: "Mark issue as lined up", Key: "2", Action: components.ActionSetOpen},
		{Name: "Close + claim next", Desc: "Close, then claim the top ready issue (bd close --claim-next)", Key: "3", Action: components.ActionCloseIssue},
		{Name: "Set priority: P1 high", Desc: "Urgent work", Key: "!", Action: components.ActionSetPriorityHigh},
		{Name: "Set priority: P2 medium", Desc: "Normal priority", Key: "@", Action: components.ActionSetPriorityMedium},
		{Name: "Set priority: P3 low", Desc: "Can wait", Key: "#", Action: components.ActionSetPriorityLow},
		{Name: "Set priority: P4 backlog", Desc: "Someday maybe", Key: "$", Action: components.ActionSetPriorityBacklog},
		{Name: "Copy branch name", Desc: "Copy git branch to clipboard", Key: "b", Action: components.ActionCopyBranch},
		{Name: "Create git branch", Desc: "Checkout new branch for issue", Key: "B", Action: components.ActionCreateBranch},
		{Name: "New issue", Desc: "Create a new beads issue", Key: "N", Action: components.ActionNewIssue},
		{Name: "Edit issue", Desc: "Edit title, type, priority, status, description", Key: "e", Action: components.ActionEditIssue},
		{Name: "Add comment", Desc: "Comment on the selected issue", Key: "r", Action: components.ActionComment},
		{Name: "Assign issue", Desc: "Set the assignee", Key: "y", Action: components.ActionAssignIssue},
		{Name: "Add label", Desc: "Label the selected issue", Key: "t", Action: components.ActionAddLabel},
		{Name: "Add dependency", Desc: "This issue depends on another", Key: "l", Action: components.ActionAddDependency},
		{Name: "Add note", Desc: "Add a note to the selected issue", Key: "", Action: components.ActionAddNote},
		{Name: "Toggle focus mode", Desc: "Show only my work + top priority", Key: "f", Action: components.ActionToggleFocus},
		{Name: "Toggle closed issues", Desc: "Show/hide past the stand", Key: "c", Action: components.ActionToggleClosed},
		{Name: "Collapse/expand children", Desc: "Fold the selected parent's nested issues", Key: "z", Action: components.ActionToggleFold},
		{Name: "Collapse/expand all", Desc: "Fold or unfold every parent", Key: "Z", Action: components.ActionToggleAllFolds},
		{Name: "Doctor diagnostics", Desc: "Run bd doctor", Key: "D", Action: components.ActionToggleDoctor},
		{Name: "Recent changes", Desc: "bd events journal", Key: "E", Action: components.ActionToggleChanges},
		{Name: "Filter", Desc: "Fuzzy filter the parade list", Key: "/", Action: components.ActionFilter},
		{Name: "Help", Desc: "Show keybinding help", Key: "?", Action: components.ActionHelp},
		{Name: "Quit", Desc: "Exit Mardi Gras", Key: "q", Action: components.ActionQuit},
		{Name: "Cycle layout", Desc: "Switch panel arrangement", Key: "", Action: components.ActionCycleLayout},
		{Name: "Prune preview (closed > 30d)", Desc: "Dry-run: report closed non-ephemeral beads older than 30d", Key: "", Action: components.ActionPrunePreview},
		{Name: "Prune closed > 30d (force)", Desc: "Delete closed non-ephemeral beads older than 30d — destructive, no undo", Key: "", Action: components.ActionPruneClosed},
		{Name: "Claim next ready", Desc: "Atomically claim the top-priority ready bead (bd ready --claim)", Key: "", Action: components.ActionClaimNextReady},
	}

	if m.agentAvail {
		cmds = append(cmds,
			components.PaletteCommand{Name: "Launch agent", Desc: fmt.Sprintf("Start %s agent on issue", m.agentRuntime.RuntimeLabel()), Key: "a", Action: components.ActionLaunchAgent},
			components.PaletteCommand{Name: "Kill agent", Desc: "Stop agent working on issue", Key: "A", Action: components.ActionKillAgent},
		)
		if m.agentRuntime == agent.RuntimeCodex && m.inTmux {
			cmds = append(cmds,
				components.PaletteCommand{Name: "Resume last Codex session", Desc: "codex resume --last in a new tmux pane", Key: "", Action: components.ActionCodexResume},
			)
		}
	}

	if m.orchestratorAvailable() {
		cmds = append(cmds,
			components.PaletteCommand{Name: "Toggle " + gastown.BackendName(m.driver.Backend()), Desc: "Show/hide the " + gastown.BackendName(m.driver.Backend()) + " panel", Key: "^g", Action: components.ActionToggleGasTown},
			components.PaletteCommand{Name: "Sling with formula", Desc: "Pick formula and sling to polecat", Key: "s", Action: components.ActionSlingFormula},
			components.PaletteCommand{Name: "Nudge agent", Desc: "Nudge agent with message", Key: "n", Action: components.ActionNudgeAgent},
			components.PaletteCommand{Name: "Create & assign to crew", Desc: "Create issue and hook to crew member", Key: "", Action: components.ActionAssign},
			components.PaletteCommand{Name: "Create convoy", Desc: "Create convoy from selected issues", Key: "C", Action: components.ActionCreateConvoy},
			components.PaletteCommand{Name: "Cascade close", Desc: "Close issue and all children", Key: "", Action: components.ActionCascadeClose},
		)
		// Recovery shells out to gt directly rather than going through the
		// Driver, so it must not be offered on a backend that has no gt.
		if m.driver.Supports(gastown.FeatureRecovery) {
			if deadRigs := gastown.FindDeadRigs(m.townStatus); len(deadRigs) > 0 {
				cmds = append(cmds,
					components.PaletteCommand{Name: "Recover dead rigs", Desc: fmt.Sprintf("Release orphans from %d dead rig(s)", len(deadRigs)), Key: "", Action: components.ActionRecoverRigs},
				)
			}
		}
	}

	return cmds
}

// executePaletteAction maps a palette action to an existing method.
func (m Model) executePaletteAction(action components.PaletteAction) (tea.Model, tea.Cmd) {
	switch action {
	case components.ActionSetInProgress:
		return m.quickAction(data.StatusInProgress, "in_progress")
	case components.ActionSetOpen:
		return m.quickAction(data.StatusOpen, "open")
	case components.ActionCloseIssue:
		return m.closeSelectedIssue()
	case components.ActionSetPriorityHigh:
		return m.setPriority(data.PriorityHigh)
	case components.ActionSetPriorityMedium:
		return m.setPriority(data.PriorityMedium)
	case components.ActionSetPriorityLow:
		return m.setPriority(data.PriorityLow)
	case components.ActionSetPriorityBacklog:
		return m.setPriority(data.PriorityBacklog)
	case components.ActionCopyBranch:
		return m.copyBranchName()
	case components.ActionCreateBranch:
		return m.createAndSwitchBranch()
	case components.ActionNewIssue:
		m.creating = true
		m.createForm = m.newCreateForm()
		return m, m.createForm.Init()
	case components.ActionAddNote:
		issue := m.parade.SelectedIssue
		if issue == nil {
			return m, nil
		}
		cmd := m.startQuickAction("note", issue.ID, "note> ", "Add note to "+issue.ID+"...")
		return m, cmd
	case components.ActionToggleFocus:
		m.focusMode = !m.focusMode
		m.rebuildParade()
		label := "Focus mode ON"
		if !m.focusMode {
			label = "Focus mode OFF"
		}
		toast, cmd := components.ShowToast(label, components.ToastInfo, toastDuration)
		m.toast = toast
		return m, cmd
	case components.ActionToggleClosed:
		m.parade.ToggleClosed()
		m.syncSelection()
		return m, nil
	case components.ActionToggleFold:
		return m.toggleFold()
	case components.ActionToggleAllFolds:
		return m.toggleAllFolds()
	case components.ActionFilter:
		m.filtering = true
		m.filterInput.Focus()
		return m, textinput.Blink
	// Editing and overlay commands replay their key, so the palette and the
	// keyboard cannot drift apart (mg-hl4).
	case components.ActionEditIssue:
		return m.handleKey(tea.KeyPressMsg{Code: 'e', Text: "e"})
	case components.ActionComment:
		return m.handleKey(tea.KeyPressMsg{Code: 'r', Text: "r"})
	case components.ActionAssignIssue:
		return m.handleKey(tea.KeyPressMsg{Code: 'y', Text: "y"})
	case components.ActionAddLabel:
		return m.handleKey(tea.KeyPressMsg{Code: 't', Text: "t"})
	case components.ActionAddDependency:
		return m.handleKey(tea.KeyPressMsg{Code: 'l', Text: "l"})
	case components.ActionToggleDoctor:
		return m.handleKey(tea.KeyPressMsg{Code: 'D', Text: "D"})
	case components.ActionToggleChanges:
		return m.handleKey(tea.KeyPressMsg{Code: 'E', Text: "E"})
	case components.ActionLaunchAgent:
		return m.handleKey(tea.KeyPressMsg{Code: 'a', Text: "a"})
	case components.ActionKillAgent:
		return m.handleKey(tea.KeyPressMsg{Code: 'A', Text: "A"})
	case components.ActionSlingFormula:
		return m.handleKey(tea.KeyPressMsg{Code: 's', Text: "s"})
	case components.ActionNudgeAgent:
		return m.handleKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	case components.ActionAssign:
		m.creating = true
		m.createForm = components.NewCreateFormWithGT(ui.OverlayInnerWidth(m.formBoxWidth()), m.height)
		return m, m.createForm.Init()
	case components.ActionToggleGasTown:
		if !m.orchestratorAvailable() {
			return m, nil
		}
		m.showGasTown = !m.showGasTown
		if m.showGasTown {
			cmd := m.activateGasTown()
			return m, cmd
		}
		return m, nil
	case components.ActionCreateConvoy:
		return m.handleKey(tea.KeyPressMsg{Code: 'C', Text: "C"})
	case components.ActionCascadeClose:
		return m.cascadeCloseIssue()
	case components.ActionCycleLayout:
		m.layoutPreset = (m.layoutPreset + 1) % layoutPresetCount
		// The Gas Town layout is the orchestrator panel; skip it without one.
		if m.layoutPreset == LayoutGasTown && !m.orchestratorAvailable() {
			m.layoutPreset = (m.layoutPreset + 1) % layoutPresetCount
		}
		labels := [...]string{"Default", gastown.BackendName(m.driver.Backend()), "Wide"}
		// Auto-toggle gastown panel for the GasTown preset
		switch m.layoutPreset {
		case LayoutGasTown:
			toast, cmd := components.ShowToast("Layout: "+labels[m.layoutPreset], components.ToastInfo, toastDuration)
			m.toast = toast
			m.layout()
			return m, tea.Batch(cmd, m.activateGasTown())
		case LayoutDefault:
			m.showGasTown = false
		}
		toast, cmd := components.ShowToast("Layout: "+labels[m.layoutPreset], components.ToastInfo, toastDuration)
		m.toast = toast
		m.layout()
		return m, cmd
	case components.ActionRecoverRigs:
		if !m.driver.Supports(gastown.FeatureRecovery) {
			toast, cmd := components.ShowToast(
				"Rig recovery is a Gas Town feature", components.ToastWarn, toastDuration,
			)
			m.toast = toast
			return m, cmd
		}
		deadRigs := gastown.FindDeadRigs(m.townStatus)
		if len(deadRigs) == 0 {
			toast, cmd := components.ShowToast("No dead rigs found", components.ToastInfo, toastDuration)
			m.toast = toast
			return m, cmd
		}
		// Recover the first dead rig (most common case is a single dead rig)
		rigName := deadRigs[0]
		orphans := gastown.FindOrphans(m.townStatus, rigName)
		m.recovering = true
		m.recoveryDialog = components.NewRecoveryDialog(rigName, orphans, m.width, m.height)
		return m, nil
	case components.ActionPrunePreview:
		return m.runPrune(true)
	case components.ActionPruneClosed:
		return m.runPrune(false)
	case components.ActionClaimNextReady:
		return m.runClaimNextReady()
	case components.ActionCodexResume:
		return m.resumeCodexSession()
	case components.ActionHelp:
		m.showHelp = true
		return m, nil
	case components.ActionQuit:
		return m, tea.Quit
	}
	return m, nil
}

// handleGasTownAction processes actions emitted by the Gas Town panel.
// toastResult handles the common error/success toast pattern for async action results.
// On error, shows an error toast with "failPrefix: err". On success, shows successMsg
// and batches any follow-up commands.
func (m Model) toastResult(err error, failPrefix, successMsg string, followUp ...tea.Cmd) (Model, tea.Cmd) {
	if err != nil {
		toast, cmd := components.ShowToast(
			failPrefix+": "+err.Error(),
			components.ToastError, toastDuration,
		)
		m.toast = toast
		return m, cmd
	}
	toast, cmd := components.ShowToast(successMsg, components.ToastSuccess, toastDuration)
	m.toast = toast
	if len(followUp) > 0 {
		return m, tea.Batch(append([]tea.Cmd{cmd}, followUp...)...)
	}
	return m, cmd
}

func (m Model) handleGasTownAction(msg views.GasTownActionMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case views.ActionNudge:
		// Reuse the existing nudge input flow
		m.nudging = true
		target := msg.Agent.Address
		if target == "" {
			target = msg.Agent.Name
		}
		m.nudgeTarget = target
		m.nudgeInput = textinput.New()
		m.nudgeInput.Prompt = ui.InputPrompt.Render("nudge> ")
		m.nudgeInput.Placeholder = "Message for " + msg.Agent.Name + "..."
		m.nudgeInput.SetWidth(50)
		m.nudgeInput.Focus()
		return m, textinput.Blink

	case views.ActionHandoff:
		// Handoff shells out to `gt handoff`, so it needs Gas Town regardless
		// of tmux — check the backend before blaming the terminal.
		if !m.driver.Supports(gastown.FeatureHandoff) {
			toast, cmd := components.ShowToast(
				"Handoff is a Gas Town feature",
				components.ToastWarn, toastDuration,
			)
			m.toast = toast
			return m, cmd
		}
		if !m.inTmux {
			toast, cmd := components.ShowToast(
				"Handoff requires tmux",
				components.ToastError, toastDuration,
			)
			m.toast = toast
			return m, cmd
		}
		target := msg.Agent.Address
		if target == "" {
			target = msg.Agent.Name
		}
		agentName := msg.Agent.Name
		projDir := m.projectDir
		return m, func() tea.Msg {
			_, err := gastown.HandoffInTmux(target, projDir)
			return handoffResultMsg{target: agentName, err: err}
		}

	case views.ActionDecommission:
		address := msg.Agent.Address
		if address == "" {
			address = msg.Agent.Name
		}
		agentName := msg.Agent.Name
		driver := m.driver
		return m, func() tea.Msg {
			err := driver.Decommission(context.Background(), address)
			return decommissionResultMsg{address: agentName, err: err}
		}

	case views.ActionConvoyLand:
		convoyID := msg.ConvoyID
		driver := m.driver
		return m, func() tea.Msg {
			err := driver.ConvoyLand(context.Background(), convoyID)
			return convoyLandResultMsg{convoyID: convoyID, err: err}
		}

	case views.ActionConvoyClose:
		convoyID := msg.ConvoyID
		driver := m.driver
		return m, func() tea.Msg {
			err := driver.ConvoyClose(context.Background(), convoyID)
			return convoyCloseResultMsg{convoyID: convoyID, err: err}
		}

	case views.ActionMailReply:
		m.mailReplying = true
		m.mailReplyID = msg.Mail.ID
		m.mailReplyInput = textinput.New()
		m.mailReplyInput.Prompt = ui.InputPrompt.Render("reply> ")
		m.mailReplyInput.Placeholder = "Reply to " + msg.Mail.From + "..."
		m.mailReplyInput.SetWidth(50)
		m.mailReplyInput.Focus()
		return m, textinput.Blink

	case views.ActionMailArchive:
		msgID := msg.Mail.ID
		driver := m.driver
		return m, func() tea.Msg {
			err := driver.MailArchive(context.Background(), msgID)
			return mailArchiveResultMsg{messageID: msgID, err: err}
		}

	case views.ActionMailRead:
		msgID := msg.Mail.ID
		driver := m.driver
		return m, func() tea.Msg {
			err := driver.MailMarkRead(context.Background(), msgID)
			return mailMarkReadResultMsg{messageID: msgID, err: err}
		}

	case views.ActionMailMarkAllRead:
		driver := m.driver
		return m, func() tea.Msg {
			err := driver.MailMarkAllRead(context.Background())
			return mailMarkAllReadResultMsg{err: err}
		}

	case views.ActionConvoyWatch:
		convoyID := msg.ConvoyID
		driver := m.driver
		return m, func() tea.Msg {
			err := driver.ConvoyWatch(context.Background(), convoyID)
			return convoyWatchResultMsg{convoyID: convoyID, err: err}
		}

	case views.ActionConvoyUnwatch:
		convoyID := msg.ConvoyID
		driver := m.driver
		return m, func() tea.Msg {
			err := driver.ConvoyUnwatch(context.Background(), convoyID)
			return convoyUnwatchResultMsg{convoyID: convoyID, err: err}
		}

	case views.ActionMailCompose:
		address := msg.Agent.Address
		if address == "" {
			address = msg.Agent.Name
		}
		m.mailComposing = true
		m.mailComposeStep = 0
		m.mailComposeAddress = address
		m.mailComposeSubject = ""
		m.mailComposeInput = textinput.New()
		m.mailComposeInput.Prompt = ui.InputPrompt.Render("subject> ")
		m.mailComposeInput.Placeholder = "Subject for " + msg.Agent.Name + "..."
		m.mailComposeInput.SetWidth(50)
		m.mailComposeInput.Focus()
		return m, textinput.Blink
	}
	return m, nil
}

// recoveryResultMsg reports the result of a rig recovery operation.
type recoveryResultMsg struct {
	rigName string
	result  gastown.RecoveryResult
}

// handleRecoveryAction shows the recovery confirmation dialog for a dead rig.
func (m Model) handleRecoveryAction(msg views.RecoveryActionMsg) (tea.Model, tea.Cmd) {
	m.recovering = true
	m.recoveryDialog = components.NewRecoveryDialog(msg.RigName, msg.Orphans, m.width, m.height)
	return m, nil
}

// executeRecovery runs the actual rig recovery after user confirms.
func (m Model) executeRecovery(result components.RecoveryDialogResult) (tea.Model, tea.Cmd) {
	m.recovering = false

	toast, toastCmd := components.ShowToast(
		fmt.Sprintf("Recovering rig %s (%d orphans)...", result.RigName, len(result.Orphans)),
		components.ToastInfo, toastDuration,
	)
	m.toast = toast

	rigName := result.RigName
	orphans := result.Orphans
	mode := result.Mode
	recoverCmd := func() tea.Msg {
		res := gastown.RecoverRig(orphans, rigName, mode, "")
		return recoveryResultMsg{rigName: rigName, result: res}
	}

	return m, tea.Batch(toastCmd, recoverCmd)
}

// handleRecoveryResult processes the result of a rig recovery and shows a toast.
func (m Model) handleRecoveryResult(msg recoveryResultMsg) (tea.Model, tea.Cmd) {
	r := msg.result
	released := len(r.Released)
	reslung := len(r.Reslung)
	failCount := len(r.ReleaseFail) + len(r.SlingFail)

	var toastMsg string
	toastType := components.ToastSuccess
	switch {
	case failCount > 0:
		toastType = components.ToastError
		toastMsg = fmt.Sprintf("Rig %s: %d released, %d reslung, %d failed",
			msg.rigName, released, reslung, failCount)
	case released == 0:
		toastType = components.ToastInfo
		toastMsg = fmt.Sprintf("Rig %s: nothing to recover", msg.rigName)
	default:
		toastMsg = fmt.Sprintf("Rig %s recovered: %d issues released + reslung",
			msg.rigName, released)
	}

	toast, cmd := components.ShowToast(toastMsg, toastType, toastDuration)
	m.toast = toast

	// Refresh Gas Town status after recovery
	return m, tea.Batch(cmd, m.pollGTStatus)
}

// diffIssues compares a fresh load against the issues on screen, marks the
// ones that changed (see data.DiffIssues for what counts) with the current
// time, and returns them along with the issues that disappeared. With nothing
// loaded before there is nothing to compare, so nothing is marked.
func (m *Model) diffIssues(newIssues []data.Issue) (changed, removed []string) {
	if len(m.issues) == 0 {
		return nil, nil
	}
	changed, removed = data.DiffIssues(m.issues, newIssues)
	now := time.Now()
	for _, id := range changed {
		m.changedIDs[id] = now
	}
	return changed, removed
}

// changedSet is the parade's view of the change indicators.
func (m Model) changedSet() map[string]bool {
	if len(m.changedIDs) == 0 {
		return nil
	}
	set := make(map[string]bool, len(m.changedIDs))
	for id := range m.changedIDs {
		set[id] = true
	}
	return set
}

// syncSelection updates the detail panel with the currently selected issue.
// It runs on every refresh and keypress, so it never shells out: it drops
// agent output that no longer belongs on screen (before rendering, so the
// drop is drawn) and asks Update for a capture when the selection lands on
// an agent whose output is not showing yet.
func (m *Model) syncSelection() {
	sel := m.parade.SelectedIssue
	if sel == nil || m.detail.AgentOutputID != sel.ID || !m.capturable(sel.ID) {
		m.detail.AgentOutput = nil
		m.detail.AgentOutputID = ""
	}
	m.detail.RecentChanges = nil
	if sel != nil {
		m.detail.RecentChanges = m.journal.recentFor(sel.ID)
	}
	m.detail.SetIssue(sel)
	if sel != nil {
		m.detail.SetFocusVerdict(sel.ID, m.focusVerdictFor(sel.ID))
	}
	if sel != nil && m.detail.AgentOutputID != sel.ID && m.capturable(sel.ID) {
		m.captureWanted = true
	}
}

// setActiveAgents installs a new issue -> agent map, whatever it came from:
// the tmux poll, orchestrator status, or a launch. A dead agent's output is
// dropped before the re-render, and a live one asks for a fresh capture, so
// the output tails the pane at the agent poll's pace.
func (m *Model) setActiveAgents(agents map[string]string) {
	m.activeAgents = agents
	if id := m.detail.AgentOutputID; id != "" && !m.capturable(id) {
		m.detail.AgentOutput = nil
		m.detail.AgentOutputID = ""
	}
	m.propagateAgentState()
	if sel := m.parade.SelectedIssue; sel != nil && m.capturable(sel.ID) {
		m.captureWanted = true
	}
}

// capturable reports whether issueID has a live agent in a tmux pane mg can
// read. Under an orchestrator the map holds agent names, not panes.
func (m Model) capturable(issueID string) bool {
	return m.inTmux && agent.IsPaneID(m.activeAgents[issueID])
}

// agentOutputMsg carries the tail of an agent's tmux pane.
type agentOutputMsg struct {
	issueID string
	lines   []string
}

// startAgentCapture clears the capture request and, when the selected issue
// still has a pane to read, returns the Cmd that reads it off the UI
// goroutine.
func (m *Model) startAgentCapture() tea.Cmd {
	m.captureWanted = false
	sel := m.parade.SelectedIssue
	if sel == nil || !m.capturable(sel.ID) {
		return nil
	}
	m.captureInFlight = true
	id, pane := sel.ID, m.activeAgents[sel.ID]
	return func() tea.Msg {
		return agentOutputMsg{issueID: id, lines: agent.CapturePane(pane, 15)}
	}
}

// maybeFetchMolecule returns a Cmd to fetch molecule data if the selected issue
// has an active agent with a hooked bead (molecule attachment).
func (m *Model) maybeFetchMolecule() tea.Cmd {
	issue := m.parade.SelectedIssue
	if issue == nil || !m.gtEnv.Available {
		return nil
	}
	// Only fetch if the issue has an active agent
	if _, active := m.activeAgents[issue.ID]; !active {
		return nil
	}
	// Don't re-fetch if we already have data for this issue
	if m.detail.MoleculeIssueID == issue.ID && m.detail.MoleculeDAG != nil {
		return nil
	}
	return m.fetchMoleculeDAG(issue.ID)
}

// maybeFetchComments returns a Cmd to fetch comments for the selected issue.
func (m *Model) maybeFetchComments() tea.Cmd {
	issue := m.parade.SelectedIssue
	if issue == nil {
		return nil
	}
	// Don't re-fetch if we already have comments cached for this issue
	if m.detail.CommentsIssueID == issue.ID {
		return nil
	}
	return m.fetchComments(issue.ID)
}

// maybeFetchIssueDetail returns a Cmd to fetch rich detail for the selected issue.
func (m *Model) maybeFetchIssueDetail() tea.Cmd {
	issue := m.parade.SelectedIssue
	if issue == nil {
		return nil
	}
	if m.detail.RichIssueID == issue.ID {
		return nil
	}
	return fetchIssueDetail(issue.ID)
}

// detailFetchBatch returns Cmds to refetch molecule, comments, and rich detail
// for the currently selected issue when their caches are stale.
func (m *Model) detailFetchBatch() []tea.Cmd {
	var cmds []tea.Cmd
	if cmd := m.maybeFetchMolecule(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if cmd := m.maybeFetchComments(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if cmd := m.maybeFetchIssueDetail(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if cmd := m.maybeFetchFormulas(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if cmd := m.scheduleFormulaSuggest(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	return cmds
}

// layout recalculates dimensions for all sub-components.
// paradeMinWidth keeps room for ~30 characters of title beside the ID,
// status glyph and priority.
const paradeMinWidth = 48

// paradeWidth is the parade's share of a terminal width: two fifths, but at
// least paradeMinWidth and at most three fifths. At 80 columns two fifths
// left titles ~9 characters while the detail pane kept more than half
// (mg-o6v); 120 columns and wider are unchanged.
func paradeWidth(width int) int {
	return max(width*2/5, min(width*3/5, paradeMinWidth))
}

// setEmptyHint tells an empty parade what to do next.
func (m *Model) setEmptyHint() {
	switch {
	case m.filterInput.Value() != "":
		m.parade.EmptyHint = "Nothing matches the filter · esc clears it"
	case m.focusMode:
		m.parade.EmptyHint = "Nothing in focus right now · f leaves focus mode"
	case len(m.issues) == 0:
		m.parade.EmptyHint = "Press N to create the first issue"
	default:
		m.parade.EmptyHint = ""
	}
}

func (m *Model) layout() {
	headerH := 2
	footerH := 2
	bodyH := m.height - headerH - footerH
	if bodyH < 1 {
		bodyH = 1
	}

	var paradeW, detailW int
	switch m.layoutPreset {
	case LayoutWide:
		paradeW = m.width
		detailW = 0
	default:
		paradeW = paradeWidth(m.width)
		detailW = m.width - paradeW
	}

	m.header = components.Header{
		Width:            m.width,
		Groups:           m.groups,
		AgentCount:       len(m.activeAgents),
		TownStatus:       m.townStatus,
		GasTownAvailable: m.orchestratorAvailable(),
		ProblemCount:     len(m.allProblems()),
		BeadOffset:       m.beadOffset,
		CurrentIssueID:   m.currentIssueID,
	}

	m.parade.SetSize(paradeW, bodyH)
	m.detail.SetSize(detailW, bodyH)
	m.gasTown.SetSize(detailW, bodyH)
	m.problems.SetSize(detailW, bodyH)
	m.doctor.SetSize(detailW, bodyH)
	m.changes.SetSize(detailW, bodyH)
	m.codexTranscript.SetSize(detailW, bodyH)
	m.detail.AllIssues = m.issues
	detailIssueMap := data.BuildIssueMap(m.issues)
	m.detail.IssueMap = detailIssueMap
	m.detail.BlockingTypes = m.blockingTypes
	m.detail.MetadataSchema = m.metadataSchema

	if len(m.parade.Items) == 0 {
		visibleIssues := data.ExcludeByLabel(data.ExcludeByType(m.issues, m.excludeTypes), m.excludeLabels)
		m.parade = views.NewParadeWithData(visibleIssues, m.groups, detailIssueMap, paradeW, bodyH, m.blockingTypes)
		m.setEmptyHint()
		m.syncSelection()
		if m.pendingCurrentID != "" {
			m.restoreParadeSelection(m.pendingCurrentID)
			m.syncSelection()
			m.pendingCurrentID = ""
		}
	}

	m.detail.ResetViewport()
	m.propagateAgentState()
	if m.parade.SelectedIssue != nil {
		m.detail.SetIssue(m.parade.SelectedIssue)
	}
}

// rebuildParade owns the full filter → layout → restore-selection → sync cycle.
//
// Callers must NOT call syncSelection after rebuildParade — it is already done
// here. The sync contract is: parade.SelectedIssue → detail.SetIssue → detail
// fetches markdown/molecule on-demand.
//
// When the previously-selected issue ID is absent from the new issue set,
// rebuildParade falls back to the nearest selectable item and sets
// m.selectionLost/m.lostIssueID so the caller can fire an informational toast.
func (m *Model) rebuildParade() {
	oldSelectedID := ""
	oldCursor := m.parade.Cursor
	if m.parade.SelectedIssue != nil {
		oldSelectedID = m.parade.SelectedIssue.ID
	}
	oldShowClosed := m.parade.ShowClosed
	oldCollapsed := m.parade.Collapsed

	paradeW := m.parade.Width
	bodyH := m.parade.Height
	if paradeW == 0 {
		paradeW = paradeWidth(m.width)
	}
	if bodyH == 0 {
		bodyH = m.height - 4
	}

	filteredIssues, highlights := data.FilterIssuesWithHighlights(m.issues, m.filterInput.Value())
	filteredIssues = data.ExcludeByLabel(data.ExcludeByType(filteredIssues, m.excludeTypes), m.excludeLabels)
	m.filterMatched = len(filteredIssues)
	defer m.setEmptyHint()
	m.filterTotal = len(data.ExcludeByLabel(data.ExcludeByType(m.issues, m.excludeTypes), m.excludeLabels))
	var ranks map[string]float64 // the judge's urgency per ranked issue, focus mode only
	if m.focusMode {
		verdicts := m.focusVerdicts()
		filteredIssues = data.FocusRank(filteredIssues, m.blockingTypes, m.focusActor(), verdicts)
		ranks = m.focusRanks(verdicts)
	}
	groups := m.groups
	detailIssueMap := data.BuildIssueMap(m.issues)
	paradeIssueMap := detailIssueMap
	if m.filterInput.Value() != "" || m.focusMode || len(m.excludeTypes) > 0 || len(m.excludeLabels) > 0 {
		groups = data.GroupByParade(filteredIssues, m.blockingTypes)
		paradeIssueMap = data.BuildIssueMap(filteredIssues)
	}

	m.header = components.Header{
		Width:            m.width,
		Groups:           groups,
		AgentCount:       len(m.activeAgents),
		TownStatus:       m.townStatus,
		GasTownAvailable: m.orchestratorAvailable(),
		ProblemCount:     len(m.allProblems()),
		BeadOffset:       m.beadOffset,
		CurrentIssueID:   m.currentIssueID,
	}

	m.parade = views.NewParadeWithData(filteredIssues, groups, paradeIssueMap, paradeW, bodyH, m.blockingTypes)
	m.parade.MatchHighlights = highlights
	m.parade.Ranks = ranks
	// Folds outlive the rebuild; a filter or focus mode suspends them so no
	// match is folded away.
	m.parade.SetFolds(oldCollapsed, m.filterInput.Value() != "" || m.focusMode)
	if oldShowClosed {
		m.parade.ToggleClosed()
	}
	found := m.restoreParadeSelection(oldSelectedID)
	if !found && oldSelectedID != "" {
		// The previously-selected issue is gone. Fall back to the nearest
		// selectable item relative to the old cursor position.
		m.selectionLost = true
		m.lostIssueID = oldSelectedID
		m.selectNearestSelectable(oldCursor)
	}
	if m.pendingSelectID != "" {
		m.restoreParadeSelection(m.pendingSelectID)
		m.pendingSelectID = ""
	}

	// Propagate change indicators to parade
	m.parade.ChangedIDs = m.changedSet()

	m.detail.AllIssues = m.issues
	m.detail.IssueMap = detailIssueMap
	m.detail.BlockingTypes = m.blockingTypes
	m.propagateAgentState()
	m.syncSelection()
}

// toggleFold collapses or expands the selected parent's nested children (z).
// An issue with nothing nested under it, or a parade whose folds a filter or
// focus mode suspends, says why instead of doing nothing silently.
func (m Model) toggleFold() (tea.Model, tea.Cmd) {
	if m.parade.SelectedIssue == nil {
		return m, nil
	}
	if !m.parade.ToggleFold() {
		text := m.parade.SelectedIssue.ID + " has no children to fold here"
		if m.parade.FoldsSuspended {
			text = "Folds are off while filtering or in focus mode"
		}
		toast, cmd := components.ShowToast(text, components.ToastInfo, toastDuration)
		m.toast = toast
		return m, cmd
	}
	m.syncSelection()
	return m, nil
}

// toggleAllFolds collapses every parent, or expands them all when every one
// is already collapsed (Z).
func (m Model) toggleAllFolds() (tea.Model, tea.Cmd) {
	collapsed, ok := m.parade.ToggleAllFolds()
	text := "Expanded all"
	switch {
	case !ok && m.parade.FoldsSuspended:
		text = "Folds are off while filtering or in focus mode"
	case !ok:
		text = "No issues with children to fold"
	case collapsed:
		text = "Collapsed all"
	}
	if ok {
		m.syncSelection()
	}
	toast, cmd := components.ShowToast(text, components.ToastInfo, toastDuration)
	m.toast = toast
	return m, cmd
}

// restoreParadeSelection restores selection by issue ID when possible.
// Returns true if the ID was found and selection was restored, false if not found.
func (m *Model) restoreParadeSelection(issueID string) bool {
	if issueID == "" {
		return false
	}
	// An issue folded under a collapsed parent (one just claimed or created,
	// say) is unfolded so it can be selected and seen.
	m.parade.RevealIssue(issueID)
	for i, item := range m.parade.Items {
		if item.IsHeader || item.Issue == nil || item.Issue.ID != issueID {
			continue
		}
		m.parade.Cursor = i
		m.parade.SelectedIssue = item.Issue

		if m.parade.Cursor < m.parade.ScrollOffset {
			m.parade.ScrollOffset = m.parade.Cursor
		}
		if m.parade.Cursor >= m.parade.ScrollOffset+m.parade.Height {
			m.parade.ScrollOffset = m.parade.Cursor - m.parade.Height + 1
		}

		maxOffset := len(m.parade.Items) - m.parade.Height
		if maxOffset < 0 {
			maxOffset = 0
		}
		if m.parade.ScrollOffset > maxOffset {
			m.parade.ScrollOffset = maxOffset
		}
		if m.parade.ScrollOffset < 0 {
			m.parade.ScrollOffset = 0
		}
		return true
	}
	return false
}

// selectNearestSelectable moves the cursor to the selectable item nearest to
// hintCursor in the current parade item list. Used as a fallback when the
// previously-selected issue has been removed from the issue set. If the parade
// contains no selectable items, selection is cleared.
func (m *Model) selectNearestSelectable(hintCursor int) {
	items := m.parade.Items
	if len(items) == 0 {
		m.parade.SelectedIssue = nil
		return
	}

	// Clamp the hint to valid range.
	if hintCursor >= len(items) {
		hintCursor = len(items) - 1
	}
	if hintCursor < 0 {
		hintCursor = 0
	}

	// Walk outward from hintCursor to find the nearest selectable item.
	for delta := 0; delta < len(items); delta++ {
		for _, candidate := range []int{hintCursor - delta, hintCursor + delta} {
			if candidate < 0 || candidate >= len(items) {
				continue
			}
			if !items[candidate].IsHeader && !items[candidate].IsFooter {
				m.parade.Cursor = candidate
				m.parade.SelectedIssue = items[candidate].Issue
				return
			}
		}
	}

	// No selectable item found (empty parade after filtering).
	m.parade.SelectedIssue = nil
}

// recomputeVelocity recalculates velocity metrics and scorecards from current data
// and pushes them to the Gas Town panel (only when visible).
func (m *Model) recomputeVelocity() {
	if !m.showGasTown {
		return
	}
	v := gastown.ComputeVelocity(m.issues, m.townStatus, m.gasTown.GetCosts())
	m.gasTown.SetVelocity(v)

	cards := gastown.ComputeScorecards(m.issues)
	m.gasTown.SetScorecards(cards)

	preds := gastown.PredictConvoys(m.gasTown.GetConvoys(), v)
	m.gasTown.SetPredictions(preds)
}

// propagateAgentState pushes active agent info to all sub-views.
func (m *Model) propagateAgentState() {
	m.parade.ActiveAgents = m.activeAgents
	m.parade.TownStatus = m.townStatus
	m.parade.OrchestratorAvailable = m.orchestratorAvailable()
	m.parade.DirectAgent = m.agentAvail
	m.parade.InTmux = m.inTmux
	m.detail.ActiveAgents = m.activeAgents
	m.detail.TownStatus = m.townStatus
	m.header.AgentCount = len(m.activeAgents)
	m.header.TownStatus = m.townStatus
	m.header.GasTownAvailable = m.orchestratorAvailable()

	// Build orphaned issue ID set from dead rigs
	m.parade.OrphanedIDs = buildOrphanedIDs(m.townStatus)
	// Build zombie issue ID set (dead sessions, not full dead rigs)
	m.parade.ZombieIDs = buildZombieIDs(m.townStatus, m.parade.OrphanedIDs)

	if m.detail.Issue != nil {
		m.detail.SetIssue(m.detail.Issue)
	}
}

// buildOrphanedIDs returns a set of issue IDs that are orphaned from dead rigs.
func buildOrphanedIDs(status *gastown.TownStatus) map[string]bool {
	deadRigs := gastown.FindDeadRigs(status)
	if len(deadRigs) == 0 {
		return nil
	}
	ids := make(map[string]bool)
	for _, rig := range deadRigs {
		for _, o := range gastown.FindOrphans(status, rig) {
			ids[o.IssueID] = true
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return ids
}

// buildZombieIDs returns a set of issue IDs where the assigned agent's session is dead
// but the hook is still active. These are individual zombie polecats, distinct from
// full dead-rig orphans (which are handled separately by buildOrphanedIDs).
func buildZombieIDs(status *gastown.TownStatus, orphanedIDs map[string]bool) map[string]bool {
	if status == nil {
		return nil
	}
	ids := make(map[string]bool)
	for _, a := range status.Agents {
		if a.HookBead != "" && !a.Running {
			// Skip issues already covered by dead-rig detection
			if orphanedIDs != nil && orphanedIDs[a.HookBead] {
				continue
			}
			ids[a.HookBead] = true
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return ids
}

// gatedPollAgentState returns a Cmd that queries Gas Town or raw tmux for agent state.
// It uses a single-flight gate to prevent overlapping gt status polls (gt status --json
// takes ~9s, and this is called from 3 watcher handlers + 8 user-action handlers).
func (m *Model) gatedPollAgentState() tea.Cmd {
	if m.orchestratorAvailable() {
		var cmds []tea.Cmd
		if !m.gtPollInFlight {
			m.gtPollInFlight = true
			// A fresh attempt clears the previous failure, so the panel returns
			// to its spinner instead of showing a stale error while retrying.
			m.townStatusErr = nil
			m.gasTown.SetStatusError(nil, "")
			cmds = append(cmds, m.pollGTStatus)
		}
		if cmd := m.gatedPollPatrolScan(); cmd != nil {
			cmds = append(cmds, cmd)
		}
		if len(cmds) > 0 {
			return tea.Batch(cmds...)
		}
		return nil
	}
	if m.inTmux {
		return pollTmuxAgentState
	}
	return nil
}

const gasTownTickInterval = 1 * time.Second
const headerShimmerInterval = 500 * time.Millisecond

// headerShimmerCmd returns a Cmd that fires a headerShimmerMsg for bead animation.
func headerShimmerCmd() tea.Cmd {
	return tea.Tick(headerShimmerInterval, func(time.Time) tea.Msg {
		return headerShimmerMsg{}
	})
}

// gasTownTickCmd returns a Cmd that fires a gasTownTickMsg after the interval.
func gasTownTickCmd() tea.Cmd {
	return tea.Tick(gasTownTickInterval, func(time.Time) tea.Msg {
		return gasTownTickMsg{}
	})
}

// newCreateForm creates a create form with or without the crew member field
// depending on whether Gas Town is available.
func (m Model) newCreateForm() components.CreateForm {
	// Both drivers implement Assign now (Gas City takes the assignee inline on
	// bead create), so the crew field is offered whenever any orchestrator is
	// live rather than only when the gt binary is present.
	if m.orchestratorAvailable() {
		return components.NewCreateFormWithGT(ui.OverlayInnerWidth(m.formBoxWidth()), m.height)
	}
	return components.NewCreateForm(ui.OverlayInnerWidth(m.formBoxWidth()), m.height)
}

const patrolScanTTL = 60 * time.Second

// gatedPollPatrolScan returns a Cmd to fetch patrol scan data if gt is available,
// a scan isn't already in flight, and the TTL has elapsed.
func (m *Model) gatedPollPatrolScan() tea.Cmd {
	if !m.driver.Supports(gastown.FeaturePatrol) || m.patrolScanInFlight {
		return nil
	}
	if !m.lastPatrolScan.IsZero() && time.Since(m.lastPatrolScan) < patrolScanTTL {
		return nil
	}
	m.patrolScanInFlight = true
	return m.pollPatrolScan
}

func (m Model) pollPatrolScan() tea.Msg {
	scan, err := m.driver.PatrolScan(context.Background())
	return patrolScanMsg{scan: scan, err: err}
}

// pollGTStatus fetches Gas Town status via the active driver.
func (m Model) pollGTStatus() tea.Msg {
	status, err := m.driver.Status(context.Background())
	return townStatusMsg{status: status, err: err}
}

// pollTmuxAgentState queries tmux for @mg_agent windows.
func pollTmuxAgentState() tea.Msg {
	agents, err := agent.ListAgentWindows()
	if err != nil {
		return agentStatusMsg{activeAgents: make(map[string]string)}
	}
	return agentStatusMsg{activeAgents: agents}
}

// fetchConvoyList returns a Cmd that fetches convoy details via the active driver.
func (m Model) fetchConvoyList() tea.Msg {
	convoys, err := m.driver.ConvoyList(context.Background())
	return convoyListMsg{convoys: convoys, err: err}
}

// fetchMailInbox returns a Cmd that fetches mail messages via the active driver.
func (m Model) fetchMailInbox() tea.Msg {
	msgs, err := m.driver.MailInbox(context.Background(), false)
	return mailInboxMsg{messages: msgs, err: err}
}

// fetchComments returns a Cmd that fetches comments for an issue.
func (m Model) fetchComments(issueID string) tea.Cmd {
	driver := m.driver
	return func() tea.Msg {
		comments, err := driver.Comments(context.Background(), issueID)
		return commentsMsg{issueID: issueID, comments: comments, err: err}
	}
}

// fetchIssueDetail returns a Cmd that fetches rich detail for an issue.
func fetchIssueDetail(issueID string) tea.Cmd {
	return func() tea.Msg {
		issue, err := data.FetchIssueDetail(issueID)
		return issueDetailMsg{issueID: issueID, issue: issue, err: err}
	}
}

func (m Model) fetchCosts() tea.Msg {
	costs, err := m.driver.Costs(context.Background())
	return costsMsg{costs: costs, err: err}
}

// fetchActivity reads the recent-activity log. The log is a Gas Town artifact
// on local disk (~/gt/.events.jsonl), so on any other backend this returns an
// empty feed rather than silently stat-ing a path that cannot exist.
func (m Model) fetchActivity() tea.Msg {
	if !m.driver.Supports(gastown.FeatureActivityFeed) {
		return activityMsg{}
	}
	path := gastown.EventsPath()
	events, err := gastown.LoadRecentEvents(path, 20)
	return activityMsg{events: events, err: err}
}

func (m Model) fetchVitals() tea.Msg {
	vitals, err := m.driver.Vitals(context.Background())
	return vitalsMsg{vitals: vitals, err: err}
}

// fetchMoleculeDAG returns a Cmd that fetches molecule DAG and progress for an issue.
func (m Model) fetchMoleculeDAG(issueID string) tea.Cmd {
	driver := m.driver
	return func() tea.Msg {
		dag, dagErr := driver.MoleculeDAG(context.Background(), issueID)
		if dagErr != nil {
			return moleculeDAGMsg{issueID: issueID, err: dagErr}
		}
		progress, _ := driver.MoleculeProgress(context.Background(), issueID)
		return moleculeDAGMsg{issueID: issueID, dag: dag, progress: progress}
	}
}

// altView wraps a string as a tea.View with AltScreen enabled.
func altView(s string) tea.View {
	v := tea.NewView(s)
	v.AltScreen = true
	return v
}

// newLoadingSpinner returns the gold spinner shown on the branded loading splash.
func newLoadingSpinner() spinner.Model {
	return spinner.New(
		spinner.WithSpinner(spinner.Dot),
		spinner.WithStyle(lipgloss.NewStyle().Foreground(ui.Gold)),
	)
}

// loadingView is the branded splash shown until the first window size arrives,
// replacing a bare "Loading...". The spinner animates while mg boots.
func (m Model) loadingView() string {
	wordmark := lipgloss.NewStyle().Bold(true).Foreground(ui.Gold).Render("⚜  MARDI GRAS")
	tag := lipgloss.NewStyle().Faint(true).Italic(true).Foreground(ui.BrightPurple).
		Render("lining up the parade…")
	return "\n\n  " + wordmark + "\n  " + m.spinner.View() + " " + tag + "\n"
}

// View implements tea.Model.
func (m Model) View() tea.View {
	if !m.ready {
		return altView(m.loadingView())
	}

	header := m.header.View()

	var body string
	if m.layoutPreset == LayoutWide {
		body = m.parade.View()
	} else {
		var rightPanel string
		switch {
		case m.showCodex:
			rightPanel = m.codexTranscript.View()
		case m.showDoctor:
			rightPanel = m.doctor.View()
		case m.showChanges:
			rightPanel = m.changes.View()
		case m.showProblems && m.orchestratorAvailable():
			rightPanel = m.problems.View()
		case m.showGasTown && m.orchestratorAvailable():
			if m.gasTownLoading() {
				m.gasTown.SetLoadingFrame(m.spinner.View())
			} else {
				m.gasTown.SetLoadingFrame("")
			}
			rightPanel = m.gasTown.View()
		default:
			rightPanel = m.detail.View()
		}
		body = lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.parade.View(),
			rightPanel,
		)
	}

	inputBarStyle := lipgloss.NewStyle().Padding(0, 1).Width(m.width)
	var bottomBar string
	switch {
	case m.parade.SelectionCount() > 0:
		bottomBar = components.BulkFooter(m.width, m.parade.SelectionCount(), m.orchestratorAvailable())
	case m.nudging:
		bottomBar = inputBarStyle.Render(m.nudgeInput.View())
	case m.slingTargeting:
		bottomBar = inputBarStyle.Render(m.slingTargetInput.View())
	case m.qaMode != "":
		bottomBar = inputBarStyle.Render(m.promptBar())
	case m.mailComposing:
		bottomBar = inputBarStyle.Render(m.mailComposeInput.View())
	case m.mailReplying:
		bottomBar = inputBarStyle.Render(m.mailReplyInput.View())
	case m.codexReplying:
		bottomBar = inputBarStyle.Render(m.codexReplyInput.View())
	case m.convoyCreating:
		bottomBar = inputBarStyle.Render(m.convoyInput.View())
	case m.filtering || m.filterInput.Value() != "":
		// Right-aligned match count so a narrowing query gives feedback
		// (audit #12).
		line := m.filterInput.View()
		// matched of searchable, not visible rows of matched (mg-9ik).
		label := fmt.Sprintf("%d of %d", m.filterMatched, m.filterTotal)
		if !m.filtering {
			label += " · esc clear"
		}
		count := components.FooterModeChip(label)
		gap := m.width - lipgloss.Width(line) - lipgloss.Width(count) - 3
		if gap > 0 {
			line += strings.Repeat(" ", gap) + count
		}
		bottomBar = inputBarStyle.Render(line)
	default:
		footer := components.NewFooter(m.width, m.activPane == PaneDetail, m.orchestratorAvailable())
		footer.NameOrchestrator(gastown.BackendName(m.driver.Backend()))
		footer.Focus = m.focusMode
		footer.FocusJev = m.focusMode && len(m.parade.Ranks) > 0
		footer.SourcePath = m.watchPath
		footer.LastRefresh = m.dataFreshAt()
		footer.Live = m.journal.follower.Live()
		footer.LivePartial = m.journal.follower.Partial
		footer.PathExplicit = m.pathExplicit
		footer.SourceMode = m.sourceMode
		footer.BeadsContext = m.beadsContext
		footer.SourceHealth = &m.sourceHealth
		footer.Jev = m.jevFooter()
		bottomBar = footer.View()
	}

	// Toasts take the divider row instead of replacing the footer, so key
	// hints stay visible while a toast shows (audit #20).
	divider := components.Divider(m.width)
	if m.toast.Active() {
		divider = m.toast.View(m.width)
	}

	screen := lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		body,
		divider,
		bottomBar,
	)

	// Confetti overlay
	if m.confetti.Active() {
		overlay := m.confetti.View()
		if overlay != "" {
			screen = overlayStrings(screen, overlay)
		}
	}

	if m.showPalette {
		return altView(m.palette.View())
	}

	if m.showHelp {
		m.help.SetSize(m.width, m.height)
		helpModal := m.help.View()
		return altView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, helpModal))
	}

	if m.editing {
		// Content-fit modal: a small form in a full-width box reads as
		// dead space (audit #8).
		formWidth := m.formBoxWidth()
		formTitle := ui.HelpTitle.Width(ui.OverlayInnerWidth(formWidth)).Render("[ EDIT ISSUE ]")
		formBody := m.editForm.View()
		formHint := ui.HelpHint.Width(ui.OverlayInnerWidth(formWidth)).Render("tab next field · enter or ctrl+s save · esc cancel")
		formContent := lipgloss.JoinVertical(lipgloss.Left, formTitle, "", formBody, "", formHint)
		formBox := ui.OverlayBox(formContent, formWidth)
		return altView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, formBox))
	}

	if m.creating {
		formWidth := m.formBoxWidth()
		formTitle := ui.HelpTitle.Width(ui.OverlayInnerWidth(formWidth)).Render("[ NEW ISSUE ]")
		formBody := m.createForm.View()
		formHint := ui.HelpHint.Width(ui.OverlayInnerWidth(formWidth)).Render("tab next field · enter create · esc cancel")
		formContent := lipgloss.JoinVertical(lipgloss.Left, formTitle, "", formBody, "", formHint)
		formBox := ui.OverlayBox(formContent, formWidth)
		return altView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, formBox))
	}

	if m.approving {
		adTitle := ui.HelpTitle.Render("[ CODEX APPROVAL ]")
		adBody := m.approvalDialog.View()
		adContent := lipgloss.JoinVertical(lipgloss.Left, adTitle, "", adBody)
		adBox := ui.OverlayBox(adContent, m.width-8)
		return altView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, adBox))
	}

	if m.dupDialogOpen {
		ddWidth := min(m.width-8, 72)
		// OverlayBox's width includes its border and padding, so the content
		// gets ddWidth-6. The hint is split by hand: as one line it overflows
		// even that and the box re-wraps it, stranding "esc" and "cancel".
		ddInner := ui.OverlayInnerWidth(ddWidth)
		ddTitle := ui.HelpTitle.Width(ddInner).Render("[ POSSIBLE DUPLICATE ]")
		ddBody := m.dupDialog.View()
		ddHint := ui.HelpHint.Width(ddInner).Render("enter go to it · c create anyway\nl create + mark duplicate · esc cancel")
		ddContent := lipgloss.JoinVertical(lipgloss.Left, ddTitle, "", ddBody, "", ddHint)
		ddBox := ui.OverlayBox(ddContent, ddWidth)
		return altView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, ddBox))
	}

	if m.recovering {
		rdWidth := min(m.width-8, 64)
		rdTitle := ui.HelpTitle.Width(ui.OverlayInnerWidth(rdWidth)).Render("[ RIG RECOVERY ]")
		rdBody := m.recoveryDialog.View()
		rdHint := ui.HelpHint.Width(ui.OverlayInnerWidth(rdWidth)).Render("enter to confirm  esc to cancel")
		rdContent := lipgloss.JoinVertical(lipgloss.Left, rdTitle, "", rdBody, "", rdHint)
		rdBox := ui.OverlayBox(rdContent, rdWidth)
		return altView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, rdBox))
	}

	return altView(screen)
}

// overlayStrings composites non-space characters from overlay onto base.
func overlayStrings(base, overlay string) string {
	if overlay == "" {
		return base
	}
	baseLines := splitLines(base)
	overlayLines := splitLines(overlay)

	for y := 0; y < len(overlayLines) && y < len(baseLines); y++ {
		if overlayLines[y] == "" {
			continue
		}
		// Fast path: if overlay line is all spaces (after ANSI stripped), skip
		// Actually, overlay has ANSI. We need to check if there are any non-space visible chars.
		// But let's just do the rune loop, it's safer.

		baseRunes := []rune(baseLines[y])
		overlayRunes := []rune(overlayLines[y])
		for x := 0; x < len(overlayRunes) && x < len(baseRunes); x++ {
			if overlayRunes[x] != ' ' {
				baseRunes[x] = overlayRunes[x]
			}
		}
		baseLines[y] = string(baseRunes)
	}

	return joinLines(baseLines)
}

func splitLines(s string) []string {
	return strings.Split(s, "\n")
}

func joinLines(lines []string) string {
	return strings.Join(lines, "\n")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
