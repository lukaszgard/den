package runbooks

import (
	"fmt"

	"github.com/lukaszgard/den/internal/config"
	"github.com/lukaszgard/den/internal/tui/components"

	"charm.land/lipgloss/v2"
)

// rowIndent is what comes before the first column: a space and the cursor.
const rowIndent = 3

// nameTitle is the NAME column's title. Two spaces in front: the names have
// them, for the ! of one that asks before running.
const nameTitle = "  NAME"

// column is one column the table can show, under its key in
// runbooks.columns. None is left out for being empty: a cell with nothing
// to say shows –, so a column someone listed is always there.
type column struct {
	title             string
	min, max, comfort int
	// drop orders the columns a narrow pane gives up, lowest first, the
	// same whatever order den.yaml lists them in; 0 never.
	drop    int
	cutLeft bool
	cell    func(m Model, e entry) string
}

// columns are the table's columns by key. A narrow pane gives up the runs
// first, then what the extra columns say (the location, the parameters, the
// source, the region), then the last run, the description and the type;
// status, name, env · profile and the terminals stay. Today's columns keep
// the order they gave way in before the extras came.
var columns = map[string]column{
	"status": {title: "STATUS", min: 11, max: 11, cell: func(m Model, e entry) string { return status(e, e.state(), m.now()) }},
	"name": {title: nameTitle, min: 16, max: 34, comfort: 20, cell: func(_ Model, e entry) string {
		marker := "  "
		if e.needsConfirm() {
			marker = lipgloss.NewStyle().Foreground(colorWarn).Render("!") + " "
		}
		return marker + e.name()
	}},
	"type": {title: "TYPE", min: 11, max: 11, drop: 8, cell: func(_ Model, e entry) string { return e.kind() }},
	"description": {title: "DESCRIPTION", min: 12, max: 60, comfort: 20, drop: 7, cell: func(_ Model, e entry) string {
		return muted.Render(e.description())
	}},
	"env": {title: "ENV · PROFILE", min: 14, max: 40, comfort: 20, cell: func(m Model, e entry) string {
		return muted.Render(e.account(m.reg))
	}},
	"last_run": {title: "LAST RUN", min: 14, max: 14, drop: 6, cell: func(m Model, e entry) string {
		return dim.Render(lastRun(e.state(), m.now()))
	}},
	// Comfort: the drop order should keep room for "137 · 2✗", not only the title.
	"runs":      {title: "RUNS", min: 4, max: 12, comfort: 10, drop: 1, cell: func(_ Model, e entry) string { return runs(e.tally()) }},
	"terminals": {title: "⌨", min: 3, max: 3, cell: Model.terminalsCell},
	"source": {title: "SOURCE", min: 6, max: 24, comfort: 10, drop: 4, cell: func(_ Model, e entry) string {
		return muted.Render(e.source())
	}},
	"region": {title: "REGION", min: 6, max: 16, comfort: 12, drop: 5, cell: func(m Model, e entry) string {
		return muted.Render(e.region(m.reg))
	}},
	"params": {title: "PARAMS", min: 6, max: 30, comfort: 12, drop: 3, cell: func(_ Model, e entry) string {
		return muted.Render(e.paramNames())
	}},
	// Cut at its start: a folder's own name tells more than its parents'.
	"location": {title: "LOCATION", min: 12, max: 60, comfort: 20, drop: 2, cutLeft: true, cell: func(_ Model, e entry) string {
		return muted.Render(e.location())
	}},
}

// WithColumns sets the table's columns, in this order: runbooks.columns, or
// the default list when empty. A name den does not have, or one listed
// twice, is left out (the config check warned of it), and the name is put
// first when missing (config.ResolveColumns).
func (m Model) WithColumns(names []string) Model {
	m.columns = config.ResolveColumns(names, config.RunbookColumns, config.DefaultRunbookColumns)
	return m
}

// table is the Runbooks table, with the columns WithColumns set. The columns
// that grow get up to what their widest cell needs; room to spare goes to
// them, so the table spans the pane (components.Table.Layout).
func (m Model) table() components.Table[entry] {
	t := components.Table[entry]{Indent: rowIndent}
	for _, k := range m.columns {
		c := columns[k]
		t.Columns = append(t.Columns, components.Column[entry]{Title: c.title, Min: c.min, Max: c.max, Comfort: c.comfort,
			Drop: c.drop, CutLeft: c.cutLeft, Cell: func(e entry) string { return c.cell(m, e) }})
	}
	return t
}

// terminalsCell is the ⌨ cell: how many terminals of the entry are open.
func (m Model) terminalsCell(e entry) string {
	if m.terminals == nil || e.isDraft() {
		return ""
	}
	if n := m.terminals(e.name()); n > 0 {
		return lipgloss.NewStyle().Foreground(colorOK).Render(fmt.Sprintf("⌨ %d", n))
	}
	return ""
}

// header is the table's title row and the rule under it.
func header(t components.Table[entry], widths []int) []string {
	return t.Header(widths, lipgloss.NewStyle().Bold(true).Foreground(colorMuted), dim)
}

// tableRow renders one entry under the header's widths: a cursor on the
// selected row, its name in bold, and what the filter matched lit.
func (m Model) tableRow(t components.Table[entry], e entry, selected, focused bool, widths []int) string {
	cursor := "  "
	if selected {
		cursor = accent.Render("▸ ")
	}
	return " " + cursor + t.Join(widths, func(i int) string {
		cell := t.Columns[i].Cell(e)
		// The name and the description are what the filter reads.
		switch m.columns[i] {
		case "name":
			style := lipgloss.NewStyle().Foreground(lipgloss.Color("#D0D0D0"))
			if selected {
				style = style.Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Faint(!focused)
			}
			return components.MarkMatches(style.Render(cell), m.query)
		case "description":
			return components.MarkMatches(cell, m.query)
		}
		return cell
	})
}
