package views

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
)

// Every row fills the parade exactly and keeps its priority badge, whatever
// the title's script, the ID's length or the agent's name (mg-bfy.16). The
// row budget used to be summed by hand: a CJK title clipped the P1 badge and
// left a row one column short.
func TestRenderIssueRowWidth(t *testing.T) {
	long := strings.Repeat("Refit the beads cannon ", 6)
	issues := []data.Issue{
		{ID: "mg-1", Title: "数据库迁移在启动时失败并且重试没有恢复连接池", Status: data.StatusOpen, Priority: 1, IssueType: data.TypeTask},
		{ID: "mg-2", Title: "🎉🎭🎺 parade 🎉🎭🎺 float " + long, Status: data.StatusOpen, Priority: 2, IssueType: data.TypeTask, CommentCount: 12},
		{ID: "mardi_gras-bfy.10.3", Title: long, Status: data.StatusOpen, Priority: 3, IssueType: data.TypeTask},
		{ID: "mg-4", Title: "日本語のタイトル " + long, Status: data.StatusInProgress, Priority: 0, IssueType: data.TypeTask},
		{ID: "mg-5", Title: "short", Status: data.StatusOpen, Priority: 1, IssueType: data.TypeTask},
	}
	for _, width := range []int{50, 64, 80, 101, 140} {
		p := NewParade(issues, width, 40, data.DefaultBlockingTypes)
		p.ActiveAgents = map[string]string{"mg-4": "furiosa"}
		p.TownStatus = &gastown.TownStatus{Agents: []gastown.AgentRuntime{{Name: "polecat-furiosa-the-long-named", HookBead: "mg-4"}}}
		for _, iss := range issues {
			item := itemFor(p, iss.ID)
			if item == nil {
				t.Fatalf("%s not in parade", iss.ID)
			}
			for _, selected := range []bool{false, true} {
				row := ansi.Strip(p.renderIssue(*item, selected, 0))
				name := fmt.Sprintf("width %d %s selected=%v", width, iss.ID, selected)
				if got := ansi.StringWidth(row); got != width {
					t.Errorf("%s: row is %d cells, want %d\n%q", name, got, width, row)
				}
				if badge := fmt.Sprintf("P%d", iss.Priority); !strings.Contains(row, badge) {
					t.Errorf("%s: row lost its %s badge\n%q", name, badge, row)
				}
			}
		}
	}
}
