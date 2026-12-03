package secrets

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lukaszgard/den/internal/config"
	"github.com/lukaszgard/den/internal/secrets"
	"github.com/lukaszgard/den/internal/secrets/gitfile"
	"github.com/lukaszgard/den/internal/tui/components"
	"github.com/lukaszgard/den/internal/tui/testkeys"

	"github.com/charmbracelet/x/ansi"
)

// headerMark finds the header row: NAME is the one column always shown.
const headerMark = " NAME "

// cell is what the list shows under the column title on the row that
// contains row, as the header lays the columns out.
func cell(t *testing.T, view, row, title string) string {
	t.Helper()
	head := lineWith(t, view, headerMark)
	var starts []int
	var titles []string
	for i := 0; i < len(head); {
		if head[i] == ' ' {
			i++
			continue
		}
		j := i
		for j < len(head) && head[j] != ' ' {
			j++
		}
		starts, titles = append(starts, i), append(titles, head[i:j])
		i = j
	}
	k := slices.Index(titles, title)
	if k < 0 {
		t.Fatalf("no %s column in %q", title, head)
	}
	line := []rune(lineWith(t, view, row))
	start, end := starts[k], len(line)
	if k+1 < len(starts) {
		end = min(starts[k+1], end)
	}
	if start >= end {
		return ""
	}
	return strings.TrimSpace(string(line[start:end]))
}

// header is the titles of the list's columns, left to right.
func header(t *testing.T, view string) []string {
	t.Helper()
	return strings.Fields(lineWith(t, view, headerMark))
}

// rowItem is a secret with something in every column of the list.
type rowItem struct {
	gitItem
	provider, desc, profile, region string
	keys                            []string
}

func (r rowItem) Provider() string    { return r.provider }
func (r rowItem) Description() string { return r.desc }
func (r rowItem) Profile() string     { return r.profile }
func (r rowItem) Region() string      { return r.region }
func (r rowItem) Keys() []string      { return r.keys }

// tablePane lists a SOPS file in git that is behind its upstream, a Vault
// secret and a Secrets Manager secret whose login expired.
func tablePane(t *testing.T) Model {
	t.Helper()
	m, _ := tablePaneWith(t, nil)
	return m
}

// tablePaneWith is tablePane with secrets.columns set to cols.
func tablePaneWith(t *testing.T, cols []string) (Model, *fakeGit) {
	t.Helper()
	g := newFakeGit()
	pay := rowItem{gitItem: newGitItem("payments dev", "/r/infra/secrets/payments-dev.enc.yaml"), provider: "sops",
		desc: "Payments team, dev account", profile: "acme-dev", region: "eu-central-1", keys: []string{"age", "kms"}}
	grafana := rowItem{gitItem: newGitItem("grafana admin", "secret/grafana/admin"), provider: "vault",
		desc: "Grafana's admin login", profile: "vault.acme.com:8200"}
	stripe := rowItem{gitItem: newGitItem("stripe", "prod/stripe"), provider: "aws secrets manager",
		desc: "Stripe API keys", profile: "acme-prod", region: "us-east-1"}
	stripe.status = secrets.Status{Reason: "SSO login expired — log in from the AWS pane"}
	g.repos[pay.path] = "/r/infra"
	st := outdatedState()
	st.Change = gitfile.Commit{Short: "c0ffee1", Subject: "add the payments key", Author: "Anna", When: time.Now().Add(-5 * time.Hour)}
	g.before[pay.path] = st
	m := New([]secrets.Item{pay, grafana, stripe}, 100, 30).WithColumns(cols).WithGit(g)
	m, _ = drive(t, m, tick(m))
	return m, g
}

// The list is a table: a header row, a rule under it, then a row per secret
// with its status, name, type, branch, git state, profile, location and
// description.
func TestSecretsListIsATable(t *testing.T) {
	m := tablePane(t)
	// Wide enough for every cell whole.
	v := ansi.Strip(m.View(180, 30, true))
	if got := header(t, v); !slices.Equal(got, []string{"STATUS", "NAME", "TYPE", "BRANCH", "GIT", "PROFILE", "LOCATION", "DESCRIPTION"}) {
		t.Fatalf("header = %q", got)
	}
	lines := strings.Split(v, "\n")
	h := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, headerMark) })
	rule := strings.TrimRight(lines[h+1], " ")
	if !strings.HasPrefix(rule, "   ─") || strings.Trim(rule, " ─") != "" || len([]rune(rule)) < len(strings.TrimRight(lines[h], " ")) {
		t.Errorf("no rule under the header:\n%s\n%s", lines[h], lines[h+1])
	}
	for col, want := range map[string]string{"STATUS": "● ready", "NAME": "payments dev", "TYPE": "sops", "BRANCH": "main", "GIT": "↓ outdated",
		"PROFILE": "acme-dev", "LOCATION": "/r/infra/secrets/payments-dev.enc.yaml", "DESCRIPTION": "Payments team, dev account"} {
		if got := cell(t, v, "payments dev", col); got != want {
			t.Errorf("%s = %q, want %q", col, got, want)
		}
	}
	if got := cell(t, v, "grafana admin", "PROFILE"); got != "vault.acme.com:8200" {
		t.Errorf("a Vault secret's PROFILE is its server: %q", got)
	}
	for _, col := range []string{"BRANCH", "GIT"} {
		if got := cell(t, v, "grafana admin", col); got != "" {
			t.Errorf("a secret in no repository has an empty %s cell: %q", col, got)
		}
	}
	// The provider headings are gone: TYPE says it on every row.
	if strings.Contains(v, "SOPS") || strings.Contains(v, "AWS SECRETS MANAGER") {
		t.Errorf("provider headings left:\n%s", v)
	}
}

// A narrow pane gives up the description first, then the profile, the type
// and the location. Status, name, branch and git stay.
func TestSecretsColumnsFollowTheWidth(t *testing.T) {
	m := tablePane(t)
	for _, c := range []struct {
		width int
		want  []string
	}{
		{140, []string{"STATUS", "NAME", "TYPE", "BRANCH", "GIT", "PROFILE", "LOCATION", "DESCRIPTION"}},
		{100, []string{"STATUS", "NAME", "TYPE", "BRANCH", "GIT", "PROFILE", "LOCATION"}},
		{80, []string{"STATUS", "NAME", "TYPE", "BRANCH", "GIT", "LOCATION"}},
		{74, []string{"STATUS", "NAME", "BRANCH", "GIT", "LOCATION"}},
		{60, []string{"STATUS", "NAME", "BRANCH", "GIT"}},
	} {
		v := ansi.Strip(m.View(c.width, 30, true))
		if got := header(t, v); !slices.Equal(got, c.want) {
			t.Errorf("%d cells: columns %q, want %q", c.width, got, c.want)
		}
		if got := strings.Count(v, "\n") + 1; got != 30 {
			t.Errorf("%d cells: the pane is %d lines, want 30", c.width, got)
		}
	}
}

// A column with nothing in any row is left out: GIT with no secret in git,
// PROFILE and DESCRIPTION when none has one. Until the first git check comes
// back, GIT says so, and the columns do not move when it does.
func TestEmptyColumnsAreLeftOut(t *testing.T) {
	plain := []secrets.Item{fakeItem{name: "a", status: secrets.Status{Ready: true}}, fakeItem{name: "b", status: secrets.Status{Ready: true}}}
	v := ansi.Strip(New(plain, 140, 30).View(140, 30, true))
	if got := header(t, v); !slices.Equal(got, []string{"STATUS", "NAME", "TYPE", "LOCATION"}) {
		t.Errorf("header = %q", got)
	}

	g := newFakeGit()
	it := newGitItem("payments dev", "/r/infra/secrets/payments-dev.enc.yaml")
	g.repos[it.path] = "/r/infra"
	m := New([]secrets.Item{it}, 140, 30).WithGit(g)
	if got := cell(t, ansi.Strip(m.View(140, 30, true)), "payments dev", "GIT"); got != "checking…" {
		t.Errorf("GIT before the first check = %q", got)
	}
}

// The list spans the pane: with room to spare, a cell its column would cut
// grows whole, and what is left widens the columns that grow, not GIT.
func TestTheListFillsThePane(t *testing.T) {
	m := tablePane(t)
	for _, width := range []int{180, 220, 260} {
		v := ansi.Strip(m.View(width, 30, true))
		lines := strings.Split(v, "\n")
		h := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, headerMark) })
		if n := strings.Count(lines[h+1], "─"); n != width-rowIndent {
			t.Errorf("%d cells: the rule is %d cells, want %d", width, n, width-rowIndent)
		}
		if got := cell(t, v, "payments dev", "GIT"); got != "↓ outdated" {
			t.Errorf("%d cells: GIT = %q", width, got)
		}
		if got := strings.Index(lines[h], "PROFILE") - strings.Index(lines[h], "GIT"); got != ansi.StringWidth("↓ outdated")+2 {
			t.Errorf("%d cells: GIT is fixed at its widest cell, and the gap after it %d: %q", width, got, lines[h])
		}
	}
	const reason = "✕ SSO login expired — log in from the AWS pane"
	if got := cell(t, ansi.Strip(m.View(220, 30, true)), "stripe", "STATUS"); got != reason {
		t.Errorf("with room to spare, STATUS is whole: %q", got)
	}
	if got := cell(t, ansi.Strip(m.View(180, 30, true)), "stripe", "STATUS"); !strings.HasSuffix(got, "…") || len([]rune(got)) <= 20 {
		t.Errorf("with some room, STATUS grows past its usual 20 cells, still cut: %q", got)
	}
}

// STATUS cuts a long reason; the details box has all of it.
func TestALongReasonIsWholeInTheBox(t *testing.T) {
	m := tablePane(t)
	if got := cell(t, view(m), "stripe", "STATUS"); !strings.HasPrefix(got, "✕ SSO login") || !strings.HasSuffix(got, "…") {
		t.Errorf("STATUS = %q, want the reason cut", got)
	}
	if strings.Contains(view(m), "Status ") {
		t.Error("a ready secret has no Status row in the box")
	}
	m, _ = press(t, m, "down")
	m, _ = press(t, m, "down")
	if l := lineWith(t, view(m), "Status "); !strings.Contains(l, "SSO login expired — log in from the AWS pane") {
		t.Errorf("the box's Status row = %q", l)
	}
}

// The selected row has the cursor, and only it.
func TestTheCursorMarksTheSelectedRow(t *testing.T) {
	m := tablePane(t)
	v := view(m)
	if strings.Count(v, "▸") != 1 || !strings.HasPrefix(lineWith(t, v, "payments dev"), " ▸ ") {
		t.Errorf("the cursor should be on payments dev alone:\n%s", v)
	}
	m, _ = press(t, m, "down")
	v = view(m)
	if strings.Count(v, "▸") != 1 || !strings.HasPrefix(lineWith(t, v, "grafana admin"), " ▸ ") {
		t.Errorf("the cursor should follow ↓:\n%s", v)
	}
}

// The filter reads the name, the location and the description, and lights
// up those cells; the profile it does not read stays as it is.
func TestFilterLightsUpTheCellsItReads(t *testing.T) {
	m := tablePane(t)
	tbl := m.table()
	widths := tbl.Layout(160, []int{0, 1, 2})
	m.itemQuery = "grafana"
	row := m.tableRow(tbl, 1, false, true, widths)
	if strings.Count(row, components.MatchStyle.Render("grafana")) != 2 || !strings.Contains(row, components.MatchStyle.Render("Grafana")) {
		t.Errorf("name, location and description should light up:\n%q", row)
	}
	m.itemQuery = "acme"
	if row := m.tableRow(tbl, 0, false, true, widths); strings.Contains(row, components.MatchStyle.Render("acme")) {
		t.Errorf("the profile is not filtered on, so it does not light up:\n%q", row)
	}
}

// A list longer than the pane scrolls with the cursor, says how many rows
// are above and below, and keeps its place when the cursor goes back up.
func TestALongListScrolls(t *testing.T) {
	var items []secrets.Item
	for i := range 30 {
		items = append(items, fakeItem{name: fmt.Sprintf("s%02d", i), status: secrets.Status{Ready: true}})
	}
	m := New(items, 100, 30)
	v := view(m)
	if !strings.Contains(v, "s11") || strings.Contains(v, "s12") || !strings.Contains(v, "↓ 18 more") || strings.Contains(v, "↑ ") {
		t.Fatalf("the first screen shows 12 secrets and says 18 more:\n%s", v)
	}
	for range 12 {
		m, _ = m.Update(testkeys.Press("down"), true)
	}
	v = view(m)
	if !strings.Contains(lineWith(t, v, "▸"), " s12 ") || strings.Contains(v, "s00") || !strings.Contains(v, "↑ 1 more") || !strings.Contains(v, "↓ 17 more") {
		t.Errorf("↓ past the last row scrolls by one:\n%s", v)
	}
	m, _ = m.Update(testkeys.Press("up"), true)
	if v := view(m); !strings.Contains(v, "↑ 1 more") || strings.Contains(v, "s00") {
		t.Errorf("going back up inside the window does not scroll:\n%s", v)
	}
	if got := strings.Count(v, "\n") + 1; got != 30 {
		t.Errorf("the pane is %d lines, want 30", got)
	}
}

// A click on a row selects that secret, scrolled or not.
func TestClickSelectsARow(t *testing.T) {
	m := tablePane(t)
	m = m.Click(components.ZoneID("item", 2))
	if it, _ := m.selected(); it.Name() != "stripe" {
		t.Fatalf("selected %q after a click on stripe", it.Name())
	}
	if !strings.HasPrefix(lineWith(t, view(m), "stripe"), " ▸ ") {
		t.Errorf("the cursor should be on the row clicked:\n%s", view(m))
	}
}

// secrets.columns picks the columns and their order. A name den does not
// have, or one listed twice, is left out, and the name comes first when
// missing; an empty list is the default one.
func TestColumnsFollowTheConfig(t *testing.T) {
	m, _ := tablePaneWith(t, []string{"git", "location", "nope", "git", "status"})
	v := ansi.Strip(m.View(180, 30, true))
	if got := header(t, v); !slices.Equal(got, []string{"NAME", "GIT", "LOCATION", "STATUS"}) {
		t.Errorf("header = %q", got)
	}
	if got := cell(t, v, "payments dev", "GIT"); got != "↓ outdated" {
		t.Errorf("GIT = %q", got)
	}
	for _, c := range []struct {
		names, want []string
	}{
		{nil, config.DefaultSecretColumns},
		{[]string{}, config.DefaultSecretColumns},
		{[]string{"bogus"}, []string{"name"}},
		{[]string{"keys", "name", "name", "type"}, []string{"keys", "name", "type"}},
	} {
		if got := m.WithColumns(c.names).columns; !slices.Equal(got, c.want) {
			t.Errorf("WithColumns(%q) = %q, want %q", c.names, got, c.want)
		}
	}
}

// Every column secrets.columns can name has a cell, and the list has no
// column den.yaml cannot name.
func TestEveryColumnCanBeNamed(t *testing.T) {
	keys := slices.Sorted(maps.Keys(columns))
	if want := slices.Sorted(slices.Values(config.SecretColumns)); !slices.Equal(keys, want) {
		t.Errorf("columns = %q, config.SecretColumns = %q", keys, want)
	}
}

// The ⎇ mark of a branch read in place of the working copy shows whatever
// the columns: in BRANCH, else in GIT, else after the name. Once.
func TestTheBranchMarkAlwaysShows(t *testing.T) {
	m, _, _ := branchPane(t)
	m, _ = viewRotate(t, m)
	m, _ = press(t, m, "esc")
	const mark = "⎇ feat/rotate-payments"
	for _, c := range []struct {
		cols      []string
		col, want string
	}{
		{nil, "BRANCH", mark},
		{nil, "GIT", "✓ up to date"},
		{[]string{"status", "name", "git"}, "GIT", "✓ up to date  " + mark},
		{[]string{"status", "name", "location"}, "NAME", "payments dev  " + mark},
	} {
		v := ansi.Strip(m.WithColumns(c.cols).View(140, 30, true))
		if got := cell(t, v, "payments dev", c.col); got != c.want {
			t.Errorf("columns %q: %s = %q, want %q", c.cols, c.col, got, c.want)
		}
		if n := strings.Count(v, mark); n != 1 {
			t.Errorf("columns %q: the mark shows %d times:\n%s", c.cols, n, v)
		}
	}
	v := ansi.Strip(m.View(140, 30, true))
	if got := cell(t, v, "billing", "BRANCH"); got != "main" {
		t.Errorf("a working copy's BRANCH is the branch checked out: %q", got)
	}
}

// The extra columns: the working copy, its upstream, when it last fetched,
// who last changed the file, the AWS region and the keys a file opens with.
func TestTheExtraColumns(t *testing.T) {
	m, g := tablePaneWith(t, []string{"name", "repo", "upstream", "fetched", "changed", "region", "keys"})
	v := ansi.Strip(m.View(180, 30, true))
	for col, want := range map[string]string{"REPO": "infra", "UPSTREAM": "origin/main", "FETCHED": "2h ago",
		"CHANGED": "5h ago · Anna", "REGION": "eu-central-1", "KEYS": "age, kms"} {
		if got := cell(t, v, "payments dev", col); got != want {
			t.Errorf("payments dev: %s = %q, want %q", col, got, want)
		}
	}
	for col, want := range map[string]string{"REPO": "", "FETCHED": "", "CHANGED": "", "REGION": "us-east-1", "KEYS": ""} {
		if got := cell(t, v, "stripe", col); got != want {
			t.Errorf("stripe, in no repository: %s = %q, want %q", col, got, want)
		}
	}

	st := g.before["/r/infra/secrets/payments-dev.enc.yaml"]
	st.FetchedAt = time.Time{}
	g.before["/r/infra/secrets/payments-dev.enc.yaml"] = st
	m, cmd := m.recheckGit(localCheck)
	m, _ = drive(t, m, cmd)
	if got := cell(t, ansi.Strip(m.View(180, 30, true)), "payments dev", "FETCHED"); got != "never" {
		t.Errorf("a working copy that never fetched: FETCHED = %q", got)
	}

	// Before the first check, what git will say is pending, and the repo,
	// which needs no git, is known.
	g2 := newFakeGit()
	it := newGitItem("payments dev", "/r/infra/secrets/payments-dev.enc.yaml")
	g2.repos[it.path] = "/r/infra"
	m = New([]secrets.Item{it}, 140, 30).WithColumns([]string{"name", "repo", "branch", "upstream", "fetched", "changed"}).WithGit(g2)
	v = ansi.Strip(m.View(140, 30, true))
	for col, want := range map[string]string{"REPO": "infra", "BRANCH": "…", "UPSTREAM": "…", "FETCHED": "…", "CHANGED": "…"} {
		if got := cell(t, v, "payments dev", col); got != want {
			t.Errorf("before the first check: %s = %q, want %q", col, got, want)
		}
	}
}

// CHANGED follows the branch shown: the working copy's last change, or the
// last commit of a branch read with b.
func TestChangedFollowsTheBranchShown(t *testing.T) {
	m, _, _ := branchPane(t)
	m = m.WithColumns([]string{"name", "changed", "git"})
	if v := ansi.Strip(m.View(140, 30, true)); !slices.Contains(header(t, v), "GIT") || slices.Contains(header(t, v), "CHANGED") {
		t.Errorf("no change known yet: CHANGED is left out:\n%s", v)
	}
	m, _ = viewRotate(t, m)
	m, _ = press(t, m, "esc")
	if got := cell(t, ansi.Strip(m.View(140, 30, true)), "payments dev", "CHANGED"); got != "3h ago · Ben" {
		t.Errorf("on feat/rotate-payments: CHANGED = %q, want its last commit", got)
	}
}

// The last change costs a git log per file, so the check asks for it only
// when CHANGED is listed.
func TestTheLastChangeIsAskedOnlyWhenShown(t *testing.T) {
	for _, c := range []struct {
		cols []string
		want bool
	}{{nil, false}, {[]string{"name", "changed"}, true}} {
		_, g := tablePaneWith(t, c.cols)
		if len(g.files) == 0 {
			t.Fatal("no check ran")
		}
		for _, f := range g.files {
			if f.Change != c.want {
				t.Errorf("columns %q: %s asked Change %v", c.cols, f.Path, f.Change)
			}
		}
	}
}

// A narrow pane gives columns up in one order, whatever their place in
// secrets.columns: the description, what the extra columns say (fetched,
// upstream, repo, region, keys, changed), then the profile, the type and the
// location. Status, name, branch and git stay.
func TestColumnsGiveWayInAFixedOrder(t *testing.T) {
	cols := slices.Clone(config.SecretColumns)
	slices.Reverse(cols)
	m, _ := tablePaneWith(t, cols)
	order := []string{"DESCRIPTION", "FETCHED", "UPSTREAM", "REPO", "REGION", "KEYS", "CHANGED", "PROFILE", "TYPE", "LOCATION"}
	var titles []string
	for _, k := range cols {
		titles = append(titles, columns[k].title)
	}
	if got := header(t, ansi.Strip(m.View(200, 30, true))); !slices.Equal(got, titles) {
		t.Fatalf("wide enough for all, in the order listed: %q", got)
	}
	for width := 200; width >= 60; width -= 2 {
		got := header(t, ansi.Strip(m.View(width, 30, true)))
		// What is left is a tail of order: a column is never given up
		// before one that comes earlier.
		kept := 0
		for _, title := range order {
			if slices.Contains(got, title) {
				kept++
			} else if kept > 0 {
				t.Errorf("%d cells: %s given up before a column after it in the order: %q", width, title, got)
			}
		}
		for _, title := range []string{"STATUS", "NAME", "BRANCH", "GIT"} {
			if !slices.Contains(got, title) {
				t.Errorf("%d cells: %s is never given up: %q", width, title, got)
			}
		}
		if width == 60 && kept != 0 {
			t.Errorf("60 cells: only what is never given up is left: %q", got)
		}
	}
}
