# Architecture Overview

Mardi Gras is a terminal UI (TUI) that visualizes [Beads](https://github.com/gastownhall/beads) issues as a parade — a motion-based metaphor where issues flow through four stages rather than sitting in static columns.

Built with [BubbleTea](https://github.com/charmbracelet/bubbletea) v2 (Elm architecture for Go), it supports two data sources: direct `.beads/issues.jsonl` reading and `bd list --json` CLI fallback (for Beads v0.56+ with Dolt). It groups issues by parade status and renders a two-pane interface with live polling. When an orchestrator — [Gas Town](https://github.com/gastownhall/gastown) or [Gas City](https://github.com/gastownhall/gascity) — is available, it becomes a full agent control surface with convoy management, mail, cost analytics, and operational intelligence.

## Package Layout

```
cmd/mg/
  main.go                 Entry point: flags, path resolution, bootstrap

internal/
  app/
    app.go                Root BubbleTea model (lifecycle, routing, layout)
    background.go         Results of background work, handled before any modal can swallow them
    loop.go               Codex results/events, resizes and animation ticks: also routed past modals
    codex.go              Codex app-server session lifecycle, transcript + approval routing
    confetti.go           Confetti celebration animation on issue close
    deferred_keys.go      Short-delay key staging so the OSC guard can spot fragments
    reads.go              readSeq: numbers background reads so an older reading never replaces a newer one
    oscguard.go           Filters terminal capability-reply traffic out of the key stream
    debug.go              Opt-in action/route/state logging
    jev.go                Jev loop: startup probe, hash-cached sweeps over changed issues, footer status
    jev_dup.go            Duplicate check on create: candidate prefilter → one Jev request → dialog / hint / create
    jev_formula.go        Formula choice: installed-list cache → debounced Jev pick per selected issue → detail + `s` picker
    jev_focus.go          Jev-ranked focus mode: the sweep's question set, verdict → data.FocusVerdict, parade ranks
    jev_approval.go       Codex approval advice: deny-list first, then one Jev request → verdict line in the modal
    modal.go              topModal: the one modal drawn and given keys when several are open

  data/
    issue.go              Domain types: Issue, Status, Priority, Dependency, DepEval
    loader.go             JSONL parsing, sorting, parade grouping
    filter.go             Query filtering (type:, label:, priority:, free-text)
    watcher.go            File polling (1.2s JSONL / 5s CLI interval, change detection)
    source.go             Source config (JSONL vs CLI), bd list/show fetchers, bd version warning
    source_health.go      Consecutive-failure tracking for the CLI source
    focus.go              Focus mode filtering (my work + top priority)
    mutate.go             Issue mutations via bd CLI (status, priority, create, claim, note, prune)
    metadata.go           Beads config parsing, metadata schema, ResolveBeadsDir
    exec.go               Timeout helpers for bd/git commands, bd doctor, SchemaSkewHint
    refusal.go            bd's typed --json refusals (migrate_consent, remote_migrate_gate): show bd's own options
    validate.go           Input validation for user-supplied mutation arguments
    crossrig.go           Cross-rig dependency detection and rendering
    snapshot.go           IssueSnapshot: the redacted view of an issue sent to Jev, and its hash
    duplicates.go         Lexical duplicate-candidate prefilter, typed `bd dep add`


  views/
    parade.go             Left pane: grouped issue list with cursor navigation
    detail.go             Right pane: scrollable issue detail, deps, molecule DAG
    gastown.go            Orchestrator control surface (agents, convoys, mail, costs)
    problems.go           Problems view overlay (stalled agents, backoff, zombies)
    doctor.go             bd doctor diagnostics overlay
    codex_transcript.go   Live Codex event transcript panel

  components/
    header.go             Title bar with parade counts and progress bar
    footer.go             Keybinding hints, source metadata, divider, bulk-mode bar
    help.go               Modal overlay (paginated keybinding reference, 9 sections)
    float.go              Float/overlay rendering utility
    palette.go            Command palette (fuzzy-match action search)
    toast.go              Toast notification system (timed dismissal, single-row fit)
    create_form.go        Issue creation form
    edit_form.go          Issue edit form (title, priority)
    approval_dialog.go    Codex exec/apply-patch approval modal
    recovery_dialog.go    Dead-rig recovery confirmation modal
    duplicate_dialog.go   "This may already exist" modal shown before a create

  agent/
    launch.go             Runtime detection (claude/cursor-agent/codex), prompt builder, CLI invocation
    tmux.go               tmux pane integration (launch, discover, capture, focus, kill)
    codex.go              Codex session-file discovery and `codex resume --last`
    codex_app.go          Codex app-server subprocess handle (spawn, thread/turn, reply, close)
    denylist.go           Static deny-list for agent approval requests (destructive, out-of-project, kills agents)

  gastown/
    driver.go             Driver interface (the orchestrator seam) + Feature/ErrUnsupported/SlingRequest
    gt_driver.go          GTDriver: Gas Town impl, delegates to the gt CLI wrappers below
    gc.go                 Evidence-based driver selection + MG_GC_API base-URL discovery
    gc_driver.go          GCDriver: Gas City impl over the Supervisor HTTP API
    gcclient/             Generated (oapi-codegen) Gas City Supervisor API client
    detect.go             Environment detection (GT_ROLE, GT_RIG, gt/gc on PATH, city.toml)
    assign.go             Create + hook a bead to a crew member (gt assign)
    validate.go           Argument validation for values passed to gt
    exec.go               Timeout helpers for gt commands (short/medium/long tiers)
    status.go             gt status --json parsing, TownStatus/AgentRuntime types
    sling.go              Issue dispatch: sling, unsling, multi-sling, nudge
    convoy.go             Convoy CRUD: list, create, land, close
    mail.go               Mail inbox, reply, compose, archive, mark-read
    molecule.go           Molecule/DAG types, gt mol integration
    dagrender.go          DAG layout engine: LayoutDAG(), critical path
    problems.go           Problem detection heuristics (stalled, stuck, backoff, zombie, dead_rig)
    patrol.go             Patrol scan integration: gt patrol scan --json parsing, patrol-sourced problems
    recovery.go           Dead-rig recovery: orphan detection, release + re-sling
    costs.go              Cost parsing from gt costs
    vitals.go             Server health + backup freshness from gt vitals
    activity.go           Activity feed event parsing
    velocity.go           Workflow velocity metrics computation
    scorecard.go          Agent scorecards (quality aggregates)
    predict.go            Convoy ETA prediction from historical throughput
    recommend.go          Formula recommendation heuristics
    comments.go           Issue comment/timeline fetching

  jev/
    doc.go                Package doc: what Jev is, why it is opt-in, why go-jev is not a dependency
    proto.go              Question/Answer/Usage wire types, NewNoul/NewChoice/NewScore
    client.go             POST /v1/systemone over net/http: timeouts, one retry, StatusError
    config.go             MG_JEV_* env, FromEnv(), SetCmdTimeout scaling
    health.go             Circuit breaker (healthy → degraded → open → half-open; disabled on 401/403/404)

  codexapp/
    proto.go              JSON-RPC envelopes, transcript event shapes, approvals, shell-word splitting
    transport.go          stdio transport over the `codex app-server` subprocess
    client.go             Handshake, request/response, server requests, notification → event translation
    session.go            Threads and turns: one Session per turn, interrupt, reviewer check

  tmux/
    status.go             tmux status line widget formatter (--status mode)

  ui/
    theme.go              Switchable color palette (SetTheme), RoleColor(), AgentStateColor()
    styles.go             Pre-built lipgloss styles (parade, detail, Gas Town, DAG)
    symbols.go            Unicode symbols (status, deps, borders, DAG connectors)
    gradient.go           Gradient text rendering
    glamour.go            Markdown rendering style derived from the active theme
    sparkline.go          Inline sparkline rendering for metrics
```

### Dependency direction

```
main.go
  --> data     (load issues)
  --> app      (create root model, run TUI)
  --> tmux     (--status mode)

app.Model
  --> views    (Parade, Detail, GasTown, Problems, Doctor, CodexTranscript)
  --> components (Header, Footer, Help, Palette, Toast, forms, dialogs)
  --> data     (types, watcher, filter, grouping, mutations)
  --> gastown  (Driver, detection, status, sling, convoy, mail, costs, ...)
  --> agent    (runtime detection, launch/tracking, Codex app-server handle)
  --> codexapp (Codex event + session types)
  --> jev      (the Jev client, cache and circuit; app is its only importer)
  --> ui       (theme, styles, symbols)

views
  --> data     (Issue, DepEval types)
  --> gastown  (TownStatus, AgentRuntime, ConvoyDetail, MailMessage, ...)
  --> codexapp (Codex event types for the transcript panel)
  --> ui       (styles, symbols)

components
  --> data     (Issue types for create form)
  --> gastown  (TownStatus for the header, OrphanedIssue for the recovery dialog)
  --> ui       (styles, symbols)

agent
  --> data     (Issue/DepEval for the prompt builder)
  --> codexapp (app-server client for the in-app Codex session)

gastown (core: status, sling, convoy, mail, molecule, problems, recovery, detect)
  --> gcclient (generated Gas City client, used by gc_driver.go)

gastown (analytics: velocity, predict, scorecard, recommend)
  --> data     (Issue types for metrics computation)

codexapp
  --> (stdlib only, no internal deps)

jev
  --> (stdlib only, no internal deps)

data
  --> (stdlib only, no internal deps)

ui
  --> (lipgloss + glamour only, no internal deps)
```

No package imports `app` — it is the root. `data`, `ui`, `codexapp` and `jev` have no internal dependencies. `jev` is imported by `app` alone: `data` builds the redacted `IssueSnapshot` that is sent, and views receive verdicts as plain values, so no other package knows the judge exists. Core `gastown` files (status, sling, convoy, mail, molecule, problems, recovery, detect) still import nothing from `internal/data`; only the analytics files (velocity, predict, scorecard, recommend) do, for issue types. The generated `gcclient` is the one internal import the core `gastown` package carries, and it is confined to `gc_driver.go`.

## BubbleTea Model Structure

### Root model (`app.Model`)

The root model owns all state and delegates rendering to sub-models:

```go
type Model struct {
    // Data
    issues        []data.Issue
    groups        map[data.ParadeStatus][]data.Issue

    // Sub-models (views)
    parade        views.Parade       // left pane
    detail        views.Detail       // right pane
    gasTown       views.GasTown      // orchestrator control surface
    problems      views.Problems     // problems overlay
    doctor        views.Doctor       // bd doctor diagnostics overlay
    codexTranscript views.CodexTranscript // live Codex transcript
    header        components.Header  // top bar
    toast         components.Toast   // notification system
    palette       components.Palette // command palette
    createForm    components.CreateForm // issue creation
    editForm      components.EditForm   // issue edit

    // Confetti animation
    confetti      Confetti

    // UI state
    activPane     Pane               // PaneParade | PaneDetail
    width, height int                // terminal dimensions
    layoutPreset  LayoutPreset       // LayoutDefault | LayoutGasTown | LayoutWide
    filterInput   textinput.Model    // search/filter bar
    filtering     bool               // filter mode active?
    showHelp      bool               // help overlay visible?
    showGasTown   bool               // orchestrator panel replaces detail?
    showProblems  bool               // problems view visible?
    showDoctor    bool               // doctor overlay visible?
    showCodex     bool               // codex transcript visible?
    showPalette   bool               // command palette visible?
    creating      bool               // issue creation form visible?
    editing       bool               // issue edit form visible?
    focusMode     bool               // focus mode active?

    // Data source
    sourceMode    data.SourceMode    // JSONL file watching or CLI polling
    watchPath     string             // JSONL path (SourceJSONL only)
    lastFileMod   time.Time          // last known modtime (JSONL only)
    sourceHealth  data.SourceHealth  // consecutive-failure tracking (CLI mode)

    // Agent integration
    agentAvail    bool
    agentRuntime  agent.Runtime
    activeAgents  map[string]string  // issueID -> tmux pane ID
    codexSessions map[string]*codexSession // issueID -> live Codex app-server session
    inTmux        bool
    projectDir    string

    // Orchestrator integration
    driver        gastown.Driver      // GTDriver or GCDriver, chosen at startup
    gtEnv         gastown.Env         // read once at startup
    townStatus    *gastown.TownStatus // latest status, nil until fetched
    townStatusErr error               // last status failure; stops the panel
                                      // spinning forever on a dead backend

    // Filters from flags
    excludeTypes  map[string]bool     // --exclude-type
    excludeLabels map[string]bool     // --exclude-label

    // Change detection
    changedIDs    map[string]time.Time // issue ID -> when a reload saw it change

    blockingTypes map[string]bool    // dep types that count as blockers

    // ... plus transient state for nudge, convoy create, mail reply/compose,
    //     formula picker, and molecule step operations
}
```

### Lifecycle

**Init()** batches the startup commands:
- The first refresh timer (`refreshTimer`) — every 1.2s in JSONL mode, every 5s in CLI mode; see "4. Live updates" below
- Agent state poll — `pollGTStatus` when an orchestrator is available, otherwise `pollTmuxAgentState` when running in tmux, otherwise nothing. Subsequent polls use a single-flight gate (`gtPollInFlight`) to prevent overlapping status calls, which are slow; Init bypasses the gate for the first poll, and calls from the watcher and user actions go through `gatedPollAgentState()`.
- Header shimmer + spinner ticks, unless `--no-animations`
- In CLI mode only: `fetchCurrentIssue`, `fetchDoctorDiagnostics`, and `fetchBeadsContext` (the last also carries the `bd` version, which feeds `data.BdVersionWarning`)

**Update(msg)** routes messages. Results of background work go first through `updateBackground` (`internal/app/background.go`): refresh ticks and results, the bd health check, gt status and patrol scans, the animation and toast timers, and the finished result of anything mg started (bd writes, orchestrator actions, and what it reads; `isResultMsg` lists them, `handleResult` applies them). Every other message goes to an open modal (palette, form, dialog, text input) when there is one, and a modal drops what it doesn't understand. A background message closes an in-flight gate, re-arms a timer, or tells the user something and starts the reload that follows, so losing one to a modal would stall a loop or swallow an error.

Three rules keep background results from fighting the user or each other:

- **A result never takes the screen or the keys.** It is applied behind the open modal and leaves the modal's text alone. A formula list waits for the open dialog or input to close, then opens the picker (`openHeldPicker`). A Codex approval and the duplicate warning wait behind a palette, a form and the inputs in the bottom bar (`topModal`).
- **A toast shows at once, whatever is open.** The palette, forms and dialogs replace the whole screen, toast row included, so `modalView` draws the toast on the screen's last line over them. Text inputs draw in the bottom bar and leave the toast row visible.
- **An older reading never replaces a newer one.** Each read takes a number from `readSeq` (`internal/app/reads.go`) when its Cmd is built, keyed by kind (and issue, for comments, detail and molecule). The result carries it as `seq`, and a successful result is shown only if nothing numbered later has been shown for that key. The formula list is stricter: only the latest request's list counts, because it opens a picker for one issue. Nothing waits on a read, so a slow or failed one never blocks the next, and the reload after the user's last action is what ends up on screen even when an earlier, slower read lands after it.

The main messages:

| Message | Handler |
|---|---|
| `tea.KeyPressMsg` | Route to help/filter/palette/form/dialog/input-bar handlers, then `handleKey` |
| `tea.WindowSizeMsg` | Recalculate layout, resize sub-models |
| **File watching** | |
| `data.FileChangedMsg` | Reload issues, rebuild parade groups, diff for change indicators |
| `data.FileUnchangedMsg` | Reschedule watcher |
| `data.FileWatchErrorMsg` | JSONL: log and reschedule. CLI: show error toast and reschedule |
| **Agent** | |
| `agentLaunchedMsg` | Track new agent pane |
| `agentLaunchErrorMsg` | Show toast with error |
| `agentStatusMsg` | Update active agents map |
| `agentFinishedMsg` | Force file reload |
| **Orchestrator status** | |
| `townStatusMsg` | Update `townStatus` on success; on failure record `townStatusErr` and hand the panel an error state instead of leaving it loading forever |
| `patrolScanMsg` | Merge `gt patrol scan` findings into the problems list |
| **Sling/dispatch** | |
| `slingResultMsg` | Show toast, reload file |
| `formulaListMsg` | Open the formula picker, once no modal or input is open |
| `unslingResultMsg` | Show toast, reload file |
| `multiSlingResultMsg` | Show toast; any issues that failed are reported by ID and selected again (see Multi-select failures), agent state is polled when some went out |
| `nudgeResultMsg` | Show toast |
| `handoffResultMsg` | Show toast, refresh status |
| `decommissionResultMsg` | Show toast, refresh status |
| **Convoys** | |
| `convoyListMsg` | Update Gas Town panel convoy data |
| `convoyCreateResultMsg` | Show toast, refresh convoys |
| `convoyLandResultMsg` | Show toast, refresh convoys |
| `convoyCloseResultMsg` | Show toast, refresh convoys |
| `convoyWatchResultMsg` / `convoyUnwatchResultMsg` | Show toast, refresh convoys |
| **Mail** | |
| `mailInboxMsg` | Update Gas Town panel mail data |
| `mailReplyResultMsg` | Show toast, refresh inbox |
| `mailArchiveResultMsg` | Show toast, refresh inbox |
| `mailSendResultMsg` | Show toast, refresh inbox |
| `mailMarkReadResultMsg` / `mailMarkAllReadResultMsg` | Refresh inbox |
| **Molecule** | |
| `moleculeDAGMsg` | Update detail panel DAG rendering |
| `moleculeStepDoneMsg` | Show toast, refresh molecule |
| **Data enrichment** | |
| `commentsMsg` | Update detail panel comments |
| `issueDetailMsg` | Merge notes/design/acceptance criteria from `bd show` into the selected issue |
| `doctorResultMsg` | Populate the doctor overlay and the problems list |
| `beadsContextMsg` | Store the Beads context; warn via toast on a known-bad `bd` version |
| `currentIssueMsg` | Highlight bd's active issue in the header |
| `costsMsg` | Update Gas Town panel cost data |
| `vitalsMsg` | Update Gas Town panel server health + backups |
| `activityMsg` | Update Gas Town panel activity feed |
| **UI feedback** | |
| `views.GasTownActionMsg` | Dispatch Gas Town panel actions (nudge, handoff, etc.) |
| `views.RecoveryActionMsg` | Initiate dead-rig recovery (release + re-sling orphans) |
| `recoveryResultMsg` | Show recovery result toast, refresh Gas Town status |
| `mutateResultMsg` | Handle status/priority change results, trigger confetti on close |
| `confettiTickMsg` | Advance confetti animation frame |
| `components.ToastDismissMsg` | Clear toast notification |
| `changeIndicatorExpiredMsg` | Clear the change indicator badges that have reached their 30s lifetime |
| `pruneResultMsg` / `claimNextReadyMsg` | Show toast; claim also selects the claimed issue |
| **Codex (app-server)** | |
| `codexLaunchedMsg` / `codexLaunchErrorMsg` | Attach or fail the in-app Codex session |
| `codexEventMsg` | Append one Codex event to the transcript |
| `codexApprovalRequestMsg` / `codexApprovalResolvedMsg` | Raise and resolve the approval modal |
| `codexReplyDispatchedMsg` / `codexReplyErrorMsg` | Confirm or report a follow-up prompt |
| `codexDoneMsg` | Finalize the session (status, duration, token usage) |
| **Internal** | |
| `deferredKeyMsg` | Deliver a printable key held for OSC-fragment detection |

**View()** composes the full screen:

```
+--------------------------------------+
| Header (counts, progress, agents)    |  2 lines
+------------------+-------------------+
| Parade (2/5)     | Detail (3/5)      |  height - 4
| grouped list     | or Gas Town panel |
|                  | or Problems view  |
|                  | or Doctor overlay |
|                  | or Codex script   |
+------------------+-------------------+
| Divider, OR the active toast         |  1 line
+--------------------------------------+
| Footer, OR the active input bar      |  1 line
+--------------------------------------+
| [Help overlay, if visible]           |  full-screen replacement
| [Command palette, if open]           |  full-screen replacement
| [Create/edit form, dialogs]          |  full-screen replacement
| [Confetti, if celebrating]           |  overlaid
```

Two details are easy to get wrong. First, the toast is **not** an overlay — it takes over the one-row divider between the body and the footer, so key hints stay visible while a toast shows. `Toast.View` therefore collapses the message to a single line and truncates it with `fitToastLine`; it does not wrap, which is what used to push the layout down a row on long messages. Second, the bottom row is a switch, not a stack: an input being typed in (nudge / sling-target / quick-action / mail / convoy / codex-reply / filter), a bulk-selection bar, an applied filter (with a right-aligned `N/M match` count), or the footer — whichever applies, in that order.

The `LayoutWide` preset drops the right panel and gives the parade the full width; `LayoutGasTown` opens the orchestrator panel alongside the parade.

### Sub-models

**`views.Parade`** — Maintains a flat `[]ParadeItem` list (headers + issue rows + footers), a cursor position, and scroll offset. Renders each parade group with decorated borders. Navigation methods (`MoveUp`, `MoveDown`) skip non-selectable items. Supports multi-select (`selectedIDs` set) for bulk operations.

**Multi-select failures** (`internal/app/bulk.go`) — A key over a multi-selection (`1 2 3 ! @ # $ a s`, on both orchestrators) clears the selection, snapshots the issues, and tries each one on its own: `bulkMutateCmd` for bd writes, `slingEach` for dispatch (one `Driver.Sling` request per issue, so a failure never stops the rest). With nothing failed the answer is the same `mutateResultMsg` / `multiSlingResultMsg` as always. Otherwise the result carries `ids` and `failed`, and `Model.bulkFailed` shows one toast (count, IDs, then the reason; changed-elsewhere issues named apart; `press D` when bd refused a schema change, with the refusal kept for `D`), selects the failed issues again if the selection is still empty and they are still listed, reloads what did go through, and polls agent state after a partial sling. `rebuildParade` carries the multi-selection across reloads (`Parade.SelectListed`), without which the reload after the write would clear it, and a reload's own toasts give way to one that reports a failure (`toastReportsFailure`). Results are handled in `updateBackground`, and an open input draws ahead of the bulk bar, so an answer neither closes nor hides a prompt the user is typing in. A selection of one issue takes the same path, including the Gas City target prompt (`slingTargetSelection`).

**`views.Detail`** — Wraps a `viewport.Model` (from bubbles) for scrollable content. Renders the selected issue's metadata, description, notes, due dates, full dependency breakdown (blocking/resolved/missing/non-blocking/reverse), comments/timeline, and molecule DAG visualization.

**`views.GasTown`** — Three-section control surface (agents/convoys/mail) that replaces the detail pane when active. Navigable with `tab` between sections and `j/k` within. Renders agent roster with role badges and state colors, convoy progress bars with expand/collapse, mail inbox with unread counts, cost dashboard, vitals (server health + backup freshness), activity feed, velocity metrics, scorecards, and predictions. Emits `GasTownActionMsg` for user actions. `SetStatusError(err, backend)` gives it a third state alongside "loading" and "populated": when a status fetch fails it explains what is unreachable and what to check, rather than animating a spinner at a backend that will never answer. Sections whose backend reports `ErrUnsupported` (vitals, costs, patrol on Gas City) are hidden, not shown as errors.

**`views.Problems`** — Overlay showing operational issues detected from orchestrator status: dead rigs (with orphan list and `R` recovery action), stuck agents, stalled agents, backoff loops, zombie sessions, plus `patrol_zombie` / `patrol_stall` findings from `gt patrol scan`. Dead-rig detection groups orphaned agents under a single problem instead of emitting individual zombie alerts. Also shows `bd doctor` diagnostics with suggested fix commands.

**`views.Doctor`** — Scrollable `bd doctor --agent --json` overlay (`D`), listing error and warning diagnostics with their suggested fix commands. `R` re-runs the check.

**`views.CodexTranscript`** — Renders one in-app Codex session as a running transcript: agent messages, exec commands, tool calls, searches, patches and errors, each with an icon, plus a meta line and a terminal status (done / errored / canceled) with duration and token usage.

**`components.Header`** — Parade group counts, progress bar, active agent count, Gas Town role badge, problem warning indicator, and the decorative bead string.

**`components.Footer`** — Context-sensitive keybinding hints and source file path with freshness indicator.

**`components.Palette`** — Command palette with fuzzy matching over available actions.

**`components.Toast`** — Timed notification in the divider row (4s auto-dismiss; 15s for critical warnings such as a known-bad `bd` version). The message is collapsed to one line and truncated to the terminal width by `fitToastLine`, so no caller can push the layout by being verbose.

**`components.CreateForm` / `components.EditForm`** — Multi-field issue creation (type, priority, title, description, and an optional crew field when an orchestrator is present) and a smaller edit form for title and priority.

**`components.ApprovalDialog` / `components.RecoveryDialog`** — Modal confirmations for Codex exec/apply-patch approvals and for dead-rig recovery (release-only vs release + re-sling).

## Data Flow: JSONL to Parade View

### 1. Bootstrap (cmd/mg/main.go)

```
Parse flags (--path, --block-types, --exclude-type, --exclude-label,
             --status, --version, --agent, --agent-cmd, --theme,
             --no-animations, --cmd-timeout)
    |
    v
Env-var equivalents fold into the same values:
  MG_BLOCK_TYPES, MG_AGENT_RUNTIME, MG_AGENT_CMD, MG_THEME,
  MG_NO_ANIMATIONS, MG_CMD_TIMEOUT
  (an explicit flag wins over the env var)
    |
    v
resolveSource(cwd, pathFlag):
  --path flag given?          --> SourceJSONL (explicit)
  .beads/ dir + bd on PATH?   --> SourceCLI (preferred)
  .beads/issues.jsonl found?  --> SourceJSONL (legacy fallback)
  none of the above           --> exit with error
    |
    v
Initial load based on source.Mode:
  SourceJSONL: data.LoadIssues(path)
  SourceCLI:   data.FetchIssuesCLI(projectDir)  (bd list --json --limit 0 --all)
    |
    v
--status mode?
  yes --> data.GroupByParade() --> tmux.StatusLine() --> print and exit
  no  --> app.New(issues, source, ...) --> tea.NewProgram(model).Run()
```

### 2. Parade grouping (data/loader.go)

`GroupByParade` builds an issue lookup map, then classifies each issue:

```
issue.ParadeGroup(issueMap, blockingTypes):

  closed?                    --> Past the Stand
  in_progress + not blocked? --> Rolling
  in_progress + blocked?     --> Stalled
  open + not blocked?        --> Lined Up
  open + blocked?            --> Stalled
```

"Blocked" is determined by `EvaluateDependencies`: an issue is blocked if it has any dependency where the type is in `blockingTypes` (default: `"blocks"` and `"conditional-blocks"`) and the target issue is either missing or still open.

### 3. Dependency evaluation (data/issue.go)

```
issue.EvaluateDependencies(issueMap, blockingTypes) --> DepEval

For each dependency edge (deduped by type|dependsOnID):
  type not in blockingTypes?       --> NonBlocking
  target not found in issueMap?    --> Missing (counts as blocked)
  target exists and closed?        --> Resolved
  target exists and open?          --> Blocking (counts as blocked)

DepEval.IsBlocked = len(BlockingIDs) > 0 || len(MissingIDs) > 0
```

mg does not enforce a fixed vocabulary of dependency types — whatever string `bd` puts in `type` is carried through. The `--block-types` flag (or `MG_BLOCK_TYPES`) names the types treated as blockers; everything else is non-blocking. The default set is `data.DefaultBlockingTypes` = `blocks` and `conditional-blocks`. The detail pane has friendly wording for `related`, `duplicates`, `supersedes`, `parent-child`, `discovered-from`, `waits-for` and `replies-to`, and falls back to printing the raw type for anything else.

### 4. Live updates (app/refresh.go, data/watcher.go, source.go)

One refresh loop per session (`refreshLoop` in `internal/app/refresh.go`) owns every reload: a single armed timer and at most one fetch in flight. Each fetch is a one-shot Cmd chosen by source:

**JSONL mode** (`data.CheckFile`): stats the file every 1.2s (`data.WatchInterval`), emits `FileChangedMsg` on change, `FileUnchangedMsg` when unchanged.

**CLI mode** (`data.FetchIssuesNow`): runs `bd list --json --limit 0 --all` every 5s (`data.CLIPollInterval`), always emits `FileChangedMsg` (the app's `diffIssues()` detects no-ops). Errors emit `FileWatchErrorMsg` and show a toast.

Results arrive wrapped in `refreshResultMsg`, tagged with the source generation they were fetched against, so a result from a source mg has since left (JSONL fallback → CLI recovery) is dropped. Mutation handlers (status change, create, claim, prune, agent finished) call `refreshAfterMutation()`, which comes down to `requestRefresh()`: it fetches immediately, or, while a fetch is in flight, marks the loop dirty so exactly one follow-up fetch runs when it lands. A burst of mutations therefore coalesces instead of each starting a poll of its own. Timers carry a generation too, so only the newest one can start a fetch.

On `FileChangedMsg`, the app diffs the fresh load against the issues on screen with `data.DiffIssues`, which compares every field mg shows (status, title, text fields, priority, assignee, labels and dependencies as sets, comment count, dates, metadata) rather than `updated_at`, since bd does not bump that for label or comment changes. Each changed issue gets a badge that expires 30s after its own change. If the selected issue changed, its cached rich detail is refetched, and its comments too when the comment count moved. The app then rebuilds parade groups and syncs the selected issue, preserving cursor position and scroll state.

**The bd events journal** (`app/journal.go`, `data/journal.go`, `data/journal_state.go`). When the workspace has `events-journal` on (bd 1.2.1+; mg never enables it), the journal replaces the fixed poll as the reload trigger, never as state: a record's issue snapshot has labels but no dependencies, and blocked state is computed from dependencies, so `bd list` stays the source of truth.

- `data.JournalFollower` is a pure state machine (like `SourceHealth`): Detecting (`bd config get events-journal`) → Baselining (`FindJournalHead`, a gallop-and-bisect over one-record `bd events tail` reads, since bd reports the head only in a truncation error) → Following, with Off and Backoff. It does not gate on bd's version string; bd 1.1.0's unknown-command error turns it off.
- While Following, the app probes (`ProbeJournal`) every 2s within a minute of the last record, and every 5s once the journal has been quiet (`JournalFollower.ProbeInterval`): a probe costs about half a `bd list`, mostly process start-up, so constant fast probing would cost more than the poll it replaces. Each probe re-reads the anchor's own record, so a reset journal (a fresh clone restarts at seq 1) returns `ErrJournalReset` instead of reading as caught up forever; a pruned-past anchor returns `JournalTruncatedError`. Both re-run the head search.
- A probe with records for issues on screen, or for unknown non-wisp IDs, asks for a reload no sooner than `CLIPollInterval` after the last one landed (`refreshSpaced`), even when it arrives mid-fetch. IDs a reload then doesn't return join an ignore set, as do wisps (templates, gates, and wisp deletes, whose issue is null). A full page (a backlog) re-runs the head search instead of paging. mg's own writes reload immediately; `refreshAfterMutation` remembers the issue so its record, already covered, doesn't cause a second reload.
- The refresh timer becomes a 30s backstop while live, and stays at 5s while bd list is failing or the follower is `Partial`: a reload showed a change no probed record explains (a library write, a `bd dolt pull`), as judged by a probe that started after that reload. The follower doesn't run under an orchestrator at all: its writes can bypass the journal, so mg keeps the 5s poll there. The footer shows `(cli ∿ live)` / `(cli ∿ live, partial)`, and its age counts the last clean probe as fresh.
- **The `bd serve` stream** (`app/bdserve.go`, `data/bdserve.go`). With `MG_BD_SERVE` set, once the follower is live the app opens `GET /v0/beads/events:watch?since=<anchor>` (bd 1.3.0+, preview, Dolt server mode only), and while it is connected the CLI probes stop. Its records go through `absorbJournal`, the same path a probe's take, so relevance, own-write suppression, spacing and partial detection are unchanged; records at or below the anchor are dropped, since the two paths can overlap. `WatchServeJournal` first checks the anchor against the paged `GET /v0/beads/events` (a reset or pruned journal re-runs the head search, as a probe would), sends `Bd-Project-Id` from `bd context` so a server for another workspace answers 400, and drops a connection that stays silent past three of serve's 20s heartbeats. Each watch is one connection. The app reconnects from the current anchor with 1s→30s backoff, and CLI probes run whenever the stream is down. A 503 honours `Retry-After`; a 409 (journal off, which serve reads only at startup) retries after 5 minutes; 400/401/403/404 turn the stream off for the session with a toast.

### 5. Filtering (data/filter.go)

`FilterIssues(issues, query)` tokenizes the query and ANDs all predicates:

- `type:bug` — match issue type
- `label:foo` — match one of the issue's labels (case-insensitive, exact)
- `priority:high` / `p0` — match priority level
- Free text — fuzzy (subsequence) match, ranked by score, against `issueSearchSource.String`: ID + Title + Description + Assignee + Owner + Notes + Labels joined into one haystack per issue

Structured tokens are ANDed. Free-text words are **not** — they are rejoined into a single fuzzy pattern before matching, so `deploy auth` and `auth deploy` are different queries. `FilterIssuesWithHighlights` is the variant the parade uses; it also returns the matched character offsets, projected back onto the title, for highlight rendering.

### 6. Focus mode (data/focus.go)

`FocusFilter(issues, blockingTypes, me)` returns the subset relevant to you: your in-progress work plus the top five ready and top three blocked issues. Activated with `f`. "Your" work is in progress and assigned to you, or claimed by nobody (an agent may mark an issue in progress without claiming it). "You" is `data.CurrentActor`, resolved the way bd 1.3.0 resolves the actor it writes into claims: `BEADS_ACTOR`, `BD_ACTOR`, the workspace's `.beads/config.yaml` `actor`, git `user.name`, then `$USER`. Names match by bd's rule (`SameActor`): runs of `.`, `_` and `-` are one separator, an exact `--` is `/`, and case is ignored.

## Gas Town Integration

The `internal/gastown` package handles all orchestrator interaction. Core files (status, sling, convoy, mail, molecule, problems, recovery, detect) import nothing from `internal/data` — only stdlib, plus the generated `gcclient` in `gc_driver.go`. Analytics files (velocity, predict, scorecard, recommend) import `internal/data` for issue types.

### Driver seam (driver.go, gt_driver.go, gc.go, gc_driver.go)

The orchestrator is abstracted behind a `Driver` interface so the rest of the app never calls a specific backend directly. `app.Model` holds one `gastown.Driver`, chosen at startup by `SelectDriver()`:

- **`GTDriver`** (default) — wraps the existing `gt` CLI helpers 1:1; behavior is unchanged from before the seam existed.
- **`GCDriver`** — speaks the [Gas City](gascity.md) Supervisor HTTP API via the generated `gcclient` package. Operations with no Gas City mapping (and gt-only features like vitals, costs, patrol, recovery, handoff, the activity feed) return `ErrUnsupported`, which callers treat as "feature absent", not an error.

`SelectDriver()` chooses **by evidence about the machine**, not by `MG_GC_API` alone. In precedence order:

1. `MG_GC_API` set — the operator named Gas City explicitly.
2. Any Gas Town evidence (`GT_*` env vars, or `gt` on PATH) — Gas Town.
3. No Gas Town evidence at all, but Gas City evidence (`gc` on PATH, or a `city.toml` in an ancestor directory) — Gas City.
4. Nothing conclusive — Gas Town, the historical default.

Rule 3 is deliberately narrow: it fires only when there is no Gas Town evidence whatsoever, so anyone with `gt` installed or inside a Gas Town session keeps the backend they had. It exists because mg previously handed back a Gas Town driver that shelled out to a `gt` which was not installed. If constructing the Gas City driver fails, selection falls back to `GTDriver` rather than leaving the app driverless. `MG_GC_API=auto` (or any non-URL value) discovers the supervisor's dynamically-assigned port from `~/.gc/supervisor.log`; `MG_GC_CITY` optionally pins the city.

`app.Model.orchestratorAvailable()` is the gate the UI actually consults: `gtEnv.Available || driver.Backend() == "gascity"`.

Pure analytics, recovery helpers, local event-log reads, and the tmux handoff stay as free functions — they're driver-agnostic and not on the interface.

### Environment Detection (detect.go)

`Detect()` reads environment variables and checks PATH at startup:

```go
type Env struct {
    Available bool   // gt binary on PATH
    Active    bool   // running inside a Gas Town-managed session
    Role      string // GT_ROLE: mayor, polecat, crew, witness, refinery, deacon, dog
    Rig       string // GT_RIG: rig name
    Scope     string // GT_SCOPE: town or rig
    Worker    string // GT_POLECAT or GT_CREW: worker name

    GCAvailable bool   // gc binary on PATH (Gas City)
    GCCityPath  string // nearest ancestor directory containing city.toml, or ""
}
```

`Active` is true when either `GT_ROLE` or `GT_RIG` is set. The two `GC*` fields are the Gas City evidence `SelectDriver()` consults; mg does not otherwise drive `gc` from `Detect()`.

Features activate progressively: Beads-only (no orchestrator) → orchestrator available → inside a Gas Town session (GT_ROLE set).

### Status Polling (status.go)

`FetchStatus()` runs `gt status --json` and parses the result. A single-flight gate (`gtPollInFlight` in the app model) prevents overlapping polls. Key gotcha: the call is **slow and highly variable** — measured from seconds to tens of seconds depending on rig count, agent count, and whether backing services (dolt, the daemon) are running, which is why it sits in the 30s `timeoutLong` tier. Always render a nil `TownStatus` gracefully. The JSON nests agents under `rigs[].agents`; `normalizeStatus()` flattens them into a single `Agents` slice for the UI. Top-level agents are HQ-level (mayor, deacon); rig agents include polecats, crew, witness, refinery.

When a fetch fails, `app.Model` records the error in `townStatusErr` and hands it to the panel via `GasTown.SetStatusError`. `gasTownLoading()` is `showGasTown && townStatus == nil && townStatusErr == nil && orchestratorAvailable()` — the error term is what stops the panel from animating a loading spinner forever against a backend that is never going to answer.

`AgentRuntime` includes `Running`, `State`, `AgentInfo` (runtime/model), `AgentAlias` (short name), and `FirstSubject` (first unread mail subject). If `State` is empty, it defaults to "idle".

### Sling & Dispatch (sling.go)

These are the `gt` CLI wrappers `GTDriver` delegates to. Callers in `app` go through `Driver` (whose `Sling` takes a single `SlingRequest` collapsing all the variants below), not these directly.

- `Sling(issueID)` — dispatch to a polecat via `gt sling`
- `SlingWithAgent(issueID, agentName)` — sling with an `--agent` runtime override
- `SlingWithFormula(issueID, formula)` — sling with a specific formula
- `SlingMultiple(issueIDs)` / `SlingMultipleWithAgent` / `SlingMultipleWithFormula` — batch variants
- `Unsling(issueID)` — remove assignment
- `Nudge(target, message)` — send a nudge to an agent
- `HandoffInTmux(target, projectDir)` — hand a live session to the user in a tmux pane (local, so not on the `Driver` interface)
- `Decommission(address)` — decommission a polecat
- `CascadeClose(issueID)` — `gt close --cascade`

### Convoy Management (convoy.go)

- `ConvoyList()` — fetch all convoys
- `ConvoyStatus(convoyID)` — fetch one convoy's detail
- `ConvoyCreate(name, issueIDs)` — create from an issue selection
- `ConvoyCreateFromEpic(name, epicID)` — create from an epic's tree
- `ConvoyAdd(convoyID, issueIDs)` — add issues to an existing convoy
- `ConvoyLand(convoyID)` — land (close + cleanup)
- `ConvoyClose(convoyID)` — close without landing
- `ConvoyWatch(convoyID)` / `ConvoyUnwatch(convoyID)` — subscribe/unsubscribe

### Mail (mail.go)

- `MailInbox(unreadOnly)` — get messages
- `MailRead(messageID)` — fetch one message
- `MailReply(messageID, body)` — reply to a message
- `MailSend(address, subject, body)` — compose a new message
- `MailArchive(messageID)` — archive a message
- `MailMarkRead(messageID)` / `MailMarkAllRead()` — mark read

### DAG Rendering (dagrender.go)

`LayoutDAG(dag)` converts a `DAGInfo` (tiers of molecule steps) into `[]DAGRow` for visual rendering:

- `RowSingle` — one node per tier (linear chain)
- `RowParallel` — multiple nodes per tier (branching)
- `RowConnector` — flow connector line (`│`) between tiers

`CriticalPathSet()`, `CriticalPathTitles()`, and `CriticalPathString()` identify and render the critical path through the molecule using human-readable step titles.

### Analytics (costs.go, vitals.go, activity.go, velocity.go, scorecard.go, predict.go, recommend.go)

Each file handles one data domain:
- **costs.go** — Parse `gt costs` output for per-agent token/cost breakdown
- **vitals.go** — Parse `gt vitals` text output for Dolt server health and backup freshness
- **activity.go** — Parse event streams for the activity feed
- **velocity.go** — Compute issue flow rates and agent utilization
- **scorecard.go** — Aggregate quality scores per agent
- **predict.go** — Convoy ETA estimation from historical throughput
- **recommend.go** — Formula recommendation based on issue characteristics

## Key Domain Types

```
Issue
  ID, Title, Description, Status, Priority, IssueType
  Owner, Assignee, CreatedAt, CreatedBy, UpdatedAt, StartedAt, ClosedAt
  Dependencies []Dependency
  Notes, Design, AcceptanceCriteria, CloseReason
  Labels []string, DueAt, DeferUntil, Metadata map[string]any
  CommentCount  (from bd list --json; the detail panel counts its own
                 fetched comments instead)

  Note: comments are NOT a field on Issue. They are fetched separately
  (Driver.Comments -> gastown.Comment) and held on views.Detail.

Status:        open | in_progress | closed
IssueType:     task | bug | feature | chore | epic | spike | story | milestone
Priority:      0 (critical) .. 4 (backlog)
ParadeStatus:  Rolling | LinedUp | Stalled | PastTheStand

Dependency
  IssueID      (source -- the issue that has this dep)
  DependsOnID  (target -- the issue being depended on)
  Type         (free-form; blockers are whichever types --block-types names,
                default "blocks" and "conditional-blocks")
  CreatedAt, CreatedBy

DepEval        (computed from EvaluateDependencies)
  Edges []DepEdge
  BlockingIDs, ResolvedIDs, MissingIDs, NonBlocking
  IsBlocked, NextBlockerID

AgentRuntime   (from gastown/status.go)
  Name, Address, Role, Rig, Running, State
  HasWork, WorkTitle, HookBead, Mail (unread count)
  AgentInfo, AgentAlias, FirstSubject

TownStatus     (from gastown/status.go)
  Agents []AgentRuntime  (flattened from all rigs)
  Rigs   []RigStatus

ConvoyDetail   (from gastown/convoy.go)
  ID, Title, Status, Completed, Total, ProgressPct
  ReadyCount, ActiveCount, Assignees
  Tracked []TrackedIssue (expanded issue details)

MailMessage    (from gastown/mail.go)
  ID, From, Subject, Body, Time, Read, Priority, Type

OrphanedIssue  (from gastown/recovery.go)
  IssueID, Title, AgentName, AgentRole

Problem        (from gastown/problems.go)
  Type, Agent, Detail, Severity, Category, Fix
  RigName, Orphans (for dead_rig problems)
  Types: stalled, stuck, backoff, zombie, dead_rig, doctor, patrol_zombie, patrol_stall

PatrolScanResult (from gastown/patrol.go)
  Rig, Timestamp, Zombies, Stalls, Completions (each: Checked, Found)
  Details []PatrolDetail (Agent, Rig, Role, HookBead, Detail)
```

## Agent Integration

Pressing `a` on a selected issue launches an agent with a context-rich prompt (title, metadata, description, notes, acceptance criteria, and the evaluated dependency list, plus `bd update` / `bd close` lifecycle hints). Behavior depends on environment:

- **With an orchestrator**: dispatches through `Driver.Sling`. On Gas Town that is `gt sling`; on Gas City mg first prompts for a target agent, because that API is addressed by target rather than auto-picking a polecat.
- **In tmux (no orchestrator)**: opens a new tmux **pane** (`split-window -h -l 60% -d`) tagged with the pane option `@mg_agent=mg-<issueID>` for discovery, focus, capture and kill. Pressing `a` again on an issue that already has a pane switches to it.
- **Outside tmux**: suspends the TUI via `tea.ExecProcess`, resumes on exit.

`A` stops the agent: with an orchestrator it calls `Driver.Unsling` (a backend that cannot returns `ErrUnsupported`, which is a truthful message); only with no orchestrator at all does it kill the tmux pane directly.

`agent.DetectRuntime()` picks the runtime at startup: `MG_AGENT_RUNTIME` / `--agent` wins if the named binary is on PATH (or a wrapper is configured), otherwise the order is `claude` → `cursor-agent` → `codex`, and a wrapper with nothing on PATH means `claude`. Each gets its own launch flags, built in one place by `agentArgv()` (`claude --teammate-mode tmux`, `cursor-agent -f -p`, `codex --sandbox workspace-write -a on-request -C <dir>`, plus `--no-alt-screen` in tmux). `MG_AGENT_CMD` / `--agent-cmd` replaces the binary those flags are given, so a session can be routed through a wrapper. It is a single executable, resolved once at startup to an absolute path (`agent.ResolveAgentCommand`, called from `cmd/mg`), because the tmux dispatch path hands the command to the tmux *server*, which resolves it against the server's own PATH; mg refuses to start if it is not executable. `agentCommand()` and `codexCommand()` fail closed — an error, never a fallback to the bare binary — and Codex resume and the `M` app-server session go through `codexCommand()`, which uses the wrapper only when it stands in for codex and refuses otherwise. When Codex is the runtime, mg propagates `--agent codex` into `gt sling`. The app polls for agent state: tmux panes (when in tmux) or orchestrator status (when available). Status badges appear in the header, parade list, and detail view, and the detail pane tails the agent's pane via `agent.CapturePane(id, 15)`.

`M` (show the transcript) then `enter` (start) is a separate dispatch path entirely: it runs a Codex session **inside** mg over `codex app-server` (`internal/codexapp` + `agent.LaunchCodexApp`; codex 0.115+, since `mcp-server` was removed in 0.154), streaming events into `views.CodexTranscript` and routing command and file-change approvals to a modal. The approvals reviewer is pinned to the user and verified, so a config.toml reviewer cannot approve on its own. It uses approval policy `on-request` because a human is watching; the tmux and orchestrator paths use `never`.

Additional agent operations from the Gas Town panel:
- `n` — nudge agent with a message
- `h` — handoff work from an agent to another
- `K` — decommission a polecat

## UI Architecture

### Theme System (ui/)

All visual constants live in `internal/ui/`:

- **theme.go** — Color palette (Mardi Gras purple, gold, green), plus `RoleColor()` for all 7 Gas Town agent roles (mayor/coordinator, deacon/health-check, polecat, crew, witness, refinery, dog) and `AgentStateColor()` for working/idle/spawning/backoff-degraded/stuck/awaiting-gate/fix_needed/propelled/patrolling/paused-muted states. The palette is **switchable**: `ui.SetTheme(ThemeDark|ThemeLight)` re-bakes it at startup from `--theme` / `MG_THEME` (`auto` sniffs the terminal background). Because of that, no package outside `internal/ui` may capture palette vars, styles, or pre-rendered strings in package-level variables — they would freeze the dark values before the theme is applied
- **styles.go** — Pre-built lipgloss styles for every context: parade items, detail sections, Gas Town panel, DAG connectors, toast notifications, command palette
- **symbols.go** — Unicode symbols: status indicators (●, ♪, ⊘, ✓), dependency arrows, DAG flow connectors (│, ┌, ├, └), progress bars
Convention: views and components import `ui` for all visual constants. No raw colors or symbols in view code.

### Receiver Conventions

- **Value receivers** on BubbleTea models (`Update`, `View`) — required by the Elm architecture
- **Pointer receivers** on mutating helpers (`layout`, `rebuildParade`, `syncSelection`) — internal state updates

## External Dependencies

The TUI core is the [Charmbracelet](https://charm.sh/) toolkit, on the v2 `charm.land/*` module paths:

| Package | Purpose |
|---|---|
| `charm.land/bubbletea/v2` | Elm-architecture TUI framework |
| `charm.land/bubbles/v2` | Reusable components (viewport, textinput, spinner) |
| `charm.land/lipgloss/v2` | Terminal styling and layout |
| `charmbracelet/x/ansi` | ANSI string width, stripping and truncation |
| `charmbracelet/glamour` + `yuin/goldmark` | Markdown rendering in the detail pane |
| `charmbracelet/ultraviolet` | Terminal primitives used by bubbletea v2 |
| `muesli/termenv`, `lucasb-eyer/go-colorful` | Color profile detection and gradient/sparkline math |

Plus:
| Package | Purpose |
|---|---|
| `atotto/clipboard` | Cross-platform clipboard access (branch name copy) |
| `sahilm/fuzzy` | Fuzzy matching for the filter bar and the command palette |
| `oapi-codegen/runtime` | Runtime support for the generated Gas City `gcclient` |
| `gopkg.in/yaml.v3` | Beads config / metadata schema parsing |

## Data Source Abstraction

`data/source.go` holds the small config value that tells the app where issues come from. It is worth being precise about what this is and is not: `SourceMode` is an **enum on a plain config struct**, not a pluggable interface. There is no `Source` interface and no registry — the modes are switched on explicitly in `usingCLI()`/`startFetch()` (`internal/app/refresh.go`) and `resolveSource()`. What the shape buys is that every mode emits the same messages, so the app layer stays mode-agnostic; adding a mode still means touching each of those switches.

```go
type SourceMode int

const (
    SourceJSONL SourceMode = iota  // Read from .beads/issues.jsonl
    SourceCLI                       // Shell out to bd list --json
)

type Source struct {
    Mode       SourceMode
    Path       string  // JSONL file path (SourceJSONL) or empty (SourceCLI)
    ProjectDir string  // Project root directory
    Explicit   bool    // True if --path was used
}
```

`Source.Label()` returns a display string for the footer: `"bd list"` in CLI mode, otherwise the base name of the JSONL path.

### Source health and JSONL fallback (source_health.go)

`SourceHealth` is a small immutable state machine — value receivers returning a new value, so it composes with BubbleTea's model pattern — that tracks consecutive `bd list` failures: `Healthy → Degraded → Fallback → Recovering → Healthy`. While `InFallback()` is true, the refresh loop watches the JSONL file even in CLI mode, so a dead Dolt server degrades to stale-but-readable data instead of an empty parade. A separate 15s `CLIHealthCheck` tick probes whether the CLI has come back, and the footer renders the degraded state.

### Adding a new source mode

To add a new mode (e.g., `SourceDolt` for direct Dolt MySQL connection):

1. Add constant to `SourceMode` in `data/source.go`
2. Add fetch function returning `([]Issue, error)` in `data/source.go`
3. Add a one-shot fetch function returning `tea.Cmd` in `data/watcher.go` or `data/source.go`
4. Extend `usingCLI()` / `refreshInterval()` / `startFetch()` in `internal/app/refresh.go`
5. Add case to `resolveSource()` in `cmd/mg/main.go`
6. Update `Source.Label()` for footer display

All modes emit the same `FileChangedMsg` / `FileWatchErrorMsg`, so the app layer is mode-agnostic.

## Architectural Frontier

### Phase 2: Direct Dolt Connection (`SourceDolt`)

Direct MySQL connection to the Dolt SQL server for sub-second polling, incremental diffs, richer queries (e.g., closed-since, changed-fields), and eliminating the `bd` CLI as a runtime dependency. The extension point already exists via `SourceMode` — add `SourceDolt`, a fetch function using `database/sql`, and a poll Cmd.

### More Agent Runtimes

`agent/launch.go` already detects and launches three runtimes (Claude Code, Cursor, Codex), and `--agent codex` propagates into `gt sling`. What remains is the rest of Gas Town's runtime list (Gemini CLI, Copilot CLI, OpenCode): reading the runtime back out of `AgentRuntime` metadata, offering per-sling runtime selection in the formula picker, and per-runtime prompt formatting.

### Orchestrator Status Latency

`gt status --json` is slow and its latency is highly variable — seconds to tens of seconds depending on rig and agent count and whether dolt/the daemon are up. Current mitigation: background polling behind a single-flight gate, nil-safe rendering, an on-demand fetch when the panel opens, and an explicit error state so a dead backend stops the spinner instead of hanging on it. Future options: an incremental status API, or local caching with a TTL. (On Gas City, the bead event stream behind `FeatureSSE` now triggers issue reloads; see `internal/app/beadstream.go` and `docs/gascity.md`. It does not carry agent status.)
