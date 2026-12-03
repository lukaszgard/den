package components

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// cellsOf is a table of string rows, one cell per column, so a test spells
// out what each column holds.
func cellsOf(cols ...Column[[]string]) Table[[]string] {
	for i := range cols {
		cols[i].Cell = func(r []string) string { return r[i] }
	}
	return Table[[]string]{Columns: cols}
}

// A growing column takes what its widest cell needs, up to its Max, and the
// room left is shared: one that needs less than its share leaves the rest to
// the others. With room to spare, a column whose cells are cut grows past
// its Max, and what is left after that goes to the growing columns, so the
// table spans the pane; a fixed one keeps its width.
func TestTableLayoutGrowsColumnsAndSharesTheRoom(t *testing.T) {
	tbl := cellsOf(
		Column[[]string]{Title: "A", Min: 4, Max: 4},
		Column[[]string]{Title: "B", Min: 4, Max: 10},
		Column[[]string]{Title: "C", Min: 4, Max: 30},
	)
	rows := [][]string{{"a", strings.Repeat("b", 10), strings.Repeat("c", 40)}}
	for _, c := range []struct {
		width int
		want  []int
	}{
		{100, []int{4, 31, 61}}, // C whole at 40, then B and C share the rest; A is fixed
		{56, []int{4, 10, 38}},  // B whole, C at its Max and past it: its cell is cut
		{48, []int{4, 10, 30}},  // B whole, C at its Max: nothing to spare
		{16 + 8, []int{4, 8, 8}},
		{16 + 20, []int{4, 10, 18}}, // B is full at 10: C takes the rest
		{10, []int{4, 4, 4}},        // too narrow: nothing to drop, cells are cut
	} {
		if got := tbl.Layout(c.width, rows); !slices.Equal(got, c.want) {
			t.Errorf("Layout(%d) = %v, want %v", c.width, got, c.want)
		}
	}
}

// A pane that cannot give the growing columns their comfortable width gives
// up columns, lowest Drop first; a column with Drop 0 stays.
func TestTableLayoutDropsColumnsInOrder(t *testing.T) {
	tbl := cellsOf(
		Column[[]string]{Title: "A", Min: 10, Max: 10},
		Column[[]string]{Title: "B", Min: 10, Max: 40, Comfort: 20},
		Column[[]string]{Title: "X", Min: 10, Max: 10, Drop: 2},
		Column[[]string]{Title: "Y", Min: 10, Max: 10, Drop: 1},
	)
	rows := [][]string{{"a", strings.Repeat("b", 40), "x", "y"}}
	for _, c := range []struct {
		width int
		want  []int
	}{
		{56, []int{10, 20, 10, 10}}, // 10+20+10+10 and three gaps
		{55, []int{10, 31, 10, 0}},  // Y goes; B takes the room left
		{43, []int{10, 31, 0, 0}},
		{20, []int{10, 10, 0, 0}},
	} {
		if got := tbl.Layout(c.width, rows); !slices.Equal(got, c.want) {
			t.Errorf("Layout(%d) = %v, want %v", c.width, got, c.want)
		}
	}
}

// HideEmpty leaves out a column no row has anything in, a styled empty cell
// included, and keeps it once one row has.
func TestTableLayoutHidesAnEmptyColumn(t *testing.T) {
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#FF0000"))
	tbl := Table[string]{Columns: []Column[string]{
		{Title: "NAME", Min: 6, Max: 6, Cell: func(string) string { return "name" }},
		{Title: "GIT", Min: 8, Max: 8, HideEmpty: true, Cell: func(r string) string { return red.Render(r) }},
	}}
	if got := tbl.Layout(14, []string{"", ""}); !slices.Equal(got, []int{14, 0}) {
		t.Errorf("every cell empty: Layout = %v, want GIT hidden", got)
	}
	if got := tbl.Layout(16, []string{"", "↓ behind"}); !slices.Equal(got, []int{6, 8}) {
		t.Errorf("one cell filled: Layout = %v, want GIT kept", got)
	}
}

// The columns laid out span the pane, whatever is dropped or hidden: the
// growing ones take what is left, and when none is laid out the fixed ones
// do.
func TestTableLayoutSpansThePane(t *testing.T) {
	tbl := cellsOf(
		Column[[]string]{Title: "FIXED", Min: 6, Max: 6},
		Column[[]string]{Title: "GROWS", Min: 5, Max: 10, HideEmpty: true},
	)
	tbl.Indent = 3
	sum := func(ws []int) int {
		n, cols := 0, 0
		for _, w := range ws {
			if w > 0 {
				n, cols = n+w, cols+1
			}
		}
		return n + (cols-1)*2
	}
	for _, c := range []struct {
		rows [][]string
		want []int
	}{
		{[][]string{{"a", "b"}}, []int{6, 69}},
		{[][]string{{"a", ""}}, []int{77, 0}}, // the growing one is hidden
	} {
		got := tbl.Layout(80, c.rows)
		if !slices.Equal(got, c.want) || sum(got) != 80-tbl.Indent {
			t.Errorf("rows %q: Layout = %v, want %v spanning 77", c.rows, got, c.want)
		}
	}
}

// The header has the title of every column laid out, at its width, and a
// rule as wide as the row; both start at the table's indent.
func TestTableHeaderLeavesOutColumnsNotLaidOut(t *testing.T) {
	tbl := cellsOf(
		Column[[]string]{Title: "STATUS"},
		Column[[]string]{Title: "GONE"},
		Column[[]string]{Title: "NAME"},
	)
	tbl.Indent = 3
	got := tbl.Header([]int{8, 0, 5}, lipgloss.NewStyle(), lipgloss.NewStyle())
	want := []string{"   STATUS    NAME ", "   " + strings.Repeat("─", 8+2+5)}
	for i := range want {
		if ansi.Strip(got[i]) != want[i] {
			t.Errorf("header line %d = %q, want %q", i, ansi.Strip(got[i]), want[i])
		}
	}
}

// Fit cuts a coloured cell on its text, not on its escape codes, and pads a
// short one.
func TestFitCutsAndPadsColouredCells(t *testing.T) {
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#FF0000"))
	for _, c := range []struct {
		cell  string
		width int
		want  string
	}{
		{red.Render("abcdefgh"), 5, "abcd…"},
		{red.Render("ab"), 5, "ab   "},
		{"abcde", 5, "abcde"},
	} {
		got := Fit(c.cell, c.width)
		if ansi.Strip(got) != c.want || lipgloss.Width(got) != c.width {
			t.Errorf("Fit(%q, %d) = %q, want %q", ansi.Strip(c.cell), c.width, ansi.Strip(got), c.want)
		}
	}
}

// A CutLeft column keeps the end of a cell too wide for it, colours and all.
func TestJoinCutsACutLeftColumnAtItsStart(t *testing.T) {
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("#9B9B9B"))
	tbl := Table[string]{Columns: []Column[string]{
		{Title: "NAME", Cell: func(r string) string { return r }},
		{Title: "LOCATION", CutLeft: true, Cell: func(r string) string { return muted.Render("/tmp/den/infra/" + r + ".enc.yaml") }},
	}}
	got := tbl.Join([]int{8, 20}, func(i int) string { return tbl.Columns[i].Cell("payments") })
	if ansi.Strip(got) != "payments  …a/payments.enc.yaml" {
		t.Errorf("Join = %q", ansi.Strip(got))
	}
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("the cut cell lost its colour: %q", got)
	}
}

// ScrollOffset moves the window only when the cursor leaves it, and never
// past the end of the list.
func TestScrollOffsetKeepsTheCursorInView(t *testing.T) {
	// visible 7: 5 rows and the two "more" markers.
	for _, c := range []struct {
		offset, cursor, total, want int
	}{
		{0, 0, 30, 0},
		{0, 4, 30, 0}, // the last row of the window
		{0, 5, 30, 1}, // one past it: scroll by one
		{1, 4, 30, 1}, // back up inside the window: it stays
		{3, 0, 30, 0}, // above it: the cursor's row comes first
		{0, 29, 30, 25},
		{20, 2, 4, 0}, // the list shrank under the window
	} {
		if got := ScrollOffset(c.offset, c.cursor, 7, c.total); got != c.want {
			t.Errorf("ScrollOffset(%d, %d, 7, %d) = %d, want %d", c.offset, c.cursor, c.total, got, c.want)
		}
	}
}
