package data

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Default timeout tiers for external command execution.
const (
	defaultTimeoutMedium = 15 * time.Second // data fetches (bd list --json)
	defaultTimeoutShort  = 5 * time.Second  // quick mutations (bd update, bd close, bd create)
)

// Runtime timeout tiers, overridable via SetCmdTimeout.
var (
	timeoutMedium = defaultTimeoutMedium
	timeoutShort  = defaultTimeoutShort
)

// SetCmdTimeout overrides data-layer timeout tiers by scaling proportionally.
// The seconds value is relative to a 30s baseline (matching gastown.SetCmdTimeout).
//
// SAFETY: Must be called during program initialization (main, before
// tea.NewProgram.Run) — never after command goroutines have started.
// Go's memory model guarantees that writes in the launching goroutine
// are visible to goroutines it subsequently spawns.
func SetCmdTimeout(seconds int) {
	if seconds <= 0 {
		return
	}
	scale := float64(seconds) / 30.0
	timeoutMedium = time.Duration(float64(defaultTimeoutMedium) * scale)
	timeoutShort = time.Duration(float64(defaultTimeoutShort) * scale)
}

// runWithTimeout executes a command with a context timeout and returns its stdout.
var runWithTimeout = func(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = bdChildEnv(name, args)
	return cmd.Output()
}

// bdChildEnv returns the child process environment. For `bd`, it pins
// `BD_JSON_ENVELOPE=0` so a user's shell setting cannot flip bd's --json
// output into the envelope form that mg does not yet parse, and pins
// `BD_DOLT_AUTO_COMMIT=off` for read-only subcommands so each query does
// not fire a no-op `dolt_commit()` that costs a fresh connection per call
// (mirrors gt's `bdReadOnlyEnv` pattern from GH#3596).
//
// Read-only subcommands also get `BD_DISABLE_METRICS=1`. bd 1.3.0+ queues a
// usage event per invocation, and mg's background reads (the reload poll,
// journal probes, detail fetches) are machine polling, not someone using bd:
// tens of thousands of events a day that skew bd's usage data and fill the
// user's event queue. Writes mg makes on the user's behalf keep the user's
// own metrics setting. For other commands it returns nil (inherits parent
// env).
//
// Beads v2.0 will default to envelope mode; that's the migration window for
// mg to handle both shapes. Until then, pin legacy.
func bdChildEnv(name string, args []string) []string {
	if name != "bd" {
		return nil
	}
	readOnly := bdReadOnlyArgs(args)
	env := os.Environ()
	// Drop any inherited copies of the keys we manage, then re-pin them.
	filtered := env[:0]
	for _, kv := range env {
		if strings.HasPrefix(kv, "BD_JSON_ENVELOPE=") {
			continue
		}
		if readOnly && (strings.HasPrefix(kv, "BD_DOLT_AUTO_COMMIT=") || strings.HasPrefix(kv, "BD_DISABLE_METRICS=")) {
			continue
		}
		filtered = append(filtered, kv)
	}
	filtered = append(filtered, "BD_JSON_ENVELOPE=0")
	if readOnly {
		filtered = append(filtered, "BD_DOLT_AUTO_COMMIT=off", "BD_DISABLE_METRICS=1")
	}
	return filtered
}

// bdReadOnlyArgs reports whether the given `bd` arg list invokes a
// read-only subcommand (list, show, context, doctor, --version, plain
// `ready`, `prune --dry-run`, `events tail`, or `config get`). Used to opt
// into BD_DOLT_AUTO_COMMIT=off without affecting mutating commands.
func bdReadOnlyArgs(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "list", "show", "context", "doctor", "comments", "--version", "version":
		// `comments` is the read form; `comments add` is a mutation (handled
		// by separate AddComment path, which calls runWithTimeout with the
		// `add` subcommand and is therefore not classified here as read-only).
		if args[0] == "comments" && len(args) > 1 && args[1] == "add" {
			return false
		}
		return true
	case "ready":
		// `bd ready` is read-only; `bd ready --claim` mutates.
		for _, a := range args {
			if a == "--claim" {
				return false
			}
		}
		return true
	case "events":
		// `bd events tail` reads the journal; `bd events prune` deletes from it.
		return len(args) > 1 && args[1] == "tail"
	case "config":
		// `bd config get` reads; `bd config set` writes .beads/config.yaml.
		return len(args) > 1 && args[1] == "get"
	case "prune":
		// `bd prune --dry-run` is read-only; `bd prune --force` mutates.
		for _, a := range args {
			if a == "--dry-run" {
				return true
			}
		}
		return false
	}
	return false
}

// bdStderrError represents a structured JSON error from bd's stderr.
type bdStderrError struct {
	Error   string `json:"error"`
	Details []struct {
		Field   string `json:"field,omitempty"`
		Message string `json:"message,omitempty"`
	} `json:"details,omitempty"`
	// Data holds the error in bd's BD_JSON_ENVELOPE=1 layout, which nests it
	// as {"schema_version": N, "data": {"error": ...}}. bd says --json moves to
	// that layout in v2.0. Without this, an envelope error reached the toast as
	// its first raw line, "{".
	Data *bdStderrError `json:"data,omitempty"`
}

// parseBdStderr extracts a human-readable error message from bd's stderr output.
// bd v0.59.1+ emits structured JSON on stderr when --json is active.
// Falls back to raw text for older versions or non-JSON errors.
func parseBdStderr(stderr []byte) string {
	trimmed := strings.TrimSpace(string(stderr))
	if trimmed == "" {
		return ""
	}

	// Try structured JSON parse first
	var bdErr bdStderrError
	parsed := json.Unmarshal(stderr, &bdErr) == nil
	if parsed && bdErr.Error == "" && bdErr.Data != nil {
		bdErr = *bdErr.Data
	}
	if parsed && bdErr.Error != "" {
		var b strings.Builder
		b.WriteString(bdErr.Error)
		for _, d := range bdErr.Details {
			if d.Message != "" {
				b.WriteString(": ")
				b.WriteString(d.Message)
			}
		}
		return sanitizeErrMsg(b.String())
	}

	// Fall back to raw text (strip common prefixes)
	msg := trimmed
	msg = strings.TrimPrefix(msg, "Error: ")
	msg = strings.TrimPrefix(msg, "error: ")
	// Take first line only for toast display
	if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
		msg = msg[:idx]
	}
	return sanitizeErrMsg(msg)
}

// sanitizeErrMsg scrubs absolute paths and truncates an error message
// for safe display in toast notifications.
func sanitizeErrMsg(msg string) string {
	msg = scrubPaths(msg)
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}
	return msg
}

// scrubPaths replaces absolute filesystem paths (/a/b/c) with .../basename
// to avoid leaking directory structure in user-visible error messages.
func scrubPaths(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		// Preserve trailing punctuation attached to the path
		clean := strings.TrimRight(w, ":),;")
		if len(clean) < 3 || clean[0] != '/' || strings.Count(clean, "/") < 2 {
			continue
		}
		if last := strings.LastIndex(clean, "/"); last > 0 {
			words[i] = ".../" + clean[last+1:] + w[len(clean):]
		}
	}
	return strings.Join(words, " ")
}

// accidentalSkewSchema is the schema version the accidental bd v1.2.0/v1.2.1
// releases migrate a database to (v53 → v65). A database sitting at exactly
// this version is the one case that wants a cursor ROLLBACK; anything higher is
// a legitimate migration and wants the lagging binaries upgraded FORWARD.
const accidentalSkewSchema = 65

// schemaSkewVersionRe extracts the database's schema version from bd's mismatch
// message, e.g. "database is at v65, binary knows up to v53".
var schemaSkewVersionRe = regexp.MustCompile(`database is at v(\d+)`)

// migrateConsentRe extracts both schema versions from bd's migration-consent
// refusal. bd words it two ways: the error and --json refusal ("database schema
// is at v66; this bd requires v69") and the operator text ("This database is at
// schema v66; this bd release uses schema v69").
var migrateConsentRe = regexp.MustCompile(`(?i)database (?:schema )?is at (?:schema )?v(\d+); this bd (?:requires|release uses schema) v(\d+)`)

// schemaBehindRe extracts both schema versions from bd's read-only-open refusal
// of a database BEHIND the binary ("schema version mismatch: database is at
// v66, binary expects v74; ..."). It shares the "schema version mismatch"
// prefix with the database-AHEAD refusal, which bd words "binary knows up to"
// instead, so "binary expects" is what tells the two directions apart.
var schemaBehindRe = regexp.MustCompile(`(?i)database is at v(\d+), binary expects v(\d+)`)

// migrateConsentHint covers the direction SchemaSkewHint's other cases do not:
// the bd binary is NEWER than the database, and bd (from the release after
// v1.3.x) no longer migrates a database without explicit consent. In embedded
// mode it refuses reads too, so mg cannot even load. The remedy is a choice
// only the operator can make, because the migration is one-way, so this lays
// out both options and runs neither. It deliberately does not mention bd's
// consent environment variable: bd keeps that out of its own refusal so that
// nothing scripts its way past the decision.
func migrateConsentHint(msg string) string {
	lower := strings.ToLower(msg)
	m := migrateConsentRe.FindStringSubmatch(msg)
	if m == nil {
		m = schemaBehindRe.FindStringSubmatch(msg)
	}
	if m == nil && !strings.Contains(lower, "without explicit consent") {
		return ""
	}
	dbV, binV := "an older schema", "a newer one"
	if m != nil {
		dbV, binV = "schema v"+m[1], "v"+m[2]
	}
	return "This is a Beads schema gap, not a connection problem — this bd is NEWER\n" +
		"than the database (" + dbV + ", this bd uses " + binV + "), and bd no longer\n" +
		"upgrades a database without your consent. mg will not do it for you.\n\n" +
		"Choose one:\n\n" +
		"  • Upgrade the database: run `bd migrate schema` in this workspace. It is\n" +
		"    ONE-WAY — bd releases built for the older schema cannot open it again,\n" +
		"    so first upgrade every other bd install, clone and agent sharing it.\n" +
		"  • Keep the database as it is: use the bd release that matches its schema\n" +
		"    (the one the rest of your setup runs) instead of this one.\n"
}

// gatewaySchemaHint covers the same direction as migrateConsentHint (bd NEWER
// than the database) for a database a gateway server serves. The gateway owns
// that schema and bd never migrates it, so `bd migrate schema` is not an
// option: the upgrade is the server administrator's to make. bd's wording
// carries no consent phrase, only "schema version mismatch", so without this
// case the message falls through to the database-AHEAD advice and tells the
// user to upgrade a bd that is already the newer side.
func gatewaySchemaHint(msg string) string {
	if !strings.Contains(strings.ToLower(msg), "gateway server owns") {
		return ""
	}
	dbV, binV := "an older schema", "a newer one"
	if m := schemaBehindRe.FindStringSubmatch(msg); m != nil {
		dbV, binV = "schema v"+m[1], "v"+m[2]
	}
	return "This is a Beads schema gap, not a connection problem — this bd is NEWER\n" +
		"than the database (" + dbV + ", this bd uses " + binV + "). A gateway server\n" +
		"serves this database and owns its schema, so neither bd nor mg upgrades it.\n\n" +
		"Choose one:\n\n" +
		"  • Ask the gateway server's administrator to upgrade the database.\n" +
		"  • Keep using the bd release that matches its schema instead of this one.\n"
}

// proxiedRemoteSchemaHint covers the same direction as migrateConsentHint (bd
// NEWER than the database) for a proxied-server workspace whose database syncs
// with a Dolt remote, from bd 1.4.0. There the plain `bd migrate schema`
// refuses, and the real risk is a second clone migrating the same remote on its
// own, which forks the schema for good (beads #4259). bd's wording also carries
// "without explicit consent", so this must run before migrateConsentHint, whose
// advice is exactly the command bd says refuses here. Its remedy follows bd's
// own refusal and the 1.4.0 release notes, and names no adopt command, because
// in this mode bd has none.
func proxiedRemoteSchemaHint(msg string) string {
	lower := strings.ToLower(msg)
	if !strings.Contains(lower, "proxied-server workspace") || !strings.Contains(lower, "syncs with a dolt remote") {
		return ""
	}
	dbV, binV, keepV := "an older schema", "a newer one", "its schema"
	if m := schemaBehindRe.FindStringSubmatch(msg); m != nil {
		dbV, binV, keepV = "schema v"+m[1], "v"+m[2], "schema v"+m[1]
	}
	return "This is a Beads schema gap, not a connection problem — this bd is NEWER\n" +
		"than the database (" + dbV + ", this bd uses " + binV + "). This proxied-server\n" +
		"workspace's database syncs with a Dolt remote that other clones share, so\n" +
		"the plain `bd migrate schema` refuses here. mg will not migrate it for you.\n\n" +
		"Choose one:\n\n" +
		"  • Upgrade the database from ONE clone only. Check with every other clone\n" +
		"    of that remote first: if two migrate on their own, the schema forks\n" +
		"    for good, and no bd command can adopt a remote another clone already\n" +
		"    migrated. Then, with the bd proxy's library clients stopped, run\n" +
		"    `bd migrate schema --force` on that one clone. It is ONE-WAY. The\n" +
		"    beads 1.4.0 release notes (Known issues) cover the other clones.\n" +
		"  • Keep the database as it is: use the bd release that matches " + keepV + "\n" +
		"    (the one the rest of your setup runs) instead of this one.\n"
}

// SchemaSkewHint returns remediation text when err carries one of bd's
// schema-version refusals, or "" for any other failure. It reads bd's full
// stderr when err came from wrapExitError (see hintText), not just the short
// message a toast shows.
//
// When bd sent a typed refusal with options (bd 1.4+ under --json; see
// bdRefusal), the hint is bd's own options and nothing below runs. The prose
// below is for refusals bd still sends as text (SchemaBehindError, including
// the proxied and gateway wordings), for schema_skew, which has no options,
// and for older bd.
//
// A newer bd refusing an older database gets its own advice:
// proxiedRemoteSchemaHint, gatewaySchemaHint or migrateConsentHint, in that
// order, most specific first. They all run before the checks below, because
// bd's read-only refusal in that direction also starts "schema version
// mismatch". The rest of this comment is about the opposite direction, where
// the database is AHEAD.
//
// Two different causes produce this error and they want OPPOSITE remedies, so
// the hint keys on the database version bd reports:
//
//   - v65 — the accidental bd v1.2.0/v1.2.1 releases, which migrate v53 → v65
//     without release testing. The database is the problem: roll the cursor back.
//   - v66+ — a legitimate migration (bd v1.3.0 moves v53 → v66 on first run).
//     The database is fine and the BINARY is stale: upgrade the lagging clients.
//
// Telling a v1.3.0 fleet to roll its schema back would corrupt a healthy
// upgrade, which is why this is not one generic message.
func SchemaSkewHint(err error) string {
	if err == nil {
		return ""
	}
	// bd's own options beat mg's rewording of them whenever bd sent them.
	if r := refusalFrom(err); r != nil {
		return renderRefusal(r)
	}
	text := hintText(err)
	if hint := proxiedRemoteSchemaHint(text); hint != "" {
		return hint
	}
	if hint := gatewaySchemaHint(text); hint != "" {
		return hint
	}
	if hint := migrateConsentHint(text); hint != "" {
		return hint
	}
	if !strings.Contains(strings.ToLower(text), "schema version mismatch") {
		return ""
	}

	const preamble = "This is a Beads schema skew, not a connection problem — the database is\n" +
		"ahead of the bd binary reading it.\n\n"
	const stopgap = "\nNeed bd right now? BD_IGNORE_SCHEMA_SKEW=1 is a documented stopgap.\n"

	const rollback = "Cause: bd v1.2.0 or v1.2.1 (both published by accident, untested) migrated\n" +
		"this database from schema v53 to v65.\n\n" +
		"  1. Upgrade every bd install/clone to v1.2.2+ FIRST — a leftover v1.2.1\n" +
		"     binary will silently re-migrate the database.\n" +
		"  2. Roll the schema cursor back per docs/RECOVERY-1.2.1.md in the beads repo:\n" +
		"     https://github.com/gastownhall/beads/blob/v1.2.2/docs/RECOVERY-1.2.1.md\n"

	const upgradeForward = "Cause: this database has been migrated by a NEWER bd than the one running\n" +
		"here — bd v1.3.0 moves the schema v53 → v66 on first use. The database is\n" +
		"fine; this binary is behind.\n\n" +
		"  1. Upgrade THIS bd to match the newest one touching the store.\n" +
		"  2. Upgrade every other install/clone sharing it — bd's forward skew guard\n" +
		"     means a mixed-version fleet is a broken fleet.\n\n" +
		"Do NOT roll the schema cursor back: that recovery is for the accidental\n" +
		"v1.2.0/v1.2.1 releases (which land at v65), not for a healthy upgrade.\n"

	// An unparseable version keeps both remedies on screen rather than guessing.
	const ambiguous = "Two different causes produce this, and they want opposite fixes:\n\n" +
		"  • Database at v65 — the accidental bd v1.2.0/v1.2.1 releases migrated it.\n" +
		"    Upgrade every install to v1.2.2+, then roll the cursor back per\n" +
		"    https://github.com/gastownhall/beads/blob/v1.2.2/docs/RECOVERY-1.2.1.md\n" +
		"  • Database at v66 or higher — a newer bd (v1.3.0+) migrated it legitimately.\n" +
		"    Upgrade this bd and every clone sharing the store. Do NOT roll back.\n\n" +
		"Check the version in the message above to tell which applies.\n"

	m := schemaSkewVersionRe.FindStringSubmatch(text)
	if len(m) != 2 {
		return preamble + ambiguous + stopgap
	}
	dbVersion, convErr := strconv.Atoi(m[1])
	if convErr != nil {
		return preamble + ambiguous + stopgap
	}
	if dbVersion == accidentalSkewSchema {
		return preamble + rollback + stopgap
	}
	return preamble + upgradeForward + stopgap
}

// wrapExitError extracts a readable error from an exec.ExitError's stderr,
// using parseBdStderr for structured JSON when available. Returns the original
// error unchanged if it's not an ExitError or has no stderr.
func wrapExitError(prefix string, err error) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return err
	}
	msg := parseBdStderr(exitErr.Stderr)
	if msg != "" {
		return &bdError{msg: prefix + ": " + msg, stderr: string(exitErr.Stderr)}
	}
	return err
}

// wrapWriteError is wrapExitError for a write run under --json. bd 1.4 is not
// consistent about where that error goes: update writes it to stderr, after a
// plain line, but close, label add, dep add and comments add write it to
// stdout and leave stderr empty. So stderr is read first and stdout second.
func wrapWriteError(prefix string, stdout []byte, err error) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return err
	}
	if msg := parseBdStderr(exitErr.Stderr); msg != "" {
		return &bdError{msg: prefix + ": " + msg, stderr: string(exitErr.Stderr)}
	}
	if msg := parseBdStderr(stdout); msg != "" {
		return &bdError{msg: prefix + ": " + msg, stderr: string(stdout)}
	}
	return err
}

// bdError is what wrapExitError returns. Error() is the short form a toast can
// show: the first line of bd's stderr, cut to 200 characters. stderr keeps all
// of it, because bd's refusals put the deciding words late. The proxied-server
// schema refusal says why the plain migrate command refuses only after the
// 200-character mark, so a hint that read Error() would never see it.
//
// It deliberately has no Unwrap: callers that need the *exec.ExitError (exit
// codes) already read it from the error they passed in, and exposing it here
// would change what errors.As finds on every wrapped bd failure.
type bdError struct {
	msg    string
	stderr string
}

func (e *bdError) Error() string { return e.msg }

// hintText is the text SchemaSkewHint matches against: err's message plus, for
// a wrapped bd failure, bd's complete stderr. The message comes first, so every
// pattern still finds what it found in the short form; the stderr adds only
// what the cut dropped.
func hintText(err error) string {
	text := err.Error()
	var be *bdError
	if errors.As(err, &be) && be.stderr != "" {
		text += "\n" + be.stderr
	}
	return text
}
