// Package codexstore remembers, per project, which codex thread belongs to
// which issue, so a later mg can offer to resume it.
//
// Location: the store is one JSON file, codex-sessions.json, in a per-user
// state directory. The directory is, in order: the MG_STATE_DIR environment
// variable, else os.UserConfigDir()/mg. (os.UserConfigDir is portable across
// macOS, Linux and Windows without XDG fallback logic.) It is never inside
// .beads/ (owned by bd) or the project's git tree.
//
// Records are scoped to the project's absolute, cleaned path. There is one
// record per project and issue; saving again for the same issue replaces it.
//
// Writes are atomic: the new content goes to a temp file in the same
// directory, is synced, then renamed over the store. A crash leaves the old
// or the new content, never a partial file. Concurrent mg processes are last
// writer wins; each write replaces the whole file from that process's view.
package codexstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// FileName is the store's file name inside the state directory.
const FileName = "codex-sessions.json"

const formatVersion = 1

// Record is one saved codex session. It holds no transcript content.
type Record struct {
	IssueID        string    `json:"issue_id"`
	ThreadID       string    `json:"thread_id"`
	Cwd            string    `json:"cwd"`
	StartedAt      time.Time `json:"started_at"`
	ApprovalPolicy string    `json:"approval_policy"`
	Sandbox        string    `json:"sandbox"`
}

type fileData struct {
	Version  int                          `json:"version"`
	Projects map[string]map[string]Record `json:"projects"`
}

// Store is a project-scoped view of the saved-session file.
type Store struct {
	mu      sync.Mutex
	path    string
	project string
	warning error
}

// DefaultDir returns the per-user state directory (see package doc).
func DefaultDir() (string, error) {
	if d := os.Getenv("MG_STATE_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("codexstore: no per-user config dir: %w", err)
	}
	return filepath.Join(base, "mg"), nil
}

// New opens the store in dir (DefaultDir when empty) for project. A missing,
// empty or unreadable file is treated as empty and reported through Warning;
// it is not an error. New fails only when no state directory can be chosen.
func New(dir, project string) (*Store, error) {
	if dir == "" {
		d, err := DefaultDir()
		if err != nil {
			return nil, err
		}
		dir = d
	}
	abs, err := filepath.Abs(project)
	if err != nil {
		abs = filepath.Clean(project)
	}
	s := &Store{path: filepath.Join(dir, FileName), project: filepath.Clean(abs)}
	_, s.warning = s.read()
	return s, nil
}

// Path is the store file's location.
func (s *Store) Path() string { return s.path }

// Warning is the non-fatal condition found when the store was opened, or nil.
func (s *Store) Warning() error { return s.warning }

// Lookup returns the record saved for issueID in this store's project.
func (s *Store) Lookup(issueID string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, _ := s.read()
	r, ok := d.Projects[s.project][issueID]
	return r, ok
}

// Save stores r (keyed by r.IssueID), replacing any earlier record.
func (s *Store) Save(r Record) error {
	if r.IssueID == "" {
		return errors.New("codexstore: record has no issue id")
	}
	return s.update(func(m map[string]Record) { m[r.IssueID] = r })
}

// Forget removes the record for issueID. Forgetting an absent record is not an error.
func (s *Store) Forget(issueID string) error {
	s.mu.Lock()
	d, _ := s.read()
	_, ok := d.Projects[s.project][issueID]
	s.mu.Unlock()
	if !ok {
		return nil
	}
	return s.update(func(m map[string]Record) { delete(m, issueID) })
}

func (s *Store) update(mutate func(map[string]Record)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, _ := s.read() // an unreadable file is replaced
	m := d.Projects[s.project]
	if m == nil {
		m = map[string]Record{}
	}
	mutate(m)
	if len(m) == 0 {
		delete(d.Projects, s.project)
	} else {
		d.Projects[s.project] = m
	}
	return s.write(d)
}

// read loads the file. It always returns usable data; err describes why the
// file was treated as empty (nil for a missing or empty file).
func (s *Store) read() (fileData, error) {
	empty := fileData{Version: formatVersion, Projects: map[string]map[string]Record{}}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, fmt.Errorf("codexstore: reading %s: %w", s.path, err)
	}
	if len(b) == 0 {
		return empty, nil
	}
	var d fileData
	if err := json.Unmarshal(b, &d); err != nil {
		return empty, fmt.Errorf("codexstore: %s is unreadable, starting empty: %w", s.path, err)
	}
	if d.Projects == nil {
		d.Projects = map[string]map[string]Record{}
	}
	d.Version = formatVersion
	return d, nil
}

func (s *Store) write(d fileData) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("codexstore: %w", err)
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return fmt.Errorf("codexstore: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".codex-sessions-*.tmp") // created 0600
	if err != nil {
		return fmt.Errorf("codexstore: %w", err)
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("codexstore: %w", err)
	}
	if _, err := tmp.Write(b); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("codexstore: %w", err)
	}
	if err := os.Rename(name, s.path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("codexstore: %w", err)
	}
	return nil
}
