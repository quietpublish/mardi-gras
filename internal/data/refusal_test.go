package data

import (
	"os/exec"
	"strings"
	"testing"
)

// consentStderr is the migration-consent refusal bd 1.4.2 printed on stderr,
// byte for byte, for `bd list --json --limit 0 --all` against a store bd 1.3.2
// created (schema v66, 8 migrations pending). It includes bd's JSON escaping
// ("-\u003e" for "->").
const consentStderr = `{
  "error": "database schema is at v66; this bd requires v74 (8 pending migration(s)), and bd no longer migrates a database without explicit consent",
  "hint": "Operator decision required: this database is at schema v66 and this bd requires v74. Migrating is ONE-WAY — bd releases built for an older schema refuse the migrated database, and whether one still has to open it is not observable from this process. Do NOT auto-run the migration or set a consent environment variable to get past this refusal: surface migrate_consent.options to the operator and let them choose.",
  "migrate_consent": {
    "current_version": 66,
    "human_decision_required": true,
    "options": [
      {
        "commands": [
          "bd migrate schema"
        ],
        "id": "migrate",
        "risk": "one-way: v66 -\u003e v74; bd releases built for an older schema refuse the migrated database",
        "when": "the operator chooses to upgrade this database, and nothing that still opens it runs a bd release built for an older schema (confirmed with the operator)"
      },
      {
        "commands": [],
        "id": "keep",
        "risk": "none to the database; this bd release refuses it until it is migrated, so keep using the release that matches it",
        "when": "something still has to open this database with a bd release built for schema v66"
      }
    ],
    "pending": 8,
    "required_version": 74,
    "severity": "blocking"
  },
  "schema_version": 1
}
`

// consentEnvelopeStderr is the same refusal in bd's BD_JSON_ENVELOPE=1 layout:
// error and hint move under "data", but the handler adds the block to the
// outer object, so migrate_consent stays at the top level.
const consentEnvelopeStderr = `{
  "data": {
    "error": "database schema is at v66; this bd requires v74 (8 pending migration(s)), and bd no longer migrates a database without explicit consent",
    "hint": "Operator decision required: surface migrate_consent.options to the operator and let them choose."
  },
  "migrate_consent": {
    "human_decision_required": true,
    "options": [
      {"commands": ["bd migrate schema"], "id": "migrate", "risk": "one-way: v66 -> v74; bd releases built for an older schema refuse the migrated database", "when": "the operator chooses to upgrade this database"},
      {"commands": [], "id": "keep", "risk": "none to the database", "when": "something still has to open this database with a bd release built for schema v66"}
    ]
  },
  "schema_version": 1
}
`

// remoteGateStderr is bd's own fixture for the remote-migrate gate's --json
// refusal on a shared server, copied verbatim from beads v1.4.2
// cmd/bd/proxied_remote_refusal_json_test.go (bluntServerJSON).
const remoteGateStderr = "{\n  \"error\": \"refusing to auto-apply 8 pending schema migrations to a remote-backed database (v66 -\\u003e v74): migrating clones independently forks the schema (#4259)\",\n  \"hint\": \"Coordination decision required: only ONE clone may migrate a shared remote; a second clone migrating independently forks the schema unrecoverably (#4259). Do NOT auto-run a migration — surface remote_migrate_gate.options to the operator and let them choose.\",\n  \"remote_migrate_gate\": {\n    \"current_version\": 66,\n    \"docs\": \"https://github.com/gastownhall/beads/blob/main/docs/getting-started/upgrading.md#remote-backed-databases-and-multiple-clones\",\n    \"expected\": \"exactly one designated clone migrates and publishes; every other clone adopts the result\",\n    \"fallback_reason\": \"shared-store\",\n    \"human_decision_required\": true,\n    \"latest_version\": 74,\n    \"observed\": \"8 pending schema migration(s) and a configured remote\",\n    \"options\": [\n      {\n        \"commands\": [\n          \"bd migrate --force\",\n          \"bd dolt push\"\n        ],\n        \"id\": \"migrate\",\n        \"risk\": \"if another clone also migrates independently, the schema forks unrecoverably (#4259)\",\n        \"when\": \"you are the single designated migrator (only ONE machine, confirmed with the operator) and no other clone has migrated yet\"\n      },\n      {\n        \"commands\": [\n          \"bd bootstrap\"\n        ],\n        \"id\": \"adopt\",\n        \"risk\": \"re-clones and replaces the local database; push or export unpushed work first or it is lost; on this shared server it also promotes the schema for every co-resident client, and clients still on an older bd will refuse the database until upgraded\",\n        \"when\": \"another machine has already migrated and pushed\"\n      }\n    ],\n    \"pending\": 8,\n    \"severity\": \"blocking\"\n  },\n  \"schema_version\": 1\n}\n"

// TestSchemaSkewHintStructuredConsent: a typed consent refusal gets bd's own
// options, not mg's prose and not bd's agent-facing hint.
func TestSchemaSkewHintStructuredConsent(t *testing.T) {
	err := wrapExitError("bd list --json", &exec.ExitError{Stderr: []byte(consentStderr)})
	got := SchemaSkewHint(err)
	for _, want := range []string{
		"Choose one:",
		"      bd migrate schema\n",
		"one-way: v66 -> v74",
		"bd release built for schema v66",
		"mg will not run any of them",
	} {
		if !strings.Contains(got, want) && !strings.Contains(flat(got), want) {
			t.Errorf("SchemaSkewHint = %q, want it to contain %q", got, want)
		}
	}
	for _, bad := range []string{"Operator decision required", "surface migrate_consent.options", "This is a Beads schema gap"} {
		if strings.Contains(got, bad) {
			t.Errorf("SchemaSkewHint = %q, must not contain %q", got, bad)
		}
	}
}

// TestSchemaSkewHintStructuredEnvelope: the envelope layout gives the same
// options, and the toast form reads the nested error instead of "{".
func TestSchemaSkewHintStructuredEnvelope(t *testing.T) {
	err := wrapExitError("bd list --json", &exec.ExitError{Stderr: []byte(consentEnvelopeStderr)})
	if want := "bd list --json: database schema is at v66; this bd requires v74"; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Error() = %q, want prefix %q", err.Error(), want)
	}
	got := SchemaSkewHint(err)
	if !strings.Contains(got, "      bd migrate schema\n") || !strings.Contains(flat(got), "built for schema v66") {
		t.Errorf("SchemaSkewHint = %q, want bd's options", got)
	}
}

// TestSchemaSkewHintStructuredRemoteGate uses bd's own fixture. Every command
// of every option is shown, one per line, unwrapped.
func TestSchemaSkewHintStructuredRemoteGate(t *testing.T) {
	err := wrapExitError("bd update", &exec.ExitError{Stderr: []byte(remoteGateStderr)})
	got := SchemaSkewHint(err)
	for _, want := range []string{"      bd migrate --force\n", "      bd dolt push\n", "      bd bootstrap\n", "forks unrecoverably", "single designated migrator"} {
		if !strings.Contains(got, want) && !strings.Contains(flat(got), want) {
			t.Errorf("SchemaSkewHint = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "Coordination decision required") {
		t.Errorf("SchemaSkewHint = %q, must not show bd's agent-facing hint", got)
	}
}

// TestSchemaSkewHintStructuredLineWidth keeps the rendered choices inside the
// width the prose hints use, except a command, which must never be wrapped.
func TestSchemaSkewHintStructuredLineWidth(t *testing.T) {
	for name, stderr := range map[string]string{"consent": consentStderr, "remote gate": remoteGateStderr} {
		got := SchemaSkewHint(wrapExitError("bd list --json", &exec.ExitError{Stderr: []byte(stderr)}))
		for _, line := range strings.Split(got, "\n") {
			if n := len([]rune(line)); n > refusalWidth && !strings.HasPrefix(line, "      bd ") {
				t.Errorf("%s: line is %d wide (> %d): %q", name, n, refusalWidth, line)
			}
		}
	}
}

// TestSchemaSkewHintStructuredStripsControlChars: bd's strings can repeat
// values a cloned repository sets, so escapes and carriage returns in them
// must not reach the terminal.
func TestSchemaSkewHintStructuredStripsControlChars(t *testing.T) {
	stderr := `{"error":"x","migrate_consent":{"options":[{"id":"migrate","when":"ok\u001b[2J\r now","commands":["bd migrate schema\u001b]0;pwned\u0007"],"risk":"r\u009bisk"}]}}`
	got := SchemaSkewHint(wrapExitError("bd list --json", &exec.ExitError{Stderr: []byte(stderr)}))
	if got == "" {
		t.Fatal("SchemaSkewHint = \"\", want the rendered options")
	}
	for _, bad := range []string{"\x1b", "\r", "\a", "\u009b"} {
		if strings.Contains(got, bad) {
			t.Errorf("SchemaSkewHint = %q, must not contain %q", got, bad)
		}
	}
}

// TestSchemaSkewHintStructuredFallsBack: JSON without usable options keeps
// mg's prose path. schema_skew (database ahead) carries no options.
func TestSchemaSkewHintStructuredFallsBack(t *testing.T) {
	skew := `{"error":"schema version mismatch: database is at v74, binary knows up to v66 (8 migrations ahead)","hint":"BD_IGNORE_SCHEMA_SKEW=1 bd <command>  or  bd --ignore-schema-skew <command>","schema_skew":{"current_version":74,"required_version":66,"delta":8},"schema_version":1}`
	if got := SchemaSkewHint(wrapExitError("bd list --json", &exec.ExitError{Stderr: []byte(skew)})); !strings.Contains(got, "Upgrade THIS bd") {
		t.Errorf("schema_skew: SchemaSkewHint = %q, want mg's database-ahead advice", got)
	}
	empty := `{"error":"database schema is at v66; this bd requires v74 (8 pending migration(s)), and bd no longer migrates a database without explicit consent","migrate_consent":{"options":[{"id":"migrate","when":" ","commands":[]}]}}`
	if got := SchemaSkewHint(wrapExitError("bd list --json", &exec.ExitError{Stderr: []byte(empty)})); !strings.Contains(got, "This is a Beads schema gap") {
		t.Errorf("empty options: SchemaSkewHint = %q, want mg's consent prose", got)
	}
}

// TestParseBdRefusalIgnoresNonRefusals covers stderr that is not a typed
// refusal at all.
func TestParseBdRefusalIgnoresNonRefusals(t *testing.T) {
	for _, stderr := range []string{"", "Error: connection refused", `{"error":"issue not found"}`, `{"error":`, `[1,2]`} {
		if r := parseBdRefusal(stderr); r != nil {
			t.Errorf("parseBdRefusal(%q) = %+v, want nil", stderr, r)
		}
	}
}

// flat collapses the wrapped hint to one line, so a phrase can be checked
// wherever the wrap happened to break it.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }
