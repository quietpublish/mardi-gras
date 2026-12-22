package data

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// bdRefusal is one of bd's typed refusals: a decision bd will not make for the
// caller, printed as JSON on stderr under --json (bd 1.4+). bd lists the
// choices itself, each with when it applies, the commands it takes and its
// risk, so mg shows those instead of writing its own advice. That advice had
// to be patched for every new wording bd shipped (#162, #175, #182).
//
// Two kinds carry options today: migrate_consent (bd newer than the database;
// reachable from mg's startup read) and remote_migrate_gate (a migration that
// could fork a shared remote; bd raises it only on writes). bd's other schema
// refusals, schema_skew and SchemaBehindError, carry no options, so they keep
// mg's prose hints in SchemaSkewHint.
//
// No refusal comes at all from a store where bd runs its own local Dolt
// server: bd 1.4.2 migrates those on the first read without asking, so mg's
// startup bd list can migrate one with nothing to show (README, "Upgrading
// bd?").
type bdRefusal struct {
	Kind    string
	Options []bdRefusalOption
}

// bdRefusalOption is one entry of a refusal's options array, as bd emits it.
type bdRefusalOption struct {
	ID       string   `json:"id"`
	When     string   `json:"when"`
	Commands []string `json:"commands"`
	Risk     string   `json:"risk"`
}

type bdRefusalBlock struct {
	Options []bdRefusalOption `json:"options"`
}

// bdRefusalJSON is the part of bd's JSON error mg reads for a refusal. The
// blocks sit at the top level in both of bd's layouts: in the
// BD_JSON_ENVELOPE=1 layout bd moves error and hint under "data" but adds the
// block to the outer object (cmd/bd migrate_consent.go, remote_migrate_gate.go
// in v1.4.2). The top-level "hint" is deliberately not read: bd writes it for
// agents ("surface migrate_consent.options to the operator"), not for people.
type bdRefusalJSON struct {
	MigrateConsent    *bdRefusalBlock `json:"migrate_consent"`
	RemoteMigrateGate *bdRefusalBlock `json:"remote_migrate_gate"`
}

// parseBdRefusal returns the typed refusal in bd's stderr, or nil when there is
// none: text output, an older bd, a JSON error without a block, or a block
// whose options are all empty.
func parseBdRefusal(stderr string) *bdRefusal {
	var raw bdRefusalJSON
	if json.Unmarshal([]byte(strings.TrimSpace(stderr)), &raw) != nil {
		return nil
	}
	for _, c := range []struct {
		kind  string
		block *bdRefusalBlock
	}{
		{"migrate_consent", raw.MigrateConsent},
		{"remote_migrate_gate", raw.RemoteMigrateGate},
	} {
		if c.block == nil {
			continue
		}
		var opts []bdRefusalOption
		for _, o := range c.block.Options {
			if strings.TrimSpace(o.When) != "" || len(o.Commands) > 0 {
				opts = append(opts, o)
			}
		}
		if len(opts) > 0 {
			return &bdRefusal{Kind: c.kind, Options: opts}
		}
	}
	return nil
}

// refusalFrom returns the typed refusal carried by err, if err is a wrapped bd
// failure whose stderr holds one.
func refusalFrom(err error) *bdRefusal {
	var be *bdError
	if !errors.As(err, &be) {
		return nil
	}
	return parseBdRefusal(be.stderr)
}

// refusalWidth is the column the rendered choices wrap at, matching the
// hand-written hints beside it.
const refusalWidth = 76

// renderRefusal lays out bd's options as the choice list mg's prose hints use.
// It does not repeat bd's error: mg prints that on the line above.
func renderRefusal(r *bdRefusal) string {
	var b strings.Builder
	b.WriteString("bd stopped here because the next step is a decision only you can make.\n")
	b.WriteString("These are bd's own options. mg will not run any of them for you.\n\n")
	b.WriteString("Choose one:\n\n")
	for _, o := range r.Options {
		if when := printableField(o.When); when != "" {
			b.WriteString(wrapIndented("If "+when+":", "  • ", "    "))
		} else {
			b.WriteString("  •\n")
		}
		for _, c := range o.Commands {
			if c = printableField(c); c != "" {
				// A command is never wrapped: a broken line would not paste.
				b.WriteString("      " + c + "\n")
			}
		}
		if risk := printableField(o.Risk); risk != "" {
			b.WriteString(wrapIndented("Risk: "+risk, "    ", "    "))
		}
	}
	return b.String()
}

// wrapIndented word-wraps text to refusalWidth, starting the first line with
// first and every later line with rest.
func wrapIndented(text, first, rest string) string {
	wrapped := ansi.Wordwrap(text, refusalWidth-ansi.StringWidth(rest), " ")
	lines := strings.Split(wrapped, "\n")
	var b strings.Builder
	for i, line := range lines {
		if i == 0 {
			b.WriteString(first)
		} else {
			b.WriteString(rest)
		}
		b.WriteString(strings.TrimRight(line, " "))
		b.WriteString("\n")
	}
	return b.String()
}

// printableField makes one of bd's JSON strings safe to print on a terminal as
// a single line. bd strips control characters from its own text output for the
// same reason (remedy.PrintedText): a value can repeat something a cloned
// repository sets, and an escape or carriage return in it would redraw the
// line, and the advice beside it, that the user reads. Control characters
// become spaces, and runs of whitespace collapse to one.
func printableField(s string) string {
	mapped := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(mapped), " ")
}
