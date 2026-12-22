package codexapp

import (
	"errors"
	"io"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// SubprocessTransport runs `codex app-server` as a child process and proxies
// stdio for the Client. Stderr is captured into Logs for inclusion in error
// messages; it is intentionally not echoed to mg's terminal since the parent
// is a fullscreen TUI.
type SubprocessTransport struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr io.ReadCloser

	// stderrTail holds the last stderrKeep lines. A mutex-guarded slice,
	// not a channel: the channel's drop-oldest receive raced StderrLines,
	// which drained it, and could block the reader forever, hanging Close
	// on stderrWG (mg-bfy.12).
	stderrMu   sync.Mutex
	stderrTail []string
	stderrWG   sync.WaitGroup

	closeOnce sync.Once
	closed    bool
	closeMu   sync.Mutex
}

// SubprocessOption customizes SubprocessTransport construction.
type SubprocessOption func(*subprocessOptions)

type subprocessOptions struct {
	binary string
	args   []string
	dir    string
	env    []string
}

// WithBinary overrides the codex binary path. Defaults to "codex".
func WithBinary(path string) SubprocessOption {
	return func(o *subprocessOptions) { o.binary = path }
}

// WithExtraArgs appends arguments to `codex app-server`.
func WithExtraArgs(args ...string) SubprocessOption {
	return func(o *subprocessOptions) { o.args = append(o.args, args...) }
}

// WithDir sets the working directory of the subprocess.
func WithDir(dir string) SubprocessOption {
	return func(o *subprocessOptions) { o.dir = dir }
}

// WithEnv supplies an environment for the subprocess. If empty, os.Environ()
// is used.
func WithEnv(env []string) SubprocessOption {
	return func(o *subprocessOptions) { o.env = env }
}

// SpawnSubprocess launches `codex app-server` and returns a Transport wired
// to its stdio.
func SpawnSubprocess(opts ...SubprocessOption) (*SubprocessTransport, error) {
	o := subprocessOptions{
		binary: "codex",
		args:   []string{"app-server"},
	}
	for _, opt := range opts {
		opt(&o)
	}

	cmd := exec.Command(o.binary, o.args...) //nolint:gosec // binary is a configured codex path, not user input
	if o.dir != "" {
		cmd.Dir = o.dir
	}
	if len(o.env) > 0 {
		cmd.Env = o.env
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		_ = stderr.Close()
		return nil, err
	}

	t := &SubprocessTransport{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		stderr: stderr,
	}
	t.stderrWG.Add(1)
	go t.drainStderr()
	return t, nil
}

// Reader implements Transport.
func (s *SubprocessTransport) Reader() io.Reader { return s.stdout }

// Writer implements Transport.
func (s *SubprocessTransport) Writer() io.Writer { return s.stdin }

// Close terminates the subprocess. It first closes stdin (giving codex a
// chance to exit cleanly), then waits up to 2 seconds, then SIGTERMs, then
// SIGKILLs. Idempotent.
func (s *SubprocessTransport) Close() error {
	var err error
	s.closeOnce.Do(func() {
		s.closeMu.Lock()
		s.closed = true
		s.closeMu.Unlock()
		_ = s.stdin.Close()

		done := make(chan error, 1)
		go func() { done <- s.cmd.Wait() }()

		select {
		case err = <-done:
		case <-time.After(2 * time.Second):
			_ = s.cmd.Process.Signal(syscall.SIGTERM)
			select {
			case err = <-done:
			case <-time.After(1 * time.Second):
				_ = s.cmd.Process.Kill()
				err = <-done
			}
		}

		_ = s.stdout.Close()
		_ = s.stderr.Close()
		s.stderrWG.Wait()

		// Treat expected shutdown errors as success.
		if err != nil {
			if ee := (&exec.ExitError{}); errors.As(err, &ee) {
				// Subprocess exited non-zero — fine if we initiated shutdown.
				err = nil
			}
		}
	})
	return err
}

// stderrKeep is how many stderr lines the transport keeps for diagnostics.
const stderrKeep = 64

// StderrLines returns the last limit stderr lines, oldest first. Reading
// does not consume them, so later diagnostics still see them.
func (s *SubprocessTransport) StderrLines(limit int) []string {
	s.stderrMu.Lock()
	defer s.stderrMu.Unlock()
	if limit <= 0 {
		return nil
	}
	from := max(len(s.stderrTail)-limit, 0)
	return append([]string(nil), s.stderrTail[from:]...)
}

func (s *SubprocessTransport) addStderrLine(line string) {
	s.stderrMu.Lock()
	defer s.stderrMu.Unlock()
	s.stderrTail = append(s.stderrTail, line)
	if over := len(s.stderrTail) - stderrKeep; over > 0 {
		s.stderrTail = append(s.stderrTail[:0], s.stderrTail[over:]...)
	}
}

func (s *SubprocessTransport) drainStderr() {
	defer s.stderrWG.Done()
	buf := make([]byte, 4096)
	var carry []byte
	for {
		n, err := s.stderr.Read(buf)
		if n > 0 {
			carry = append(carry, buf[:n]...)
			start := 0
			for i, b := range carry {
				if b == '\n' {
					s.addStderrLine(string(carry[start:i]))
					start = i + 1
				}
			}
			carry = append(carry[:0], carry[start:]...)
		}
		if err != nil {
			return
		}
	}
}
