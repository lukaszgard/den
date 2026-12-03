package components

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Column is one column of a Table whose rows are of type R.
type Column[R any] struct {
	Title string
	// Min is the narrowest the column gets; a cell is cut to what the
	// column gets. Max is as wide as it grows while the pane is short of
	// room: with room to spare, a column whose cells are cut grows past it,
	// and what is left after that widens every column (Layout).
	Min, Max int
	// Comfort is the width a growing column should have before the pane keeps
	// a column it could drop; 0 for a fixed column.
	Comfort int
	// Drop orders the columns a narrow pane gives up, lowest first; 0 never.
	Drop int
	// HideEmpty leaves the column out when no row has anything in it: a
	// header over nothing but blanks only takes room.
	HideEmpty bool
	// CutLeft cuts a cell too wide for the column at its start, not its
	// end: a path's file name tells more than its first folders.
	CutLeft bool
	Cell    func(R) string
}

// Table lays rows out under a header, in columns that grow with the pane
// and are given up in a fixed order when it is narrow.
type Table[R any] struct {
	Columns []Column[R]
	// Indent is what comes before the first column, such as a space and a
	// cursor.
	Indent int
}

// tableGap separates two columns.
const tableGap = 2

// Layout gives each column its width for a pane width cells wide: 0 for a
// column the pane is too narrow for, or an empty one that hides. Growing
// columns get up to what their widest cell in rows needs, and the columns
// laid out span the whole width.
func (t Table[R]) Layout(width int, rows []R) []int {
	avail := width - t.Indent
	natural, filled := t.naturalWidths(rows)
	widths := make([]int, len(t.Columns))
	for i, c := range t.Columns {
		if c.HideEmpty && !filled[i] {
			continue
		}
		widths[i] = c.Min
	}
	// need is the room the kept columns take at their minimum, or, with
	// comfortable, at the width each growing one should have.
	need := func(comfortable bool) int {
		n, cols := 0, 0
		for i, w := range widths {
			if w == 0 {
				continue
			}
			if c := t.Columns[i]; comfortable && c.Comfort > 0 {
				w = max(w, min(natural[i], c.Comfort))
			}
			n += w
			cols++
		}
		return n + max(cols-1, 0)*tableGap
	}
	// A pane that cannot give the growing columns their comfortable width
	// gives up a column for them, in the columns' Drop order. With nothing
	// left to drop, cells are cut instead.
	last := 0
	for _, c := range t.Columns {
		last = max(last, c.Drop)
	}
	for rank := 1; rank <= last && need(true) > avail; rank++ {
		for i, c := range t.Columns {
			if c.Drop == rank {
				widths[i] = 0
			}
		}
	}

	// The room left is shared like water: every column still growing gets
	// an equal share, one that needs less than its share takes only that,
	// and what it leaves goes to the others. The columns then come out
	// balanced instead of one of them taking it all.
	grow := func(extra int, limit func(i int) int) int {
		for extra > 0 {
			var growing []int
			for i := range t.Columns {
				if widths[i] > 0 && widths[i] < limit(i) {
					growing = append(growing, i)
				}
			}
			if len(growing) == 0 {
				break
			}
			share := max(extra/len(growing), 1)
			for _, i := range growing {
				g := min(share, limit(i)-widths[i], extra)
				widths[i] += g
				extra -= g
			}
		}
		return extra
	}
	extra := grow(avail-need(false), func(i int) int { return min(natural[i], t.Columns[i].Max) })
	// Max keeps one long column from taking the room another needs, not the
	// room nobody needs: a cell cut beside empty space only hides what it
	// says. Then what is still left goes to the growing columns, so the
	// table spans the pane instead of stopping short of its edge; a fixed
	// one keeps its width, unless no column grows.
	extra = grow(extra, func(i int) int { return natural[i] })
	growing := false
	for i, c := range t.Columns {
		growing = growing || (widths[i] > 0 && c.Max > c.Min)
	}
	grow(extra, func(i int) int {
		if c := t.Columns[i]; growing && c.Max <= c.Min {
			return widths[i]
		}
		return avail
	})
	return widths
}

// naturalWidths is the width of each column's widest cell, title included,
// and whether any row has something in it.
func (t Table[R]) naturalWidths(rows []R) (natural []int, filled []bool) {
	natural, filled = make([]int, len(t.Columns)), make([]bool, len(t.Columns))
	for i, c := range t.Columns {
		natural[i] = lipgloss.Width(c.Title)
		for _, r := range rows {
			w := lipgloss.Width(c.Cell(r))
			natural[i] = max(natural[i], w)
			filled[i] = filled[i] || w > 0
		}
	}
	return natural, filled
}

// Header is the table's title row in title and the rule under it in rule.
func (t Table[R]) Header(widths []int, title, rule lipgloss.Style) []string {
	total := 0
	for _, w := range widths {
		if w > 0 {
			total += w + tableGap
		}
	}
	indent := strings.Repeat(" ", t.Indent)
	line := indent + t.Join(widths, func(i int) string { return title.Render(t.Columns[i].Title) })
	return []string{line, rule.Render(indent + strings.Repeat("─", max(total-tableGap, 1)))}
}

// Join fits cell(i) of every column laid out (width over 0) to its width and
// puts them side by side, the Indent left to the caller.
func (t Table[R]) Join(widths []int, cell func(col int) string) string {
	var cells []string
	for i, c := range t.Columns {
		if widths[i] == 0 {
			continue
		}
		text := cell(i)
		if w := lipgloss.Width(text); c.CutLeft && w > widths[i] {
			text = ansi.TruncateLeft(text, w-widths[i]+1, "…")
		}
		cells = append(cells, Fit(text, widths[i]))
	}
	return strings.Join(cells, strings.Repeat(" ", tableGap))
}

// Fit cuts a cell, colours and all, to width cells and pads it to them.
func Fit(cell string, width int) string {
	if lipgloss.Width(cell) > width {
		cell = ansi.Truncate(cell, width, "…")
	}
	return cell + strings.Repeat(" ", max(width-lipgloss.Width(cell), 0))
}

// ScrollOffset keeps the cursor inside a window of visible rows, two of which
// are kept for the "more" markers, moving it as little as possible.
func ScrollOffset(offset, cursor, visible, total int) int {
	inner := max(visible-2, 1)
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+inner {
		offset = cursor - inner + 1
	}
	return max(min(offset, total-inner), 0)
}
