# Keybindings

Press `?` from anywhere to open the full help overlay. Inside it, `h` / `l` (or `←` / `→`) page through the sections and `esc`, `q`, or `?` closes it.

Keys marked **(orch)** need a live orchestrator — Gas Town (`gt`) or Gas City. Without one they show a short note saying so, and help leaves them out. A few are narrower still and say so.

## Global

| Key          | Action                     |
| ------------ | -------------------------- |
| `q`          | Quit application           |
| `ctrl+c`     | Quit from anywhere, including forms, dialogs and input bars |
| `tab`        | Switch active pane         |
| `esc`        | Clear an applied filter, else exit focus mode, else return to the parade pane |
| `?`          | Toggle help overlay        |
| `: / Ctrl+K` | Open command palette      |
| `/`          | Enter filter mode          |
| `f`          | Toggle focus mode (my work + top priority) |
| `c`          | Toggle closed issues       |
| `ctrl+g`     | Toggle the Gas Town / Gas City panel **(orch)** |
| `p`          | Toggle problems view **(orch)** |
| `D`          | Toggle doctor diagnostics overlay |
| `E`          | Toggle recent changes (bd events journal) |
| `M`          | Show/hide the Codex transcript; it never starts a session by itself |

`ctrl+g`, `p`, `D`, `E` and `M` are mutually exclusive — opening one closes the others.

## Parade

| Key          | Action                                    |
| ------------ | ----------------------------------------- |
| `j` / `k`    | Navigate down/up                         |
| `g` / `G`    | Jump to top / bottom                     |
| `enter`      | Focus detail pane                         |
| `c`          | Toggle closed issues                      |
| `z`          | Collapse/expand the selected parent's children |
| `Z`          | Collapse/expand every parent              |
| `/`          | Enter filter mode                         |
| `f`          | Toggle focus mode (my work + top priority)|
| `a`          | Launch agent (tmux: new pane; orchestrator: sling) |
| `A`          | Stop the active agent on the issue         |

`z` folds away the issues nested under the selected parent in its section, and the parent shows how many with `▸+3`. A child that sits in another section (its parent Lined Up, the child Rolling) is listed on its own there and stays visible, so folding never hides work in progress. Folds survive reloads, pause while a filter or focus mode is on, and open up again when mg selects an issue inside one, such as a claim or a new issue.

`a` picks its dispatch path from the environment: with an orchestrator it slings, on the Gas City backend it first prompts for a target agent, in tmux without an orchestrator it opens an agent pane, and outside tmux it suspends the TUI. Pressing `a` on an issue that already has a tmux agent switches to that pane instead of launching a second one. `A` asks the orchestrator to unsling when one is present and only falls back to killing the tmux pane when there is none.

## Quick Actions

| Key           | Action                                   |
| ------------- | ---------------------------------------- |
| `1` / `2` / `3` | Claim (assign to you + in_progress) / set open / close + claim next |
| `!` / `@` / `#` / `$` | Set priority: P1 / P2 / P3 / P4 |
| `b`           | Copy branch name to clipboard            |
| `B`           | Create + checkout git branch             |
| `N`           | Create new issue                         |
| `e`           | Edit selected issue (title, type, priority, status, description; `enter` or `ctrl+s` saves, `enter` in the description adds a line) |
| `r`           | Add comment to selected issue            |
| `y`           | Assign selected issue                    |
| `t`           | Add label to selected issue              |
| `l`           | Add dependency link                      |
| `s`           | Pick a formula and sling the issue **(orch)** |
| `n`           | Nudge the agent working the issue **(orch)** |
| `C`           | Create a convoy from the selection **(orch)** |

The `y`, `t` and `l` prompts complete from the backlog: known assignees, labels the issue doesn't have yet, and other issue IDs. `tab` accepts the suggestion, `↓` / `ctrl+n` cycles through matches, and `l` shows the title of the issue it would link to.

`3` on a single issue closes it and atomically claims the next ready bead. `n` only fires when an agent is actually active on the selected issue. `C` on an epic builds the convoy from that epic's tree; on any other issue (or a multi-selection) it builds from the selected IDs.

## Multi-select

| Key           | Action                              |
| ------------- | ----------------------------------- |
| `space` / `x` | Toggle select on cursor issue      |
| `Shift+J/K`   | Select and move down/up            |
| `X`           | Clear all selections                |
| `1/2/3`       | Bulk set status on selected (no claiming) |
| `!/@/#/$`     | Bulk set priority on selected       |
| `a`           | Sling all selected issues           |
| `s`           | Pick formula and sling all selected |
| `C`           | Create a convoy from all selected   |

The status, priority and sling keys try each selected issue on its own, so one that fails does not stop the ones after it. A selection of one issue counts as a selection. An issue mg already shows with the status or priority asked for counts as done. When some fail, one message gives how many of the selection were not done and names them by ID, then the reason (the first one if they differ). An issue that changed elsewhere is said to have changed elsewhere, and only that one. If bd refused any over a schema change, the message points to `D`, which shows the refusal. The issues that were not done, and only those, are selected again, so pressing the same key retries just them. A selection lasts through reloads; an issue that leaves the list leaves the selection too. If you have selected something else by the time the answer arrives, that selection is left alone, and an issue no longer in the list is not selected again. Sent to agents, the issues that went out show as soon as the answer arrives.

## Detail Pane

| Key          | Action                     |
| ------------ | -------------------------- |
| `j` / `k`    | Scroll down/up            |
| `esc`        | Back to parade pane        |
| `/`          | Enter filter mode          |
| `a`          | Launch agent               |
| `A`          | Stop the active agent      |
| `m`          | Mark active molecule step done |

Any other navigation key (`pgup`, `pgdn`, `home`, `end`, …) is passed straight to the viewport.

## Gas Town Panel (`ctrl+g`)

The panel takes over the detail pane; give it focus with `tab` (or `enter` from the parade) and these keys route to it instead of the global handlers.

| Key          | Action                          |
| ------------ | ------------------------------- |
| `j` / `k`    | Navigate agents/convoys/mail   |
| `g` / `G`    | Jump to first/last             |
| `tab`        | Switch section (agents/convoys/mail) |
| `n`          | Nudge selected agent (agents)   |
| `h`          | Handoff work from agent (agents) |
| `K`          | Decommission polecat (agents; polecat role only) |
| `enter`      | Expand/collapse convoy or message |
| `l`          | Land convoy (convoys)           |
| `x`          | Close convoy (convoys)          |
| `w`          | Watch convoy (convoys) / compose message (agents, mail) |
| `W`          | Unwatch convoy (convoys)        |
| `r`          | Reply to selected message (mail) |
| `d`          | Archive selected message (mail) |
| `R`          | Mark all mail read (mail)       |

`tab` skips sections with nothing in them, so a town with no convoys cycles agents → mail → agents. Expanding an unread message also marks it read. Note that `l`, `x`, `r`, `d` and `w` mean something different here than they do in the parade — the panel claims them while it has focus.

## Problems View (`p`)

| Key          | Action                          |
| ------------ | ------------------------------- |
| `j` / `k`    | Navigate problems              |
| `g` / `G`    | Jump to first/last             |
| `enter`      | Go to the issue the problem's agent has hooked |
| `n`          | Nudge agent on selected problem |
| `h`          | Handoff from agent              |
| `K`          | Decommission polecat (polecat role only) |
| `R`          | Recover dead rig — opens a confirmation dialog, then releases + re-slings orphans |

`R` only applies to a `dead_rig` problem; on any other row it does nothing. Recovery shells out to `gt` directly, so it is offered on the Gas Town backend only.

## Doctor Overlay (`D`)

| Key          | Action                          |
| ------------ | ------------------------------- |
| `j` / `k`    | Scroll diagnostics             |
| `g` / `G`    | Jump to first/last             |
| `R`          | Re-run `bd doctor`              |

## Recent Changes (`E`)

The newest changes the bd events journal recorded, newest first: what happened, to which issue, and who did it. It needs the journal on (`bd config set events-journal true`; see the README's Live updates section); otherwise it says why it's empty.

| Key          | Action                          |
| ------------ | ------------------------------- |
| `j` / `k`    | Scroll                          |
| `g` / `G`    | Jump to newest/oldest           |

## Codex Transcript (`M`)

`M` only shows the transcript for the selected issue. With no session it says so and offers to start one; starting is a separate keypress because it sets `codex app-server` working on the issue in the project directory.

| Key          | Action                          |
| ------------ | ------------------------------- |
| `M`          | Close the transcript            |
| `enter`      | Start a session (no session yet, or the last one stopped or errored) |
| `K`          | Stop the session (shuts down its `codex app-server`) |
| `r`          | Reply to the live Codex session |
| `esc`        | Dismiss the reply input         |

Approval requests from Codex surface as a modal dialog: `j`/`k` to choose, `enter` to confirm, `esc` to cancel.

## Command Palette (`:` / `Ctrl+K`)

| Key                | Action                     |
| ------------------ | -------------------------- |
| type               | Fuzzy-filter the actions   |
| `up` / `ctrl+p`    | Previous match             |
| `down` / `ctrl+n`  | Next match                 |
| `enter`            | Run selected action        |
| `esc`              | Close the palette          |

The palette also carries actions with no key of their own — add note, claim next ready, prune preview/prune closed, create & assign to crew, cascade close, cycle layout, resume last Codex session, recover dead rigs. See [filtering.md](filtering.md#command-palette).

## Filter Mode (`/`)

| Key          | Action                          |
| ------------ | ------------------------------- |
| `enter`      | Keep the query applied and return to list navigation |
| `esc`        | Clear the query and exit        |

Every other printable key is a literal, so `q` and `?` type rather than quit or open help. `ctrl+c` still quits.
