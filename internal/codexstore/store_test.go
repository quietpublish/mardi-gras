package codexstore

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func sampleRecord(issue, thread string) Record {
	return Record{
		IssueID:        issue,
		ThreadID:       thread,
		Cwd:            "/work/proj",
		StartedAt:      time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC),
		ApprovalPolicy: "on-request",
		Sandbox:        "workspace-write",
	}
}

func mustOpen(t *testing.T, dir, project string) *Store {
	t.Helper()
	s, err := New(dir, project)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func TestSaveLookupRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir, "/work/p")
	want := sampleRecord("mg-1", "thr-1")
	if _, ok := s.Lookup("mg-1"); ok {
		t.Fatal("empty store returned a record")
	}
	if err := s.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, ok := s.Lookup("mg-1")
	if !ok || !got.StartedAt.Equal(want.StartedAt) || got.ThreadID != want.ThreadID ||
		got.Cwd != want.Cwd || got.ApprovalPolicy != want.ApprovalPolicy || got.Sandbox != want.Sandbox {
		t.Fatalf("Lookup = %+v, %v; want %+v", got, ok, want)
	}
	// survives reopen
	got, ok = mustOpen(t, dir, "/work/p").Lookup("mg-1")
	if !ok || got.ThreadID != "thr-1" {
		t.Fatalf("after reopen = %+v, %v", got, ok)
	}
}

func TestSaveReplacesAndForget(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir, "/work/p")
	if err := s.Save(sampleRecord("mg-1", "old")); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(sampleRecord("mg-1", "new")); err != nil {
		t.Fatal(err)
	}
	if got, _ := mustOpen(t, dir, "/work/p").Lookup("mg-1"); got.ThreadID != "new" {
		t.Fatalf("thread = %q, want new", got.ThreadID)
	}
	if err := s.Forget("mg-1"); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	if _, ok := mustOpen(t, dir, "/work/p").Lookup("mg-1"); ok {
		t.Fatal("record still present after Forget")
	}
	if err := s.Forget("mg-1"); err != nil {
		t.Fatalf("Forget of absent record: %v", err)
	}
}

func TestProjectScoping(t *testing.T) {
	dir := t.TempDir()
	a := mustOpen(t, dir, "/work/a")
	b := mustOpen(t, dir, "/work/b")
	if err := a.Save(sampleRecord("mg-1", "thr-a")); err != nil {
		t.Fatal(err)
	}
	if _, ok := mustOpen(t, dir, "/work/b").Lookup("mg-1"); ok {
		t.Fatal("project B saw project A's record")
	}
	if err := b.Save(sampleRecord("mg-1", "thr-b")); err != nil {
		t.Fatal(err)
	}
	if got, _ := mustOpen(t, dir, "/work/b").Lookup("mg-1"); got.ThreadID != "thr-b" {
		t.Fatalf("B got %q", got.ThreadID)
	}
	if got, _ := mustOpen(t, dir, "/work/a").Lookup("mg-1"); got.ThreadID != "thr-a" {
		t.Fatalf("A got %q (B's save clobbered it)", got.ThreadID)
	}
	// unclean spelling of the same path shares scope
	if got, ok := mustOpen(t, dir, "/work/x/../a/").Lookup("mg-1"); !ok || got.ThreadID != "thr-a" {
		t.Fatalf("unclean path = %+v, %v", got, ok)
	}
}

func TestStoreFileLocationAndMode(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir, "/work/p")
	if err := s.Save(sampleRecord("mg-1", "t")); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s.Path(), dir) {
		t.Fatalf("Path %q not under %q", s.Path(), dir)
	}
	if strings.Contains(s.Path(), ".beads") {
		t.Fatalf("Path %q is inside .beads", s.Path())
	}
	fi, err := os.Stat(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", fi.Mode().Perm())
	}
}

func TestDefaultDirHonoursOverride(t *testing.T) {
	override := t.TempDir()
	t.Setenv("MG_STATE_DIR", override)
	got, err := DefaultDir()
	if err != nil || got != override {
		t.Fatalf("DefaultDir = %q, %v; want %q", got, err, override)
	}
	// New with an empty dir uses the default.
	s := mustOpen(t, "", "/work/p")
	if err := s.Save(sampleRecord("mg-1", "t")); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s.Path(), override) {
		t.Fatalf("Path %q not under override %q", s.Path(), override)
	}
}

func TestSaveIsAtomicNoTempLeftovers(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir, "/work/p")
	if err := s.Save(sampleRecord("mg-1", "first")); err != nil {
		t.Fatal(err)
	}
	// A partial temp file from a crashed writer must not affect reads.
	stray := filepath.Join(filepath.Dir(s.Path()), ".codex-sessions-crashed.tmp")
	if err := os.WriteFile(stray, []byte(`{"version":1,"proj`), 0o600); err != nil {
		t.Fatal(err)
	}
	s2 := mustOpen(t, dir, "/work/p")
	if got, ok := s2.Lookup("mg-1"); !ok || got.ThreadID != "first" {
		t.Fatalf("stray temp changed reads: %+v, %v", got, ok)
	}
	if s2.Warning() != nil {
		t.Fatalf("unexpected warning: %v", s2.Warning())
	}
	if err := s2.Save(sampleRecord("mg-2", "second")); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Dir(s.Path()))
	for _, e := range entries {
		if e.Name() != filepath.Base(s.Path()) && e.Name() != filepath.Base(stray) {
			t.Fatalf("leftover file %q after Save", e.Name())
		}
	}
	if got, _ := mustOpen(t, dir, "/work/p").Lookup("mg-1"); got.ThreadID != "first" {
		t.Fatal("earlier record lost by later Save")
	}
}

func TestUnreadableStoreIsEmptyWithWarning(t *testing.T) {
	cases := map[string][]byte{
		"truncated": []byte(`{"version":1,"projects":{"/work/p":{"mg-1":{"thr`),
		"garbage":   []byte("\x00\x01 not json"),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			first := mustOpen(t, dir, "/work/p")
			if err := os.MkdirAll(filepath.Dir(first.Path()), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(first.Path(), content, 0o600); err != nil {
				t.Fatal(err)
			}
			s, err := New(dir, "/work/p")
			if err != nil {
				t.Fatalf("New must not fail: %v", err)
			}
			if s.Warning() == nil {
				t.Fatal("want a warning for a corrupt store")
			}
			if _, ok := s.Lookup("mg-1"); ok {
				t.Fatal("corrupt store returned a record")
			}
			if err := s.Save(sampleRecord("mg-1", "fresh")); err != nil {
				t.Fatalf("Save over corrupt store: %v", err)
			}
			if got, ok := mustOpen(t, dir, "/work/p").Lookup("mg-1"); !ok || got.ThreadID != "fresh" {
				t.Fatalf("after recovery = %+v, %v", got, ok)
			}
		})
	}
}

func TestMissingOrEmptyStoreIsEmpty(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir, "/work/p")
	if s.Warning() != nil {
		t.Fatalf("missing file should not warn: %v", s.Warning())
	}
	if err := os.WriteFile(s.Path(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s = mustOpen(t, dir, "/work/p")
	if _, ok := s.Lookup("mg-1"); ok {
		t.Fatal("empty file returned a record")
	}
}
