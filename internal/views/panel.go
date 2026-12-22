package views

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// fitPanel lays a right-hand panel's body and footer out in at most h rows of
// text width w. lipgloss's Height pads a short block but never clips a tall
// one, so a panel with more lines than the screen pushed the footer and
// status bar off the bottom, and its cursor could move below the fold
// (mg-bfy.8).
//
// Lines are wrapped to w first, so each counts as the rows it really takes.
// When the body is taller than the rows left after the footer, it is windowed
// so that body lines from..to (inclusive; from < 0 for no selection) are on
// screen, scrolling no further than needed. The footer stays pinned below.
func fitPanel(body []string, from, to int, footer []string, w, h int) string {
	if h <= 0 {
		return ""
	}
	footRows := wrapRows(footer, w)
	if len(footRows) >= h {
		footRows = nil // no room for both: the body matters more
	}
	avail := h - len(footRows)

	var rows []string
	fromRow, toRow := -1, -1
	for i, line := range body {
		if i == from {
			fromRow = len(rows)
		}
		rows = append(rows, wrapRows([]string{line}, w)...)
		if i == to {
			toRow = len(rows) - 1
		}
	}

	offset := 0
	if len(rows) > avail && fromRow >= 0 {
		if toRow < fromRow {
			toRow = fromRow
		}
		if toRow >= avail {
			offset = toRow - avail + 1
		}
		offset = min(offset, fromRow, len(rows)-avail)
	}
	end := min(offset+avail, len(rows))
	return strings.Join(append(rows[offset:end:end], footRows...), "\n")
}

// wrapRows splits lines into the screen rows they take at width w.
func wrapRows(lines []string, w int) []string {
	var rows []string
	for _, line := range lines {
		if w > 0 && ansi.StringWidth(line) > w {
			line = ansi.Wrap(line, w, "")
		}
		rows = append(rows, strings.Split(line, "\n")...)
	}
	return rows
}
