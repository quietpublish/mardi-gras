package codexapp

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// newStderrTransport is a transport with only its stderr reader running.
func newStderrTransport() (*SubprocessTransport, *io.PipeWriter) {
	r, w := io.Pipe()
	s := &SubprocessTransport{stderr: r}
	s.stderrWG.Add(1)
	go s.drainStderr()
	return s, w
}

func TestStderrLines(t *testing.T) {
	s, w := newStderrTransport()
	for i := range stderrKeep + 10 {
		fmt.Fprintf(w, "line %d\n", i)
	}
	fmt.Fprint(w, "partial")
	_ = w.Close()
	s.stderrWG.Wait()

	got := s.StderrLines(3)
	want := fmt.Sprintf("line %d|line %d|line %d", stderrKeep+7, stderrKeep+8, stderrKeep+9)
	if strings.Join(got, "|") != want {
		t.Fatalf("StderrLines(3) = %q, want the last three: %s", got, want)
	}
	// Reading does not consume: diagnostics can ask twice.
	if again := s.StderrLines(3); strings.Join(again, "|") != want {
		t.Fatalf("second read = %q, want the same lines", again)
	}
	if all := s.StderrLines(1000); len(all) != stderrKeep {
		t.Fatalf("kept %d lines, want %d", len(all), stderrKeep)
	}
}

// A reader of the lines must never stall the stderr drain. The old
// channel buffer dropped its oldest line with a receive that raced
// StderrLines draining the channel; the drain then blocked forever and
// Close hung on stderrWG (mg-bfy.12). The old window was too narrow to hit
// reliably here; this guards the new buffer against any stall.
func TestStderrLinesEdgeCaseConcurrentReadNeverStallsDrain(t *testing.T) {
	for trial := range 20 {
		s, w := newStderrTransport()
		stop := make(chan struct{})
		go func() {
			for {
				select {
				case <-stop:
					return
				default:
					s.StderrLines(stderrKeep)
				}
			}
		}()
		done := make(chan struct{})
		go func() {
			for i := range 2000 {
				fmt.Fprintf(w, "line %d\n", i)
			}
			_ = w.Close()
			s.stderrWG.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			close(stop)
			t.Fatalf("trial %d: the stderr drain stalled", trial)
		}
		close(stop)
	}
}
