package secrets

import (
	"fmt"
	"strings"

	"github.com/lukaszgard/den/internal/secrets"
	"github.com/lukaszgard/den/internal/tui/components"

	"charm.land/lipgloss/v2"
)

// rowIndent is what comes before the first column: a space and the cursor.
const rowIndent = 3

// The titles of the columns a row styles itself: the name, and what the
// filter reads.
const (
	nameTitle        = "NAME"
	locationTitle    = "LOCATION"
	descriptionTitle = "DESCRIPTION"
)

// table is the list of secrets, one row per item index, in the order
// den.yaml gives them. A narrow pane gives up the description first, then
// the profile, the type and the location; status, name and git stay.
func (m Model) table() components.Table[int] {
	muted := lipgloss.NewStyle().Foreground(colorMuted)
	// GIT is as wide as its widest cell: a state and the branch a secret is
	// read as are short, and a cut branch name hides that the values shown
	// are not the working copy's. The columns that can be dropped give way.
	git := len("GIT")
	for i := range m.items {
		git = max(git, lipgloss.Width(m.gitCell(i)))
	}
	git = min(git, 36)
	return components.Table[int]{Indent: rowIndent, Columns: []components.Column[int]{
		// Narrow, so a long reason is cut: the details box has all of it.
		{Title: "STATUS", Min: 9, Max: 20, Comfort: 12, Cell: m.statusCell},
		{Title: nameTitle, Min: 12, Max: 30, Comfort: 16, Cell: func(i int) string { return m.items[i].Name() }},
		{Title: "TYPE", Min: 4, Max: 19, Drop: 3, Cell: func(i int) string { return muted.Render(m.items[i].Provider()) }},
		{Title: "GIT", Min: git, Max: git, HideEmpty: true, Cell: m.gitCell},
		{Title: "PROFILE", Min: 7, Max: 30, Comfort: 12, Drop: 2, HideEmpty: true, Cell: func(i int) string {
			if p, ok := m.items[i].(secrets.Profiled); ok {
				return muted.Render(p.Profile())
			}
			return ""
		}},
		{Title: locationTitle, Min: 12, Max: 60, Comfort: 20, Drop: 4, CutLeft: true, Cell: func(i int) string {
			return muted.Render(m.items[i].Location())
		}},
		{Title: descriptionTitle, Min: 12, Max: 50, Comfort: 16, Drop: 1, HideEmpty: true, Cell: func(i int) string {
			return muted.Render(m.items[i].Description())
		}},
	}}
}

// statusCell is item i's readiness: ready, or why not.
func (m Model) statusCell(i int) string {
	if st := m.status(i); !st.Ready {
		return lipgloss.NewStyle().Foreground(colorErr).Render("✕ " + st.Reason)
	}
	return lipgloss.NewStyle().Foreground(colorOK).Render("● ready")
}

// gitCell is where item i stands in git, and the branch it is read as when
// it is not the working copy. Readiness and freshness are apart: a file can
// be readable and outdated.
func (m Model) gitCell(i int) string {
	if _, checked := m.gitStates[i]; m.gitRepo(i) != "" && !checked {
		// Shown from the first frame, so the columns do not move when
		// the first pass comes back.
		return lipgloss.NewStyle().Foreground(colorDim).Render("checking…")
	}
	return strings.TrimSpace(m.gitBadge(i) + "  " + m.viewBadge(i))
}

// tableRow renders item i under the header's widths: a cursor on the
// selected row, its name in bold, and what the filter matched lit.
func (m Model) tableRow(t components.Table[int], i int, selected, focused bool, widths []int) string {
	cursor := "  "
	if selected {
		cursor = lipgloss.NewStyle().Foreground(colorAccent).Render("▸ ")
	}
	return " " + cursor + t.Join(widths, func(col int) string {
		c := t.Columns[col]
		cell := c.Cell(i)
		switch c.Title {
		case nameTitle:
			style := lipgloss.NewStyle().Foreground(lipgloss.Color("#D0D0D0"))
			if selected {
				style = style.Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Faint(!focused)
			}
			cell = components.MarkMatches(style.Render(cell), m.itemQuery)
		case locationTitle, descriptionTitle:
			cell = components.MarkMatches(cell, m.itemQuery)
		}
		return cell
	})
}

// renderTable is the list's header and the rows that fit in visible lines,
// with a "more" marker above and below when the list goes on.
func (m Model) renderTable(vis []int, width, visible int, focused bool) []string {
	t := m.table()
	all := make([]int, len(m.items))
	for i := range all {
		all[i] = i
	}
	// Laid out over every secret, not the filtered ones: the columns stay
	// put while a filter is typed.
	widths := t.Layout(width, all)
	dim := lipgloss.NewStyle().Foreground(colorDim)
	rows := t.Header(widths, lipgloss.NewStyle().Bold(true).Foreground(colorMuted), dim)
	offset := components.ScrollOffset(m.offset, m.cursor, visible, len(vis))
	end := min(offset+max(visible-2, 1), len(vis))
	if offset > 0 {
		rows = append(rows, dim.Render(fmt.Sprintf("   ↑ %d more", offset)))
	}
	for row := offset; row < end; row++ {
		rows = append(rows, components.Zone(components.ZoneID("item", row), m.tableRow(t, vis[row], row == m.cursor, focused, widths)))
	}
	if end < len(vis) {
		rows = append(rows, dim.Render(fmt.Sprintf("   ↓ %d more", len(vis)-end)))
	}
	return rows
}

// listHeight is the height of the list in a pane height rows tall: the
// details box and the hint line take the rest.
func listHeight(height int) int { return max(height-boxHeight-1, 1) }

// listRows is how many lines of a list height rows tall hold secrets and
// the "more" markers: the title, the header and the search bar take the
// rest.
func listRows(height int) int { return max(height-6, 3) }

// follow scrolls the list, as View lays it out, so the cursor is on screen.
// The offset is kept, so moving back up does not scroll until the cursor
// reaches the top.
func (m Model) follow() Model {
	m.offset = components.ScrollOffset(m.offset, m.cursor, listRows(listHeight(m.height)), len(m.visibleItems()))
	return m
}
