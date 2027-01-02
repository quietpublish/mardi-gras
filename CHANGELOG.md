# Changelog

All notable changes to Mardi Gras are documented here. For full release details including binaries and install instructions, see the [Releases](https://github.com/quietpublish/mardi-gras/releases) page.

## v0.37.2 (2027-01-02)

A patch release for acting on several issues at once. If some of them failed, mg didn't say which, and you had to find them again yourself. Now it names them and keeps them selected.

### Fixed
- **Bulk actions name what failed** ([#203](https://github.com/quietpublish/mardi-gras/pull/203)). With several issues selected, a status, priority or sling key that partly failed showed one error as if it covered them all. mg now says, for example, "2 of 5 not done: mg-102, mg-104", followed by the reason. Those issues stay selected, so pressing the same key again retries just them.
- **A bulk sling tries every issue** ([#203](https://github.com/quietpublish/mardi-gras/pull/203)). It stopped at the first failure without saying what had already gone out. If a sling timed out, check whether its agent started before you retry: retrying can send the issue twice.
- **Your selection survives a reload** ([#203](https://github.com/quietpublish/mardi-gras/pull/203)). A background refresh could clear the issues you had picked while you were still picking them. Issues that leave the list are dropped from the selection.
- **The palette opens Gas Town where you can see it** ([#204](https://github.com/quietpublish/mardi-gras/pull/204)). With Doctor, Recent changes or the Codex transcript open, "Toggle Gas Town" and "Cycle layout" opened the panel behind the one on screen, so nothing seemed to happen.

## v0.37.1 (2026-12-30)

A patch release: mg could lose track of its own answers. If a dialog was open when bd refused a write, the refusal vanished. A Codex approval could open over what you were typing and take your next `enter`. And the rig recovery dialog, once open, never closed. mg also says so now when it doesn't understand a setting.

### Fixed
- **No dialog opens over your typing** ([#200](https://github.com/quietpublish/mardi-gras/pull/200)). A Codex approval or a duplicate warning could open while you were typing a filter, comment or reply, so your next `enter` or `esc` answered it. An `enter` could approve a command you had never seen. Both now wait until the input closes.
- **Results show while a dialog is open** ([#200](https://github.com/quietpublish/mardi-gras/pull/200)). With the palette, a form, a dialog or a text input open, the result of a write or an orchestrator action was dropped, so a refused write said nothing and a saved one didn't reload the list right away. mg now applies the result at once and shows its message on the bottom line, over the dialog.
- **Older readings no longer replace newer ones** ([#200](https://github.com/quietpublish/mardi-gras/pull/200)). A slow read could put back what a newer one had already replaced, such as mail you had just archived. This covers mail, convoys, costs, comments, issue details, town status, agents and Doctor.
- **Sling always names its issue** ([#200](https://github.com/quietpublish/mardi-gras/pull/200)). Pressing `s` on a second issue before the formula list arrived could send out a sling with no issue. The picker now opens once, for the last issue you chose.
- **Rig recovery works** ([#201](https://github.com/quietpublish/mardi-gras/pull/201)). Since v0.10.0, no key closed the recovery dialog: `esc` didn't cancel, `enter` didn't recover, and you had to quit mg. Both keys now do what they say, so confirming really does release the orphaned issues and, unless you pick "Release only", re-sling them.
- **A warning for settings mg doesn't accept** ([#198](https://github.com/quietpublish/mardi-gras/pull/198), [#199](https://github.com/quietpublish/mardi-gras/pull/199)). A value like `MG_CMD_TIMEOUT=60s` or `MG_JEV=0` was ignored without a word. mg now prints one line to stderr naming the setting and what it wants, then starts as before.

## v0.37.0 (2026-12-22)

Ready for Beads 1.4, and a release that does what it shows. bd 1.4 refuses some schema changes until you choose how to make them, and mg now shows bd's own choices, with their risks, instead of rewording them. Codex sessions survive a restart. And an architecture audit found 17 places where mg did something other than what it showed: a key landing in a dialog you couldn't see, a panel taller than the screen, a write saying "exit status 1". All are fixed here. Thanks to [@KoscheiiB](https://github.com/KoscheiiB) for the Homebrew fix.

### Added
- **bd's own options when it refuses a schema change** ([#183](https://github.com/quietpublish/mardi-gras/pull/183), [#192](https://github.com/quietpublish/mardi-gras/pull/192)). When bd 1.4 stops at a migration that needs your decision, mg shows the choices bd lists: when each applies, the commands it takes, and its risk. mg runs none of them. At startup they appear on the load screen. When a write or a reload is refused, a toast says "a schema change needs your decision — press D", and `D` shows them above the diagnostics. mg's own advice remains for refusals bd still sends as plain text, and for older bd.
- **Resume a Codex session after mg restarts** ([#181](https://github.com/quietpublish/mardi-gras/pull/181), closes [#49](https://github.com/quietpublish/mardi-gras/issues/49)). Opening the transcript (`M`) on an issue that had a session offers it back. `enter` resumes it, with the earlier turns replayed at the times they happened. `n` starts a new session instead, and `K` forgets the saved one. Nothing runs until you choose. Saved sessions live in one file under your config directory (or `MG_STATE_DIR`), never in the repo.
- **Section headers list their keys** ([#178](https://github.com/quietpublish/mardi-gras/pull/178)). Rolling shows `n nudge · A unsling · 3 close`, and Lined Up and Stalled show sling, formula and their status key; without an orchestrator they show what works instead. Hints drop from the right when the header is narrow.

### Fixed
- **Better advice for bd 1.4's schema refusals** ([#175](https://github.com/quietpublish/mardi-gras/pull/175), [#182](https://github.com/quietpublish/mardi-gras/pull/182)). A database *behind* bd on a gateway server got advice for one that is *ahead*. A proxied-server workspace that syncs with a Dolt remote was told to run the bare `bd migrate schema`, which bd had just refused there; it is now told to migrate from one clone only. mg reads bd's full error for this, not just the first line.
- **Writes say why they failed** ([#187](https://github.com/quietpublish/mardi-gras/pull/187), [#192](https://github.com/quietpublish/mardi-gras/pull/192)). A claim conflict, a schema refusal or a bad type reached the toast as `exit status 1`. mg now shows bd's message, whichever stream bd writes it to.
- **The edit form saves all or nothing** ([#187](https://github.com/quietpublish/mardi-gras/pull/187)). It wrote one `bd update` per field and checked the status last, so a status changed elsewhere could leave the other fields saved while the toast said the edit wasn't.
- **No writes to a file you are only viewing** ([#189](https://github.com/quietpublish/mardi-gras/pull/189)). With `--path`, or after falling back to `.beads/issues.jsonl`, writes went to whatever bd workspace mg was started in, not the file on screen. mg now says it is read-only and why.
- **Every bd status has its section** ([#190](https://github.com/quietpublish/mardi-gras/pull/190)). `hooked` issues are Rolling, `blocked` and `deferred` are Stalled, and `pinned` and custom statuses are placed like open ones. They were all Lined Up. One malformed issue in `bd list` is now skipped with a warning instead of failing the whole load.
- **Panels fit the screen** ([#195](https://github.com/quietpublish/mardi-gras/pull/195)). Gas Town, Problems, Doctor and the Codex transcript could grow taller than the terminal, pushing mg's footer, input bars and toasts off the bottom, and their cursors below the fold. Each panel now keeps its selection and its key hints visible.
- **Parade rows with wide characters line up** ([#191](https://github.com/quietpublish/mardi-gras/pull/191)). CJK titles, emoji and badges were measured by a hand-kept budget and could push the border out of line.
- **The dialog you see gets the keys** ([#186](https://github.com/quietpublish/mardi-gras/pull/186)). A Codex approval that arrived while help was open was hidden behind it, and `esc` or `enter` answered it unseen. Palette commands could also run as a focused panel's key instead of the command you picked.
- **Codex sessions** ([#185](https://github.com/quietpublish/mardi-gras/pull/185), [#188](https://github.com/quietpublish/mardi-gras/pull/188)): a transcript no longer sticks on "running" after you open a modal mid-turn or when a turn's last events race its end; stopping a session no longer freezes mg; a resumed session runs under the same sandbox and approval policy as a new one.
- **Gas City only offers what it can do** ([#194](https://github.com/quietpublish/mardi-gras/pull/194)). Unsling, cascade close, convoy land and watch, and molecules are hidden or answered with "isn't available on Gas City", instead of failing after the fact. Startup no longer polls Gas City twice at once.
- **Agent states look the same everywhere** ([#193](https://github.com/quietpublish/mardi-gras/pull/193)). A `propelled` agent showed ⚡ in Gas Town and the idle circle in Detail.
- **Jev never sees a raw Codex command** ([#184](https://github.com/quietpublish/mardi-gras/pull/184)). With Jev on, the approval advisor also sent each command's unscrubbed argv. It now sends only the program name and the scrubbed command, and the scrubber catches command-line secrets it missed (`--password`, `-u user:pass`, credentials in URLs).
- **No Homebrew deprecation warning** ([#173](https://github.com/quietpublish/mardi-gras/pull/173), by [@KoscheiiB](https://github.com/KoscheiiB), fixes [#172](https://github.com/quietpublish/mardi-gras/issues/172)). The cask's quarantine hook moves to `postflight_steps`, so `brew` stops warning on every command.

### Changed
- **Upgrading to bd 1.4** ([#196](https://github.com/quietpublish/mardi-gras/pull/196)): the README now warns that the migration is one-way, and that bd 1.4.2 makes it without asking on a store whose Dolt server it runs locally, even for mg's first `bd list`. Back up `.beads/` first if you might go back.

## v0.36.0 (2026-10-09)

Fold the parade. A parent issue can hide the children listed under it, so a long epic takes one row until you want its detail. This closes [#110](https://github.com/quietpublish/mardi-gras/issues/110), the last part of what [@dcaixinha](https://github.com/dcaixinha) asked for in [#102](https://github.com/quietpublish/mardi-gras/issues/102).

### Added
- **Collapse and expand parent issues** ([#168](https://github.com/quietpublish/mardi-gras/pull/168)). `z` folds or unfolds the children listed under the selected parent; `Z` folds every parent, or unfolds them all when every one is already folded. A folded parent shows how many rows it hides, e.g. `▸+3`. Both keys are in the command palette and the help overlay.
  - **Work in progress stays visible:** a fold hides only the children listed under the parent in its own section. A child in another section (the parent Lined Up, the child Rolling) is listed there on its own and stays put.
  - **Folds stay folded** when the list reloads, pause while a filter or focus mode is on so no match is hidden, and open when mg selects an issue inside one, such as an issue you just claimed or created.

## v0.35.0 (2026-10-09)

mg stops overwriting changes it hasn't seen, and gets ready for the next Beads release. Status changes and assigns now check that the issue still looks the way mg showed it, so mg no longer takes an issue away from an agent that just claimed it. Everything here came out of an upstream check against Beads 1.3.1 and Gas City 1.5.0.

### Added
- **Writes don't overwrite changes mg hasn't seen** ([#165](https://github.com/quietpublish/mardi-gras/pull/165)). Changing a status, assigning with `y`, and the edit form's status field now tell bd what mg last showed. If an agent or another terminal changed the issue since, bd writes nothing and mg shows "changed elsewhere — not saved, reloaded" with the issue as it is now.
  - **Needs bd 1.3.0 or newer.** On an older bd, mg writes as it always did.
  - **Claims are unchanged:** `1` and claim-next were already atomic.
- **A hint when bd's ready list has gone stale** ([#166](https://github.com/quietpublish/mardi-gras/pull/166)). On bd 1.3.0 and 1.3.1, a database migration can mark issues as blocked when they aren't ([beads #7037](https://github.com/gastownhall/beads/issues/7037)), so they disappear from `bd ready`. mg's list works blockedness out itself, so it still shows them. When claim-next or `3` finds nothing to claim but mg can see claimable issues, the toast says so and suggests `bd recompute-blocked`.

### Fixed
- **A clear message when a newer bd won't migrate your database** ([#162](https://github.com/quietpublish/mardi-gras/pull/162)). The next Beads release stops upgrading a database automatically and refuses to open an older one until you choose. mg used to answer that with "Ensure the Dolt server is running", which is the wrong fix. It now explains the two choices: run `bd migrate schema` (one-way, so upgrade every other bd that shares the database first), or keep using the bd release that matches the database.
- **Faster updates when a Gas City claim changes hands** ([#163](https://github.com/quietpublish/mardi-gras/pull/163)). A claim an agent gives back, takes over from a stalled session, or loses when its session dies now shows up within a couple of seconds instead of on the next 5-second poll.

### Changed
- **The Gas City API client targets Gas City 1.5.0** ([#164](https://github.com/quietpublish/mardi-gras/pull/164)). The change is additive for everything mg uses. mg no longer generates the status endpoint it never called.

## v0.34.1 (2026-10-09)

A patch release: mg could show issues it could not write to, and release binaries move to a supported Go. Thanks to [@tillo](https://github.com/tillo) for finding and fixing the child-issue half.

### Fixed
- **Child issues can be edited** ([#158](https://github.com/quietpublish/mardi-gras/pull/158), by [@tillo](https://github.com/tillo)). Beads gives a child issue a dotted ID (`mg-42.1`, and `mg-42.1.1` for a grandchild). mg's ID check allowed only hyphens, so editing, claiming, closing, commenting on, linking or slinging a child issue failed with `invalid issue ID` before mg ever ran `bd`. Reading never checked IDs, so the issue still showed up and opened normally.
- **Workspaces with an underscore or capitals in their prefix can be edited** ([#159](https://github.com/quietpublish/mardi-gras/pull/159)). `bd` names the prefix after the directory by default, so a repo called `my_project` gets IDs like `my_project-hbu`, and `--prefix MyApp` gives `MyApp-d0g`. mg rejected both, so no issue in such a workspace could be changed from mg. mg now accepts every prefix `bd` itself considers valid.
  - **Still guarded:** the check exists to keep an ID from turning into a flag or a second argument. An ID must still start with a letter, and `-` and `.` may only appear between other characters, so anything shaped like a flag or a path is still refused.

### Changed
- **Built with Go 1.26** ([#160](https://github.com/quietpublish/mardi-gras/pull/160)). Go 1.25 stopped getting security fixes when Go 1.27 shipped, and nine newly published standard library advisories in `net/http`, `net/textproto` and `crypto/tls` are fixed only in 1.26.9. Release binaries are now built with the latest Go 1.26, `golang.org/x/net` moves to v0.60.0, and building from source needs Go 1.26 or newer.
- **Docs:** the README documents the optional Jev judge ([#156](https://github.com/quietpublish/mardi-gras/pull/156)), and says app-server, not MCP, for the in-app Codex session ([#157](https://github.com/quietpublish/mardi-gras/pull/157)).

## v0.34.0 (2026-10-05)

An optional judge, a working in-app Codex again, and a round of fixes from driving mg for real. Jev, TypeSafe's System One model, can now weigh in on duplicates, formulas, focus order and Codex approvals when you opt in with a key. The in-app Codex session runs on `codex app-server`, since Codex removed the `mcp-server` it used to speak. And an interactive audit — mg driven key by key in tmux against sample data, fake orchestrators and this repo's own backlog — turned up 29 issues, all fixed here. Thanks to [@tillo](https://github.com/tillo) for `MG_AGENT_CMD`.

### Added
- **Jev, an optional judge** ([#142](https://github.com/quietpublish/mardi-gras/pull/142)–[#147](https://github.com/quietpublish/mardi-gras/pull/147), [#150](https://github.com/quietpublish/mardi-gras/pull/150)). Off unless `MG_JEV_API_KEY` is set; every feature reads exactly as before when Jev is off, slow or wrong. Only a redacted snapshot is sent: no people, notes, timestamps or dependency IDs. See [docs/jev.md](docs/jev.md).
  - **Duplicate check on create:** submitting `N` asks whether the new issue is the same work as an existing one with an overlapping title; a strong match opens a dialog to jump to it, create anyway, or create and mark it a duplicate.
  - **Formula choice:** with an orchestrator, the FORMULA suggestion and the `s` picker rank the formulas actually installed.
  - **Focus order:** focus mode (`f`) orders the ready list by how soon each issue should start. Snapshots say whether an issue is yours or someone else's (never who), so your own work isn't rated "Park".
  - **Codex approval advice:** the approval modal shows a static deny-list banner for clearly destructive requests and Jev's risk reading for the rest. Neither answers for you.
- **Launch agents through a wrapper** ([#141](https://github.com/quietpublish/mardi-gras/pull/141), by [@tillo](https://github.com/tillo)). `--agent-cmd` / `MG_AGENT_CMD` names an executable to launch in place of the runtime's binary — a gateway, a sandbox, a credential broker — on every launch path, including tmux. It is resolved once at startup and fails closed.
- **Edit every field** ([#152](https://github.com/quietpublish/mardi-gras/pull/152)). `e` now edits type, status and the description as well as title and priority. Type, priority and status are one-line selectors so the description fits on 80×24; `enter` or `ctrl+s` saves, and only changed fields are written.
- **Completion in the quick prompts** ([#152](https://github.com/quietpublish/mardi-gras/pull/152)). `y` completes known assignees, `t` labels the issue doesn't have yet, `l` other issue IDs (and shows the title it would link to). `tab` accepts.
- **Section counts in the corner** ([#151](https://github.com/quietpublish/mardi-gras/pull/151)): `╭─ ● Rolling ──────── 3 ╮` replaces the hard-to-read `Rolling³`.

### Fixed
- **The in-app Codex session works on current Codex** ([#153](https://github.com/quietpublish/mardi-gras/pull/153)). Codex removed `codex mcp-server` in 0.154.0, so `M`'s transcript, the approval modal and everything on it could not start. mg now speaks `codex app-server` (codex 0.115+).
  - **Approvals reach you:** a `config.toml` that sets `approvals_reviewer` to Codex's own reviewer used to approve escalations mg never saw. mg now pins the reviewer to the user and refuses the session if Codex applies another ([#148](https://github.com/quietpublish/mardi-gras/pull/148), [#153](https://github.com/quietpublish/mardi-gras/pull/153)).
  - **The approval modal closes:** enter and esc did nothing, so only quitting mg escaped it ([#148](https://github.com/quietpublish/mardi-gras/pull/148)).
  - **`M` only shows the transcript:** it used to start a Codex agent on the selected issue with one keystroke. `enter` starts a session and `K` stops it ([#148](https://github.com/quietpublish/mardi-gras/pull/148)).
- **Keys say what they do** ([#148](https://github.com/quietpublish/mardi-gras/pull/148)). `1` claims (it takes the assignee) and `3` closes then claims the next ready issue; help and the palette said "Set status" and "Close issue". Help and the palette now list `e`, `r`, `y`, `t`, `l` and `D`.
- **Fast typing reaches text fields** ([#148](https://github.com/quietpublish/mardi-gras/pull/148)). The guard against leaked terminal replies dropped dictation, macros and unbracketed paste after the first character; it now stands down while a text field has focus.
- **Gas Town failures say why** instead of only "exit status 1" ([#148](https://github.com/quietpublish/mardi-gras/pull/148)).
- **The filter matches words** ([#149](https://github.com/quietpublish/mardi-gras/pull/149)). A fuzzy match over every field let "auth" match "Evaluate new caching layer". Words must now appear (any order), sections keep priority order, `esc` clears an applied filter, the counter reads `11 of 21`, and paste works.
- **Forms create on enter** and say "Title is required" instead of failing silently ([#149](https://github.com/quietpublish/mardi-gras/pull/149)); **a new issue is named and selected** after you create it.
- **Beads-only machines don't see orchestration** ([#149](https://github.com/quietpublish/mardi-gras/pull/149)): no FORMULA suggestions, no Gas Town help pages, and orchestrator keys say they need one. **Gas City is called Gas City.** **80×24 is readable**: titles get about 30 characters instead of 9.
- **Polish** ([#151](https://github.com/quietpublish/mardi-gras/pull/151)): dialogs size their content to the box (no stray `──`), help shows its banner on page 1 only, empty lists say what to do next, skipped malformed lines and missing timestamps are no longer silent, the Gas Town roster stays aligned with emoji states and runtime tags, and `enter` on a problem jumps to its issue.

### Changed
- **`internal/codexmcp` is now `internal/codexapp`** ([#153](https://github.com/quietpublish/mardi-gras/pull/153)).
- **`make contract-jev`** checks the Jev client against a real System One endpoint ([#142](https://github.com/quietpublish/mardi-gras/pull/142)).

## v0.33.0 (2026-09-27)

Live updates. When a workspace has bd's events journal on, mg reloads when something changes instead of on a timer, and shows you what changed and who changed it. Thanks to [@csells](https://github.com/csells) of the Beads team, whose suggestion in [#124](https://github.com/quietpublish/mardi-gras/issues/124) started this.

### Added
- **Reloads driven by the bd events journal** ([#129](https://github.com/quietpublish/mardi-gras/pull/129), [#130](https://github.com/quietpublish/mardi-gras/pull/130), closing [#124](https://github.com/quietpublish/mardi-gras/issues/124)).
  - **What it does:** bd 1.2.1+ can keep an ordered journal of every change made through `bd`. When a workspace has it on, mg checks the journal and reloads only when a record names an issue it shows. It checks every 2 seconds within a minute of activity and every 5 after that, so an outside edit lands in about two seconds.
  - **Cheaper when idle:** an idle mg runs `bd list` twice a minute instead of twelve times. In a 40-issue workspace, idle CPU fell from about 3.8 to 2.6 CPU-seconds a minute.
  - **A trigger, not the data:** `bd list` stays the source of truth. It still runs every 30 seconds as a safety net for writes the journal can't see, such as `bd dolt pull` or the beads Go library. When mg spots one, the footer shows `(cli ∿ live, partial)` and mg polls every 5 seconds until things are quiet.
  - **Off unless you turn it on:** `bd config set events-journal true` edits the tracked `.beads/config.yaml` and journals every writer, agents included, so mg never does it for you. Under Gas Town or Gas City mg doesn't use the journal, since orchestrator writes can bypass it. `MG_EVENTS=off` keeps plain polling.
- **`bd serve` support** ([#137](https://github.com/quietpublish/mardi-gras/pull/137), [#138](https://github.com/quietpublish/mardi-gras/pull/138)). bd 1.3.0's `bd serve` (a preview, for workspaces in Dolt server mode) streams the journal over HTTP. Set `MG_BD_SERVE=<url>` and mg listens to that stream instead of starting a `bd` process for each check, so changes usually land within a second. If the stream drops, mg goes back to checking through `bd` and reconnects on its own. A server for a different workspace is refused.
- **Recent changes (`E`)** ([#135](https://github.com/quietpublish/mardi-gras/pull/135)). `E` shows the newest journal records in place of the detail pane: when, which issue, what happened (created, closed, commented, now waits on, became blocked) and who did it. Each issue's detail panel gains an ACTIVITY section with its own records. When there's nothing to show, the overlay says why.
- **Faster updates under Gas City** ([#136](https://github.com/quietpublish/mardi-gras/pull/136)). mg follows the supervisor's event stream, so a sling, a convoy change or a close made by the controller shows up within a couple of seconds instead of up to five. The 5-second poll stays, because agents' `bd` writes reach the stream only when the supervisor rescans.

### Fixed
- **Change marks cover every visible edit** ([#128](https://github.com/quietpublish/mardi-gras/pull/128)).
  - **More edits get a mark:** the ◈ mark only noticed status changes, so a retitle, a new label, dependency or comment reloaded unmarked. Now every field mg shows counts. Fields are compared directly, since bd doesn't bump `updated_at` for labels or comments.
  - **Marks expire one by one:** each mark lasts 30 seconds from its own change. They no longer all clear with the first.
  - **Your own comment shows up:** the selected issue's detail refreshes when it changes, and a comment you add appears right away.
  - **The toast reads "N issues changed"** and no longer replaces your action's own confirmation.
- **Focus mode recognises your work** ([#133](https://github.com/quietpublish/mardi-gras/pull/133)). Focus compared assignees against `$USER`, but bd assigns a claim to its actor. That's `BEADS_ACTOR`, `BD_ACTOR`, the workspace's configured `actor`, git `user.name`, then `$USER`. Where those differ, focus showed none of your in-progress work. It now works out who you are the way bd does and matches names by bd's rules. In-progress issues nobody claimed, as mg's own agent prompt leaves them, now count as yours instead of disappearing.

### Changed
- **mg's background reads don't count as bd usage** ([#130](https://github.com/quietpublish/mardi-gras/pull/130)). bd 1.3.0 queues a usage event for every call. mg's reads (the reload poll, journal checks, detail fetches) now run with `BD_DISABLE_METRICS=1`. Writes mg makes for you keep your own setting.
- **README visuals redrawn** with the hierarchy mg draws today, where children indent under a real parent-child link, not a dotted ID ([#134](https://github.com/quietpublish/mardi-gras/pull/134)).
- **`make contract-bd BD=/path/to/bd`** checks mg's journal client against a real `bd` in a throwaway workspace, so drift shows up when bd changes ([#131](https://github.com/quietpublish/mardi-gras/pull/131)).
- **The OSC guard tests run on a fake clock.** That ends a timing flake on busy CI runners and cuts `internal/app`'s tests from about 6 seconds to 2 ([#132](https://github.com/quietpublish/mardi-gras/pull/132)).
- **`fakegc -bead-events <interval>`** streams synthetic bead changes for testing Gas City locally ([#136](https://github.com/quietpublish/mardi-gras/pull/136)).

## v0.32.2 (2026-09-27)

A patch release: mg's polling quietly multiplied with every action you took, an open dialog could stop background work for good, and selecting an issue with a live agent in tmux froze the whole interface.

### Fixed
- **Each action no longer adds another `bd list` poll** ([#125](https://github.com/quietpublish/mardi-gras/pull/125)).
  - **The bug:** claiming, changing status, creating, closing, commenting, pruning, or an agent finishing each triggered an immediate refresh. That refresh started a new 5-second polling loop alongside the one already running, and none of them ever stopped. After three claims mg ran `bd list` four times every five seconds, and in tmux the agent-state poll multiplied with it.
  - **The fix:** one refresh loop now owns every reload, with one timer and at most one fetch in flight. A burst of actions costs one extra fetch.
  - **Same bug in the fallback:** leaving the JSONL fallback leaked a loop the same way and skipped the change marks for issues that changed while `bd` was down. Both are fixed.
  - **Also fixed:** in JSONL mode every file change was loaded twice; now it's loaded once.
  - **Measured** with a logging fake `bd`: three status changes followed by 20 idle seconds went from 15 `bd list` runs to 4.
- **An open dialog no longer stops background work for good** ([#125](https://github.com/quietpublish/mardi-gras/pull/125)). While the command palette, a form, a dialog or a text input is open, mg hands every message to it, and it drops what it doesn't understand, including the results of background work. A Gas Town status result that arrived then left the next poll waiting forever, so the panel stopped updating for the rest of the session. The header shimmer, toast dismissal and change-mark expiry could stop the same way. Background results now reach their handlers first.
- **Selecting an issue with a live agent no longer freezes the TUI in tmux** ([#126](https://github.com/quietpublish/mardi-gras/pull/126)).
  - **The bug:** the detail panel read the agent's tmux pane synchronously on every keypress and every refresh, two `tmux` round trips each time, blocking the whole interface.
  - **The fix:** the capture now runs in the background, one at a time, with a 2-second timeout, and makes one `tmux` call instead of two.
  - **Output shows up sooner:** it appears as soon as it's captured, where before it waited for an unrelated redraw.
  - **It follows every selection change:** filter, focus mode, the palette, startup, a freshly launched agent, and an agent exiting.
  - **Orchestrator agents** have no pane mg can read, so they're no longer captured; that always came back empty.
- **`G` selects the last issue** ([#126](https://github.com/quietpublish/mardi-gras/pull/126)). It could land on a section footer and leave the previous issue selected, so the detail panel and actions kept targeting it. `g` and `G` now move the selection with the cursor.

### Changed
- **The Homebrew cask is published with a GitHub App token and checked every week** ([#121](https://github.com/quietpublish/mardi-gras/pull/121), [#122](https://github.com/quietpublish/mardi-gras/pull/122)). The personal access token that published the cask expired, so v0.32.1's release went out but its cask push failed, and the cask only landed the next day. Publishing now uses a GitHub App, which doesn't expire. A preflight proves write access to the tap before anything is published, and a scheduled check catches trouble weeks before a release. v0.32.2 is the first release published this way.
- **The README is rewritten** around what mg does today ([#123](https://github.com/quietpublish/mardi-gras/pull/123)).
- **`make dev-bd`** runs mg in CLI mode against a fake `bd` that serves the sample data. `MG_FAKE_BD_LOG=<file>` logs every `bd` call, which is how the polling leak above was measured ([#125](https://github.com/quietpublish/mardi-gras/pull/125)).

## v0.32.1 (2026-09-12)

A patch release: comment bodies were invisible in the detail panel, and CI had gone red on its own.

### Fixed
- **Comment bodies now show in the detail panel** ([#118](https://github.com/quietpublish/mardi-gras/pull/118)) — `bd comments --json` has always serialized the comment text under `text`, but mg's struct tag read `body`, so every comment rendered its author and timestamp above nothing. This dates back to when comments were first added. The tag is fixed, and comment bodies now go through the same markdown renderer as the description, so bold, lists and code fences in a comment render instead of showing as raw markup. Tests now assert the body from a `bd`-shaped fixture and reject the old key, so the field name cannot quietly drift back — the previous parse test only checked the author, which is how this went unnoticed. Reported and fixed by [@djha-skin](https://github.com/djha-skin).

### Changed
- **CI pins govulncheck to v1.7.0** ([#119](https://github.com/quietpublish/mardi-gras/pull/119)) — `govulncheck@latest` had started resolving to x/vuln v1.8.0, which requires Go 1.26. With the workflow's Go 1.25 the install step failed before any scan ran, so every CI run since 2026-09-08 was red regardless of the code under test. The pin is documented to move together with the Go line.

## v0.32.0 (2026-08-29)

Two fixes for things that were quietly wrong: the parade's indentation, and Codex replies that could vanish.

### Fixed
- **Parade indentation stops lying, and children now sort under their parents** ([#113](https://github.com/quietpublish/mardi-gras/pull/113), closing most of [#110](https://github.com/quietpublish/mardi-gras/issues/110)) — indentation claims "the row above me is my parent", but sorting is priority-then-recency, so a child routinely landed nowhere near its parent while still being indented, appearing to belong to whatever unrelated row preceded it. v0.31.0 fixed the dotted-ID half of this; the ordering half is fixed here. Each section is now ordered depth-first — roots keep their priority and recency order, and every child follows its parent directly — and indent depth is computed per section, so a child whose parent sits in a *different* section renders flat rather than nesting under a stranger. A dependency cycle can no longer make rows disappear from the parade.
- **Epic progress counted the wrong children** ([#113](https://github.com/quietpublish/mardi-gras/pull/113)) — the detail panel measured an epic's progress by dotted-ID prefix, so an issue reparented away still credited progress to the epic it had left, while a child linked only by a `parent-child` edge never counted at all. It now counts by the edge. Verified against `bd` first: `bd create --parent` writes both the dotted ID and the edge, so ordinary children are unaffected; removing the edge while keeping the ID is exactly the reparenting case this fixes.
- **A Codex reply's output could silently vanish from the transcript** ([#112](https://github.com/quietpublish/mardi-gras/pull/112)) — each session ran its own demuxer over one shared event channel and discarded anything not addressed to it, so whenever two sessions overlapped — which replying does by construction — the wrong demuxer could consume an event and throw it away. Not delay it: destroy it. Events are now routed by request ID directly to the session that owns them. This surfaced as an intermittent CI failure that looked like a flaky test; it was reporting real data loss.

### Changed
- **The parade's visible order changes if you use hierarchical issues.** Children now appear beneath their parent instead of in flat priority order. This is deliberate — it is what makes the indent truthful — but it is a change you will notice.
- **`Client.Events()` is removed** from the Codex MCP client, and `WithEventBuffer` now sizes each session's channel rather than a single shared one. With per-session routing the shared accessor had no consumer left.

### Known issues
- **Collapse/expand for hierarchies is still open** ([#110](https://github.com/quietpublish/mardi-gras/issues/110)) — the keybinding requested in [#102](https://github.com/quietpublish/mardi-gras/issues/102) is not implemented. It is a smaller job now that children sort contiguously under their parent.

## v0.31.0 (2026-08-29)

A community release: the first outside bug report and the first outside code contribution both land here.

### Fixed
- **Parade indentation follows real parent-child relationships, not dotted IDs** ([#104](https://github.com/quietpublish/mardi-gras/pull/104), fixing [#102](https://github.com/quietpublish/mardi-gras/issues/102)) — mg indented rows by counting dots in the issue ID, so an issue reparented to the top level while keeping its hierarchical ID stayed indented, appearing to be a child of whatever unrelated row happened to sit above it. Indentation now walks the current `parent-child` dependency chain, stopping at a missing parent or a cycle so a row is never nested under an ancestor mg cannot see. Reported by [@dcaixinha](https://github.com/dcaixinha), fixed by [@pttydou](https://github.com/pttydou).

### Changed
- **Go dependencies and GitHub Actions updated** ([#109](https://github.com/quietpublish/mardi-gras/pull/109)) — bubbletea 2.0.6 → 2.0.9, lipgloss 2.0.3 → 2.0.6, bubbles 2.1.0 → 2.2.1, oapi-codegen/runtime 1.4.1 → 1.5.0, sahilm/fuzzy 0.1.2 → 0.1.3; checkout, setup-go and codecov-action all v6 → v7. Transitively this moves go-runewidth 0.0.23 → 0.0.27 and x/ansi 0.11.7 → 0.11.8 — the libraries behind the single-row toast truncation added in v0.30.1 — so that path was re-verified by rendering rather than assumed from a green build.
- **`Issue.NestingDepth` removed.** The indentation fix above left it with no production caller. `Issue.ParentID` remains, since the detail panel's epic progress still parses dotted IDs.

### Known issues
- **Cross-section nesting and collapse/expand are not addressed** ([#110](https://github.com/quietpublish/mardi-gras/issues/110)) — when a parent and child fall in different parade sections, the child is still indented beneath whatever precedes it in its own section. This predates [#104](https://github.com/quietpublish/mardi-gras/pull/104); `main` behaved identically with dotted IDs. The collapse/expand keybinding requested in [#102](https://github.com/quietpublish/mardi-gras/issues/102) is also still open, as is the same ID-shape assumption in the detail panel's epic progress count.

## v0.30.1 (2026-08-29)

A correctness release out of an upstream check: six fixes, then a documentation audit that found a seventh bug and a broken security-disclosure path.

### Fixed
- **Schema-skew advice was backwards for anyone on a healthy upgrade** ([#105](https://github.com/quietpublish/mardi-gras/pull/105)) — bd v1.3.0 migrates the store v53 → v66, which gives `schema version mismatch` a second, entirely legitimate cause. The hint assumed only the accidental v1.2.0/v1.2.1 releases and sent every user to the rollback runbook; for a v1.3.0 fleet the database is fine and the *binary* is stale, so rolling the schema cursor back would damage a correct upgrade. It now reads the version out of bd's own message: v65 means roll back, v66+ means upgrade the lagging clients forward, and an unparseable message keeps both remedies on screen rather than guessing.
- **mg picked a backend it could see was wrong** ([#105](https://github.com/quietpublish/mardi-gras/pull/105)) — `detect.go` has always computed whether `gc` is on PATH and whether a `city.toml` sits above the working directory, and nothing ever read either value. A user inside a real Gas City workspace with no `gt` installed got a Gas Town driver that shelled out to a binary they did not have. Backend selection now uses that evidence, in strict precedence: an explicit `MG_GC_API` wins, then any Gas Town evidence, then Gas City evidence, then the historical default. The third rule fires only when there is no sign of Gas Town at all, so no existing user's backend changed and the global default is still Gas Town.
- **Issue comments were unavailable on Gas City** ([#105](https://github.com/quietpublish/mardi-gras/pull/105)) — the driver returned "unsupported" on the grounds that the Supervisor API has no comments endpoint. That reasoning was itself the bug: comments come from `bd comments`, a Beads call that works identically whichever orchestrator is running, so Gas City users lost an entire panel for data mg could already read.
- **A long error toast pushed the layout off the bottom of the screen** ([#105](https://github.com/quietpublish/mardi-gras/pull/105)) — the toast occupies a single divider row, but it was rendered with a width that sets a *minimum* and wraps anything longer. A real 362-character bd error rendered as five rows at 80 columns and three at 120, hiding the entire footer — the help, palette and filter hints, and the data-source line — at exactly the moment something had gone wrong. It now truncates to one row, measuring display cells rather than bytes so emoji and box-drawing characters count as the terminal renders them.
- **An unreachable orchestrator spun forever instead of reporting itself** ([#105](https://github.com/quietpublish/mardi-gras/pull/105)) — two independent causes: the status handler discarded its error, and the loading check never consulted whether a poll was actually in flight. A missing `gt` binary and a supervisor that was not listening both rendered as an endless spinner, indistinguishable from the genuinely slow case that line exists for. The panel now shows the underlying error and a backend-specific remedy, keeps any status it already had, and returns to the spinner while a retry runs.
- **`a` did nothing on a single issue without a local agent runtime** ([#107](https://github.com/quietpublish/mardi-gras/pull/107)) — the runtime guard sat ahead of the sling branch, while the multi-select and Gas City branches ran before it, so the two selection modes disagreed: a multi-selection dispatched fine and a single issue silently did nothing. Only direct launch needs an agent binary on the machine, because that is the path where mg execs it; the orchestrator starts the agent itself. Focusing an already-running agent's pane no longer requires the runtime either.
- **`mg --help` and the in-app help described things mg does not do** ([#106](https://github.com/quietpublish/mardi-gras/pull/106)) — `--agent` was advertised as "claude or cursor" though codex has been supported for some time, and the help overlay said `a` opens a tmux *window* when it opens a split *pane*.

### Changed
- **`bd show` is asked for `--brief-deps` where the binary accepts it** ([#105](https://github.com/quietpublish/mardi-gras/pull/105)) — the detail panel's fetch inlines every dependency at full body; upstream measured one response at 214 KB of which 193 KB was the dependencies array. mg parses that array and throws it away, because `bd show` and `bd list` return different dependency shapes and only `list`'s matches what mg models. A latching probe sends the flag once and falls back cleanly on older bd, so this costs one wasted call per process rather than a doubled subprocess on every open.
- **Every user-facing document was audited against the code** ([#106](https://github.com/quietpublish/mardi-gras/pull/106)) — claims were verified at the source rather than trusted from the prose. Two docs were wrong within the hour because of the fixes above; others had drifted further. README badges advertised Beads ≥ v0.60 and Gas Town ≥ v0.12 against a GitHub org that has since moved, and are now dropped rather than bumped, since nothing in the code gates on either number and mg already reports version problems at runtime. Gas City is no longer described as Gas Town's successor. `keybindings.md` misdescribed four keys and omitted whole sections; `filtering.md` missed the `label:` token and wrongly claimed AND semantics for free text.
- **Private vulnerability reporting is enabled on the repository** ([#107](https://github.com/quietpublish/mardi-gras/pull/107)) — the advisory link in `SECURITY.md` was reachable only by users with admin access, so an outside reporter following the documented route received a 404. The workaround it had accumulated — open a public issue with no details — is removed.

## v0.30.0 (2026-08-17)

Two more Gas City capabilities, unlocked by the v1.4.1 API bump in v0.29.1.

### Added
- **Create & assign to crew works on Gas City** ([#100](https://github.com/quietpublish/mardi-gras/pull/100)) — previously a Gas Town-only action. Gas City takes the assignee inline when the bead is created, so unlike a create-then-assign pair the issue is never briefly unowned. With nudge enabled the crew member's session is woken afterwards; if only the nudge fails, mg reports the partial success rather than implying the issue was not created. The create form's crew field now appears whenever any orchestrator is live, not only when the `gt` binary is present.
- **Convoy create-from-epic works on Gas City** ([#100](https://github.com/quietpublish/mardi-gras/pull/100)) — Gas City has no `--from-epic` flag, so mg walks the epic's dependency graph and enrols its members, excluding the epic itself. An epic with no members is reported as an error instead of producing an empty convoy.

### Changed
- **`docs/gascity.md` now records *why* each unsupported operation is unsupported** ([#100](https://github.com/quietpublish/mardi-gras/pull/100)) — every remaining `ErrUnsupported` operation was checked against the v1.4.1 spec. Comments have no endpoint and beads carry no comments field; `sling` is create-only so there is no unsling; `close` takes no cascade parameter; convoy land/watch/unwatch have no endpoint. The molecule DAG remains unsupported for a subtler reason: Gas City's runs are *formula* runs and its bead graph has no tier structure, so it is a modelling question rather than missing wiring.

## v0.29.1 (2026-08-17)

A Gas City correctness release: features that only exist in Gas Town no longer pretend to work on a Gas City backend.

### Fixed
- **Gas Town-only features are no longer offered on Gas City** ([#98](https://github.com/quietpublish/mardi-gras/pull/98)) — three operations call `gt` directly rather than going through the driver seam, and each failed badly on a Gas City backend instead of cleanly. "Recover dead rigs" appeared in the command palette and then died with `exec: "gt": executable not found`; handoff blamed tmux for what was actually a missing binary; and the recent-activity section silently never appeared, because it reads `~/gt/.events.jsonl` off local disk. They are now gated like vitals/costs/patrol already were — recovery is hidden, handoff explains itself, and the activity feed returns empty without looking for a file that cannot exist.
- **Stopping an agent no longer reports a false success on Gas City** ([#98](https://github.com/quietpublish/mardi-gras/pull/98)) — `shift+A` gated on the `gt` binary, so on Gas City it fell through to killing the tmux window and reported success while the orchestrator still held the agent. It now asks the active driver to unsling and surfaces a truthful "not supported" when the backend cannot.
- **Dead-rig advice no longer names a binary you may not have** ([#98](https://github.com/quietpublish/mardi-gras/pull/98)) — the suggested fix was hardcoded `gt sling <issue> <rig>`. It is now backend-specific, and the Problems overlay simply omits the command rather than printing wrong advice.

### Changed
- **Pinned Gas City Supervisor spec refreshed to v1.4.1** ([#98](https://github.com/quietpublish/mardi-gras/pull/98)) — the committed OpenAPI spec was from 2026-06-12; the generated client now covers 127 paths (up from 111, none removed). Error handling decodes the raw problem+json response body instead of a generated typed field, so it survives future regenerations regardless of how the spec models its errors.
- **`docs/gascity.md` capability table corrected** ([#98](https://github.com/quietpublish/mardi-gras/pull/98)) — it previously listed only convoy land/watch/unwatch and vitals/costs/patrol as unsupported, omitting comments, unsling, cascade close, crew assign, the molecule DAG trio, and convoy create-from-epic.

## v0.29.0 (2026-08-17)

A safety release prompted by an accident upstream: beads published two untested versions, and mg now tells you when it is talking to one of them.

### Added
- **Warning when bd is a known-bad release** ([#96](https://github.com/quietpublish/mardi-gras/pull/96)) — beads published **v1.2.0 and v1.2.1 by accident** on 2026-08-11 without release testing. Running either one *even once* migrates the local Dolt schema v53 → v65, after which every other bd binary halts with `schema version mismatch`. mg now warns on startup when it is talking to one of them, and says which version to move to. The version comes from the `bd context --json` fetch that already runs at startup, so the check costs no extra subprocess. [beads v1.2.2](https://github.com/gastownhall/beads/releases/tag/v1.2.2) is the recovery release; it re-issues the tested 1.1.2 code under a higher version number.
- **Comment count in the parade** ([#96](https://github.com/quietpublish/mardi-gras/pull/96)) — issues carrying discussion now show a muted `💬N` after the priority badge, so you can see where the conversation is without opening anything. `bd list --json` has returned `comment_count` since bd v1.1.0 and mg was discarding it, so this costs no extra CLI call. The detail panel continues to count the comments it actually fetches.

### Fixed
- **Schema-skew errors point somewhere useful** ([#96](https://github.com/quietpublish/mardi-gras/pull/96)) — when the Beads database is ahead of the bd binary reading it (the v1.2.1 aftermath), mg answered with "Ensure the Dolt server is running", which is the wrong place to look. It now names the skew, links the recovery guide, and mentions the `BD_IGNORE_SCHEMA_SKEW=1` stopgap. Every other `bd list` failure keeps the original advice.

## v0.28.1 (2026-07-29)

A one-fix patch release: typing in the filter no longer quits the app.

### Fixed
- **`q` and `?` are literals in the filter input** ([#91](https://github.com/quietpublish/mardi-gras/issues/91)) — `handleFilteringKey` intercepted `q` as quit and `?` as help before the keypress reached the text input, so a query containing either was truncated there and `q` killed the app mid-typing (filtering for `label:asdq` exited instead of entering the `q`). The filter now intercepts only `esc`/`enter` and forwards the rest, matching every other input mode in the app. `ctrl+c` still quits from the filter; help stays reachable with `?` from the parade and via the command palette.

## v0.28.0 (2026-07-24)

A design-quality release driven by a screenshot-based audit of every surface ([#89](https://github.com/quietpublish/mardi-gras/pull/89)) — before/after pairs in `docs/screenshots/design-audit/`.

### Fixed
- **Selection rendering** — cursor rows in the parade, agent roster, convoys, mail, and command palette now paint clean full-row highlights. Previously inner style resets punched holes in the background, leaving a detached block at the row edge (and a wrapped orphan bar on narrow panes). Shared mechanism: `ui.FillBackground`/`ui.SelectedRow`.
- **Footer pushed off-screen** — a latent layout bug rebuilt the detail viewport at full pane height behind `SetSize`'s back; now routed through `Detail.ResetViewport` and guarded by a screen-height regression test.
- **Command palette rows wrapped** — the right-aligned hotkey overflowed the box by a hair, rendering every hotkey on its own line. Items are now single-line with a leading key chip and fuzzy-match highlighting.

### Changed
- **Truncation favors titles** — issue titles get a guaranteed width floor; blocker hints degrade to id-only (`→ vv-001`) and overdue badges compress (`▲151d`) before a title loses characters.
- **Responsive Gas Town roster** — narrow panes shrink the Role column, then drop the sparkline, Work column, and session tags; `[Session]` tags that just restate the agent name are gone everywhere.
- **Better orientation** — persistent `⚜ FOCUS` footer badge, live filter match count, detail scroll-position cue, humanized ages (`5w ago`, not `969h ago`), footer hints elide whole chips instead of clipping mid-keyword, header counts pair tightly in parade order, and the progress bar is labeled (`✓13%`).
- **Calmer hierarchy** — closed issues render muted, markdown H2–H4 show slim bars instead of literal `##`, expanded mail meta collapses to one line, spare parade space carries a status legend, and toasts occupy the divider row so key hints stay visible.
- **Forms** — create/edit dialogs are content-fit centered modals with complete hints and type/priority options in their semantic colors.

### Docs
- All committed screenshots (`demo.gif`, Gas City panels, light theme) regenerated against the new UI.

## v0.27.0 (2026-07-23)

A light theme release. Mardi Gras now adapts to light-background terminals ([#86](https://github.com/quietpublish/mardi-gras/issues/86)) — the palette, every derived style, the markdown theme, and all overlay surfaces follow the active theme.

### Added
- **Light theme with terminal background auto-detection** ([#87](https://github.com/quietpublish/mardi-gras/pull/87)) — a full light palette selectable via `--theme light|dark|auto` or `MG_THEME`, defaulting to auto: the terminal background is queried (OSC 11) before the TUI starts, falling back to dark on pipes or unresponsive terminals. The brand look survives the flip — purple/gold/green stay, with inks darkened for light backgrounds; the glamour markdown theme and Gas Town panel follow suit.

### Fixed
- **Overlay background stripes on light terminals** ([#87](https://github.com/quietpublish/mardi-gras/pull/87)) — all overlay surfaces (help, command palette, create/edit forms, approval/recovery dialogs) now render through a shared `ui.OverlayBox` that re-asserts the box background after inner style resets. The stripes existed before but were invisible on dark terminals.

### Internal
- **Theme-switchable design system** ([#87](https://github.com/quietpublish/mardi-gras/pull/87)) — `internal/ui` styles, pre-rendered strings, and gradients rebake through `ui.SetTheme`; theme-invariant color aliases live in one place. New light-theme screenshot pipeline (`make screenshot-light`) with a shared vhs runner consolidating the capture scripts. Bumped `golang.org/x/text` to v0.39.0 (GO-2026-5970).

## v0.26.0 (2026-06-13)

A UI-polish release. The detail panel and the Gas Town panel get brand-cohesive refinements, the slow orchestrator poll no longer reads as frozen, and the README gains an animated demo backed by a reproducible screenshot pipeline.

### Added
- **Mardi Gras markdown theme in the detail panel** ([#73](https://github.com/quietpublish/mardi-gras/pull/73)) — issue description / design / notes / acceptance-criteria now render through a custom [glamour](https://github.com/charmbracelet/glamour) theme matched to the brand palette (gold-on-purple H1 banner, bright-purple subheadings, gold emphasis and links, green inline code) instead of the generic dark theme. Code-block highlighting and spacing are inherited from the dark base.
- **Pane focus indicator** ([#73](https://github.com/quietpublish/mardi-gras/pull/73)) — the detail pane's left border doubles as the pane divider and a focus cue: a dim-purple rule normally, brightening to gold when the detail pane holds focus (`Tab`), so it's obvious which pane the scroll/nav keys drive.
- **Convoy progress in the Gas City convoy list** ([#71](https://github.com/quietpublish/mardi-gras/pull/71)) — the Gas City (`MG_GC_API`) convoy list now shows per-convoy progress (closed/total), matching the Gas Town panel.

### Changed
- **Branded loading splash** ([#72](https://github.com/quietpublish/mardi-gras/pull/72)) — the bare `Loading...` shown before the first frame is now a branded splash (⚜ MARDI GRAS + an animated gold spinner via `bubbles/spinner` + "lining up the parade…"). Honors `--no-animations` (renders a static frame).
- **Animated Gas Town loading line** ([#74](https://github.com/quietpublish/mardi-gras/pull/74)) — `gt status --json` (and the Gas City status poll) can take seconds to tens of seconds; the panel's loading line now animates the gold spinner instead of a static message that reads as frozen. Driven by "the panel is open and waiting on a fetch", so it covers both the Gas Town and Gas City backends (the latter previously fell through to "not available" during its first fetch).

### Docs
- **Animated README hero GIF** ([#75](https://github.com/quietpublish/mardi-gras/pull/75)) — the static hero screenshot is replaced with an animated demo (browse the parade → focus the themed detail pane → open the Gas Town roster), captured against a fake Gas City supervisor so it needs no live `gt`/`gc`. Regenerate with `make demo-gif`.

### Internal
- **Fake Gas City supervisor + deterministic screenshot pipeline** ([#70](https://github.com/quietpublish/mardi-gras/pull/70)) — a canned Supervisor API stub (`testdata/fakegc`) plus `vhs` tapes and `make` targets (`make screenshots-gc`, `make demo-gif`) for repeatable, reviewable captures. The supervisor's `-delay` flag exercises the loading spinner.

## v0.25.0 (2026-06-13)

Completes the Gas City backend: agent dispatch, convoys, and activation without Gas Town installed. With this, mg drives Gas City over the Supervisor API for the full control surface (roster, mail, formulas, nudge, decommission, sling, convoys) — opt in with `MG_GC_API`; Gas Town remains the default.

### Added
- **Gas City works without Gas Town installed** — the agent control surface (panel, roster polling, sling/nudge/decommission/convoys/mail, header/footer indicators) now activates when a Gas City supervisor is configured (`MG_GC_API`) even if `gt` is not on PATH. Previously every orchestration feature was gated on the `gt` binary; it's now gated on "an orchestrator is reachable" (`gt` **or** the Gas City driver). No change for Gas Town users. Patrol scan stays Gas Town-only (no Gas City equivalent).
- **Gas City convoys + sling** — closes the remaining Gas City gaps. Convoys (`ctrl+g` panel) list/create/close over the Supervisor API, where Gas City models a convoy as a bead. Agent dispatch (`a`) works too: because Gas City requires an explicit target agent (unlike gt's auto-pick), `a` on the Gas City backend prompts for a target before slinging. `convoy land`/`watch`/`unwatch` have no Gas City endpoint and stay unavailable there. Validated against a live `gc` v1.2.1 supervisor.

## v0.24.0 (2026-06-12)

The Gas City release. Mardi Gras can now drive [Gas City](https://github.com/gastownhall/gascity) (`gc`) — Gas Town's pack-based successor — through its Supervisor HTTP API, alongside the existing Gas Town CLI backend. It's opt-in via `MG_GC_API`; without it, behavior is unchanged. (This release also carries the codex MCP approval routing prepared as v0.23.0, which was never tagged — see below.)

### Added
- **`Driver` interface seam** ([#57](https://github.com/quietpublish/mardi-gras/pull/57)) — the orchestrator is abstracted behind a `gastown.Driver` interface. `GTDriver` wraps the existing `gt` CLI 1:1 (no behavior change); the app routes every orchestrator call through a single driver selected at startup. This is the abstraction that makes a second backend possible.
- **Gas City read path** ([#60](https://github.com/quietpublish/mardi-gras/pull/60)) — `GCDriver` speaks the Gas City Supervisor HTTP API via an `oapi-codegen`-generated client (pinned to the gascity v1.2.1 spec). Opt in with `MG_GC_API` — a base URL, or `auto` to discover the supervisor's port — and optionally `MG_GC_CITY` to pin a city. Brings the live agent roster over HTTP instead of the CLI.
- **Gas City mail + formulas** ([#59](https://github.com/quietpublish/mardi-gras/pull/59)) — mail inbox/read/reply/send/archive/mark-read and formula listing over the Supervisor API, with the required `X-GC-Request` anti-CSRF header on every mutation. New `make gc-client` target regenerates the client.
- **Gas City nudge + decommission** ([#64](https://github.com/quietpublish/mardi-gras/pull/64)) — `n` (nudge) and `K` (decommission) work on the Gas City backend: mg resolves the roster agent to a live session (`GET .../sessions`) and submits a message or kills the session. Validated against a live `gc` supervisor.

### Fixed
- **Gas City API discovery + formula scope** ([#61](https://github.com/quietpublish/mardi-gras/pull/61)) — found by validating `GCDriver` against a live `gc` v1.2.1 supervisor. The Supervisor API binds a *dynamically assigned* port (not a fixed one) and its control socket isn't HTTP, so `MG_GC_API=auto` now reads the live address from `~/.gc/supervisor.log`. The formula listing also now sends the required `scope_kind`/`scope_ref` parameters.

### Notes
- Gas City support is opt-in. Roster, mail, formulas, nudge, and decommission work; agent dispatch (sling) and convoys are not yet wired to Gas City — use Gas Town for those. Vitals/costs/patrol have no Gas City equivalent. See [docs/gascity.md](docs/gascity.md) for the full capability matrix.

## v0.23.0 (2026-05-28)

The approvals release. The MCP launch path no longer silently auto-approves every shell command and patch under `workspace-write` — `M`-key sessions now prompt before codex runs an exec or applies a patch, making the MCP path strictly safer than the tmux path.

### Added
- **Codex MCP exec/patch approval modal** — when an `M`-key (human-present) session is running and codex wants to run a shell command or apply a patch, mg surfaces a centered modal with the command (or changed-file list), the cwd / reason, and four choices: *Approve once*, *Approve for this session*, *Deny*, *Abort turn*. The transcript keeps streaming under the modal while the user decides. The load-bearing protocol detail: codex sends approvals as a **server-initiated `elicitation/create` JSON-RPC request** with a server-allocated id, separate from the `codex/event` render hint — mg must reply on that request's id (not the event id, and not via a new `tools/call`). `internal/codexmcp/client.go::readLoop` previously dropped these silently because it had no branch for server-initiated requests; the new branch routes them to a `ServerRequests()` channel, and `Respond` echoes the raw id verbatim. The codex MCP `elicitation` capability is now advertised in the `initialize` handshake. `M`-key launches default to `approval-policy=on-request` (polecat / `gt sling` / tmux launches stay `never` — no human at the terminal). A per-session queue handles back-to-back approvals; unsupported elicitations auto-deny so the agent loop can't stall. Implements [#48](https://github.com/quietpublish/mardi-gras/issues/48) ([#52](https://github.com/quietpublish/mardi-gras/pull/52)).

### Fixed
- **Latent `readLoop` crash on non-integer JSON-RPC ids** — `response.ID` was `*int`, so any inbound message whose id wasn't a JSON number (allowed by the MCP spec, used by some servers) would have failed the whole-line decode and killed the read loop, taking the client and the in-flight session with it. Unreachable before this release because mg pinned `approval-policy=never` and codex's MCP server didn't send anything that would carry a string id — but became reachable the moment `elicitation/create` started flowing. Hardened: `response.ID` is now `json.RawMessage`, our outbound request ids stay int-allocated, and server-request ids are echoed verbatim on the reply. Regression locked in via `TestServerRequestStringIDSurvivesAndEchoes`.

### Changed
- **`github.com/sahilm/fuzzy` 0.1.1 → 0.1.2** — pulls in `FindFrom` respecting original input order on score ties ([upstream #28](https://github.com/sahilm/fuzzy/pull/28)) plus a NUL-rune crash guard. mg feeds pre-sorted slices into `FindFrom` (parade order for issues, definition order for palette commands), so the tie-break is now the intended order rather than arbitrary. Strict improvement for the `/` filter and command palette. ([#33](https://github.com/quietpublish/mardi-gras/pull/33))

### Deferred / known
- **Codex 0.134.0 guardian flow** — empirical probes against codex 0.134.0 (workspace-write+untrusted; read-only+on-request) showed that in current codex, most approvals are mediated by the **guardian** flow (`guardian_assessment` + `guardian_warning` → `exec_command_begin`) rather than by `elicitation/create`. The elicitation path is still wired in the native binary (`strings` confirms the `elicitation/create`, `codex_elicitation`, `exec-approval`, `patch-approval`, `codex_command`, `codex_cwd`, `codex_changes`, `codex_reason` symbols are all present in 0.134.0), and the new modal is correctly shaped for when it fires — but for typical 0.134.0 coding sessions the modal may fire less often than the design doc anticipated. A follow-up issue will scope routing the guardian flow (different event shape, different reply Op) through the same modal so the UX is preserved on current codex.
- **Strand risk on unforwarded approval types** — `request_permissions`, `request_user_input`, and `elicitation_request` are still emitted only as `codex/event` notifications, not forwarded as `elicitation/create` requests (`codex_tool_runner.rs` has a `TODO`). An `on-request` session that hits one of those would stall waiting on a reply mg can't send. Common coding sessions don't hit them; if it surfaces, the fallback is to default to `never` and expose `on-request` as opt-in (the plumbing still ships).
- **Amendment decision variants and inline diff viewer** — the lean-minimum scope deliberately offers only `approved` / `approved_for_session` / `denied` / `abort`. The amendment variants (`approved_execpolicy_amendment`, `network_policy_amendment`) carry structured payloads unverified upstream and are deferred. The patch modal shows the changed-file list only; an inline diff viewer is deferred.

## v0.22.0 (2026-05-17)

The replies release. Codex MCP sessions are no longer one-shot — press `r` in the transcript overlay to continue the conversation against the same `threadId` without spawning a fresh subprocess.

### Added
- **Codex MCP follow-up replies (Phase 2 of [#40](https://github.com/quietpublish/mardi-gras/issues/40))** — the transcript overlay is no longer one-shot. Press `r` while the overlay is open and the prior turn has terminated to send a follow-up prompt against the existing codex conversation via the `codex-reply` tool. The codex subprocess is reused, so replies are near-instant: in the real-codex integration test the first turn took 26–38s (cold sub-MCP startup) and the reply turn took **1.6–2.0s** — a 13–24× speedup. The transcript naturally interleaves both sides of the conversation via the existing `user_message`/`agent_message` rendering. The reply input lives in the bottom bar (same pattern as `mailReplyInput`); `enter` submits, `esc` cancels. Gated on `Status != "running"` and a non-empty `ThreadID`; mid-turn replies surface a toast rather than racing the prior `tools/call`. Implements [#47](https://github.com/quietpublish/mardi-gras/issues/47) ([#50](https://github.com/quietpublish/mardi-gras/pull/50)). Phase 3 (approval routing) and Phase 4 (mg-restart resume) carved off into [#48](https://github.com/quietpublish/mardi-gras/issues/48) and [#49](https://github.com/quietpublish/mardi-gras/issues/49).

### Fixed
- **Reply path repeats the v0.21.0 launch-ctx bug** — caught during the [#50](https://github.com/quietpublish/mardi-gras/pull/50) `/simplify` review. `codexReplyCmd`'s 30s ctx timeout propagated into `awaitResponse` and killed the reply session the instant the dispatch goroutine returned. `CodexMCPHandle.Reply` now uses `context.Background()` for `StartReplySession`, mirroring `LaunchCodexMCP`'s detachment. Regression locked in via `TestReplyCtxDoesNotKillSession`. The integration test passed before the fix only because it bypassed `codexReplyCmd` and called `Reply(context.Background(), ...)` directly.

## v0.21.1 (2026-05-16)

### Fixed
- **Codex MCP transcript stuck at "waiting for first event…"** — the transcript overlay opened, status displayed `running`, and the elapsed timer ticked, but no events ever rendered even though codex was streaming them on the wire. Two collaborating bugs caused this:
  1. `internal/app/codex.go::codexLaunchCmd` ran a `defer cancel()` on the 90s launch context. `internal/agent/codex_mcp.go::LaunchCodexMCP` then handed that same context to `Client.StartSession`, which parented its session-wide `callCtx` to it. As soon as the launch goroutine returned `codexLaunchedMsg`, the deferred cancel fired and `awaitResponse` picked `<-ctx.Done()`, pushing `Err: context.Canceled` onto the session's done channel — the session died before the first event was rendered. Fix: `LaunchCodexMCP` now passes `context.Background()` to `StartSession`; the launch ctx still bounds the handshake (Dial), but the session itself outlives the launch goroutine and lives until `CodexMCPHandle.Close()`.
  2. `codexNextEventCmd`'s select had two ready cases when the session terminated (`Events` closed AND `Done` populated). Go picks pseudo-randomly, so half the time the closed-Events branch won, returned `codexEventMsg{done: true}`, and the handler returned `nil` without scheduling another reader — the terminal result on `Done` was never delivered and the UI stayed at `running` indefinitely. Fix: when `Events` returns closed, block on `Done` in the same Cmd. `awaitResponse` always pushes to `Done` before `signalStop` closes events, so the read returns immediately.
- **Companion fix in `internal/codexmcp/session.go::awaitResponse`** — added a `<-s.client.Done()` arm so the goroutine unblocks when the subprocess exits before responding. Without it, the new background-context lifetime meant `awaitResponse` could block forever on `respCh` if codex crashed mid-session.

Regression test in `internal/agent/codex_mcp_test.go::TestLaunchCtxDoesNotKillSession` reproduces the original failure mode and asserts events + terminal result both still flow after the launch ctx is canceled.

## v0.21.0 (2026-05-16)

The MCP release. Adds first-class Model Context Protocol support so mg can speak directly to `codex mcp-server`, surfacing live agent state in the TUI instead of black-boxing a tmux pane.

### Added
- **Codex MCP integration (Phase 1)** — mg now speaks the Model Context Protocol over stdio to `codex mcp-server`, letting it surface live agent state inside the TUI rather than black-boxing a tmux pane. Press `M` on a selected issue to spawn a codex session via MCP and open a live transcript overlay that renders `agent_message`, `exec_command_*`, `mcp_tool_call_*`, `task_started/complete`, and `error` events as they arrive. The tmux dispatch path (`a`) is unchanged. New `internal/codexmcp` package implements a focused JSON-RPC client + typed event envelopes + session wrapper (race-tested, integration-tested against real codex 0.130.0). Subprocess lifecycle: codex is spawned via stdio pipes, terminated cleanly on app quit via `Model.Cleanup()`. Deferred to follow-ups: interactive replies on a running session, exec/patch approval routing, resume-on-restart. ([#40](https://github.com/quietpublish/mardi-gras/issues/40) / [#43](https://github.com/quietpublish/mardi-gras/pull/43))

## v0.20.0 (2026-05-13)

The codex release. Adds OpenAI Codex as a third agent runtime alongside Claude Code and Cursor, with first-class Gas Town routing and a session-resume palette action for codex-specific workflows.

### Added
- **Codex as a third agent runtime** — `codex` is now detected on PATH alongside `claude` and `cursor-agent`. Default detection order is claude → cursor-agent → codex, and the existing `MG_AGENT_RUNTIME` env var / `--agent` flag now accept `codex` as a value. mg launches codex with `--sandbox workspace-write -a on-request -C <projectDir>` (plus `--no-alt-screen` inside tmux) so unattended agents don't block on permission prompts. Docs cover first-run auth (`codex login`), project-trust gating, nvm install caveats, and the AGENTS.md ecosystem. ([#39](https://github.com/quietpublish/mardi-gras/pull/39))
- **Gas Town sling routing for codex** — when mg's active runtime is codex and `gt` is on PATH, sling dispatches `gt sling --agent codex <id>` so `MG_AGENT_RUNTIME=codex` propagates into Gas Town. Requires gt v1.1.0+ which added first-class `--agent` support. Claude/cursor behavior with gt is intentionally unchanged. ([#41](https://github.com/quietpublish/mardi-gras/pull/41))
- **"Resume last Codex session" palette entry** — visible when codex is the active runtime inside tmux. Launches `codex resume --last --no-alt-screen -C <projectDir>` in a new tmux split. Gated on a rollout file actually existing under `~/.codex/sessions/YYYY/MM/DD/*.jsonl` so a never-launched codex doesn't surface as a confusing empty pane. ([#41](https://github.com/quietpublish/mardi-gras/pull/41))

### Changed
- **Test coverage raised from 64% → 71.6%** — backfill of high-ROI tests across `internal/ui`, `internal/data`, `internal/gastown`, and `internal/views`. No behavior change. ([#38](https://github.com/quietpublish/mardi-gras/pull/38))

### Deferred
- **Codex MCP-server integration** ([#40](https://github.com/quietpublish/mardi-gras/issues/40)) — codex exposes an `mcp-server` stdio mode that mg could speak to and surface live agent state (tool calls, messages) inside the TUI rather than black-boxing a tmux pane. Substantially bigger scope (MCP client in Go, BubbleTea message routing, transcript UI), filed as a separate issue.

## v0.19.0 (2026-05-13)

### Added
- **`label:` filter token** — the `/` filter now accepts `label:foo` alongside `type:` and `priority:`. Case-insensitive exact match against issue labels, AND across tokens (`label:backend label:security` matches issues carrying both), OR within an issue (matches if any of the issue's labels equals the value). Mirrors the v0.18.0 `--exclude-label` flag's semantics so the inline filter and the launch-time flag behave symmetrically. ([#30](https://github.com/quietpublish/mardi-gras/issues/30) / [#35](https://github.com/quietpublish/mardi-gras/pull/35))
- **`MG_AGENT_RUNTIME` env var + `--agent` flag** — pick between Claude Code and Cursor when both are installed, instead of relying on the hardcoded claude-first detection order. Accepts `claude` or `cursor` (case-insensitive). If the requested binary isn't on PATH, mg falls back to the default detection order rather than failing silently — so a stale env var never leaves you with no runtime. The override applies only to the local launch path; Gas Town `gt sling` dispatch continues to choose the runtime per formula. ([#29](https://github.com/quietpublish/mardi-gras/issues/29) / [#36](https://github.com/quietpublish/mardi-gras/pull/36))

### Fixed
- **Detail viewport no longer snaps to top during polls** — when reading a long issue, the 5-second CLI / 1.2-second JSONL refresh tick was calling `Viewport.GotoTop()` unconditionally inside `SetIssue`, scrolling the user back to the top every poll. `SetIssue` now only resets scroll position when the displayed issue ID actually changes, matching the existing behavior of `SetMolecule` / `SetComments` / `SetRichDetail` / `SetSize`. Switching to a different issue still snaps to top. Fix also covers the Gas Town status poll path (`propagateAgentState`). Thanks @fixpunkt for the report, root-cause, and clean fix in their first PR. ([#31](https://github.com/quietpublish/mardi-gras/issues/31) / [#32](https://github.com/quietpublish/mardi-gras/pull/32))

## v0.18.0 (2026-05-13)

### Added
- **`--exclude-label` CLI flag** — hide issues carrying specific labels from the parade and status output, mirroring `--exclude-type`. Case-insensitive match. Issues with no labels are always kept. Useful for suppressing `gt:agent` bot-tracked beads. Parallels the upstream [beads `bd ready --exclude-label`](https://github.com/gastownhall/beads/commit/34a580c) that landed 2026-04-24.
- **`bd prune` palette actions** — new command-palette entries for `bd prune --older-than 30d --dry-run` (preview) and `bd prune --older-than 30d --force` (delete). Tees into the upstream [beads `bd prune`](https://github.com/gastownhall/beads/pull/3353) command. Available when bd v1.1+ is installed; older bd will surface a command-not-found error toast.
- **`Claim next ready` palette action** — atomically claims the highest-priority ready bead via `bd ready --claim --json` and selects it in the parade. Replaces the two-step "find ready, then `bd update --claim`" flow with a single CAS-protected call. Available on bd v1.0.4+ ([beads#3578](https://github.com/gastownhall/beads/pull/3578)); older bd surfaces an "unknown flag" toast.
- **Gas City detection (informational)** — `gastown.Detect()` now also reports `gc` binary availability and the nearest `city.toml` ancestor path. No behavior change; groundwork for a future Gas City driver. Driven by the Gas City v1.0 rewrite announcement.
- **`patrolling` agent state** — Gas Town v1.1.0 main exposes a typed `AgentState` enum that promotes `patrolling` to a first-class state (witness/deacon scanning rounds). mg now renders it with a sky-blue badge (`StatePatrolling = #5DADE2`) and a `⊙` symbol, distinct from `idle` and `working`. Previously patrolling agents fell through to idle styling.

### Changed
- **Pin `BD_JSON_ENVELOPE=0` for `bd` subprocesses** — defensive against the upcoming beads v2.0 default where `--json` output will be wrapped as `{schema_version, data}`. Set in `internal/data/exec.go` and `internal/gastown/exec.go` so a user's shell setting can't flip bd output into a shape mg doesn't yet parse. Migration before bd v2.0 will add envelope-aware unmarshalling.
- **Pin `BD_DOLT_AUTO_COMMIT=off` for read-only `bd` subprocesses** — `internal/data/exec.go` now allowlists read-only bd subcommands (`list`, `show`, `context`, `doctor`, `--version`, plain `ready`, `prune --dry-run`, and `comments` read) and pins `BD_DOLT_AUTO_COMMIT=off` for them. Without this, each read fires a no-op `dolt_commit()` that opens a fresh connection and fails with "nothing to commit". Mutating calls keep bd's auto-commit default. Mirrors the upstream gas town pattern from [gastown GH#3596](https://github.com/steveyegge/gastown/issues/3596).
- **Dependencies updated** — `charmbracelet/ultraviolet` dated bump (2026-04-16 → 2026-04-22 → 2026-04-28).

## v0.17.0 (2026-04-19)

### Added
- **`started_at` timestamp in Detail panel** — Beads v1.0.1 added `started_at` to the issue JSON, auto-set on the first `in_progress` transition and preserved across later status changes. mg parses the field into `Issue.StartedAt` and renders a "Started" event in the Detail activity timeline between Created and Due. Contract tests cover populated, minimal, and explicit-null fixtures.

### Changed
- **`gt status` latency note** — replaced the obsolete "~9 seconds" gotcha in `CLAUDE.md` with a variability note. Gas Town v1.0.0 parallelizes within-rig work ([gastown#3504](https://github.com/steveyegge/gastown/pull/3504)), but latency still ranges from seconds to tens of seconds depending on rig count and whether dolt/daemon/tmux are running.
- **Dependencies updated** — `bubbletea/v2` 2.0.2 → 2.0.6, `lipgloss/v2` 2.0.2 → 2.0.3, `charmbracelet/ultraviolet` dated bump (2026-03-16 → 2026-04-16), `charmbracelet/x/ansi` 0.11.6 → 0.11.7, plus indirect refresh of `regexp2`, `mattn/go-isatty`, `mattn/go-runewidth`, `yuin/goldmark`, and `golang.org/x/{net,sys,term,text}`. All patch- or date-level within the same major.

## v0.16.0 (2026-04-09)

### Added
- **Beads v1.0.0 issue types** — `spike`, `story`, and `milestone` are now first-class types with distinct colors in the parade and detail views. Matches the types added in beads v1.0.0 ([beads#2923](https://github.com/steveyegge/beads/pull/2923)).
- **Convoy watch/unwatch** — new convoy-panel actions to subscribe to or unsubscribe from convoy notifications via `gt convoy watch` / `gt convoy unwatch`.
- **Mail mark-all-read** — bulk-dismiss mail inbox via `R` in the Gas Town mail section (`gt mail mark-read --all`).

### Security / Hardened
- **Input validation, source resilience, and ANSI stripping** — broader hardening of CLI-argument paths, `.beads/` discovery fallbacks, and output sanitization.

### Changed
- **Dependencies updated** — `charm.land/bubbles/v2` 2.0.0 → 2.1.0, `lucasb-eyer/go-colorful` 1.3.0 → 1.4.0. CI: `codecov/codecov-action` 5 → 6.

## v0.15.1 (2026-03-31)

### Added
- **Patrol scan integration** — Problems overlay now includes findings from `gt patrol scan --json` (requires Gas Town v0.13.0+). Polled every 60s in the background with TTL gating and in-flight dedup. Patrol-detected zombies and stalls appear alongside existing heuristics, with agent identity preserved for nudge/handoff/decommission actions. Header warning count updates immediately when patrol data arrives.

### Changed
- **Performance optimizations** — dependency evaluation cached on parade items (eliminates 3-4x redundant `EvaluateDependencies` calls per issue per render), glamour markdown renderer cached on detail panel (recreated only on resize), confetti particles and necklace beads pre-styled at creation time, status indicators and priority badges pre-rendered as package-level vars, age-colored issue IDs cached during parade rebuild. Contributed by @asbjaare. ([#16](https://github.com/quietpublish/mardi-gras/pull/16))
- **Dependencies updated** — charmbracelet/ultraviolet, charmbracelet/x, goldmark v1.7.17 (XSS URL escaping fix, table cell panic fix), kr/pretty v0.3.1.

### Fixed
- **Hyphenated issue prefixes** — CLI mode now correctly handles issue prefixes containing hyphens (e.g., `mcc-tools-7pk`). Previously `issuePrefixFromID()` split on the first hyphen, extracting `mcc` instead of `mcc-tools`. ([#17](https://github.com/quietpublish/mardi-gras/issues/17))

## v0.15.0 (2026-03-22)

### Added
- **`--exclude-type` flag** — hide issue types from the parade and status output (e.g., `mg --exclude-type=epic,chore`). Excluded issues remain in dependency graphs and the detail panel.
- **Claim-next on close** — closing a single issue now runs `bd close --claim-next`, automatically claiming the next ready issue. The parade selects the claimed issue and fetches its detail. Falls back gracefully when no ready work exists.
- **Add note** — new palette action (`:` → "Add note") to append notes via `bd note`. Notes appear in the detail panel after reload.
- **Create & assign to crew** — new palette shortcut (`:` → "Create & assign to crew") for the Gas Town crew assignment flow.

### Removed
- **HOP dead code** — removed ~650 lines of dead HOP (Hierarchy of Proof) code after beads v0.62.0 dropped these fields from the schema. Types, views, tests, scorecard logic, UI constants, and docs all cleaned up. `SymCrystal` renamed to `SymDiamond` for molecule critical-path reuse.

### Fixed
- **Detail cache refresh** — molecule, comments, and rich detail now auto-refresh when the selected issue changes after a reload (e.g., via claim-next). Previously required manually pressing `enter`.

## v0.14.0 (2026-03-20)

### Added
- **Assign to crew** — when Gas Town is available, the issue create form (`N`) shows a "Crew" field. Enter a crew member name to create the issue, hook it, and nudge the agent in one step via `gt assign`. The field is optional — leave it empty for a normal `bd create`.

### Changed
- **Documentation restructured** — README slimmed from 430 to 211 lines. Detailed docs moved to topic-based files under `docs/`:
  - [Keybindings](docs/keybindings.md) — full shortcut reference
  - [Parade and filtering](docs/filtering.md) — sections, detail panel, filtering syntax, command palette
  - [Agent integration](docs/agents.md) — runtime detection, tmux dispatch
  - [Gas Town integration](docs/gastown.md) — sling, assign, convoys, operational intelligence, problems
- Updated hero screenshot to current UI.

## v0.13.1 (2026-03-18)

### Fixed
- **Navigation sluggishness** — reduced OSC guard suppression window from 500ms to 80ms. Terminal capability reply bursts (OSC 11, DECRPM) complete within ~60ms; the old 500ms window was eating real `j`/`k` keypresses. Also reduced deferred key delay from 60ms to 30ms for snappier input. ([#9](https://github.com/quietpublish/mardi-gras/issues/9))
- Added debug logging for OSC guard pass-through decisions and deferred key lifecycle (`MG_DEBUG=1`).
- Sanitized environment variables in debug log output to prevent accidental secret exposure.

## v0.13.0 (2026-03-17)

### Added
- **CODE_OF_CONDUCT.md** — Contributor Covenant v2.1.
- **SECURITY.md** — vulnerability reporting policy with scope, response timeline, and credit.
- **Dependabot** — automated weekly updates for Go modules and GitHub Actions.
- **GitHub issue templates** — structured bug report and feature request forms.
- **Pull request template** — checklist for tests, lint, changelog, and screenshots.
- **`.editorconfig`** — cross-editor formatting standards for Go, YAML, Markdown, and Makefile.
- **`.gitattributes`** — line ending normalization and binary file markers.
- **macOS CI job** — test suite now runs on both Linux and macOS.
- **Codecov integration** — coverage uploads on push to main with badge in README.
- **Man page via Homebrew** — `man mg` now works after `brew install`.

### Security
- **CLI argument hardening** — added `--` separator before user-supplied positional args in mail, convoy, sling, and mutate commands to prevent flag injection.
- **ANSI stripping upgrade** — replaced hand-rolled CSI-only regex with `charmbracelet/x/ansi.Strip()` for full escape sequence coverage (OSC, DCS, APC).
- **Path traversal guard** — `.beads/redirect` resolution now rejects paths containing `..` components.
- **`--path` flag sanitization** — applies `filepath.Clean` before use.
- **govulncheck in CI** — dependency vulnerability scanning on every push and PR.
- **Debug log permissions** — restricted from 0644 to 0600.
- **Error message sanitization** — raw stderr in toast notifications truncated to first line (max 200 chars) to avoid leaking internal paths.
- **`.gitignore` hardening** — added `.env`, `.pem`, `.key`, `credentials.json` patterns.

### Changed
- **Man page updated** — reflects current features (v0.12.1): CLI mode as preferred data source, all flags and env vars documented, `gt(1)` in SEE ALSO.
- **Linters expanded** — golangci-lint now runs `errcheck`, `staticcheck`, `gosec`, and `unused` in addition to `gocritic` and `misspell`.

## v0.12.1 (2026-03-16)

### Added
- **Propelled agent state** — Gas Town v0.12.1 adds a `propelled` state for agents under ACP propulsion. Renders with dark turquoise color and ⚡ symbol in the agent roster.

## v0.12.0 (2026-03-15)

### Added
- **Doctor diagnostics overlay** — press `D` to run `bd doctor --agent --json` and display results in a dedicated panel with severity indicators, category labels, and fix commands. Navigate with `j`/`k`, refresh with `R`.
- **Quick-action shortcuts** — `r` comment, `y` assign, `t` tag/label, `l` link/dependency. Each opens an input bar in the footer, submits via `bd` CLI, and shows a success/error toast. Bypasses the CLI discoverability gap.
- **Full-text search** — the `/` filter now searches across issue description, assignee, owner, notes, and labels — not just ID and title.
- **Inline issue editing** — press `e` to open a pre-populated edit form for the selected issue's title and priority. Tab cycles fields, `j`/`k` adjusts priority, enter saves.
- **Agent alias in roster** — Gas Town agent roster shows `AgentAlias` (e.g., `[sonnet-46]`) when available, preferring it over the raw `AgentInfo` field.
- **Zombie indicators in parade** — when a polecat's session dies but its hook is still active, the associated issue shows a ☠ indicator directly in the parade. Distinct from dead-rig orphans (💀) and suppressed when both apply.
- **Live agent output** — detail panel shows the last 15 lines of an active agent's tmux pane output in an AGENT OUTPUT section, captured via `tmux capture-pane` with ANSI stripping.
- **Superscript counts in Gas Town** — AGENTS, CONVOYS, and MAIL section headers show item counts as Unicode superscripts (e.g., AGENTS³).
- **Dual velocity sparkline** — VELOCITY section shows a 7-day created-vs-closed dual sparkline using braille characters.
- **bd version in footer** — workspace identity now includes the bd version (e.g., `mardi_gras/dolt v0.60.0`).

### Infrastructure
- **Command mocking** — exec functions converted to `var` function pointers for testability. Mock helpers (`mockRun`, `mockExecCapture`) in both `data` and `gastown` packages.
- **274 new tests** — mock-based tests for all 26 functions that shell out to `bd` or `gt`. Total test count: 532 → 850+.
- **CI hardening** — added `go vet`, coverage profiling with 55% threshold, coverage artifact upload, and `go.sum` drift check.
- **Gas Town contract tests** — embedded JSON fixtures and forward-compatibility tests for convoy, mail, costs, and comments.

## v0.11.0 (2026-03-15)

### Added
- **`--no-animations` flag** — disable confetti and header shimmer for SSH/low-bandwidth sessions. Also available as `MG_NO_ANIMATIONS=1` env var. (PR #2 by @jason-curtis)
- **`--cmd-timeout` flag** — scale external command timeouts for slow connections (default 30s, max 300s). Also available as `MG_CMD_TIMEOUT` env var. (PR #2 by @jason-curtis)
- **Multi-rig indicator** — header shows rig count when Gas Town reports multiple rigs. (PR #2 by @jason-curtis)
- **Convoy from epic** — pressing `C` on an epic auto-populates the convoy with child issues via `gt convoy create --from-epic`.
- **Workspace identity in footer** — footer shows database name and backend type from `bd context --json` (e.g., `bd list (cli) · 5s ago · mardi_gras/dolt`).

### Fixed
- bd version warning updated to reference v0.60.0+.
- Command timeout capped at 300s to prevent degenerate durations.

## v0.10.0 (2026-03-12)

### Added
- **Rig recovery confirmation dialog** — pressing `R` on a dead rig now opens a confirmation dialog showing orphaned issues and letting you choose between "Release + Re-sling" or "Release only" modes.
- **Orphan indicators** — issues assigned to dead rigs show a skull badge in the parade.
- **Recovery in command palette** — "Recover dead rigs" action available via `:` when dead rigs are detected.
- **Epic progress** — detail panel shows N/M completion progress for epic issues.
- **Pre-push hook** — `make test` and `make lint` run automatically before every `git push`.

### Changed
- CI GitHub Actions bumped to Node.js 24-compatible versions (checkout v6, setup-go v6, golangci-lint-action v9, goreleaser-action v7).
- All Go dependencies updated to latest (glamour v1.0.0, chroma v2.23, golang.org/x/net v0.52, and 10 others).

## v0.9.0 (2026-03-08)

### Added
- **Rig recovery** — detect dead rigs (0 polecats, orphaned work) and recover them via `R` key. Releases orphaned issues and optionally re-slings them to healthy polecats.
- **Dead rig detection** — problems view groups orphaned agents under dead-rig banners instead of individual zombie alerts.

## v0.8.0 (2026-03-06)

### Added
- **FIX_NEEDED polecat state** — renders in agent roster with distinct color and icon when a polecat needs manual intervention.
- **Dog agents in roster** — dog agents (reaper, compactor, etc.) render with a dog symbol in the Gas Town panel.

## v0.7.0 (2026-03-04)

### Added
- **JSON contract tests** — 19 tests verifying compatibility with `bd list --json` output format.
- **Structured JSON error handling** — parses bd v0.59.1+ structured JSON errors from stderr for clearer toast messages.
- **`bd show --current`** — header shows the currently active issue ID.

## v0.6.0 (2026-03-02)

### Added
- **Comments & timeline** — detail panel shows issue comments and activity timeline fetched via `bd comments --json`.
- **Molecule DAG rendering** — visual flow graph with parallel branching and connector lines between tiers.
- **HOP quality badges** — reputation stars, crystal/ephemeral indicators, and validator verdicts in detail panel.

## v0.5.0 (2026-02-28)

### Added
- **Vitals panel** — Dolt server health (port, PID, disk, connections, latency) and backup freshness in Gas Town dashboard.
- **Cost dashboard** — session counts, token usage, and cost breakdown per agent.
- **Activity feed** — real-time event ticker in Gas Town panel.
- **Velocity metrics** — issue flow rates and agent utilization.

## v0.4.0 (2026-02-26)

### Added
- **Gas Town panel** (`ctrl+g`) — full agent control surface with roster, convoys, and mail.
- **Sling & nudge** — dispatch issues to polecats via `gt sling`, nudge agents with `n`.
- **Mail inbox** — read, reply, compose, and archive messages between agents.
- **Convoy management** — create, land, and close delivery batches.

## v0.3.0 (2026-02-24)

### Added
- **Multi-select** — `space`/`x` to toggle, `Shift+J/K` to select and move, bulk status changes.
- **Command palette** — fuzzy-match palette via `:` or `Ctrl+K`.
- **Focus mode** — `f` to filter to assigned work and top-priority issues.
- **Issue creation** — `N` to create new issues with type, priority, and description.

## v0.2.0 (2026-02-22)

### Added
- **Detail panel** — metadata, dependencies, rich fields with markdown rendering.
- **Agent integration** — launch Claude Code or Cursor agents from the TUI.
- **tmux dispatch** — agents open in new tmux windows for multi-agent workflows.
- **Filter mode** — `/` with free text, type tokens, and priority shorthands.

## v0.1.0 (2026-02-20)

### Added
- Initial release: parade view, status changes, clipboard branch names, tmux status widget.
