package runbooks

import (
	"fmt"

	"github.com/lukaszgard/den/internal/tui/components"

	"charm.land/lipgloss/v2"
)

// rowIndent is what comes before the first column: a space and the cursor.
const rowIndent = 3

// nameTitle is the NAME column's title. Two spaces in front: the names have
// them, for the ! of one that asks before running.
const nameTitle = "  NAME"

// table is the Runbooks table. Name, description and env · profile grow up
// to what their widest cell needs; room to spare goes to the columns that
// grow, so the table spans the pane (components.Table.Layout).
func (m Model) table() components.Table[entry] {
	return components.Table[entry]{Indent: rowIndent, Columns: []components.Column[entry]{
		{Title: "STATUS", Min: 11, Max: 11, Cell: func(e entry) string { return status(e, e.state(), m.now()) }},
		{Title: nameTitle, Min: 16, Max: 34, Comfort: 20, Cell: func(e entry) string {
			marker := "  "
			if e.needsConfirm() {
				marker = lipgloss.NewStyle().Foreground(colorWarn).Render("!") + " "
			}
			return marker + e.name()
		}},
		{Title: "TYPE", Min: 11, Max: 11, Drop: 4, Cell: func(e entry) string { return e.kind() }},
		{Title: "DESCRIPTION", Min: 12, Max: 60, Comfort: 20, Drop: 3, Cell: func(e entry) string { return muted.Render(e.description()) }},
		{Title: "ENV · PROFILE", Min: 14, Max: 40, Comfort: 20, Cell: func(e entry) string { return muted.Render(e.account(m.reg)) }},
		{Title: "LAST RUN", Min: 14, Max: 14, Drop: 2, Cell: func(e entry) string { return dim.Render(lastRun(e.state(), m.now())) }},
		// Comfort: the drop order should keep room for "137 · 2✗", not only the title.
		{Title: "RUNS", Min: 4, Max: 12, Comfort: 10, Drop: 1, Cell: func(e entry) string { return runs(e.tally()) }},
		{Title: "⌨", Min: 3, Max: 3, Cell: func(e entry) string {
			if m.terminals == nil || e.isDraft() {
				return ""
			}
			if n := m.terminals(e.name()); n > 0 {
				return lipgloss.NewStyle().Foreground(colorOK).Render(fmt.Sprintf("⌨ %d", n))
			}
			return ""
		}},
	}}
}

// header is the table's title row and the rule under it.
func header(t components.Table[entry], widths []int) []string {
	return t.Header(widths, lipgloss.NewStyle().Bold(true).Foreground(colorMuted), dim)
}

// tableRow renders one entry under the header's widths.
func (m Model) tableRow(t components.Table[entry], e entry, selected, focused bool, widths []int) string {
	cursor := "  "
	if selected {
		cursor = accent.Render("▸ ")
	}
	return " " + cursor + t.Join(widths, func(i int) string {
		c := t.Columns[i]
		cell := c.Cell(e)
		if c.Title == nameTitle {
			style := lipgloss.NewStyle().Foreground(lipgloss.Color("#D0D0D0"))
			if selected {
				style = style.Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Faint(!focused)
			}
			cell = style.Render(cell)
		}
		// The two columns the filter reads.
		if c.Title == nameTitle || c.Title == "DESCRIPTION" {
			cell = components.MarkMatches(cell, m.query)
		}
		return cell
	})
}
