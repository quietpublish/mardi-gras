package codexapp

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The resume API is looked up by name so each test fails by assertion, not by
// a compile error, until ResumeThread exists. Its contract:
//
//	func (c *Client) ResumeThread(ctx context.Context, threadID string, opts SessionOptions) (ThreadInfo, []CodexEvent, error)
func resumeThread(t *testing.T, c *Client, threadID string, opts SessionOptions) (ThreadInfo, []CodexEvent, error) {
	t.Helper()
	m := reflect.ValueOf(c).MethodByName("ResumeThread")
	if !m.IsValid() {
		t.Fatal("Client.ResumeThread does not exist")
	}
	out := m.Call([]reflect.Value{reflect.ValueOf(context.Background()), reflect.ValueOf(threadID), reflect.ValueOf(opts)})
	info, _ := out[0].Interface().(ThreadInfo)
	events, _ := out[1].Interface().([]CodexEvent)
	err, _ := out[2].Interface().(error)
	return info, events, err
}

type resumed struct {
	info   ThreadInfo
	events []CodexEvent
	err    error
}

// resumeAsync runs ResumeThread while the test scripts the server side.
func resumeAsync(t *testing.T, c *Client, threadID string, opts SessionOptions) <-chan resumed {
	ch := make(chan resumed, 1)
	go func() {
		info, ev, err := resumeThread(t, c, threadID, opts)
		ch <- resumed{info, ev, err}
	}()
	return ch
}

// threadItems are item shapes as codex 0.177.3 reports them in thread.turns
// (v2 ThreadItem: type, id, plus per-type fields).
func historyItems() (turn1, turn2 []any) {
	turn1 = []any{
		map[string]any{"type": "userMessage", "id": "u1", "content": []any{map[string]any{"type": "text", "text": "hello"}}},
		map[string]any{"type": "agentMessage", "id": "a1", "text": "hi there"},
	}
	turn2 = []any{
		map[string]any{"type": "commandExecution", "id": "c1", "command": "/bin/zsh -lc 'ls -la'", "cwd": "/w", "status": "completed", "exitCode": 0},
		map[string]any{"type": "fileChange", "id": "f1", "status": "completed", "changes": []any{map[string]any{"path": "a.go"}}},
	}
	return
}

func resumeResult(threadID, reviewer string, turns []any) map[string]any {
	return map[string]any{
		"thread":            map[string]any{"id": threadID, "turns": turns, "ephemeral": false, "historyMode": "legacy"},
		"model":             "gpt-test",
		"approvalPolicy":    "on-request",
		"approvalsReviewer": reviewer,
		"cwd":               "/w",
		"sandbox":           map[string]any{"type": "workspaceWrite"},
	}
}

func completedTurn(id string, items []any) map[string]any {
	return map[string]any{"id": id, "status": "completed", "items": items}
}

func TestResumeThreadSendsParamsAndReturnsInfo(t *testing.T) {
	c, p := dial(t)
	ch := resumeAsync(t, c, "T", SessionOptions{Cwd: "/w", Sandbox: "workspace-write", ApprovalPolicy: "on-request",
		ApprovalsReviewer: "user", Model: "gpt-test"})
	req := p.expect("thread/resume")
	params, _ := req["params"].(map[string]any)
	cfg, _ := params["config"].(map[string]any)
	if params["threadId"] != "T" || params["approvalsReviewer"] != "user" || cfg["approvals_reviewer"] != "user" ||
		params["sandbox"] != "workspace-write" || params["approvalPolicy"] != "on-request" || params["cwd"] != "/w" {
		t.Fatalf("thread/resume params = %v", params)
	}
	p.respond(req["id"], resumeResult("T", "user", nil))
	r := <-ch
	if r.err != nil {
		t.Fatalf("ResumeThread: %v", r.err)
	}
	want := ThreadInfo{ID: "T", Model: "gpt-test", ApprovalPolicy: "on-request", ApprovalsReviewer: "user", Cwd: "/w"}
	if r.info != want {
		t.Fatalf("info = %+v, want %+v", r.info, want)
	}
}

func TestResumeThreadEdgeCaseReviewerMismatchFailsClosed(t *testing.T) {
	c, p := dial(t)
	ch := resumeAsync(t, c, "T", SessionOptions{ApprovalsReviewer: "user"})
	req := p.expect("thread/resume")
	turns := []any{completedTurn("t1", []any{map[string]any{"type": "agentMessage", "id": "a1", "text": "x"}})}
	p.respond(req["id"], resumeResult("T", "guardian_subagent", turns))
	r := <-ch
	if r.err == nil || !strings.Contains(r.err.Error(), "guardian_subagent") || !strings.Contains(r.err.Error(), "user") {
		t.Fatalf("err = %v, want a refusal naming both reviewers", r.err)
	}
	if r.info.ID != "" || len(r.events) != 0 {
		t.Fatalf("a refused thread must not be returned: %+v, %d events", r.info, len(r.events))
	}
}

// Live: the events one turn produces when streamed, as the real server sends
// them (item/started then item/completed for each item).
func liveEvents(t *testing.T, turns map[string][]any, order []string) []CodexEvent {
	t.Helper()
	c, p := dial(t)
	var all []CodexEvent
	for i, id := range order {
		var s *Session
		if i == 0 {
			s = startSession(t, c, p, SessionOptions{Prompt: "go"})
			next(t, s) // session_configured
		} else {
			ch := make(chan *Session, 1)
			go func() {
				s, _ := c.StartReplySession(context.Background(), "thread-1", "again")
				ch <- s
			}()
			turn := p.expect("turn/start")
			p.respond(turn["id"], map[string]any{"turn": map[string]any{"id": id}})
			s = <-ch
		}
		p.notify("turn/started", map[string]any{"threadId": "thread-1", "turn": map[string]any{"id": id}})
		for _, it := range turns[id] {
			p.notify("item/started", map[string]any{"threadId": "thread-1", "turnId": id, "item": it})
			p.notify("item/completed", map[string]any{"threadId": "thread-1", "turnId": id, "item": it})
		}
		p.notify("turn/completed", map[string]any{"threadId": "thread-1", "turn": map[string]any{"id": id, "status": "completed"}})
		for ev := range s.Events() {
			all = append(all, ev)
		}
		done(t, s)
	}
	return all
}

func canon(t *testing.T, evs []CodexEvent) []string {
	t.Helper()
	var out []string
	for _, ev := range evs {
		// Thread ids differ between the two fixtures; the message is what the
		// transcript renders.
		var m map[string]any
		_ = json.Unmarshal(ev.Msg, &m)
		b, _ := json.Marshal(m)
		out = append(out, string(b))
	}
	return out
}

func TestResumeThreadReturnsHistoryAsLiveEvents(t *testing.T) {
	t1, t2 := historyItems()
	live := liveEvents(t, map[string][]any{"t1": t1, "t2": t2}, []string{"t1", "t2"})

	c, p := dial(t)
	ch := resumeAsync(t, c, "thread-1", SessionOptions{ApprovalsReviewer: "user"})
	req := p.expect("thread/resume")
	p.respond(req["id"], resumeResult("thread-1", "user", []any{completedTurn("t1", t1), completedTurn("t2", t2)}))
	r := <-ch
	if r.err != nil {
		t.Fatalf("ResumeThread: %v", r.err)
	}
	got, want := canon(t, r.events), canon(t, live)
	if len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Fatalf("restored events differ from live events\n got: %q\nwant: %q", got, want)
	}
	for _, ev := range r.events {
		if ev.Meta.ThreadID != "thread-1" {
			t.Fatalf("event thread = %q, want thread-1", ev.Meta.ThreadID)
		}
	}
}

func TestResumeThreadEdgeCaseInProgressTurnIsInterrupted(t *testing.T) {
	c, p := dial(t)
	ch := resumeAsync(t, c, "T", SessionOptions{ApprovalsReviewer: "user"})
	req := p.expect("thread/resume")
	running := map[string]any{"id": "t1", "status": "inProgress", "items": []any{
		map[string]any{"type": "commandExecution", "id": "c1", "command": "sleep 99", "cwd": "/w", "status": "inProgress"},
	}}
	p.respond(req["id"], resumeResult("T", "user", []any{running}))
	r := <-ch
	if r.err != nil {
		t.Fatalf("ResumeThread: %v", r.err)
	}
	var last CodexEvent
	for _, ev := range r.events {
		if ev.EventType() == "task_complete" {
			last = ev
		}
	}
	var tc TaskCompleteEvent
	if last.EventType() != "task_complete" || json.Unmarshal(last.Msg, &tc) != nil || tc.Status != "interrupted" {
		t.Fatalf("in-progress turn events = %q, want a task_complete with status interrupted", canon(t, r.events))
	}
}

// chainShares reports whether the two errors' wrap chains hold a common
// comparable error: the sentinel both wrap.
func chainShares(a, b error) bool {
	for e := a; e != nil; e = errors.Unwrap(e) {
		if reflect.TypeOf(e).Comparable() && errors.Is(b, e) {
			return true
		}
	}
	return false
}

func resumeFailure(t *testing.T, code int, msg string) error {
	t.Helper()
	c, p := dial(t)
	ch := resumeAsync(t, c, "T", SessionOptions{})
	req := p.expect("thread/resume")
	p.send(map[string]any{"id": req["id"], "error": map[string]any{"code": code, "message": msg}})
	r := <-ch
	if r.err == nil {
		t.Fatalf("code %d: want an error", code)
	}
	return r.err
}

func TestResumeThreadEdgeCaseNotFoundAndUnsupportedAreDistinct(t *testing.T) {
	notFound := resumeFailure(t, -32600, "no rollout found for thread id T")
	notFound2 := resumeFailure(t, -32600, "no rollout found for thread id T")
	unsupported := resumeFailure(t, -32601, "Method not found")
	unsupported2 := resumeFailure(t, -32601, "Method not found")

	if !chainShares(notFound, notFound2) {
		t.Fatalf("two not-found failures should share a sentinel: %v / %v", notFound, notFound2)
	}
	if !chainShares(unsupported, unsupported2) {
		t.Fatalf("two unsupported failures should share a sentinel: %v / %v", unsupported, unsupported2)
	}
	if chainShares(notFound, unsupported) || chainShares(unsupported, notFound) {
		t.Fatalf("not-found and unsupported must be distinguishable: %v / %v", notFound, unsupported)
	}
}

func TestResumeThreadStampsHistoryWithTheTurnTimes(t *testing.T) {
	t1, _ := historyItems()
	turn := completedTurn("t1", t1)
	turn["startedAt"] = int64(1797126202)
	turn["completedAt"] = int64(1797126213)
	old := completedTurn("t0", t1) // older history: no times recorded

	c, p := dial(t)
	ch := resumeAsync(t, c, "thread-1", SessionOptions{ApprovalsReviewer: "user"})
	req := p.expect("thread/resume")
	p.respond(req["id"], resumeResult("thread-1", "user", []any{old, turn}))
	r := <-ch
	if r.err != nil {
		t.Fatalf("ResumeThread: %v", r.err)
	}
	start, end := time.Unix(1797126202, 0), time.Unix(1797126213, 0)
	var sawStart, sawEnd bool
	for _, ev := range r.events {
		var m struct {
			Type   string `json:"type"`
			TurnID string `json:"turn_id"`
		}
		_ = json.Unmarshal(ev.Msg, &m)
		switch {
		case ev.At.IsZero():
			// only t0's events, which codex recorded no time for
		case ev.At.Equal(start):
			sawStart = true
		case ev.At.Equal(end):
			sawEnd = true
			if m.Type != "task_complete" {
				t.Fatalf("%s stamped with the turn's end, want only task_complete", m.Type)
			}
		default:
			t.Fatalf("%s stamped %v, want the turn's start or end", m.Type, ev.At)
		}
	}
	if !sawStart || !sawEnd {
		t.Fatalf("turn times not carried: start=%v end=%v", sawStart, sawEnd)
	}
	if !r.events[0].At.IsZero() {
		t.Fatalf("a turn with no recorded time was stamped %v", r.events[0].At)
	}
}
