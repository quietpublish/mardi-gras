package main

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runMainEnv makes the test binary run main() instead of the tests, so a test
// can start mg the way a user does without building it.
const runMainEnv = "MG_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// runMg runs mg with only the given settings in its environment and returns
// what it printed. mg must exit 0.
func runMg(t *testing.T, env map[string]string, args ...string) (stdout, stderr string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...) //nolint:gosec // this test binary
	cmd.Env = []string{
		runMainEnv + "=1", "HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"),
		// CI runs these with -race and -coverprofile. Without these two, a race
		// binary sleeps a second at exit and a coverage one warns on stderr.
		"GORACE=atexit_sleep_ms=0", "GOCOVERDIR=" + t.TempDir(),
	}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("mg %v: %v\n%s", args, err, errBuf.String())
	}
	return outBuf.String(), errBuf.String()
}

func runMgStatus(t *testing.T, env map[string]string, args ...string) (stdout, stderr string) {
	t.Helper()
	sample := filepath.Join("..", "..", "testdata", "sample.jsonl")
	return runMg(t, env, append([]string{"--status", "--path", sample}, args...)...)
}

// badSettings maps each setting that accepts only certain values to a value it
// does not accept and the one line mg prints for it.
var badSettings = map[string]struct{ value, want string }{
	"MG_AGENT_RUNTIME": {"cluade", `Warning: invalid MG_AGENT_RUNTIME "cluade" (want claude, cursor, cursor-agent, or codex); using the default detection order`},
	"MG_NO_ANIMATIONS": {"true", `Warning: invalid MG_NO_ANIMATIONS "true" (want 1); animations stay on`},
	"MG_EVENTS":        {"no", `Warning: invalid MG_EVENTS "no" (want off or auto); using auto`},
	"MG_BD_SERVE":      {"127.0.0.1:8181", `Warning: invalid MG_BD_SERVE "127.0.0.1:8181" (want an http(s) URL); ignoring it`},
	"MG_JEV":           {"0", `Warning: invalid MG_JEV "0" (want off); ignoring it`},
	"MG_JEV_SCOPE":     {"minimum", `Warning: invalid MG_JEV_SCOPE "minimum" (want minimal or standard); using standard`},
	"MG_THEME":         {"neon", `Warning: unknown theme "neon" (want auto, dark, or light); using dark`},
	"MG_CMD_TIMEOUT":   {"60s", `Warning: invalid MG_CMD_TIMEOUT "60s" (want a whole number of seconds greater than 0); using default of 30`},
}

func TestStatusWarnsOnBadSetting(t *testing.T) {
	plain, _ := runMgStatus(t, nil)
	for name, bad := range badSettings {
		t.Run(name, func(t *testing.T) {
			stdout, stderr := runMgStatus(t, map[string]string{name: bad.value})
			if stderr != bad.want+"\n" {
				t.Errorf("stderr = %q, want %q", stderr, bad.want+"\n")
			}
			if stdout != plain {
				t.Errorf("stdout = %q, want %q as without the setting", stdout, plain)
			}
		})
	}
}

func TestStatusWarnsOncePerBadSetting(t *testing.T) {
	env := map[string]string{}
	for name, bad := range badSettings {
		env[name] = bad.value
	}
	_, stderr := runMgStatus(t, env)
	for _, bad := range badSettings {
		if n := strings.Count(stderr, bad.want+"\n"); n != 1 {
			t.Errorf("%q printed %d times, want 1", bad.want, n)
		}
	}
	if n := strings.Count(stderr, "\n"); n != len(badSettings) {
		t.Errorf("%d lines, want %d:\n%s", n, len(badSettings), stderr)
	}
}

func TestStatusWarnsOnBadFlag(t *testing.T) {
	const badTimeout = ` (want a whole number of seconds greater than 0); ignoring it`
	cases := []struct{ flag, value, want string }{
		{"--agent", "cluade", `Warning: invalid --agent "cluade" (want claude, cursor, cursor-agent, or codex); using the default detection order`},
		{"--theme", "neon", badSettings["MG_THEME"].want},
		{"--cmd-timeout", "-3", `Warning: invalid --cmd-timeout "-3"` + badTimeout},
		{"--cmd-timeout", "0", `Warning: invalid --cmd-timeout "0"` + badTimeout},
	}
	for _, c := range cases {
		t.Run(c.flag+"="+c.value, func(t *testing.T) {
			if _, stderr := runMgStatus(t, nil, c.flag, c.value); stderr != c.want+"\n" {
				t.Errorf("stderr = %q, want %q", stderr, c.want+"\n")
			}
		})
	}
}

// A flag that decides the outcome leaves nothing to say about the variable it
// overrides.
func TestStatusFlagSilencesBadEnv(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"MG_AGENT_RUNTIME", []string{"--agent", "codex"}},
		{"MG_THEME", []string{"--theme", "light"}},
		{"MG_CMD_TIMEOUT", []string{"--cmd-timeout", "60"}},
		{"MG_NO_ANIMATIONS", []string{"--no-animations"}},
		{"MG_JEV", []string{"--no-jev"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := map[string]string{c.name: badSettings[c.name].value}
			if _, stderr := runMgStatus(t, env, c.args...); stderr != "" {
				t.Errorf("unexpected warning %q", stderr)
			}
		})
	}
}

func TestStatusAcceptedSettingNoWarning(t *testing.T) {
	accepted := map[string][]string{
		"MG_AGENT_RUNTIME": {"claude", "Cursor", "cursor-agent", " codex "},
		"MG_NO_ANIMATIONS": {"1"},
		"MG_EVENTS":        {"off", "OFF", "auto"},
		"MG_BD_SERVE":      {"http://127.0.0.1:8181", "HTTPS://example.com/", " http://localhost "},
		"MG_JEV":           {"off", " Off "},
		"MG_JEV_SCOPE":     {"minimal", "Standard"},
		"MG_THEME":         {"light", "DARK", "auto"},
	}
	for name := range badSettings {
		if name == "MG_CMD_TIMEOUT" {
			continue // TestResolveCmdTimeout* cover it, and it rejects blanks
		}
		for _, value := range append(accepted[name], "", "  ") {
			t.Run(name+"="+value, func(t *testing.T) {
				if _, stderr := runMgStatus(t, map[string]string{name: value}); stderr != "" {
					t.Errorf("unexpected warning %q", stderr)
				}
			})
		}
	}
}

func TestStatusWarnsOnBadJevURL(t *testing.T) {
	bad := map[string]string{"MG_JEV_API_KEY": "k", "MG_JEV_URL": "ftp://localhost"}
	_, stderr := runMgStatus(t, bad)
	if strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "MG_JEV_URL") || !strings.Contains(stderr, "running without Jev") {
		t.Errorf("stderr = %q, want one line about MG_JEV_URL", stderr)
	}

	if _, stderr := runMgStatus(t, bad, "--no-jev"); stderr != "" {
		t.Errorf("--no-jev: unexpected warning %q", stderr)
	}
	off := maps.Clone(bad)
	off["MG_JEV"] = "off"
	if _, stderr := runMgStatus(t, off); stderr != "" {
		t.Errorf("MG_JEV=off: unexpected warning %q", stderr)
	}
}

func TestVersionWarnsOnBadSetting(t *testing.T) {
	bad := badSettings["MG_JEV"]
	stdout, stderr := runMg(t, map[string]string{"MG_JEV": bad.value}, "--version")
	if stdout != "mg "+version+"\n" {
		t.Errorf("stdout = %q, want only the version", stdout)
	}
	if stderr != bad.want+"\n" {
		t.Errorf("stderr = %q, want %q", stderr, bad.want+"\n")
	}
}
