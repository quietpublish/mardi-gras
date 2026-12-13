package codexapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SessionOptions controls the thread StartSession opens. Only Prompt is
// required; zero values are omitted so the server uses its defaults.
type SessionOptions struct {
	Prompt         string
	Cwd            string
	Sandbox        string // "read-only" | "workspace-write" | "danger-full-access"
	ApprovalPolicy string // "untrusted" | "on-request" | "never"
	Model          string
	// ApprovalsReviewer is who answers approval requests: "user" routes them
	// to mg. Sent as the thread parameter and as a config override, and when
	// set the server's effective value must match or StartSession fails:
	// a config.toml reviewer such as guardian_subagent used to approve
	// escalations mg never saw (mg-xge.4).
	ApprovalsReviewer string
	// Config overrides individual settings from CODEX_HOME/config.toml for
	// this thread.
	Config map[string]any
}

// ThreadInfo is what thread/start reports the server actually applied.
type ThreadInfo struct {
	ID                string
	Model             string
	ApprovalPolicy    string
	ApprovalsReviewer string
	Cwd               string

	turnsCursor string // thread/resume: cursor for a paginated thread's history
}

// Session is one turn on a thread: it streams the turn's events and ends
// with its result. Replies run as new turns (StartReplySession) on the same
// thread and process.
//
// A session ends when:
//   - the server reports turn/completed (completed, failed or interrupted)
//   - the transport closes underneath it
//   - Cancel is called (it interrupts the turn)
type Session struct {
	client   *Client
	threadID string
	turnID   atomic.Value // string

	events chan CodexEvent
	done   chan SessionResult

	lastMu    sync.Mutex
	lastAgent string

	finishOnce sync.Once
	closeOnce  sync.Once

	// evMu guards delivery into events against closeEvents, so readLoop can
	// never send on a channel a finishing session just closed.
	evMu     sync.Mutex
	evClosed bool
}

// SessionResult is the terminal outcome of a turn.
type SessionResult struct {
	ThreadID string
	Content  string
	Err      error
}

// StartSession opens a thread with opts and runs its first turn with
// opts.Prompt. The returned Session's first event is session_configured,
// carrying the settings the server applied.
func (c *Client) StartSession(ctx context.Context, opts SessionOptions) (*Session, error) {
	if opts.Prompt == "" {
		return nil, errors.New("codexapp: SessionOptions.Prompt is required")
	}
	info, err := c.StartThread(ctx, opts)
	if err != nil {
		return nil, err
	}
	if opts.ApprovalsReviewer != "" && info.ApprovalsReviewer != opts.ApprovalsReviewer {
		return nil, fmt.Errorf("codex applied approvals reviewer %q, not %q: refusing to run with approvals mg would not see",
			info.ApprovalsReviewer, opts.ApprovalsReviewer)
	}
	return c.startTurn(ctx, info.ID, opts.Prompt, &info)
}

// StartReplySession runs another turn with prompt on an existing thread. The
// previous turn must have completed.
func (c *Client) StartReplySession(ctx context.Context, threadID, prompt string) (*Session, error) {
	if prompt == "" {
		return nil, errors.New("codexapp: StartReplySession requires a prompt")
	}
	if threadID == "" {
		return nil, errors.New("codexapp: StartReplySession requires a threadID")
	}
	return c.startTurn(ctx, threadID, prompt, nil)
}

// StartThread sends thread/start and reports what the server applied. The
// thread is persisted (codex writes it under CODEX_HOME), so it can be
// resumed later with ResumeThread.
func (c *Client) StartThread(ctx context.Context, opts SessionOptions) (ThreadInfo, error) {
	params := threadParams(opts)
	params["serviceName"] = clientName
	raw, err := c.Call(ctx, methodThreadStart, params)
	if err != nil {
		return ThreadInfo{}, fmt.Errorf("thread/start: %w", err)
	}
	info, _, err := decodeThread(raw)
	if err != nil {
		return ThreadInfo{}, fmt.Errorf("thread/start: %w", err)
	}
	return info, nil
}

// threadParams are the settings shared by thread/start and thread/resume.
func threadParams(opts SessionOptions) map[string]any {
	params := map[string]any{}
	set := func(k, v string) {
		if v != "" {
			params[k] = v
		}
	}
	set("cwd", opts.Cwd)
	set("sandbox", opts.Sandbox)
	set("approvalPolicy", opts.ApprovalPolicy)
	set("model", opts.Model)
	set("approvalsReviewer", opts.ApprovalsReviewer)
	config := map[string]any{}
	for k, v := range opts.Config {
		config[k] = v
	}
	if opts.ApprovalsReviewer != "" {
		config["approvals_reviewer"] = opts.ApprovalsReviewer
	}
	if len(config) > 0 {
		params["config"] = config
	}
	return params
}

// historyTurn is one turn of a thread's saved history.
type historyTurn struct {
	ID     string            `json:"id"`
	Status string            `json:"status"`
	Items  []json.RawMessage `json:"items"`
	// StartedAt and CompletedAt are Unix seconds; codex leaves them null in
	// older history.
	StartedAt   *int64 `json:"startedAt"`
	CompletedAt *int64 `json:"completedAt"`
}

// unixTime is a codex Unix-seconds timestamp as a time, zero when absent.
func unixTime(sec *int64) time.Time {
	if sec == nil || *sec <= 0 {
		return time.Time{}
	}
	return time.Unix(*sec, 0)
}

// decodeThread reads a thread/start or thread/resume response: what the
// server applied, and the saved turns the response carries.
func decodeThread(raw json.RawMessage) (ThreadInfo, []historyTurn, error) {
	var res struct {
		Thread struct {
			ID    string        `json:"id"`
			Turns []historyTurn `json:"turns"`
		} `json:"thread"`
		Model                string `json:"model"`
		ApprovalPolicy       any    `json:"approvalPolicy"`
		ApprovalsReviewer    string `json:"approvalsReviewer"`
		Cwd                  string `json:"cwd"`
		TurnsBackwardsCursor string `json:"turnsBackwardsCursor"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return ThreadInfo{}, nil, fmt.Errorf("decode: %w", err)
	}
	if res.Thread.ID == "" {
		return ThreadInfo{}, nil, errors.New("no thread id in response")
	}
	policy, _ := res.ApprovalPolicy.(string) // a granular policy is an object
	info := ThreadInfo{ID: res.Thread.ID, Model: res.Model, ApprovalPolicy: policy, ApprovalsReviewer: res.ApprovalsReviewer, Cwd: res.Cwd}
	info.turnsCursor = res.TurnsBackwardsCursor
	return info, res.Thread.Turns, nil
}

// ResumeThread re-attaches to a saved thread with thread/resume and returns
// what the server applied plus the thread's earlier turns as transcript
// events, in order, built by the same translation live turns use. It enforces
// the same safety settings as a new session: if the server reports another
// approvals reviewer or approval policy than opts asked for, it returns an
// error and nothing of the thread. A turn that was still running when the
// thread was saved comes back as interrupted.
//
// The errors ErrThreadNotFound and ErrResumeUnsupported (errors.Is) tell a
// missing thread from a server without thread/resume.
//
// History comes from the thread/resume response. For a paginated thread
// (codex 0.177+, which leaves turns empty and returns a cursor) one page of
// thread/turns/list is read instead; deeper paging is not done.
func (c *Client) ResumeThread(ctx context.Context, threadID string, opts SessionOptions) (ThreadInfo, []CodexEvent, error) {
	if threadID == "" {
		return ThreadInfo{}, nil, errors.New("codexapp: ResumeThread requires a threadID")
	}
	params := threadParams(opts)
	params["threadId"] = threadID
	raw, err := c.Call(ctx, methodThreadResume, params)
	if err != nil {
		return ThreadInfo{}, nil, resumeError(err)
	}
	info, turns, err := decodeThread(raw)
	if err != nil {
		return ThreadInfo{}, nil, fmt.Errorf("thread/resume: %w", err)
	}
	if opts.ApprovalsReviewer != "" && info.ApprovalsReviewer != opts.ApprovalsReviewer {
		return ThreadInfo{}, nil, fmt.Errorf("codex applied approvals reviewer %q, not %q: refusing to resume with approvals mg would not see",
			info.ApprovalsReviewer, opts.ApprovalsReviewer)
	}
	if opts.ApprovalPolicy != "" && info.ApprovalPolicy != "" && info.ApprovalPolicy != opts.ApprovalPolicy {
		return ThreadInfo{}, nil, fmt.Errorf("codex applied approval policy %q, not %q: refusing to resume under another policy",
			info.ApprovalPolicy, opts.ApprovalPolicy)
	}
	if len(turns) == 0 && info.turnsCursor != "" {
		turns = c.pagedTurns(ctx, info.ID, info.turnsCursor)
	}
	info.turnsCursor = ""
	return info, replayTurns(info.ID, turns), nil
}

// resumeError types a thread/resume failure.
func resumeError(err error) error {
	var rpc *RPCError
	if !errors.As(err, &rpc) {
		return fmt.Errorf("thread/resume: %w", err)
	}
	msg := strings.ToLower(rpc.Message)
	switch {
	case rpc.Code == rpcMethodNotFound:
		return fmt.Errorf("%w (%s)", ErrResumeUnsupported, rpc.Message)
	case strings.Contains(msg, "not found") || strings.Contains(msg, "no rollout"):
		return fmt.Errorf("%w (%s)", ErrThreadNotFound, rpc.Message)
	}
	return fmt.Errorf("thread/resume: %w", err)
}

// pagedTurns reads the newest page of a paginated thread's turns, oldest
// first. A failure yields no history rather than failing the resume.
func (c *Client) pagedTurns(ctx context.Context, threadID, cursor string) []historyTurn {
	raw, err := c.Call(ctx, methodTurnsList, map[string]any{"threadId": threadID, "cursor": cursor, "sortDirection": "desc", "limit": 50})
	if err != nil {
		return nil
	}
	var res struct {
		Data []historyTurn `json:"data"`
	}
	if json.Unmarshal(raw, &res) != nil {
		return nil
	}
	for i, j := 0, len(res.Data)-1; i < j; i, j = i+1, j-1 {
		res.Data[i], res.Data[j] = res.Data[j], res.Data[i]
	}
	return res.Data
}

// replayTurns turns saved turns into transcript events by feeding translate
// the notifications a live turn would have produced, so history and live
// events cannot drift. A turn still marked inProgress ends as interrupted,
// and its unfinished items never complete.
func replayTurns(threadID string, turns []historyTurn) []CodexEvent {
	var scratch *Session // one per turn, as live: last_agent_message does not carry over
	var out []CodexEvent
	var at time.Time
	emit := func(method string, params any) {
		b, _ := json.Marshal(params)
		for _, msg := range translate(method, b, scratch) {
			out = append(out, CodexEvent{Meta: EventMeta{ThreadID: threadID}, Msg: msg, At: at})
		}
	}
	for _, turn := range turns {
		scratch = &Session{threadID: threadID}
		// Items carry no time of their own: they are stamped with the turn's
		// start, and its completion with the turn's end when codex has one.
		at = unixTime(turn.StartedAt)
		emit("turn/started", map[string]any{"threadId": threadID, "turn": map[string]any{"id": turn.ID}})
		for _, raw := range turn.Items {
			var it threadItem
			if json.Unmarshal(raw, &it) != nil {
				continue
			}
			emit("item/started", map[string]any{"threadId": threadID, "item": raw})
			if it.Status != "inProgress" {
				emit("item/completed", map[string]any{"threadId": threadID, "item": raw})
			}
		}
		status := turn.Status
		if status == "inProgress" || status == "" {
			status = "interrupted"
		}
		if end := unixTime(turn.CompletedAt); !end.IsZero() {
			at = end
		}
		emit("turn/completed", map[string]any{"threadId": threadID, "turn": map[string]any{"id": turn.ID, "status": status}})
	}
	return out
}

// startTurn registers a Session for threadID and sends turn/start. info,
// when set, is announced first as session_configured.
func (c *Client) startTurn(ctx context.Context, threadID, prompt string, info *ThreadInfo) (*Session, error) {
	s := &Session{
		client:   c,
		threadID: threadID,
		events:   make(chan CodexEvent, c.eventBuffer),
		done:     make(chan SessionResult, 1),
	}
	if info != nil {
		b, _ := json.Marshal(map[string]any{"type": "session_configured", "thread_id": info.ID,
			"model": info.Model, "approval_policy": info.ApprovalPolicy, "cwd": info.Cwd})
		s.deliver(CodexEvent{Meta: EventMeta{ThreadID: threadID}, Msg: b})
	}
	// Register before writing: the server streams the turn's notifications
	// as soon as it reads turn/start, and readLoop drops events for a thread
	// with no live session.
	if prev, loaded := c.sessions.Swap(threadID, s); loaded {
		if p, ok := prev.(*Session); ok {
			p.finish(SessionResult{ThreadID: threadID, Err: errors.New("superseded by a new turn")})
		}
	}

	raw, err := c.Call(ctx, methodTurnStart, map[string]any{
		"threadId": threadID,
		"input":    []map[string]any{{"type": "text", "text": prompt, "text_elements": []any{}}},
	})
	if err != nil {
		c.sessions.CompareAndDelete(threadID, s)
		s.closeEvents()
		return nil, fmt.Errorf("turn/start: %w", err)
	}
	var res struct {
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	if json.Unmarshal(raw, &res) == nil {
		s.setTurnID(res.Turn.ID)
	}
	return s, nil
}

// Events returns the turn's transcript events. The channel is closed when
// the turn ends.
func (s *Session) Events() <-chan CodexEvent {
	return s.events
}

// Done yields the turn's result exactly once.
func (s *Session) Done() <-chan SessionResult {
	return s.done
}

// ThreadID returns the thread this turn runs on.
func (s *Session) ThreadID() string {
	return s.threadID
}

// TurnID returns the turn's id, once the server has reported it.
func (s *Session) TurnID() string {
	if v, ok := s.turnID.Load().(string); ok {
		return v
	}
	return ""
}

func (s *Session) setTurnID(id string) {
	if id != "" {
		s.turnID.Store(id)
	}
}

func (s *Session) lastAgentMessage() string {
	s.lastMu.Lock()
	defer s.lastMu.Unlock()
	return s.lastAgent
}

func (s *Session) setLastAgentMessage(text string) {
	s.lastMu.Lock()
	defer s.lastMu.Unlock()
	s.lastAgent = text
}

// Cancel interrupts the turn. The server answers with turn/completed
// (interrupted), which ends the session; if it does not within a few
// seconds, the session ends anyway.
func (s *Session) Cancel() {
	turn := s.TurnID()
	go func() {
		if turn != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_, _ = s.client.Call(ctx, methodTurnInterrupt, map[string]any{"threadId": s.threadID, "turnId": turn})
		}
		select {
		case <-time.After(3 * time.Second):
			s.finish(SessionResult{ThreadID: s.threadID, Err: errors.New("turn interrupted")})
		case <-s.client.Done():
		}
	}()
}

// finish ends the turn with res: it unregisters the session, closes Events
// and sends res on Done. Only the first call has an effect.
func (s *Session) finish(res SessionResult) {
	s.finishOnce.Do(func() {
		s.client.sessions.CompareAndDelete(s.threadID, s)
		s.closeEvents()
		s.done <- res
	})
}

// closeEvents closes the events channel. Events already buffered stay
// readable, so a final agent_message emitted just before turn/completed is
// still seen.
func (s *Session) closeEvents() {
	s.evMu.Lock()
	defer s.evMu.Unlock()
	s.closeOnce.Do(func() {
		s.evClosed = true
		close(s.events)
	})
}

// deliver pushes an event, dropping the oldest when the buffer is full.
// Serialized with closeEvents under evMu.
func (s *Session) deliver(ev CodexEvent) {
	s.evMu.Lock()
	defer s.evMu.Unlock()
	if s.evClosed {
		return
	}
	select {
	case s.events <- ev:
	default:
		select {
		case <-s.events:
		default:
		}
		select {
		case s.events <- ev:
		default:
		}
	}
}
