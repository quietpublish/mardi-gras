package data

import (
	"slices"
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

// mockExecCapture records bd writes. Every write runs under --json, so the
// mock checks for it (see writeCall) and records the call without it,
// keeping the argv tests about the rest.
func mockExecCapture(err error) (calls *[][]string, restore func()) {
	var c [][]string
	orig := runWithTimeout
	runWithTimeout = func(_ time.Duration, name string, args ...string) ([]byte, error) {
		c = append(c, writeCall(name, args))
		return nil, err
	}
	return &c, func() { runWithTimeout = orig }
}

// writeCall is name and args with the --json every write carries removed. A
// write without it records MISSING-json; one with it after a "--", where bd
// reads it as a positional argument, records JSON-AFTER-SEPARATOR.
func writeCall(name string, args []string) []string {
	call := append([]string{name}, args...)
	j := slices.Index(call, "--json")
	if j < 0 {
		return append(call, "MISSING-json")
	}
	if sep := slices.Index(call, "--"); sep >= 0 && sep < j {
		return append(call, "JSON-AFTER-SEPARATOR")
	}
	return slices.Delete(call, j, j+1)
}

// mockRunGuarded replaces runWithTimeout: a call carrying an --if-* guard
// fails with guardErr, any other succeeds. It captures every call.
func mockRunGuarded(guardErr error) (calls *[][]string, restore func()) {
	var c [][]string
	orig := runWithTimeout
	runWithTimeout = func(_ time.Duration, name string, args ...string) ([]byte, error) {
		c = append(c, writeCall(name, args))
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
