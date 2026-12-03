package secrets

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/lukaszgard/den/internal/secrets"
	"github.com/lukaszgard/den/internal/tui/components"
	"github.com/lukaszgard/den/internal/tui/testkeys"

	"github.com/charmbracelet/x/ansi"
)

// cell is what the list shows under the column title on the row that
// contains row, as the header lays the columns out.
func cell(t *testing.T, view, row, title string) string {
	t.Helper()
	head := lineWith(t, view, " STATUS ")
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
	return strings.Fields(lineWith(t, view, " STATUS "))
}

// rowItem is a secret with something in every column of the list.
type rowItem struct {
	gitItem
	provider, desc, profile string
}

func (r rowItem) Provider() string    { return r.provider }
func (r rowItem) Description() string { return r.desc }
func (r rowItem) Profile() string     { return r.profile }

// tablePane lists a SOPS file in git that is behind its upstream, a Vault
// secret and a Secrets Manager secret whose login expired.
func tablePane(t *testing.T) Model {
	t.Helper()
	g := newFakeGit()
	pay := rowItem{newGitItem("payments dev", "/r/infra/secrets/payments-dev.enc.yaml"), "sops", "Payments team, dev account", "acme-dev"}
	grafana := rowItem{newGitItem("grafana admin", "secret/grafana/admin"), "vault", "Grafana's admin login", "vault.acme.com:8200"}
	stripe := rowItem{newGitItem("stripe", "prod/stripe"), "aws secrets manager", "Stripe API keys", "acme-prod"}
	stripe.status = secrets.Status{Reason: "SSO login expired — log in from the AWS pane"}
	g.repos[pay.path] = "/r/infra"
	g.before[pay.path] = outdatedState()
	m := New([]secrets.Item{pay, grafana, stripe}, 100, 30).WithGit(g)
	m, _ = drive(t, m, tick(m))
	return m
}

// The list is a table: a header row, a rule under it, then a row per secret
// with its status, name, type, git state, profile, location and description.
func TestSecretsListIsATable(t *testing.T) {
	m := tablePane(t)
	// Wide enough for every cell whole.
	v := ansi.Strip(m.View(180, 30, true))
	if got := header(t, v); !slices.Equal(got, []string{"STATUS", "NAME", "TYPE", "GIT", "PROFILE", "LOCATION", "DESCRIPTION"}) {
		t.Fatalf("header = %q", got)
	}
	lines := strings.Split(v, "\n")
	h := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, " STATUS ") })
	rule := strings.TrimRight(lines[h+1], " ")
	if !strings.HasPrefix(rule, "   ─") || strings.Trim(rule, " ─") != "" || len([]rune(rule)) < len(strings.TrimRight(lines[h], " ")) {
		t.Errorf("no rule under the header:\n%s\n%s", lines[h], lines[h+1])
	}
	for col, want := range map[string]string{"STATUS": "● ready", "NAME": "payments dev", "TYPE": "sops", "GIT": "↓ outdated",
		"PROFILE": "acme-dev", "LOCATION": "/r/infra/secrets/payments-dev.enc.yaml", "DESCRIPTION": "Payments team, dev account"} {
		if got := cell(t, v, "payments dev", col); got != want {
			t.Errorf("%s = %q, want %q", col, got, want)
		}
	}
	if got := cell(t, v, "grafana admin", "PROFILE"); got != "vault.acme.com:8200" {
		t.Errorf("a Vault secret's PROFILE is its server: %q", got)
	}
	if got := cell(t, v, "grafana admin", "GIT"); got != "" {
		t.Errorf("a secret in no repository has an empty GIT cell: %q", got)
	}
	// The provider headings are gone: TYPE says it on every row.
	if strings.Contains(v, "SOPS") || strings.Contains(v, "AWS SECRETS MANAGER") {
		t.Errorf("provider headings left:\n%s", v)
	}
}

// A narrow pane gives up the description first, then the profile, the type
// and the location. Status, name and git stay.
func TestSecretsColumnsFollowTheWidth(t *testing.T) {
	m := tablePane(t)
	for _, c := range []struct {
		width int
		want  []string
	}{
		{140, []string{"STATUS", "NAME", "TYPE", "GIT", "PROFILE", "LOCATION", "DESCRIPTION"}},
		{100, []string{"STATUS", "NAME", "TYPE", "GIT", "PROFILE", "LOCATION"}},
		{80, []string{"STATUS", "NAME", "TYPE", "GIT", "LOCATION"}},
		{66, []string{"STATUS", "NAME", "GIT", "LOCATION"}},
		{60, []string{"STATUS", "NAME", "GIT"}},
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
	if !strings.Contains(v, "▸ ● ready    s12") || strings.Contains(v, "s00") || !strings.Contains(v, "↑ 1 more") || !strings.Contains(v, "↓ 17 more") {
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
