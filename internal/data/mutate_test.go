package data

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestBranchName(t *testing.T) {
	tests := []struct {
		name     string
		issue    Issue
		expected string
	}{
		{
			name:     "Bug issue",
			issue:    Issue{ID: "bd-a1b2", Title: "Fix login token expiry", IssueType: TypeBug},
			expected: "fix/bd-a1b2-fix-login-token-expiry",
		},
		{
			name:     "Feature issue",
			issue:    Issue{ID: "bd-c3d4", Title: "Add search feature", IssueType: TypeFeature},
			expected: "feat/bd-c3d4-add-search-feature",
		},
		{
			name:     "Task issue",
			issue:    Issue{ID: "bd-e5f6", Title: "Update documentation", IssueType: TypeTask},
			expected: "task/bd-e5f6-update-documentation",
		},
		{
			name:     "Chore issue",
			issue:    Issue{ID: "bd-g7h8", Title: "Clean up CI config", IssueType: TypeChore},
			expected: "chore/bd-g7h8-clean-up-ci-config",
		},
		{
			name:     "Special characters stripped",
			issue:    Issue{ID: "bd-i9j0", Title: "Handle @mentions & #tags (v2)", IssueType: TypeFeature},
			expected: "feat/bd-i9j0-handle-mentions-tags-v2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BranchName(tt.issue)
			if got != tt.expected {
				t.Errorf("BranchName() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestSlugify(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Hello World", "hello-world"},
		{"Fix login/auth bug", "fix-login-auth-bug"},
		{"UPPER CASE", "upper-case"},
		{"   spaces   ", "spaces"},
		{"no-change", "no-change"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := slugify(tt.input)
			if got != tt.expected {
				t.Errorf("slugify(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

func TestSetStatusArgs(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	err := SetStatus("mg-42", "", StatusInProgress)
	if err != nil {
		t.Fatalf("SetStatus() error = %v", err)
	}
	args := (*calls)[0]
	// No known prior status, so no guard: bd update mg-42 --status=in_progress
	if len(args) != 4 || args[0] != "bd" || args[1] != "update" || args[2] != "mg-42" || args[3] != "--status=in_progress" {
		t.Errorf("args = %v", args)
	}
}

func TestSetStatusGuardedArgs(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	if err := SetStatus("mg-42", StatusOpen, StatusInProgress); err != nil {
		t.Fatalf("SetStatus() error = %v", err)
	}
	want := "bd update mg-42 --status=in_progress --if-status=open"
	if got := strings.Join((*calls)[0], " "); got != want {
		t.Errorf("ran %q, want %q", got, want)
	}
}

// bdExit produces a real *exec.ExitError carrying stderr and an exit code,
// the shape runWithTimeout returns when bd fails.
func bdExit(t *testing.T, code int, stderr string) error {
	t.Helper()
	// A constant script with the values as positional arguments, so nothing
	// is spliced into the shell source.
	_, err := exec.Command("sh", "-c", `printf '%s\n' "$1" >&2; exit "$2"`, "sh", stderr, strconv.Itoa(code)).Output()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != code {
		t.Fatalf("bdExit: got %v, want an ExitError with code %d", err, code)
	}
	return err
}

// A guard mismatch (bd exit 13) must come back as ErrChangedElsewhere with bd's
// reason, and must not fall back to the unguarded write, which would overwrite
// the change the guard just caught.
func TestGuardedUpdateMismatch(t *testing.T) {
	t.Cleanup(func() { casGuardsUnsupported.Store(false) })
	calls, restore := mockRunGuarded(bdExit(t, 13, `Error updating mg-42: status mismatch: mg-42 has status "closed", expected "open"`))
	defer restore()

	err := SetStatus("mg-42", StatusOpen, StatusInProgress)
	if !errors.Is(err, ErrChangedElsewhere) {
		t.Fatalf("err = %v, want ErrChangedElsewhere", err)
	}
	if !strings.Contains(err.Error(), `has status "closed"`) {
		t.Errorf("err = %q, want bd's mismatch reason", err)
	}
	if guarded, plain := split(*calls); len(guarded) != 1 || len(plain) != 0 {
		t.Errorf("ran %v then %v, want the guarded write only", guarded, plain)
	}
	if casGuardsUnsupported.Load() {
		t.Error("a mismatch must not latch the guards off")
	}
}

// bd before v1.3.0 rejects the guard flags. mg then writes unguarded, as it
// always did, and stops probing for the rest of the process.
func TestGuardedUpdateFallsBackOnOldBd(t *testing.T) {
	t.Cleanup(func() { casGuardsUnsupported.Store(false) })
	calls, restore := mockRunGuarded(bdExit(t, 1, "Error: unknown flag: --if-assignee"))
	defer restore()

	for range 2 {
		if err := SetAssignee("mg-42", "", "alice"); err != nil {
			t.Fatalf("SetAssignee() = %v, want the unguarded fallback to succeed", err)
		}
	}
	guarded, plain := split(*calls)
	if len(guarded) != 1 {
		t.Errorf("guarded probes = %d, want 1 (latched after the first)", len(guarded))
	}
	want := "bd update mg-42 --assignee=alice"
	if len(plain) != 2 || strings.Join(plain[1], " ") != want {
		t.Errorf("unguarded writes = %v, want two of %q", plain, want)
	}
}

// Any other failure is reported as is, without a second, unguarded attempt.
func TestGuardedUpdateOtherFailure(t *testing.T) {
	t.Cleanup(func() { casGuardsUnsupported.Store(false) })
	calls, restore := mockRunGuarded(bdExit(t, 1, "Error: issue mg-42 not found"))
	defer restore()

	err := SetAssignee("mg-42", "", "alice")
	if err == nil || errors.Is(err, ErrChangedElsewhere) || !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %v, want bd's not-found error", err)
	}
	if _, plain := split(*calls); len(plain) != 0 {
		t.Errorf("ran %v, want no unguarded retry", plain)
	}
}

func TestClaimIssueArgs(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	err := ClaimIssue("mg-42")
	if err != nil {
		t.Fatalf("ClaimIssue() error = %v", err)
	}
	args := (*calls)[0]
	// Should be: bd update mg-42 --claim
	if len(args) != 4 || args[1] != "update" || args[2] != "mg-42" || args[3] != "--claim" {
		t.Errorf("args = %v", args)
	}
}

func TestCloseIssueArgs(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	err := CloseIssue("mg-42")
	if err != nil {
		t.Fatalf("CloseIssue() error = %v", err)
	}
	args := (*calls)[0]
	// Should be: bd close mg-42
	if len(args) != 3 || args[0] != "bd" || args[1] != "close" || args[2] != "mg-42" {
		t.Errorf("args = %v", args)
	}
}

func TestCloseAndClaimNextArgsAndParse(t *testing.T) {
	calls, restore := mockRunCapture([]byte(`{"claimed":{"id":"mg-99"},"closed":[{"id":"mg-42"}]}`), nil)
	defer restore()

	claimedID, err := CloseAndClaimNext("mg-42")
	if err != nil {
		t.Fatalf("CloseAndClaimNext() error = %v", err)
	}
	if claimedID != "mg-99" {
		t.Fatalf("claimedID = %q, want %q", claimedID, "mg-99")
	}

	args := (*calls)[0]
	if len(args) != 5 || args[0] != "bd" || args[1] != "close" || args[2] != "--claim-next" || args[3] != "--json" || args[4] != "mg-42" {
		t.Errorf("args = %v", args)
	}
}

func TestCloseAndClaimNextNoClaimedIssue(t *testing.T) {
	defer mockRun([]byte(`{"claimed":null,"closed":[{"id":"mg-42"}]}`), nil)()

	claimedID, err := CloseAndClaimNext("mg-42")
	if err != nil {
		t.Fatalf("CloseAndClaimNext() error = %v", err)
	}
	if claimedID != "" {
		t.Fatalf("claimedID = %q, want empty string", claimedID)
	}
}

func TestCloseAndClaimNextParseError(t *testing.T) {
	defer mockRun([]byte(`{bad json`), nil)()

	_, err := CloseAndClaimNext("mg-42")
	if err == nil {
		t.Fatal("expected parse error, got nil")
	}
}

func TestCloseAndClaimNextExecError(t *testing.T) {
	defer mockRun(nil, errors.New("bd not found"))()

	_, err := CloseAndClaimNext("mg-42")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestClaimNextReadyArgsAndParse(t *testing.T) {
	calls, restore := mockRunCapture([]byte(`[{"id":"mg-77","title":"Make the parade roll faster"}]`), nil)
	defer restore()

	issue, err := ClaimNextReady()
	if err != nil {
		t.Fatalf("ClaimNextReady() error = %v", err)
	}
	if issue == nil || issue.ID != "mg-77" || issue.Title != "Make the parade roll faster" {
		t.Fatalf("issue = %+v, want mg-77 with title", issue)
	}

	args := (*calls)[0]
	if len(args) != 4 || args[0] != "bd" || args[1] != "ready" || args[2] != "--claim" || args[3] != "--json" {
		t.Errorf("args = %v", args)
	}
}

func TestClaimNextReadyEmpty(t *testing.T) {
	defer mockRun([]byte(`[]`), nil)()

	issue, err := ClaimNextReady()
	if err != nil {
		t.Fatalf("ClaimNextReady() error = %v", err)
	}
	if issue != nil {
		t.Fatalf("issue = %+v, want nil", issue)
	}
}

func TestClaimNextReadyExecError(t *testing.T) {
	defer mockRun(nil, errors.New("unknown flag: --claim"))()

	_, err := ClaimNextReady()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestSetPriorityArgs(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	err := SetPriority("mg-42", PriorityHigh)
	if err != nil {
		t.Fatalf("SetPriority() error = %v", err)
	}
	args := (*calls)[0]
	// Should be: bd update mg-42 --priority=1
	if len(args) != 4 || args[3] != "--priority=1" {
		t.Errorf("args = %v", args)
	}
}

func TestCreateIssueHappy(t *testing.T) {
	defer mockRun([]byte("mg-99\n"), nil)()
	id, err := CreateIssue("New feature", TypeFeature, PriorityMedium)
	if err != nil {
		t.Fatalf("CreateIssue() error = %v", err)
	}
	if id != "mg-99" {
		t.Errorf("ID = %q, want mg-99", id)
	}
}

func TestCreateIssueExecError(t *testing.T) {
	defer mockRun(nil, errors.New("database locked"))()
	_, err := CreateIssue("New feature", TypeFeature, PriorityMedium)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- AddComment tests ---

func TestAddCommentArgs(t *testing.T) {
	calls, restore := mockRunCapture([]byte("ok\n"), nil)
	defer restore()
	err := AddComment("mg-42", "Fixed the auth bug")
	if err != nil {
		t.Fatalf("AddComment() error = %v", err)
	}
	args := (*calls)[0]
	// Should be: bd comments add mg-42 -- "Fixed the auth bug"
	if len(args) != 6 || args[0] != "bd" || args[1] != "comments" || args[2] != "add" || args[3] != "mg-42" || args[4] != "--" || args[5] != "Fixed the auth bug" {
		t.Errorf("args = %v", args)
	}
}

func TestAddCommentExecError(t *testing.T) {
	defer mockRun(nil, errors.New("bd not found"))()
	err := AddComment("mg-42", "comment")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestAddNoteArgs(t *testing.T) {
	calls, restore := mockRunCapture([]byte("ok\n"), nil)
	defer restore()

	err := AddNote("mg-42", "Remember to backfill fixtures")
	if err != nil {
		t.Fatalf("AddNote() error = %v", err)
	}

	args := (*calls)[0]
	if len(args) != 5 || args[0] != "bd" || args[1] != "note" || args[2] != "mg-42" || args[3] != "--" || args[4] != "Remember to backfill fixtures" {
		t.Errorf("args = %v", args)
	}
}

func TestAddNoteExecError(t *testing.T) {
	defer mockRun(nil, errors.New("bd not found"))()

	err := AddNote("mg-42", "note")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- SetAssignee tests ---

func TestSetAssigneeArgs(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	err := SetAssignee("mg-42", "", "alice")
	if err != nil {
		t.Fatalf("SetAssignee() error = %v", err)
	}
	// Always guarded; an empty --if-assignee means "expected unassigned".
	want := "bd update mg-42 --assignee=alice --if-assignee="
	if got := strings.Join((*calls)[0], " "); got != want {
		t.Errorf("ran %q, want %q", got, want)
	}
}

func TestSetAssigneeError(t *testing.T) {
	restore := mockRun(nil, errors.New("not found"))
	defer restore()
	err := SetAssignee("mg-42", "", "alice")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- AddLabel tests ---

func TestAddLabelArgs(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	err := AddLabel("mg-42", "backend")
	if err != nil {
		t.Fatalf("AddLabel() error = %v", err)
	}
	args := (*calls)[0]
	// Should be: bd label add mg-42 -- backend
	if len(args) != 6 || args[0] != "bd" || args[1] != "label" || args[2] != "add" || args[3] != "mg-42" || args[4] != "--" || args[5] != "backend" {
		t.Errorf("args = %v", args)
	}
}

func TestAddLabelError(t *testing.T) {
	_, restore := mockExecCapture(errors.New("not found"))
	defer restore()
	err := AddLabel("mg-42", "backend")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- AddDependency tests ---

func TestAddDependencyArgs(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	err := AddDependency("mg-42", "mg-10")
	if err != nil {
		t.Fatalf("AddDependency() error = %v", err)
	}
	args := (*calls)[0]
	// Should be: bd dep add mg-42 -- mg-10
	if len(args) != 6 || args[0] != "bd" || args[1] != "dep" || args[2] != "add" || args[3] != "mg-42" || args[4] != "--" || args[5] != "mg-10" {
		t.Errorf("args = %v", args)
	}
}

func TestAddDependencyError(t *testing.T) {
	_, restore := mockExecCapture(errors.New("not found"))
	defer restore()
	err := AddDependency("mg-42", "mg-10")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestFirstLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"whitespace only", "   \n\t  \n", ""},
		{"single line", "hello", "hello"},
		{"leading whitespace", "  hello  ", "hello"},
		{"trailing CR trimmed", "hello\r", "hello"},
		{"multiline", "first line\nsecond\nthird", "first line"},
		{"leading blank lines", "\n\nactual content\nmore\n", "actual content"},
		{"trailing newline", "summary line\n", "summary line"},
		{"trailing whitespace on first line", "summary  \nignored", "summary"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := firstLine(tc.in)
			if got != tc.want {
				t.Errorf("firstLine(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPrunePreviewArgs(t *testing.T) {
	calls, restore := mockRunCapture([]byte("Would delete 5 closed issues.\n"), nil)
	defer restore()

	got, err := PrunePreview("14d")
	if err != nil {
		t.Fatalf("PrunePreview() error = %v", err)
	}
	if got != "Would delete 5 closed issues." {
		t.Errorf("PrunePreview() = %q, want first line", got)
	}

	args := (*calls)[0]
	if len(args) != 5 || args[0] != "bd" || args[1] != "prune" || args[2] != "--older-than" || args[3] != "14d" || args[4] != "--dry-run" {
		t.Errorf("args = %v", args)
	}
}

func TestPrunePreviewDefaultsTo30d(t *testing.T) {
	calls, restore := mockRunCapture([]byte("ok"), nil)
	defer restore()
	if _, err := PrunePreview(""); err != nil {
		t.Fatal(err)
	}
	args := (*calls)[0]
	if args[3] != "30d" {
		t.Errorf("default olderThan = %q, want 30d", args[3])
	}
}

func TestPruneClosedArgs(t *testing.T) {
	calls, restore := mockRunCapture([]byte("Deleted 3 issues.\n"), nil)
	defer restore()

	got, err := PruneClosed("30d")
	if err != nil {
		t.Fatalf("PruneClosed() error = %v", err)
	}
	if got != "Deleted 3 issues." {
		t.Errorf("PruneClosed() = %q, want first line", got)
	}

	args := (*calls)[0]
	if len(args) != 5 || args[0] != "bd" || args[1] != "prune" || args[2] != "--older-than" || args[3] != "30d" || args[4] != "--force" {
		t.Errorf("args = %v", args)
	}
}

func TestUpdateIssue(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	title, typ, pri, st, desc := "Switch parade to MQ4", TypeBug, Priority(1), StatusClosed, "two\nlines"
	err := UpdateIssue("mg-42", IssuePatch{Title: &title, Type: &typ, Priority: &pri, Status: &st, Description: &desc, FromStatus: StatusOpen})
	if err != nil {
		t.Fatalf("UpdateIssue() error = %v", err)
	}
	// One write carrying every changed field, guarded by the status mg showed.
	want := []string{"bd", "update", "mg-42", "--title=Switch parade to MQ4", "--type=bug", "--priority=1", "--status=closed", "--description=two\nlines", "--if-status=open"}
	if len(*calls) != 1 || strings.Join((*calls)[0], "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %q\nwant one: %q", *calls, want)
	}
}

func TestUpdateIssueEdgeCaseNoStatusChangeIsUnguarded(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	title := "New title"
	if err := UpdateIssue("mg-42", IssuePatch{Title: &title, FromStatus: StatusOpen}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join((*calls)[0], " "); got != "bd update mg-42 --title=New title" {
		t.Fatalf("call = %q, want no guard when the status does not change", got)
	}
}

func TestUpdateIssueEdgeCaseEmptyPatchWritesNothing(t *testing.T) {
	calls, restore := mockExecCapture(nil)
	defer restore()
	if err := UpdateIssue("mg-42", IssuePatch{}); err != nil || len(*calls) != 0 {
		t.Fatalf("err %v, calls %v: an empty patch should not run bd", err, *calls)
	}
}

func TestUpdateIssueRejectsBadID(t *testing.T) {
	_, restore := mockExecCapture(nil)
	defer restore()
	title := "title"
	if err := UpdateIssue("", IssuePatch{Title: &title}); err == nil {
		t.Fatal("expected ValidateIssueID error, got nil")
	}
}

// fakeBd puts a bd on PATH that logs its arguments and runs body.
func fakeBd(t *testing.T, body string) (log string) {
	t.Helper()
	bin := t.TempDir()
	log = filepath.Join(t.TempDir(), "bd.log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n" + body
	if err := os.WriteFile(filepath.Join(bin, "bd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return log
}

// A failed write reports what bd said, not "exit status 1" (mg-bfy.6).
func TestWritesKeepBdStderr(t *testing.T) {
	fakeBd(t, "echo 'Error: mg-1 is already claimed by alice' >&2\nexit 1\n")
	writes := map[string]func() error{
		"claim":     func() error { return ClaimIssue("mg-1") },
		"close":     func() error { return CloseIssue("mg-1") },
		"status":    func() error { return SetStatus("mg-1", "", StatusClosed) },
		"priority":  func() error { return SetPriority("mg-1", 1) },
		"label":     func() error { return AddLabel("mg-1", "x") },
		"dep":       func() error { return AddDependency("mg-1", "mg-2") },
		"typed dep": func() error { return AddDependencyTyped("mg-1", "mg-2", "duplicates") },
	}
	for name, write := range writes {
		err := write()
		if err == nil || !strings.Contains(err.Error(), "already claimed by alice") {
			t.Errorf("%s: err = %v, want bd's own message", name, err)
		}
	}
}

// A tripped status guard writes nothing: the whole edit is one bd call, so no
// field lands ahead of the guard (mg-bfy.11).
func TestUpdateIssueGuardTripWritesNothingElse(t *testing.T) {
	log := fakeBd(t, "case \"$*\" in *--if-status*) echo 'Error: status is in_progress, not open' >&2; exit 13;; esac\n")
	title, st := "New title", StatusClosed
	err := UpdateIssue("mg-1", IssuePatch{Title: &title, Status: &st, FromStatus: StatusOpen})
	if !errors.Is(err, ErrChangedElsewhere) {
		t.Fatalf("err = %v, want ErrChangedElsewhere", err)
	}
	got, _ := os.ReadFile(log)
	if lines := strings.Split(strings.TrimSpace(string(got)), "\n"); len(lines) != 1 {
		t.Fatalf("bd ran %d times:\n%s\nwant one guarded write", len(lines), got)
	}
}

func TestCloseAndClaimNextEdgeCaseUnreadableOutput(t *testing.T) {
	// bd exited 0, so the issue is closed; only the claim is unknown. That
	// used to read as a failed close (mg-299).
	defer mockRun([]byte(``), nil)()
	_, err := CloseAndClaimNext("mg-42")
	if !errors.Is(err, ErrClaimUnreadable) {
		t.Fatalf("err = %v, want ErrClaimUnreadable", err)
	}
}

// Under --json, bd 1.4's close, label add, dep add and comments add print
// their error as JSON on stdout and leave stderr empty; update prints a plain
// line and a JSON object on stderr. Both reach the error (mg-bfy.10).
func TestWritesReadBdJSONErrorFromEitherStream(t *testing.T) {
	fakeBd(t, `case "$1" in
update) echo 'Error updating mg-1: issue not claimable: status in_progress' >&2
        echo '{"error":"1 of 1 issues failed to update","failed":[{"id":"mg-1","error":"updating issue: issue not claimable"}],"schema_version":1}' >&2 ;;
*) printf '{\n  "error": "resolving ID mg-1: no issue found matching \\"mg-1\\"",\n  "schema_version": 1\n}\n' ;;
esac
exit 1
`)
	if err := ClaimIssue("mg-1"); err == nil || !strings.Contains(err.Error(), "issue not claimable") {
		t.Errorf("claim: err = %v, want the update reason from stderr", err)
	}
	for name, write := range map[string]func() error{
		"close": func() error { return CloseIssue("mg-1") },
		"label": func() error { return AddLabel("mg-1", "x") },
		"dep":   func() error { return AddDependency("mg-1", "mg-2") },
	} {
		if err := write(); err == nil || !strings.Contains(err.Error(), "no issue found matching") {
			t.Errorf("%s: err = %v, want bd's JSON error from stdout", name, err)
		}
	}
}

// bd raises remote_migrate_gate only on writes, and prints its options only
// under --json. A refused write now carries them to SchemaSkewHint
// (mg-bfy.10).
func TestWriteSchemaRefusalCarriesOptions(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate.json")
	if err := os.WriteFile(gate, []byte(remoteGateStderr), 0o600); err != nil {
		t.Fatal(err)
	}
	fakeBd(t, `case "$*" in *--json*) cat '`+gate+`' >&2 ;; *) echo 'Error: refusing to auto-apply 8 pending schema migrations' >&2 ;; esac
exit 1
`)
	t.Setenv("PATH", os.Getenv("PATH")+":/bin:/usr/bin") // the shim uses cat
	err := SetPriority("mg-1", 1)
	hint := SchemaSkewHint(err)
	if !strings.Contains(hint, "bd bootstrap") || !strings.Contains(hint, "bd migrate --force") {
		t.Fatalf("hint = %q, want bd's options", hint)
	}
}
