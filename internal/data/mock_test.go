package data

import (
	"strings"
	"time"
)

// mockRun replaces runWithTimeout with a stub returning fixed output.
func mockRun(output []byte, err error) func() {
	orig := runWithTimeout
	runWithTimeout = func(_ time.Duration, _ string, _ ...string) ([]byte, error) {
		return output, err
	}
	return func() { runWithTimeout = orig }
}

// mockRunCapture replaces runWithTimeout, capturing all calls.
func mockRunCapture(output []byte, err error) (calls *[][]string, restore func()) {
	var c [][]string
	orig := runWithTimeout
	runWithTimeout = func(_ time.Duration, name string, args ...string) ([]byte, error) {
		c = append(c, append([]string{name}, args...))
		return output, err
	}
	return &c, func() { runWithTimeout = orig }
}

// mockExecCapture records bd writes, which run through runWithTimeout and
// keep its output only for stderr, capturing all calls.
func mockExecCapture(err error) (calls *[][]string, restore func()) {
	return mockRunCapture(nil, err)
}

// mockRunGuarded replaces runWithTimeout: a call carrying an --if-* guard
// fails with guardErr, any other succeeds. It captures every call.
func mockRunGuarded(guardErr error) (calls *[][]string, restore func()) {
	var c [][]string
	orig := runWithTimeout
	runWithTimeout = func(_ time.Duration, name string, args ...string) ([]byte, error) {
		c = append(c, append([]string{name}, args...))
		for _, a := range args {
			if strings.HasPrefix(a, "--if-") {
				return nil, guardErr
			}
		}
		return nil, nil
	}
	return &c, func() { runWithTimeout = orig }
}

// split separates guarded calls from plain ones.
func split(calls [][]string) (guarded, plain [][]string) {
	for _, c := range calls {
		if strings.Contains(strings.Join(c, " "), " --if-") {
			guarded = append(guarded, c)
		} else {
			plain = append(plain, c)
		}
	}
	return guarded, plain
}
