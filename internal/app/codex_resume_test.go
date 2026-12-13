package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/matt-wright86/mardi-gras/internal/agent"
	"github.com/matt-wright86/mardi-gras/internal/codexapp"
	"github.com/matt-wright86/mardi-gras/internal/codexstore"
	"github.com/matt-wright86/mardi-gras/internal/views"
)

// pipeTransport joins mg's client to a scripted app-server over io.Pipe.
type pipeTransport struct {
	r *io.PipeReader
	w *io.PipeWriter
}

func (p *pipeTransport) Reader() io.Reader { return p.r }
func (p *pipeTransport) Writer() io.Writer { return p.w }
func (p *pipeTransport) Close() error {
	_ = p.w.Close()
	_ = p.r.Close()
	return nil
}

// scriptedServer is a `codex app-server` that knows thread "T". It records
// each method's params; no codex binary and no model call is involved.
type scriptedServer struct {
	mu        sync.Mutex
	methods   []string
	params    map[string]map[string]any
	history   []any
	resumeErr string // when set, thread/resume fails with this message
	reviewer  string
}

func (s *scriptedServer) called(method string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.methods {
		if m == method {
			return true
		}
	}
	return false
}

func (s *scriptedServer) paramsOf(method string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.params[method]
}

// useScriptedServer routes agent.LaunchCodexApp to a fresh scripted server.
func useScriptedServer(t *testing.T, s *scriptedServer) {
	t.Helper()
	s.params = map[string]map[string]any{}
	restore := agent.UseCodexTransport(func(agent.LaunchCodexAppOptions) (codexapp.Transport, *codexapp.SubprocessTransport, error) {
		cr, sw := io.Pipe()
		sr, cw := io.Pipe()
		go func() {
			defer func() { _ = sr.Close(); _ = sw.Close() }()
			dec := json.NewDecoder(bufio.NewReader(sr))
			enc := json.NewEncoder(sw)
			for {
				var m map[string]any
				if err := dec.Decode(&m); err != nil {
					return
				}
				method, _ := m["method"].(string)
				params, _ := m["params"].(map[string]any)
				s.mu.Lock()
				s.methods = append(s.methods, method)
				s.params[method] = params
				s.mu.Unlock()
				id, hasID := m["id"]
				if !hasID {
					continue
				}
				switch method {
				case "initialize":
					_ = enc.Encode(map[string]any{"id": id, "result": map[string]any{"userAgent": "fake/0.177.3"}})
				case "thread/resume":
					if s.resumeErr != "" {
						_ = enc.Encode(map[string]any{"id": id, "error": map[string]any{"code": -32600, "message": s.resumeErr}})
						continue
					}
					reviewer := s.reviewer
					if reviewer == "" {
						reviewer = "user"
					}
					_ = enc.Encode(map[string]any{"id": id, "result": map[string]any{
						"thread": map[string]any{"id": "T", "turns": s.history},
						"model":  "gpt-test", "approvalPolicy": params["approvalPolicy"], "approvalsReviewer": reviewer,
						"cwd": params["cwd"],
					}})
				case "thread/start":
					_ = enc.Encode(map[string]any{"id": id, "result": map[string]any{
						"thread": map[string]any{"id": "thread-new"},
						"model":  "gpt-test", "approvalPolicy": params["approvalPolicy"], "approvalsReviewer": params["approvalsReviewer"],
						"cwd": params["cwd"],
					}})
				case "turn/start":
					_ = enc.Encode(map[string]any{"id": id, "result": map[string]any{"turn": map[string]any{"id": "t-new", "status": "inProgress"}}})
				default:
					_ = enc.Encode(map[string]any{"id": id, "result": map[string]any{}})
				}
			}
		}()
		return &pipeTransport{r: cr, w: cw}, nil, nil
	})
	t.Cleanup(restore)
}

func newTestState(issueID string) *views.CodexTranscriptState {
	return &views.CodexTranscriptState{IssueID: issueID, Status: "running", StartAt: time.Now()}
}

func agentMsg(id, text, status string) map[string]any {
	return map[string]any{"type": "agentMessage", "id": id, "text": text, "status": status}
}

func twoTurnHistory() []any {
	return []any{
		map[string]any{"id": "t1", "status": "completed", "items": []any{agentMsg("a1", "first answer", "completed")}},
		map[string]any{"id": "t2", "status": "completed", "items": []any{agentMsg("a2", "second answer", "completed")}},
	}
}

// resumeModel is a model with a temp store holding a saved session for the
// selected issue, and the codex binary check satisfied.
func resumeModel(t *testing.T, saved bool) (Model, *codexstore.Store, string) {
	t.Helper()
	fakeCodexOnPath(t)
	got := setupModel(t)
	issueID := got.parade.SelectedIssue.ID
	store, err := codexstore.New(t.TempDir(), got.projectDir)
	if err != nil {
		t.Fatal(err)
	}
	got.codexStore = store
	if saved {
		if err := store.Save(codexstore.Record{IssueID: issueID, ThreadID: "T", Cwd: got.projectDir,
			StartedAt: time.Now(), ApprovalPolicy: "on-request", Sandbox: "workspace-write"}); err != nil {
			t.Fatal(err)
		}
	}
	return got, store, issueID
}

func keyTap(m Model, code rune, text string) (Model, tea.Cmd) {
	model, cmd := m.Update(tea.KeyPressMsg{Code: code, Text: text})
	return model.(Model), cmd
}

// settle runs cmd (flattening batches) and feeds every codex message it
// produces back into the model. It runs commands with a deadline; the event
// pump is never reached on a resume, so nothing here blocks on a channel.
func settle(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	var msgs []tea.Msg
	var run func(c tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		ch := make(chan tea.Msg, 1)
		go func() { ch <- c() }()
		select {
		case msg := <-ch:
			if b, ok := msg.(tea.BatchMsg); ok {
				for _, sub := range b {
					run(sub)
				}
				return
			}
			if strings.HasPrefix(fmt.Sprintf("%T", msg), "app.codex") {
				msgs = append(msgs, msg)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("command did not finish")
		}
	}
	run(cmd)
	for _, msg := range msgs {
		model, _ := m.Update(msg)
		m = model.(Model)
	}
	return m
}

func TestCodexLaunchSavesSessionAndKForgetsIt(t *testing.T) {
	got, store, issueID := resumeModel(t, false)
	s := &scriptedServer{}
	useScriptedServer(t, s)

	h, err := agent.LaunchCodexApp(context.Background(), agent.LaunchCodexAppOptions{
		Prompt: "work", ProjectDir: got.projectDir, ApprovalPolicy: "on-request"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })

	model, _ := got.Update(codexLaunchedMsg{issueID: issueID, sess: &codexSession{handle: h, state: newTestState(issueID)}})
	got = model.(Model)
	rec, ok := store.Lookup(issueID)
	if !ok || rec.ThreadID != "thread-new" || rec.ApprovalPolicy != "on-request" {
		t.Fatalf("saved record = %+v ok=%v, want thread-new saved", rec, ok)
	}
	// A relaunched mg reads it back from the same file.
	again, _ := codexstore.New(store.Path()[:len(store.Path())-len(codexstore.FileName)-1], got.projectDir)
	if _, ok := again.Lookup(issueID); !ok {
		t.Fatal("a fresh store does not see the saved session")
	}

	got, _ = keyTap(got, 'M', "M")
	got, _ = keyTap(got, 'K', "K")
	if _, ok := store.Lookup(issueID); ok {
		t.Fatal("K should forget the saved session")
	}
}

func TestCodexKForgetsOfferedSession(t *testing.T) {
	got, store, issueID := resumeModel(t, true)
	got, _ = keyTap(got, 'M', "M")
	got, _ = keyTap(got, 'K', "K")
	if _, ok := store.Lookup(issueID); ok {
		t.Fatal("K on the resume offer should forget the saved session")
	}
	if view := got.codexTranscript.View(); !strings.Contains(view, "enter start session") {
		t.Fatalf("after forgetting, the plain start view returns:\n%s", view)
	}
}

func TestCodexMOffersResumeWithoutStartingAnything(t *testing.T) {
	got, _, _ := resumeModel(t, true)
	s := &scriptedServer{}
	useScriptedServer(t, s)

	got, cmd := keyTap(got, 'M', "M")
	if cmd != nil || len(got.codexSessions) != 0 {
		t.Fatalf("M started something: cmd %v sessions %d", cmd != nil, len(got.codexSessions))
	}
	view := got.codexTranscript.View()
	if !strings.Contains(view, "enter resume") || !strings.Contains(view, "n new session") {
		t.Fatalf("transcript should offer resume:\n%s", view)
	}
	if len(s.methods) != 0 {
		t.Fatalf("a codex process was started: %v", s.methods)
	}
}

func TestCodexResumeShowsHistoryAndReplyContinuesThread(t *testing.T) {
	got, _, issueID := resumeModel(t, true)
	s := &scriptedServer{history: twoTurnHistory()}
	useScriptedServer(t, s)

	got, _ = keyTap(got, 'M', "M")
	got, cmd := keyTap(got, tea.KeyEnter, "")
	if cmd == nil {
		t.Fatal("enter on the offer should resume")
	}
	got = settle(t, got, cmd)
	t.Cleanup(got.Cleanup)

	sess := got.codexSessions[issueID]
	if sess == nil || sess.handle == nil {
		t.Fatalf("no resumed session: %+v", sess)
	}
	if !s.called("thread/resume") || s.called("thread/start") {
		t.Fatalf("methods %v, want thread/resume and no thread/start", s.methods)
	}
	var all strings.Builder
	for _, e := range sess.state.Entries {
		all.WriteString(e.Title + "\n" + e.Body + "\n")
	}
	if !strings.Contains(all.String(), "first answer") || !strings.Contains(all.String(), "second answer") {
		t.Fatalf("earlier turns missing from the transcript:\n%s", all.String())
	}
	if sess.state.Status == "running" || sess.state.ThreadID != "T" {
		t.Fatalf("status %q thread %q, want a replyable session on T", sess.state.Status, sess.state.ThreadID)
	}

	got, _ = keyTap(got, 'r', "r")
	if !got.codexReplying {
		t.Fatal("r should open the reply input on a resumed session")
	}
	got, _ = keyTap(got, 'x', "x")
	got, cmd = keyTap(got, tea.KeyEnter, "")
	_ = settle(t, got, cmd)
	if p := s.paramsOf("turn/start"); p["threadId"] != "T" {
		t.Fatalf("turn/start params = %v, want threadId T", p)
	}
}

func TestCodexResumeShowsInterruptedTurnNotRunning(t *testing.T) {
	got, _, issueID := resumeModel(t, true)
	s := &scriptedServer{history: []any{
		map[string]any{"id": "t1", "status": "completed", "items": []any{agentMsg("a1", "done earlier", "completed")}},
		map[string]any{"id": "t2", "status": "inProgress", "items": []any{agentMsg("a2", "half way", "inProgress")}},
	}}
	useScriptedServer(t, s)

	got, _ = keyTap(got, 'M', "M")
	got, cmd := keyTap(got, tea.KeyEnter, "")
	got = settle(t, got, cmd)
	t.Cleanup(got.Cleanup)

	sess := got.codexSessions[issueID]
	if sess == nil {
		t.Fatal("no resumed session")
	}
	var interrupted bool
	for _, e := range sess.state.Entries {
		if strings.Contains(e.Title, "interrupted") {
			interrupted = true
		}
	}
	if !interrupted {
		t.Fatalf("the unfinished turn should read as interrupted: %+v", sess.state.Entries)
	}
	if sess.state.Status == "running" || strings.Contains(got.codexTranscript.View(), "running") {
		t.Fatalf("a resumed session must not show running (status %q)", sess.state.Status)
	}
}

func TestCodexResumeNotFoundForgetsAndOffersFreshStart(t *testing.T) {
	got, store, issueID := resumeModel(t, true)
	s := &scriptedServer{resumeErr: "thread not found: T"}
	useScriptedServer(t, s)

	got, _ = keyTap(got, 'M', "M")
	got, cmd := keyTap(got, tea.KeyEnter, "")
	got = settle(t, got, cmd)

	if _, ok := store.Lookup(issueID); ok {
		t.Fatal("a thread codex cannot find should be forgotten")
	}
	if !got.toast.Active() {
		t.Fatal("expected one message explaining the saved session is gone")
	}
	if view := got.codexTranscript.View(); !strings.Contains(view, "enter start session") {
		t.Fatalf("the plain start view should return:\n%s", view)
	}
	if _, cmd := keyTap(got, tea.KeyEnter, ""); cmd == nil {
		t.Fatal("enter should start a fresh session after the record is gone")
	}
}

func TestCodexResumeEdgeCaseReviewerMismatchKeepsRecord(t *testing.T) {
	got, store, issueID := resumeModel(t, true)
	s := &scriptedServer{history: twoTurnHistory(), reviewer: "guardian_subagent"}
	useScriptedServer(t, s)

	got, _ = keyTap(got, 'M', "M")
	got, cmd := keyTap(got, tea.KeyEnter, "")
	got = settle(t, got, cmd)

	if _, ok := store.Lookup(issueID); !ok {
		t.Fatal("a safety refusal must keep the record")
	}
	if s.called("turn/start") {
		t.Fatal("the thread must not run after a refusal")
	}
	if sess := got.codexSessions[issueID]; sess != nil && sess.handle != nil {
		t.Fatal("no live session after a refusal")
	}
	view := got.codexTranscript.View()
	if !strings.Contains(view, "reviewer") || strings.Contains(view, "running") {
		t.Fatalf("the refusal reason should show, not running:\n%s", view)
	}
}

func TestCodexNoSavedSessionKeysUnchanged(t *testing.T) {
	got, _, _ := resumeModel(t, false)
	got, cmd := keyTap(got, 'M', "M")
	if cmd != nil || len(got.codexSessions) != 0 {
		t.Fatal("M must not start anything")
	}
	view := got.codexTranscript.View()
	if strings.Contains(view, "resume") || !strings.Contains(view, "enter start session") {
		t.Fatalf("no saved session: the view must be today's:\n%s", view)
	}
	if _, cmd := keyTap(got, 'K', "K"); cmd != nil {
		t.Fatal("K with nothing to stop does nothing")
	}
	if _, cmd := keyTap(got, 'r', "r"); cmd == nil {
		t.Fatal("r with no session toasts as today")
	}
	if _, cmd := keyTap(got, tea.KeyEnter, ""); cmd == nil {
		t.Fatal("enter starts a new session as today")
	}
}

func TestCodexSavedSessionsAreScopedToProject(t *testing.T) {
	got, _, issueID := resumeModel(t, false)
	other, err := codexstore.New(got.codexStore.Path()[:len(got.codexStore.Path())-len(codexstore.FileName)-1], "/some/other/project")
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Save(codexstore.Record{IssueID: issueID, ThreadID: "elsewhere"}); err != nil {
		t.Fatal(err)
	}
	got, _ = keyTap(got, 'M', "M")
	if view := got.codexTranscript.View(); strings.Contains(view, "enter resume") {
		t.Fatalf("another project's session was offered:\n%s", view)
	}
}
