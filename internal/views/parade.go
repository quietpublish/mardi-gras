// Package views provides the main TUI panels: the parade list, issue detail
// panel, Gas Town dashboard, and problems overlay.
package views

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/matt-wright86/mardi-gras/internal/data"
	"github.com/matt-wright86/mardi-gras/internal/gastown"
	"github.com/matt-wright86/mardi-gras/internal/ui"
)

// paradeSection defines how each parade group renders.
type paradeSection struct {
	Title          string
	Symbol         string
	Style          lipgloss.Style
	Color          color.Color
	Status         data.ParadeStatus
	BorderVertical string
}

// sections is built per call (not a package var) so a theme switch at startup
// is reflected in the captured styles and pre-rendered borders.
func sections() []paradeSection {
	return []paradeSection{
		{Title: "Rolling", Symbol: ui.SymRolling, Style: ui.SectionRolling, Color: ui.StatusRolling, Status: data.ParadeRolling, BorderVertical: lipgloss.NewStyle().Foreground(ui.StatusRolling).Render(ui.BoxVertical)},
		{Title: "Lined Up", Symbol: ui.SymLinedUp, Style: ui.SectionLinedUp, Color: ui.StatusLinedUp, Status: data.ParadeLinedUp, BorderVertical: lipgloss.NewStyle().Foreground(ui.StatusLinedUp).Render(ui.BoxVertical)},
		{Title: "Stalled", Symbol: ui.SymStalled, Style: ui.SectionStalled, Color: ui.StatusStalled, Status: data.ParadeStalled, BorderVertical: lipgloss.NewStyle().Foreground(ui.StatusStalled).Render(ui.BoxVertical)},
		{Title: "Past the Stand", Symbol: ui.SymPassed, Style: ui.SectionPassed, Color: ui.StatusPassed, Status: data.ParadePastTheStand, BorderVertical: lipgloss.NewStyle().Foreground(ui.StatusPassed).Render(ui.BoxVertical)},
	}
}

// ParadeItem is a renderable entry — a section header, footer, or issue.
type ParadeItem struct {
	IsHeader   bool
	IsFooter   bool
	Section    paradeSection
	Issue      *data.Issue
	Eval       *data.DepEval
	RenderedID string // cached styled ID (heat color)
	Depth      int    // indent level within this section (see data.OrderHierarchically)
	Hidden     int    // descendants folded away under this row (0 unless collapsed)
}

// isSelectable returns true if this item can receive the cursor.
func (item ParadeItem) isSelectable() bool {
	return !item.IsHeader && !item.IsFooter
}

// Parade is the grouped issue list view.
type Parade struct {
	// EmptyHint is the next step shown under "No issues found": the app
	// sets it by why the list is empty (no issues yet, a filter, focus
	// mode); an empty workspace used to say nothing more (mg-9f5).
	EmptyHint       string
	Items           []ParadeItem
	Cursor          int
	ShowClosed      bool
	Width           int
	Height          int
	ScrollOffset    int
	AllIssues       []data.Issue
	Groups          map[data.ParadeStatus][]data.Issue
	issueMap        map[string]*data.Issue
	blockingTypes   map[string]bool
	SelectedIssue   *data.Issue
	ActiveAgents    map[string]string // issueID -> tmux window name
	TownStatus      *gastown.TownStatus
	ChangedIDs      map[string]bool    // recently changed issues (change indicator dot)
	OrphanedIDs     map[string]bool    // orphaned issues from dead rigs
	ZombieIDs       map[string]bool    // issues with dead agent sessions (zombie polecats)
	Selected        map[string]bool    // multi-selected issue IDs
	MatchHighlights map[string][]int   // issueID -> matched char indices in title (fuzzy search)
	Ranks           map[string]float64 // issueID -> judge's urgency (0 Park … 3 Do now); focus mode only

	// OrchestratorAvailable gates the orchestrator-only section hints. The app
	// sets it from orchestratorAvailable(), so it follows Gas Town and Gas City
	// alike; the view never inspects the driver itself.
	OrchestratorAvailable bool
	// CanUnsling is false on an orchestrator that cannot take an agent off its
	// issue (Gas City), so the Rolling header does not offer `A` (mg-bfy.15).
	CanUnsling bool

	// DirectAgent and InTmux gate the hints for a machine with no orchestrator:
	// `a` launches an agent itself when a runtime is installed, and `A` can only
	// stop one by killing its tmux window.
	DirectAgent bool
	InTmux      bool

	// Collapsed holds the parents whose nested children are folded away (z).
	// It is keyed by issue ID so it survives the app rebuilding the parade on
	// every reload. A fold hides only the children nested under the parent in
	// its own section: a child that sits in another section renders as a root
	// there and stays visible, so collapsing never hides work in progress.
	Collapsed map[string]bool
	// FoldsSuspended shows every row regardless of Collapsed. The app sets it
	// while a filter or focus mode is on, so a match is never folded away.
	FoldsSuspended bool

	parents  map[string]bool   // issues with children nested under them in their section
	hiddenBy map[string]string // folded-away issue -> the collapsed ancestor hiding it
}

// NewParade creates a parade view from a set of issues.
func NewParade(issues []data.Issue, width, height int, blockingTypes map[string]bool) Parade {
	groups := data.GroupByParade(issues, blockingTypes)
	issueMap := data.BuildIssueMap(issues)
	return NewParadeWithData(issues, groups, issueMap, width, height, blockingTypes)
}

// NewParadeWithData creates a parade view using precomputed grouping data.
func NewParadeWithData(
	issues []data.Issue,
	groups map[data.ParadeStatus][]data.Issue,
	issueMap map[string]*data.Issue,
	width, height int,
	blockingTypes map[string]bool,
) Parade {
	if groups == nil {
		groups = data.GroupByParade(issues, blockingTypes)
	}
	if issueMap == nil {
		issueMap = data.BuildIssueMap(issues)
	}

	p := Parade{
		ShowClosed:    false,
		Width:         width,
		Height:        height,
		AllIssues:     issues,
		Groups:        groups,
		issueMap:      issueMap,
		blockingTypes: blockingTypes,
	}
	p.rebuildItems()
	if len(p.Items) > 0 {
		// Move cursor to first selectable item
		for i, item := range p.Items {
			if item.isSelectable() {
				p.Cursor = i
				p.SelectedIssue = item.Issue
				break
			}
		}
	}
	return p
}

// rebuildItems flattens groups into the renderable item list.
func (p *Parade) rebuildItems() {
	p.Items = nil
	p.parents = make(map[string]bool)
	p.hiddenBy = make(map[string]string)
	for _, sec := range sections() {
		issues := p.Groups[sec.Status]
		if len(issues) == 0 {
			continue
		}

		// Header (top border)
		p.Items = append(p.Items, ParadeItem{IsHeader: true, Section: sec})

		// The closed section lists its issues only when expanded (c).
		if sec.Status != data.ParadePastTheStand || p.ShowClosed {
			p.appendSectionIssues(sec, issues)
		}

		// Footer (bottom border)
		p.Items = append(p.Items, ParadeItem{IsFooter: true, Section: sec})
	}
}

// appendSectionIssues adds one section's issues in hierarchical order,
// folding away the children of collapsed parents. data.OrderHierarchically
// puts every child directly beneath its parent, so a parent's nested children
// are exactly the run of deeper rows that follows it.
func (p *Parade) appendSectionIssues(sec paradeSection, issues []data.Issue) {
	ordered, depth := data.OrderHierarchically(issues)
	for i := 0; i < len(ordered); i++ {
		iss := ordered[i]
		d := depth[iss.ID]
		end := i + 1
		for end < len(ordered) && depth[ordered[end].ID] > d {
			end++
		}
		if end > i+1 {
			p.parents[iss.ID] = true
		}

		eval := iss.EvaluateDependencies(p.issueMap, p.blockingTypes)
		ageDays := int(iss.Age().Hours() / 24)
		agePct := min(ageDays*100/30, 100)
		item := ParadeItem{
			Issue:      iss,
			Section:    sec,
			Eval:       &eval,
			RenderedID: ui.GradientHeat.At(agePct).Render(iss.ID),
			Depth:      d,
		}
		if end > i+1 && p.Collapsed[iss.ID] && !p.FoldsSuspended {
			item.Hidden = end - (i + 1)
			for _, child := range ordered[i+1 : end] {
				p.hiddenBy[child.ID] = iss.ID
			}
			i = end - 1
		}
		p.Items = append(p.Items, item)
	}
}

// SetFolds installs fold state carried over from a previous parade and
// rebuilds the rows with it. The app rebuilds the parade on every reload, so
// without this a fold would undo itself within seconds.
func (p *Parade) SetFolds(collapsed map[string]bool, suspended bool) {
	p.Collapsed = collapsed
	p.FoldsSuspended = suspended
	if len(collapsed) == 0 || suspended {
		return // nothing folds, so the rows built already stand
	}
	p.rebuildItems()
	p.clampScroll()
	p.Cursor, p.SelectedIssue = 0, nil
	for i, item := range p.Items {
		if item.isSelectable() {
			p.Cursor, p.SelectedIssue = i, item.Issue
			break
		}
	}
}

// ToggleFold collapses or expands the nested children of the issue at the
// cursor. It reports false, changing nothing, when that issue has no children
// in its section (or folds are suspended) — the caller says so.
func (p *Parade) ToggleFold() bool {
	if p.FoldsSuspended || p.SelectedIssue == nil {
		return false
	}
	id := p.SelectedIssue.ID
	if !p.parents[id] {
		return false
	}
	if p.Collapsed == nil {
		p.Collapsed = make(map[string]bool)
	}
	if p.Collapsed[id] {
		delete(p.Collapsed, id)
	} else {
		p.Collapsed[id] = true
	}
	p.refold(id)
	return true
}

// ToggleAllFolds collapses every parent when any is open, and otherwise
// expands them all. It reports whether the parade now shows folds, and false
// with nothing changed when there are no parents (or folds are suspended).
func (p *Parade) ToggleAllFolds() (collapsed, ok bool) {
	if p.FoldsSuspended || len(p.parents) == 0 {
		return false, false
	}
	anyOpen := false
	for id := range p.parents {
		if !p.Collapsed[id] {
			anyOpen = true
			break
		}
	}
	if anyOpen {
		if p.Collapsed == nil {
			p.Collapsed = make(map[string]bool)
		}
		for id := range p.parents {
			p.Collapsed[id] = true
		}
	} else {
		p.Collapsed = nil
	}
	selectedID := ""
	if p.SelectedIssue != nil {
		selectedID = p.SelectedIssue.ID
	}
	p.refold(selectedID)
	return anyOpen, true
}

// RevealIssue expands whichever collapsed ancestors hide id, so the app can
// select an issue that was folded away (one it just claimed or created).
// It reports whether anything changed; the caller re-selects afterwards.
func (p *Parade) RevealIssue(id string) bool {
	changed := false
	for {
		anc, hidden := p.hiddenBy[id]
		if !hidden {
			return changed
		}
		delete(p.Collapsed, anc)
		p.rebuildItems()
		p.clampScroll()
		changed = true
	}
}

// refold rebuilds the rows after a fold change and puts the cursor back on
// keepID — or, when that row was just folded away, on the collapsed parent
// that now stands in for it.
func (p *Parade) refold(keepID string) {
	p.rebuildItems()
	p.clampScroll()
	if anc, hidden := p.hiddenBy[keepID]; hidden {
		keepID = anc
	}
	for i, item := range p.Items {
		if item.isSelectable() && item.Issue.ID == keepID {
			p.Cursor = i
			p.SelectedIssue = item.Issue
			p.ensureVisible()
			return
		}
	}
}

// MoveUp moves the cursor up, skipping headers and footers.
func (p *Parade) MoveUp() {
	for i := p.Cursor - 1; i >= 0; i-- {
		if p.Items[i].isSelectable() {
			p.Cursor = i
			p.SelectedIssue = p.Items[i].Issue
			p.ensureVisible()
			return
		}
	}
}

// MoveDown moves the cursor down, skipping headers and footers.
func (p *Parade) MoveDown() {
	for i := p.Cursor + 1; i < len(p.Items); i++ {
		if p.Items[i].isSelectable() {
			p.Cursor = i
			p.SelectedIssue = p.Items[i].Issue
			p.ensureVisible()
			return
		}
	}
}

// MoveToTop moves the cursor to the first issue, scrolled to the top.
func (p *Parade) MoveToTop() {
	p.ScrollOffset = 0
	for i := range p.Items {
		if p.Items[i].isSelectable() {
			p.Cursor = i
			p.SelectedIssue = p.Items[i].Issue
			p.ensureVisible()
			return
		}
	}
}

// MoveToBottom moves the cursor to the last issue, skipping headers and
// footers.
func (p *Parade) MoveToBottom() {
	for i := len(p.Items) - 1; i >= 0; i-- {
		if p.Items[i].isSelectable() {
			p.Cursor = i
			p.SelectedIssue = p.Items[i].Issue
			p.ensureVisible()
			return
		}
	}
}

// ToggleClosed shows or hides closed issues.
func (p *Parade) ToggleClosed() {
	p.ShowClosed = !p.ShowClosed
	selectedID := ""
	if p.SelectedIssue != nil {
		selectedID = p.SelectedIssue.ID
	}
	p.rebuildItems()
	p.clampScroll()
	// Restore cursor to the same issue if possible
	for i, item := range p.Items {
		if item.isSelectable() && item.Issue.ID == selectedID {
			p.Cursor = i
			p.SelectedIssue = item.Issue
			p.ensureVisible()
			return
		}
	}
	// Fallback to first selectable item
	for i, item := range p.Items {
		if item.isSelectable() {
			p.Cursor = i
			p.SelectedIssue = item.Issue
			p.ensureVisible()
			return
		}
	}
	// No selectable items at all
	p.Cursor = 0
	p.ScrollOffset = 0
	p.SelectedIssue = nil
}

// clampScroll ensures ScrollOffset is within valid bounds for the current Items slice.
func (p *Parade) clampScroll() {
	maxOffset := len(p.Items) - p.Height
	if maxOffset < 0 {
		maxOffset = 0
	}
	if p.ScrollOffset > maxOffset {
		p.ScrollOffset = maxOffset
	}
	if p.ScrollOffset < 0 {
		p.ScrollOffset = 0
	}
}

// ensureVisible adjusts scroll offset so cursor is visible.
func (p *Parade) ensureVisible() {
	if p.Cursor < p.ScrollOffset {
		p.ScrollOffset = p.Cursor
	}
	if p.Cursor >= p.ScrollOffset+p.Height {
		p.ScrollOffset = p.Cursor - p.Height + 1
	}
	p.clampScroll()
}

// ToggleSelect toggles multi-select on the issue at the cursor.
func (p *Parade) ToggleSelect() {
	if p.Cursor < 0 || p.Cursor >= len(p.Items) {
		return
	}
	item := p.Items[p.Cursor]
	if !item.isSelectable() || item.Issue == nil {
		return
	}
	if p.Selected == nil {
		p.Selected = make(map[string]bool)
	}
	id := item.Issue.ID
	if p.Selected[id] {
		delete(p.Selected, id)
	} else {
		p.Selected[id] = true
	}
}

// ClearSelection removes all multi-selections.
func (p *Parade) ClearSelection() {
	p.Selected = nil
}

// SelectedIssues returns the list of multi-selected issues.
func (p *Parade) SelectedIssues() []*data.Issue {
	if len(p.Selected) == 0 {
		return nil
	}
	var result []*data.Issue
	for _, item := range p.Items {
		if item.Issue != nil && p.Selected[item.Issue.ID] {
			result = append(result, item.Issue)
		}
	}
	return result
}

// SelectListed replaces the multi-selection with those of ids that are in the
// list. SelectedIssues finds only listed issues, so a selection that lost its
// last one would send the next key to the issue under the cursor.
func (p *Parade) SelectListed(ids map[string]bool) {
	p.Selected = nil
	for _, item := range p.Items {
		if item.Issue == nil || !ids[item.Issue.ID] {
			continue
		}
		if p.Selected == nil {
			p.Selected = make(map[string]bool)
		}
		p.Selected[item.Issue.ID] = true
	}
}

// VisibleIssues returns the number of issue rows currently in the parade
// (section headers and footers excluded). Used for the filter match count.
func (p *Parade) VisibleIssues() int {
	n := 0
	for _, item := range p.Items {
		if item.isSelectable() {
			n++
		}
	}
	return n
}

// SelectionCount returns the number of multi-selected issues in the list: the
// ones a key would act on, not any that a fold has since hidden.
func (p *Parade) SelectionCount() int {
	return len(p.SelectedIssues())
}

// SetSize updates the available dimensions.
func (p *Parade) SetSize(width, height int) {
	p.Width = width
	p.Height = height
}

// View renders the parade list.
func (p *Parade) View() string {
	if len(p.Items) == 0 {
		content := "No issues found"
		if p.EmptyHint != "" {
			content += "\n" + lipgloss.NewStyle().Foreground(ui.Dim).Render(p.EmptyHint)
		}
		return lipgloss.NewStyle().Width(p.Width).Height(p.Height).Render(content)
	}

	p.clampScroll()

	var lines []string

	end := p.ScrollOffset + p.Height
	if end > len(p.Items) {
		end = len(p.Items)
	}

	visible := p.Items[p.ScrollOffset:end]

	for idx, item := range visible {
		globalIdx := p.ScrollOffset + idx
		switch {
		case item.IsHeader:
			lines = append(lines, p.renderBorderTop(item.Section))
		case item.IsFooter:
			lines = append(lines, p.renderBorderBottom(item.Section))
		default:
			dist := globalIdx - p.Cursor
			if dist < 0 {
				dist = -dist
			}
			lines = append(lines, p.renderIssue(item, globalIdx == p.Cursor, dist))
		}
	}

	// Pad to fill height. With room to spare, the bottom row carries the
	// status-symbol legend instead of dead space (audit #19).
	free := p.Height - len(lines)
	padLine := strings.Repeat(" ", p.Width)
	for i := 0; i < free; i++ {
		lines = append(lines, padLine)
	}
	if free >= 2 {
		lines[len(lines)-1] = p.renderLegend()
	}

	return strings.Join(lines, "\n")
}

// renderLegend renders the parade status-symbol legend shown in spare space
// at the bottom of the pane.
func (p *Parade) renderLegend() string {
	dim := lipgloss.NewStyle().Foreground(ui.Dim)
	legend := "  " + ui.StatusRollingStr + dim.Render(" rolling   ") +
		ui.StatusLinedUpStr + dim.Render(" lined up   ") +
		ui.StatusStalledStr + dim.Render(" stalled   ") +
		ui.StatusPassedStr + dim.Render(" passed")
	return ansi.Truncate(legend, p.Width, "")
}

// renderBorderTop builds a top border line with the count in the right
// corner, btop-style: ╭─ ● Rolling ──────────── 8 ╮. The count used to be
// a superscript on the title (hard to read small) and a space sat before
// the corner instead (mg-3n0).
func (p *Parade) renderBorderTop(sec paradeSection) string {
	count := len(p.Groups[sec.Status])
	borderStyle := lipgloss.NewStyle().Foreground(sec.Color)

	// Build the title content
	var titleText string
	if sec.Status == data.ParadePastTheStand {
		toggle := ui.Collapsed
		if p.ShowClosed {
			toggle = ui.Expanded
		}
		titleText = fmt.Sprintf("%s %s %s", toggle, sec.Symbol, sec.Title)
		if !p.ShowClosed {
			titleText += " press c"
		}
	} else {
		titleText = fmt.Sprintf("%s %s", sec.Symbol, sec.Title)
	}

	// ╭─ <title> ───────── <count> ╮
	prefix := borderStyle.Render(ui.BoxTopLeft + ui.BoxHorizontal + " ")
	countPart := " " + sec.Style.Render(strconv.Itoa(count)) + borderStyle.Render(" "+ui.BoxTopRight)
	prefixW := lipgloss.Width(prefix)
	countW := lipgloss.Width(countPart)

	// The title gives way first, so the line never outgrows the box: at
	// narrow widths a forced fill used to push the corner one column out.
	availableForTitle := p.Width - prefixW - countW - 2 // space after title + at least one ─
	if lipgloss.Width(titleText) > availableForTitle {
		titleText = truncate(titleText, max(availableForTitle, 0))
	}
	coloredTitle := sec.Style.Render(titleText)
	titleWidth := lipgloss.Width(coloredTitle)

	fillLen := max(p.Width-prefixW-titleWidth-1-countW, 0)
	fill := borderStyle.Render(" " + strings.Repeat(ui.BoxHorizontal, fillLen))
	if hint := p.fitHints(sec, p.Width-prefixW-titleWidth-countW); hint != "" {
		rest := p.Width - prefixW - titleWidth - countW - 4 - lipgloss.Width(hint) - 1
		fill = borderStyle.Render(" "+strings.Repeat(ui.BoxHorizontal, 2)+" ") +
			lipgloss.NewStyle().Foreground(ui.Dim).Render(hint) +
			borderStyle.Render(" "+strings.Repeat(ui.BoxHorizontal, rest))
	}

	return prefix + coloredTitle + fill + countPart
}

// sectionHints lists the keys that act on rows in a section, in the order
// they are dropped from the right when the header is short of room. Each key
// is checked against its handler in app.go. Nudge, unsling, sling and formula
// need an orchestrator; claim, open and close are plain bd mutations. With no
// orchestrator, `a` launches an agent directly and `A` stops one in tmux.
func (p *Parade) sectionHints(sec paradeSection) []string {
	orch := p.OrchestratorAvailable
	var hints []string
	switch sec.Status {
	case data.ParadeRolling:
		switch {
		case orch:
			hints = append(hints, "n nudge")
			if p.CanUnsling {
				hints = append(hints, "A unsling")
			}
		case p.InTmux:
			hints = append(hints, "A stop")
		}
		hints = append(hints, "3 close")
	case data.ParadeLinedUp:
		hints = append(hints, p.launchHints()...)
		hints = append(hints, "1 claim")
	case data.ParadeStalled:
		hints = append(hints, p.launchHints()...)
		hints = append(hints, "2 open")
	}
	return hints
}

// launchHints names what `a` (and `s`) do on a row that has no agent yet.
func (p *Parade) launchHints() []string {
	switch {
	case p.OrchestratorAvailable:
		return []string{"a sling", "s formula"}
	case p.DirectAgent:
		return []string{"a agent"}
	}
	return nil
}

// fitHints joins as many of the section's hints as fit in avail columns (the
// room between the title and the count), dropping from the right. It returns
// "" when not even the first fits, so the title and count are never displaced.
func (p *Parade) fitHints(sec paradeSection, avail int) string {
	hints := p.sectionHints(sec)
	for n := len(hints); n > 0; n-- {
		text := strings.Join(hints[:n], " · ")
		// " ── " + hint + " " + at least one ─ before the count.
		if avail >= 4+lipgloss.Width(text)+1+1 {
			return text
		}
	}
	return ""
}

// renderBorderBottom builds a bottom border line: ╰────────────────────╯
func (p *Parade) renderBorderBottom(sec paradeSection) string {
	borderStyle := lipgloss.NewStyle().Foreground(sec.Color)

	// ╰─...─╯
	cornerL := borderStyle.Render(ui.BoxBottomLeft)
	cornerR := borderStyle.Render(ui.BoxBottomRight)
	cornersW := lipgloss.Width(cornerL) + lipgloss.Width(cornerR)

	fillLen := p.Width - cornersW
	if fillLen < 1 {
		fillLen = 1
	}
	fill := borderStyle.Render(strings.Repeat(ui.BoxHorizontal, fillLen))

	return cornerL + fill + cornerR
}

// renderIssue renders an issue row wrapped in │ section borders.
// distFromCursor controls positional fading (btop-style depth effect).
func (p *Parade) renderIssue(item ParadeItem, selected bool, distFromCursor int) string {
	issue := item.Issue
	sec := item.Section

	var isBlocked bool
	var eval data.DepEval
	if item.Eval != nil {
		eval = *item.Eval
		isBlocked = eval.IsBlocked
	} else {
		eval = issue.EvaluateDependencies(p.issueMap, p.blockingTypes)
		isBlocked = eval.IsBlocked
	}

	var symStr string
	switch data.GroupFor(issue.Status, isBlocked) {
	case data.ParadePastTheStand:
		symStr = ui.StatusPassedStr
	case data.ParadeStalled:
		symStr = ui.StatusStalledStr
	case data.ParadeRolling:
		symStr = ui.StatusRollingStr
	default:
		symStr = ui.StatusLinedUpStr
	}

	var prioStr string
	switch issue.Priority {
	case 0:
		prioStr = ui.BadgeP0
	case 1:
		prioStr = ui.BadgeP1
	case 2:
		prioStr = ui.BadgeP2
	case 3:
		prioStr = ui.BadgeP3
	default:
		prioStr = ui.BadgeP4
	}
	// Closed issues render muted throughout — done work shouldn't compete
	// with live work for attention (audit #9).
	isClosed := issue.Status == data.StatusClosed
	if isClosed {
		prioStr = lipgloss.NewStyle().Foreground(ui.Muted).Render(fmt.Sprintf("P%d", issue.Priority))
	}

	// Multi-select checkbox
	selectPrefix := ""
	if len(p.Selected) > 0 {
		if p.Selected[issue.ID] {
			selectPrefix = lipgloss.NewStyle().Foreground(ui.BrightGold).Bold(true).Render(ui.SymSelected) + " "
		} else {
			selectPrefix = lipgloss.NewStyle().Foreground(ui.Dim).Render(ui.SymUnselected) + " "
		}
	}

	// Change indicator dot
	changePrefix := ""
	if p.ChangedIDs != nil && p.ChangedIDs[issue.ID] {
		changePrefix = lipgloss.NewStyle().Foreground(ui.BrightGold).Render(ui.SymChanged) + " "
	}

	// Orphan indicator (dead rig)
	orphanPrefix := ""
	if p.OrphanedIDs != nil && p.OrphanedIDs[issue.ID] {
		orphanPrefix = lipgloss.NewStyle().Foreground(ui.StatusStalled).Render(ui.SymDeadRig) + " "
	}

	// Zombie indicator (dead agent session, not a full dead rig)
	zombiePrefix := ""
	if p.ZombieIDs != nil && p.ZombieIDs[issue.ID] && orphanPrefix == "" {
		zombiePrefix = lipgloss.NewStyle().Foreground(ui.StatusStalled).Render(ui.SymZombie) + " "
	}

	// Focus-mode rank: the judge's urgency as a heat-coloured ›
	rankPrefix := ""
	if p.Ranks != nil {
		if u, ok := p.Ranks[issue.ID]; ok {
			rankPrefix = ui.GradientHeat.At(int(u/3*100)).Render(ui.SymRank) + " "
		}
	}

	// Agent badge prefix
	agentPrefix := ""
	if p.ActiveAgents != nil {
		if _, active := p.ActiveAgents[issue.ID]; active {
			if p.TownStatus != nil {
				// Gas Town: show named agent
				if a := p.TownStatus.AgentForIssue(issue.ID); a != nil {
					label := fmt.Sprintf("%s %s", ui.SymAgent, a.Name)
					agentPrefix = ui.AgentBadge.Render(label) + " "
				} else {
					agentPrefix = ui.AgentBadge.Render(ui.SymAgent) + " "
				}
			} else {
				// Tmux-only: generic badge
				agentPrefix = ui.AgentBadge.Render(ui.SymAgent) + " "
			}
		}
	}

	// Hierarchical indent is computed per section by data.OrderHierarchically,
	// which places each child directly beneath its parent. It is deliberately
	// section-relative: a child whose parent sits in another section renders at
	// depth 0 rather than appearing to belong to whatever row precedes it.
	depth := item.Depth
	indent := strings.Repeat("  ", depth)

	// Due date badge. Under width pressure the badge compresses ("▲151d")
	// so it never crowds out the title (audit #2).
	innerWidth := p.Width - 4 // │ + space + content + space + │
	compactBadges := innerWidth < 70
	dueBadge := ""
	if issue.IsOverdue() {
		label := fmt.Sprintf("%s %s", ui.SymOverdue, issue.DueLabel())
		if compactBadges {
			label = ui.SymOverdue + strings.Fields(issue.DueLabel())[0]
		}
		dueBadge = " " + ui.OverdueBadge.Render(label)
	} else if issue.DueAt != nil && issue.Status != data.StatusClosed {
		days := int(time.Until(*issue.DueAt).Hours() / 24)
		if days <= 3 {
			label := fmt.Sprintf("%s %s", ui.SymDueDate, issue.DueLabel())
			if compactBadges {
				label = ui.SymDueDate + strings.Fields(issue.DueLabel())[0]
			}
			dueBadge = " " + ui.DueSoonBadge.Render(label)
		}
	}

	// Deferred badge
	deferBadge := ""
	if issue.IsDeferred() {
		deferBadge = " " + ui.DeferredStyle.Render(ui.SymDeferred)
	}

	// Comment badge — shows that an issue carries discussion without opening
	// it. Free from `bd list --json`, so it costs no extra CLI call. Width is
	// measured rather than assumed, since the glyph is wide.
	commentBadge := ""
	if issue.CommentCount > 0 {
		label := ui.SymComment + strconv.Itoa(issue.CommentCount)
		commentBadge = " " + ui.CommentBadge.Render(label)
	}

	// Fold badge — a collapsed parent says how many rows it hides (z).
	foldBadge := ""
	if item.Hidden > 0 {
		foldBadge = " " + ui.FoldBadge.Render(ui.SymFolded+"+"+strconv.Itoa(item.Hidden))
	}

	// Build the "next blocker" hint for stalled issues
	var rawHint string
	hintStyle := lipgloss.NewStyle().Foreground(ui.Muted)
	if isBlocked && eval.NextBlockerID != "" {
		if target, ok := p.issueMap[eval.NextBlockerID]; ok {
			rawHint = fmt.Sprintf(" %s %s %s", ui.SymNextArrow, eval.NextBlockerID, target.Title)
		} else {
			rawHint = fmt.Sprintf(" %s missing %s", ui.SymNextArrow, eval.NextBlockerID)
		}
	}

	// Age-based color for issue ID (fresh=green, aging=gold, stale=red);
	// closed issues skip the heat gradient and stay muted.
	if isClosed {
		item.RenderedID = lipgloss.NewStyle().Foreground(ui.Muted).Render(issue.ID)
	}
	renderedID := item.RenderedID
	if renderedID == "" {
		ageDays := int(issue.Age().Hours() / 24)
		agePct := min(ageDays*100/30, 100) // 30 days = fully stale
		idStyle := ui.GradientHeat.At(agePct)
		renderedID = idStyle.Render(issue.ID)
	}

	// Everything on the row but the title and the hint, measured as rendered.
	// The budgets used to be summed by hand around a fixed 16 cells: an agent
	// name counted in bytes, an ID assumed short, a title cut by runes, so a
	// wide title pushed the priority badge off the row (mg-bfy.16).
	prefix := indent + symStr + " " + selectPrefix + changePrefix + orphanPrefix + zombiePrefix + agentPrefix + rankPrefix + renderedID + " "
	suffix := " " + prioStr + foldBadge + dueBadge + deferBadge + commentBadge
	fixed := 2 + lipgloss.Width(prefix) + lipgloss.Width(suffix) // 2: the cursor column

	// Reserve a floor for the title before spending width on the blocker
	// hint: the issue's own title is the primary scent, the hint is context
	// (audit #2). The hint degrades to id-only before character truncation.
	titleFloor := min(lipgloss.Width(issue.Title), max(innerWidth/3, 12))
	maxHint := max(innerWidth-fixed-titleFloor, 0)

	if lipgloss.Width(rawHint) > maxHint && isBlocked && eval.NextBlockerID != "" {
		idOnly := fmt.Sprintf(" %s %s", ui.SymNextArrow, eval.NextBlockerID)
		if lipgloss.Width(idOnly) <= maxHint {
			rawHint = idOnly
		}
	}
	// Below ~10 cells a truncated hint is just fragments — drop it instead.
	if maxHint < 10 {
		rawHint = ""
	} else if lipgloss.Width(rawHint) > maxHint {
		rawHint = ansi.Truncate(rawHint, maxHint, "...")
	}

	hint := ""
	if rawHint != "" {
		hint = hintStyle.Render(rawHint)
	}

	maxTitle := max(innerWidth-fixed-lipgloss.Width(hint), 0)
	title := ansi.Truncate(issue.Title, maxTitle, "...") // by display width, not runes

	// Apply dim styling to deferred issue titles, or highlight fuzzy matches
	var renderedTitle string
	if indices, ok := p.MatchHighlights[issue.ID]; ok && len(indices) > 0 {
		renderedTitle = ui.HighlightMatches(title, indices, 0) // title is already cut to fit
	} else {
		titleStyle := lipgloss.NewStyle()
		if issue.IsDeferred() {
			titleStyle = ui.DeferredStyle
		}
		if isClosed {
			titleStyle = lipgloss.NewStyle().Foreground(ui.Muted)
		}
		renderedTitle = titleStyle.Render(title)
	}

	line := prefix + renderedTitle + suffix + hint

	leftBorder := sec.BorderVertical
	rightBorder := sec.BorderVertical

	if selected {
		cursor := ui.ItemCursor.Render(ui.Cursor + " ")
		content := ui.SelectedRow(cursor+line, innerWidth)
		return leftBorder + " " + content + " " + rightBorder
	}

	// Non-selected: pad with leading space for alignment (matching cursor indent)
	row := "  " + line
	if padLen := innerWidth - lipgloss.Width(row); padLen > 0 {
		row += strings.Repeat(" ", padLen)
	}
	content := ansi.Truncate(row, innerWidth, "")

	// Positional fade: items far from cursor get dimmed (btop-style depth)
	if distFromCursor > 6 {
		content = lipgloss.NewStyle().Faint(true).Render(content)
	}

	return leftBorder + " " + content + " " + rightBorder
}

// sectionOf is the parade section an issue shows as. The detail panel's
// symbol, color and label read it, so they always match the section the issue
// is listed in (mg-bfy.14: a hooked issue in Rolling was labelled Lined Up).
func sectionOf(issue *data.Issue, isBlocked bool) paradeSection {
	g := data.GroupFor(issue.Status, isBlocked)
	for _, sec := range sections() {
		if sec.Status == g {
			return sec
		}
	}
	return sections()[1] // unreachable: every group has a section
}
