package secrets

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lukaszgard/den/internal/config"
	"github.com/lukaszgard/den/internal/secrets"
	"github.com/lukaszgard/den/internal/secrets/gitfile"
	"github.com/lukaszgard/den/internal/tui/components"

	"charm.land/lipgloss/v2"
)

// rowIndent is what comes before the first column: a space and the cursor.
const rowIndent = 3

// column is one column the list can show, under its key in
// secrets.columns. Every one but status and name is left out when no row
// has anything in it.
type column struct {
	title             string
	min, max, comfort int
	// drop orders the columns a narrow pane gives up, lowest first, the
	// same whatever order den.yaml lists them in; 0 never.
	drop    int
	cutLeft bool
	cell    func(m Model, i int) string
}

// columns are the list's columns by key. A narrow pane gives up the
// description first, then what the extra columns say, then the profile,
// the type and the location; status, name, branch and git stay. GIT's and
// BRANCH's widths come from their cells (table).
var columns = map[string]column{
	// Narrow, so a long reason is cut: the details box has all of it.
	"status": {title: "STATUS", min: 9, max: 20, comfort: 12, cell: Model.statusCell},
	"name":   {title: "NAME", min: 12, max: 30, comfort: 16, cell: Model.nameCell},
	"type":   {title: "TYPE", min: 4, max: 19, drop: 9, cell: func(m Model, i int) string { return mutedText(m.items[i].Provider()) }},
	"branch": {title: "BRANCH", cell: Model.branchCell},
	"git":    {title: "GIT", cell: Model.gitCell},
	"repo":   {title: "REPO", min: 4, max: 20, comfort: 8, drop: 4, cell: Model.repoCell},
	"upstream": {title: "UPSTREAM", min: 8, max: 30, comfort: 12, drop: 3, cell: func(m Model, i int) string {
		return m.gitField(i, func(st gitfile.FileState) string { return mutedText(st.Upstream) })
	}},
	"profile": {title: "PROFILE", min: 7, max: 30, comfort: 12, drop: 8, cell: func(m Model, i int) string {
		if p, ok := m.items[i].(secrets.Profiled); ok {
			return mutedText(p.Profile())
		}
		return ""
	}},
	"region": {title: "REGION", min: 6, max: 16, comfort: 12, drop: 5, cell: func(m Model, i int) string {
		if r, ok := m.items[i].(secrets.Regioned); ok {
			return mutedText(r.Region())
		}
		return ""
	}},
	"keys": {title: "KEYS", min: 4, max: 24, comfort: 8, drop: 6, cell: func(m Model, i int) string {
		if k, ok := m.items[i].(secrets.Keyed); ok {
			return mutedText(strings.Join(k.Keys(), ", "))
		}
		return ""
	}},
	"location": {title: "LOCATION", min: 12, max: 60, comfort: 20, drop: 10, cutLeft: true, cell: func(m Model, i int) string {
		return mutedText(m.items[i].Location())
	}},
	"description": {title: "DESCRIPTION", min: 12, max: 50, comfort: 16, drop: 1, cell: func(m Model, i int) string {
		return mutedText(m.items[i].Description())
	}},
	"fetched": {title: "FETCHED", min: 7, max: 12, drop: 2, cell: Model.fetchedCell},
	"changed": {title: "CHANGED", min: 7, max: 28, comfort: 14, drop: 7, cell: Model.changedCell},
}

// WithColumns sets the list's columns, in this order: secrets.columns, or
// the default list when empty. A name den does not have, or one listed
// twice, is left out (the config check warned of it), and the name is put
// first when missing: a row nobody can tell apart is no use.
func (m Model) WithColumns(names []string) Model {
	if len(names) == 0 {
		names = config.DefaultSecretColumns
	}
	var keys []string
	for _, k := range names {
		if _, ok := columns[k]; ok && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if !slices.Contains(keys, "name") {
		keys = append([]string{"name"}, keys...)
	}
	m.columns = keys
	// Whoever reads a row must see that its values are not the working
	// copy's: the ⎇ mark goes in BRANCH, else in GIT, else after the name.
	m.markCol = "name"
	for _, k := range []string{"git", "branch"} {
		if slices.Contains(keys, k) {
			m.markCol = k
		}
	}
	return m
}

// table is the list of secrets, one row per item index, in the order
// den.yaml gives them, with the columns WithColumns set.
func (m Model) table() components.Table[int] {
	// GIT and BRANCH are as wide as their widest cell: a state and a branch
	// name are short, and a cut branch name hides that the values shown are
	// not the working copy's. The columns that can be dropped give way.
	widest := func(cell func(Model, int) string, title string) int {
		w := len(title)
		for i := range m.items {
			w = max(w, lipgloss.Width(cell(m, i)))
		}
		return w
	}
	t := components.Table[int]{Indent: rowIndent}
	for _, k := range m.columns {
		c := columns[k]
		switch k {
		case "git":
			c.min = min(widest(c.cell, c.title), 36)
			c.max = c.min
		case "branch":
			c.min, c.max = min(widest(c.cell, c.title), 30), 40
		case "name":
			// Carrying the ⎇ mark, NAME is kept wide enough for it too.
			for i := range m.items {
				if m.viewMark(i, "name") != "" {
					w := lipgloss.Width(m.nameCell(i))
					c.min, c.max = max(c.min, min(w, 40)), max(c.max, min(w, 60))
				}
			}
		}
		t.Columns = append(t.Columns, components.Column[int]{Title: c.title, Min: c.min, Max: c.max, Comfort: c.comfort,
			Drop: c.drop, HideEmpty: k != "status" && k != "name", CutLeft: c.cutLeft,
			Cell: func(i int) string { return c.cell(m, i) }})
	}
	return t
}

func mutedText(s string) string { return lipgloss.NewStyle().Foreground(colorMuted).Render(s) }

func dimText(s string) string { return lipgloss.NewStyle().Foreground(colorDim).Render(s) }

// statusCell is item i's readiness: ready, or why not.
func (m Model) statusCell(i int) string {
	if st := m.status(i); !st.Ready {
		return lipgloss.NewStyle().Foreground(colorErr).Render("✕ " + st.Reason)
	}
	return lipgloss.NewStyle().Foreground(colorOK).Render("● ready")
}

// nameCell is item i's name, and the ⎇ mark when neither BRANCH nor GIT is
// shown. tableRow styles the name itself.
func (m Model) nameCell(i int) string {
	return strings.TrimSpace(m.items[i].Name() + "  " + m.viewMark(i, "name"))
}

// viewMark is the ⎇ mark of the branch item i shows, if not its working
// copy, in the one column that carries it: col.
func (m Model) viewMark(i int, col string) string {
	if m.markCol != col {
		return ""
	}
	return m.viewBadge(i)
}

// gitField is f of item i's git state: "" when it is in no working copy,
// … until the first check comes back, so the columns do not move when it
// does.
func (m Model) gitField(i int, f func(gitfile.FileState) string) string {
	if m.gitRepo(i) == "" {
		return ""
	}
	st, checked := m.gitStates[i]
	if !checked {
		return dimText("…")
	}
	return f(st)
}

// branchCell is the branch whose version of item i is shown: the one
// checked out, or the ⎇ mark of the one picked with b.
func (m Model) branchCell(i int) string {
	if mark := m.viewMark(i, "branch"); mark != "" {
		return mark
	}
	return m.gitField(i, func(st gitfile.FileState) string {
		switch {
		case st.Branch != "":
			return mutedText(st.Branch)
		case st.Head != "":
			return dimText("(detached)")
		}
		return "" // not tracked, or git could not tell
	})
}

// gitCell is where item i stands in git, and the branch it is read as when
// BRANCH is not shown. Readiness and freshness are apart: a file can be
// readable and outdated.
func (m Model) gitCell(i int) string {
	if _, checked := m.gitStates[i]; m.gitRepo(i) != "" && !checked {
		// Shown from the first frame, so the columns do not move when
		// the first pass comes back.
		return dimText("checking…")
	}
	return strings.TrimSpace(m.gitBadge(i) + "  " + m.viewMark(i, "git"))
}

// repoCell is the working copy item i is in, known before git is asked.
func (m Model) repoCell(i int) string {
	repo := m.gitRepo(i)
	if repo == "" {
		return ""
	}
	if st, ok := m.gitStates[i]; ok && st.Name != "" {
		return mutedText(st.Name)
	}
	return mutedText(filepath.Base(repo))
}

// fetchedCell is when item i's working copy last fetched.
func (m Model) fetchedCell(i int) string {
	return m.gitField(i, func(st gitfile.FileState) string {
		switch {
		case st.Repo == "": // git could not read the working copy
			return ""
		case st.FetchedAt.IsZero():
			return dimText("never")
		}
		return mutedText(ago(st.FetchedAt, time.Now()))
	})
}

// changedCell is when item i's file last changed, and who changed it, on
// the branch shown: the working copy's HEAD, or the branch picked with b.
func (m Model) changedCell(i int) string {
	return m.gitField(i, func(st gitfile.FileState) string {
		c := st.Change
		if v, viewing := m.views[i]; viewing {
			c = v.last // zero when no commit of its own changes the file
		}
		if c.Short == "" {
			return ""
		}
		return mutedText(ago(c.When, time.Now()) + " · " + c.Author)
	})
}

// tableRow renders item i under the header's widths: a cursor on the
// selected row, its name in bold, and what the filter matched lit.
func (m Model) tableRow(t components.Table[int], i int, selected, focused bool, widths []int) string {
	cursor := "  "
	if selected {
		cursor = lipgloss.NewStyle().Foreground(colorAccent).Render("▸ ")
	}
	return " " + cursor + t.Join(widths, func(col int) string {
		switch m.columns[col] {
		case "name":
			style := lipgloss.NewStyle().Foreground(lipgloss.Color("#D0D0D0"))
			if selected {
				style = style.Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Faint(!focused)
			}
			cell := components.MarkMatches(style.Render(m.items[i].Name()), m.itemQuery)
			if mark := m.viewMark(i, "name"); mark != "" {
				cell += "  " + mark
			}
			return cell
		case "location", "description":
			// What the filter reads, lit where it matched.
			return components.MarkMatches(t.Columns[col].Cell(i), m.itemQuery)
		}
		return t.Columns[col].Cell(i)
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
