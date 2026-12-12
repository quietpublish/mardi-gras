package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"reflect"
	"sync"
	"testing"

	"github.com/matt-wright86/mardi-gras/internal/codexapp"
)

// resumeServer is a scripted `codex app-server` that knows thread "T". It
// records every method the client calls; messages follow the schema codex
// 0.177.3 generates (thread/resume, turn/start).
type resumeServer struct {
	mu      sync.Mutex
	methods []string
	params  map[string]map[string]any
	review  string
}

func newResumeServer(t *testing.T, reviewer string) (*pipeTransport, *resumeServer) {
	t.Helper()
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	rs := &resumeServer{params: map[string]map[string]any{}, review: reviewer}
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
			rs.mu.Lock()
			rs.methods = append(rs.methods, method)
			rs.params[method] = params
			rs.mu.Unlock()
			id, hasID := m["id"]
			if !hasID {
				continue
			}
			switch method {
			case "thread/resume":
				_ = enc.Encode(map[string]any{"id": id, "result": map[string]any{
					"thread": map[string]any{"id": "T", "ephemeral": false, "historyMode": "legacy", "turns": []any{
						map[string]any{"id": "t1", "status": "completed", "items": []any{
							map[string]any{"type": "agentMessage", "id": "a1", "text": "earlier"},
						}},
					}},
					"model": "gpt-test", "approvalPolicy": params["approvalPolicy"], "approvalsReviewer": rs.review,
					"cwd": params["cwd"], "sandbox": map[string]any{"type": "workspaceWrite"},
				}})
			case "turn/start":
				_ = enc.Encode(map[string]any{"id": id, "result": map[string]any{"turn": map[string]any{"id": "t2", "status": "inProgress"}}})
			default:
				_ = enc.Encode(map[string]any{"id": id, "result": map[string]any{}})
			}
		}
	}()
	return &pipeTransport{clientRead: cr, clientWrite: cw}, rs
}

func (rs *resumeServer) called(method string) bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	for _, m := range rs.methods {
		if m == method {
			return true
		}
	}
	return false
}

// resumeOptions sets LaunchCodexAppOptions.ResumeThreadID by name so the test
// fails by assertion, not by a compile error, until the field exists.
func resumeOptions(t *testing.T, threadID string) LaunchCodexAppOptions {
	t.Helper()
	opts := LaunchCodexAppOptions{ProjectDir: "/tmp", ApprovalPolicy: "on-request"}
	f := reflect.ValueOf(&opts).Elem().FieldByName("ResumeThreadID")
	if !f.IsValid() {
		t.Fatal("LaunchCodexAppOptions.ResumeThreadID does not exist")
	}
	f.SetString(threadID)
	return opts
}

func TestLaunchCodexAppResumesThreadWithoutStarting(t *testing.T) {
	var rs *resumeServer
	prev := codexTransportFactory
	codexTransportFactory = func(LaunchCodexAppOptions) (codexapp.Transport, *codexapp.SubprocessTransport, error) {
		var tp *pipeTransport
		tp, rs = newResumeServer(t, "user")
		return tp, nil, nil
	}
	t.Cleanup(func() { codexTransportFactory = prev })

	h, err := LaunchCodexApp(context.Background(), resumeOptions(t, "T"))
	if err != nil {
		t.Fatalf("LaunchCodexApp resume: %v", err)
	}
	defer func() { _ = h.Close() }()
	if !rs.called("thread/resume") || rs.called("thread/start") {
		t.Fatalf("methods = %v, want thread/resume and no thread/start", rs.methods)
	}
	rs.mu.Lock()
	p := rs.params["thread/resume"]
	rs.mu.Unlock()
	if p["threadId"] != "T" || p["approvalsReviewer"] != "user" || p["approvalPolicy"] != "on-request" || p["sandbox"] != "workspace-write" {
		t.Fatalf("thread/resume params = %v", p)
	}
	// The resumed thread takes replies like a started one.
	sess, err := h.Reply(context.Background(), "continue")
	if err != nil {
		t.Fatalf("Reply on a resumed thread: %v", err)
	}
	if sess.ThreadID() != "T" {
		t.Fatalf("reply thread = %q, want T", sess.ThreadID())
	}
}

func TestLaunchCodexAppResumeEdgeCaseOtherReviewerFailsClosed(t *testing.T) {
	var rs *resumeServer
	prev := codexTransportFactory
	codexTransportFactory = func(LaunchCodexAppOptions) (codexapp.Transport, *codexapp.SubprocessTransport, error) {
		var tp *pipeTransport
		tp, rs = newResumeServer(t, "guardian_subagent")
		return tp, nil, nil
	}
	t.Cleanup(func() { codexTransportFactory = prev })

	h, err := LaunchCodexApp(context.Background(), resumeOptions(t, "T"))
	if err == nil {
		_ = h.Close()
		t.Fatal("resume under another reviewer must fail")
	}
	if rs.called("turn/start") {
		t.Fatal("no turn may start on a thread resumed under another reviewer")
	}
}
