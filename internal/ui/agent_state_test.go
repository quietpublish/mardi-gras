package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The Detail panel's badge and the Gas Town panel draw the same symbol for
// every agent state. The badge kept its own switch without propelled, so a
// propelled agent showed a bolt in Gas Town and idle in Detail (mg-bfy.17).
func TestStateBadgeUsesAgentStateSymbol(t *testing.T) {
	want := map[string]string{
		"working": SymWorking, "spawning": SymSpawning, "backoff": SymBackoff, "degraded": SymBackoff,
		"stuck": SymStuck, "awaiting-gate": SymGate, "fix_needed": SymFixNeeded, "propelled": SymPropelled,
		"patrolling": SymPatrolling, "paused": SymPaused, "muted": SymPaused, "idle": SymIdle, "": SymIdle,
	}
	for state, sym := range want {
		if got := AgentStateSymbol(state); got != sym {
			t.Errorf("AgentStateSymbol(%q) = %q, want %q", state, got, sym)
		}
		if badge := ansi.Strip(StateBadge(state)); !strings.HasPrefix(badge, sym+" ") {
			t.Errorf("StateBadge(%q) = %q, want it to start with %q", state, badge, sym)
		}
	}
}
