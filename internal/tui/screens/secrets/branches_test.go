package secrets

import (
	"strings"
	"testing"
	"time"

	"github.com/lukaszgard/den/internal/secrets/gitfile"
	"github.com/lukaszgard/den/internal/tui/components"
	"github.com/lukaszgard/den/internal/tui/testkeys"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	mainDoc   = `{"user":"app","password":"old","legacy":"x"}`
	rotateDoc = `{"user":"app","password":"new","token":"t"}`
)

func remoteBranch(name, oid, blob, subject string, age time.Duration) gitfile.Branch {
	return gitfile.Branch{Ref: "refs/remotes/origin/" + name, Short: "origin/" + name, OID: oid, Blob: blob,
		Subject: subject, Author: "Ben", When: time.Now().Add(-age)}
}

// branchPane is gitPane over a remote with a pull request that rotates the
// payments password (feat/rotate-payments), one that leaves the file alone
// (feat/unrelated), one without the file (feat/drop), and main.
func branchPane(t *testing.T) (Model, gitItem, *fakeGit) {
	t.Helper()
	g := newFakeGit()
	st := inRepo(gitfile.UpToDate)
	st.Path = "secrets/payments-dev.enc.yaml"
	g.before["/r/infra/secrets/payments-dev.enc.yaml"] = st
	g.branches = []gitfile.Branch{
		remoteBranch("feat/rotate-payments", "r1r1r1r1", "blob-rotate", "rotate the payments password", 3*time.Hour),
		remoteBranch("feat/unrelated", "u1u1u1u1", "blob-main", "touch nothing", 5*time.Hour),
		remoteBranch("feat/drop", "d1d1d1d1", "", "drop the secret", 30*time.Hour),
		remoteBranch("main", "m1m1m1m1", "blob-main", "the base", 50*time.Hour),
	}
	g.blobs["blob-main"], g.blobs["blob-rotate"] = []byte(mainDoc), []byte(rotateDoc)
	m, pay := gitPane(t, g)
	return m, pay, g
}

// viewRotate picks feat/rotate-payments from the list: b, ↓, enter.
func viewRotate(t *testing.T, m Model) (Model, []string) {
	t.Helper()
	m, _ = press(t, m, "b")
	m, _ = press(t, m, "down")
	return press(t, m, "enter")
}

// flat is v as one line of words, without the box's borders, so text the
// box wraps reads whole.
func flat(v string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(v, "│", " ")), " ")
}

func TestBranchPickerListsTheBranchesThatChangeTheFile(t *testing.T) {
	m, pay, g := branchPane(t)
	m, _ = press(t, m, "b")
	if !m.Busy() {
		t.Error("esc must stay with the picker")
	}
	v := view(m)
	for _, want := range []string{"Branches", "payments dev", "secrets/payments-dev.enc.yaml · compared with origin/main · fetched 2h ago",
		"4 branches of origin, 2 changing the file", "working copy (main @ a1b2c3d)", "origin/feat/rotate-payments", "~ changed",
		"rotate the payments password", "not on this branch", "s: all branches", "f: fetch all"} {
		if !strings.Contains(v, want) {
			t.Errorf("picker lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "feat/unrelated") || strings.Contains(v, "the base") {
		t.Errorf("a branch with the same file is left out until s:\n%s", v)
	}
	if l := lineWith(t, v, "working copy"); !strings.Contains(l, "●") {
		t.Errorf("the working copy is what is shown: %q", l)
	}

	m, _ = press(t, m, "s")
	v = view(m)
	if l := lineWith(t, v, "feat/unrelated"); !strings.Contains(l, "same file") {
		t.Errorf("s shows every branch: %q", l)
	}
	if l := lineWith(t, v, "the base"); !strings.Contains(l, "origin/main") || !strings.Contains(l, " base ") {
		t.Errorf("the base is named: %q", l)
	}

	m, _ = press(t, m, "/")
	for _, r := range "unrel" {
		m, _ = m.Update(testkeys.Text(string(r)), true)
	}
	if vis := m.visibleBranches(); len(vis) != 1 || m.pick.list[vis[0]].Short != "origin/feat/unrelated" {
		t.Errorf("/ filters the branches: %v", vis)
	}
	m, _ = press(t, m, "esc") // the query
	m, _ = press(t, m, "esc") // the picker
	if m.pick.on || m.Busy() {
		t.Error("esc leaves the picker")
	}
	if *pay.reads != 0 || *pay.decrypts != 0 || g.blobReads != 0 || g.fetchAlls != 0 {
		t.Errorf("listing branches decrypts and fetches nothing: reads %d, decrypts %d, blobs %d, fetches %d",
			*pay.reads, *pay.decrypts, g.blobReads, g.fetchAlls)
	}
}

func TestPickingABranchMarksWhatItChanged(t *testing.T) {
	m, pay, g := branchPane(t)
	m, flashes := viewRotate(t, m)
	if strings.Join(flashes, "|") != "reading payments dev on origin/feat/rotate-payments…" {
		t.Errorf("flashes = %q", flashes)
	}
	if !m.open || *pay.reads != 0 || *pay.decrypts != 2 {
		t.Fatalf("open %v: the branch and the base are decrypted, the working copy is not (reads %d, decrypts %d)", m.open, *pay.reads, *pay.decrypts)
	}
	if l := lineWith(t, view(m), "password"); !strings.Contains(l, "~ password  "+mask+" → "+mask) || strings.Contains(l, "old") {
		t.Errorf("a changed key is masked on both sides: %q", l)
	}
	m, _ = press(t, m, "a")
	v := view(m)
	for _, want := range []string{
		"⎇ viewing origin/feat/rotate-payments @ r1r1r1r, not your working copy",
		"1 added, 1 changed, 1 removed vs origin/main   b: branch  d: changes only",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("banner lacks %q:\n%s", want, v)
		}
	}
	for key, mark := range map[string]string{"user": "  user", "password": "~ password  old → new", "token": "+ token", "legacy": "− legacy"} {
		if l := lineWith(t, v, " "+key+" "); !strings.Contains(l, mark) {
			t.Errorf("%s: %q, want %q", key, l, mark)
		}
	}
	if l := lineWith(t, v, "legacy"); !strings.Contains(l, "x") {
		t.Errorf("a removed key shows the base's value: %q", l)
	}

	m, _ = press(t, m, "d")
	v = view(m)
	if strings.Contains(v, " user ") || !strings.Contains(v, "3 of 4 keys") || !strings.Contains(v, "d: all keys") {
		t.Errorf("d shows the changed keys only:\n%s", v)
	}
	m, _ = press(t, m, "t")
	if v := view(m); strings.Contains(v, " user") || !strings.Contains(v, "~ password") {
		t.Errorf("the tree keeps the marks and the filter:\n%s", v)
	}

	m, _ = press(t, m, "esc")
	v = view(m)
	// Whole: the columns that can be dropped give way before the branch name.
	for _, v := range []string{v, ansi.Strip(m.View(80, 30, true))} {
		if b := cell(t, v, "payments dev", "BRANCH"); b != "⎇ feat/rotate-payments" {
			t.Errorf("the list says which branch is shown: %q", b)
		}
		if git := cell(t, v, "payments dev", "GIT"); git != "✓ up to date" {
			t.Errorf("GIT keeps the state alone: %q", git)
		}
	}
	if !strings.Contains(flat(v), "Viewing origin/feat/rotate-payments @ r1r1r1r · 1 commit: r1r1r1r1 rotate the payments") {
		t.Errorf("details:\n%s", v)
	}
	if g.ffs != 0 || len(g.fetches) != 0 || g.fetchAlls != 0 {
		t.Errorf("viewing a branch moved nothing: %d fast-forwards, fetches %v, %d fetch-alls", g.ffs, g.fetches, g.fetchAlls)
	}
}

func TestEditAndUpdateActOnTheWorkingCopyOnly(t *testing.T) {
	m, pay, g := branchPane(t)
	m, _ = viewRotate(t, m)
	_, flashes := press(t, m, "e")
	if *pay.edits != 0 || len(flashes) != 1 || !strings.Contains(flashes[0], "e edits the working copy, so press b") {
		t.Errorf("e: edits %d, flashes %q", *pay.edits, flashes)
	}
	_, flashes = press(t, m, "u")
	if g.ffs != 0 || len(g.fetches) != 0 || !strings.Contains(strings.Join(flashes, ""), "u updates the working copy") {
		t.Errorf("u: %d fast-forwards, fetches %v, flashes %q", g.ffs, g.fetches, flashes)
	}
}

func TestWorkingCopyRowGoesBack(t *testing.T) {
	m, pay, _ := branchPane(t)
	m, _ = viewRotate(t, m)
	m, _ = press(t, m, "b")
	if l := lineWith(t, view(m), "feat/rotate-payments"); !strings.Contains(l, "●") {
		t.Errorf("the branch on screen is marked: %q", l)
	}
	if m.pick.cur != 1 {
		t.Errorf("the cursor starts on the branch on screen: %d", m.pick.cur)
	}
	m, _ = press(t, m, "up")
	m, flashes := press(t, m, "enter")
	if len(m.views) != 0 || *pay.reads != 1 || strings.Join(flashes, "") != "payments dev: back to the working copy" {
		t.Fatalf("views %v, reads %d, flashes %q", m.views, *pay.reads, flashes)
	}
	if v := view(m); strings.Contains(v, "viewing") || strings.Contains(v, "~ ") {
		t.Errorf("the working copy has no banner or marks:\n%s", v)
	}
}

// The choice is not secret: it survives focus loss, the values do not.
func TestHideKeepsTheBranchDropsTheValues(t *testing.T) {
	m, pay, _ := branchPane(t)
	m, _ = viewRotate(t, m)
	m = m.Hide()
	if m.open || m.fields != nil || m.marks != nil || m.changesOnly {
		t.Error("Hide must drop the decrypted fields and their marks")
	}
	if _, ok := m.views[0]; !ok {
		t.Fatal("the branch must survive focus loss")
	}
	m, _ = press(t, m, "enter")
	if *pay.decrypts != 4 || *pay.reads != 0 || !strings.Contains(view(m), "⎇ viewing origin/feat/rotate-payments") {
		t.Errorf("enter reads the branch again: decrypts %d, reads %d", *pay.decrypts, *pay.reads)
	}
}

func TestNewKeysAreAskedAboutFirst(t *testing.T) {
	m, pay, g := branchPane(t)
	pay.keys[rotateDoc] = []string{"AWS KMS key arn:aws:kms:eu-central-1:999:key/theirs"}
	m, _ = viewRotate(t, m)
	if !m.Asking() || *pay.decrypts != 0 {
		t.Fatalf("asking %v, decrypts %d: nothing is decrypted before the answer", m.Asking(), *pay.decrypts)
	}
	v := flat(view(m))
	for _, want := range []string{"On origin/feat/rotate-payments, payments dev names keys origin/main does not: AWS KMS key arn:aws:kms:eu-central-1:999:key/theirs.",
		"sops would use your credentials with them to decrypt it. Decrypt anyway?", "y: decrypt", "n: cancel"} {
		if !strings.Contains(v, want) {
			t.Errorf("the question lacks %q:\n%s", want, v)
		}
	}
	m, flashes := press(t, m, "n")
	if m.Asking() || len(m.views) != 0 || *pay.decrypts != 0 || strings.Join(flashes, "") != "payments dev: origin/feat/rotate-payments not decrypted" {
		t.Fatalf("n: views %v, decrypts %d, flashes %q", m.views, *pay.decrypts, flashes)
	}

	m, _ = viewRotate(t, m)
	m, _ = press(t, m, "y")
	if !m.open || *pay.decrypts != 2 || !strings.Contains(view(m), "⎇ viewing") {
		t.Fatalf("y decrypts: open %v, decrypts %d", m.open, *pay.decrypts)
	}
	// The same branch again: the keys were agreed to.
	m, _ = press(t, m, "b")
	m, _ = press(t, m, "enter")
	if m.Asking() || *pay.decrypts != 4 {
		t.Errorf("asking %v, decrypts %d: the answer holds for the branch", m.Asking(), *pay.decrypts)
	}
	if g.blobReads == 0 {
		t.Error("the keys are read from the ciphertext")
	}
}

func TestBranchWithoutTheFileIsRefused(t *testing.T) {
	m, pay, _ := branchPane(t)
	m, _ = press(t, m, "b")
	m, _ = press(t, m, "down")
	m, _ = press(t, m, "down")
	m, flashes := press(t, m, "enter")
	if !m.pick.on || len(m.views) != 0 || *pay.decrypts != 0 || strings.Join(flashes, "") != "payments dev is not on origin/feat/drop" {
		t.Errorf("picker %v, views %v, flashes %q", m.pick.on, m.views, flashes)
	}
}

func TestFetchDropsAGoneBranch(t *testing.T) {
	m, pay, g := branchPane(t)
	m, _ = viewRotate(t, m)
	g.afterAll = []gitfile.Branch{g.branches[1], g.branches[3]} // merged and deleted
	m, flashes := press(t, m, "f")
	if g.fetchAlls != 1 || len(g.fetches) != 0 {
		t.Errorf("f on a branch fetches every branch: %d fetch-alls, fetches %v", g.fetchAlls, g.fetches)
	}
	if len(m.views) != 0 || *pay.reads != 1 || !strings.Contains(strings.Join(flashes, "|"), "origin/feat/rotate-payments is gone, merged or deleted") {
		t.Errorf("views %v, reads %d, flashes %q", m.views, *pay.reads, flashes)
	}
	if strings.Contains(view(m), "viewing") {
		t.Errorf("back to the working copy:\n%s", view(m))
	}
}

func TestFetchReadsAMovedBranchAgain(t *testing.T) {
	m, pay, g := branchPane(t)
	m, _ = viewRotate(t, m)
	moved := remoteBranch("feat/rotate-payments", "r2r2r2r2", "blob-rotate2", "rotate again", time.Minute)
	g.blobs["blob-rotate2"] = []byte(`{"user":"app","password":"newer"}`)
	g.afterAll = []gitfile.Branch{moved, g.branches[1], g.branches[2], g.branches[3]}
	m, flashes := press(t, m, "f")
	if !strings.Contains(strings.Join(flashes, "|"), "origin/feat/rotate-payments moved to r2r2r2r: reading payments dev again") {
		t.Errorf("flashes = %q", flashes)
	}
	if m.views[0].oid != "r2r2r2r2" || *pay.decrypts != 4 {
		t.Errorf("view %+v, decrypts %d", m.views[0], *pay.decrypts)
	}
	if v := view(m); !strings.Contains(v, "@ r2r2r2r") || !strings.Contains(v, "1 changed, 1 removed vs origin/main") {
		t.Errorf("the new tip is read:\n%s", v)
	}

	// Nothing new: f says so.
	_, flashes = press(t, m, "f")
	if !strings.Contains(strings.Join(flashes, "|"), "origin/feat/rotate-payments has nothing new") {
		t.Errorf("flashes = %q", flashes)
	}
}

func TestPickerFetchesEveryBranch(t *testing.T) {
	m, _, g := branchPane(t)
	g.afterAll = append([]gitfile.Branch{remoteBranch("feat/new-key", "n1n1n1n1", "blob-rotate", "add a key", time.Minute)}, g.branches...)
	m, _ = press(t, m, "b")
	m, flashes := press(t, m, "f")
	if g.fetchAlls != 1 || strings.Join(flashes, "") != "fetching every branch of origin…" {
		t.Errorf("fetch-alls %d, flashes %q", g.fetchAlls, flashes)
	}
	if !m.pick.on || !strings.Contains(view(m), "origin/feat/new-key") {
		t.Errorf("the picker lists what the fetch brought:\n%s", view(m))
	}
}

// A branch read started before the pane lost focus is not decrypted, or
// asked about, off screen.
func TestBranchResultAfterHideIsDropped(t *testing.T) {
	m, pay, _ := branchPane(t)
	m, _ = press(t, m, "b")
	m, _ = press(t, m, "down")
	m, cmd := m.Update(testkeys.Press("enter"), true)
	m = m.Hide()
	m, _ = drive(t, m, cmd)
	if len(m.views) != 0 || m.Asking() || m.open || *pay.decrypts != 0 {
		t.Errorf("views %v, asking %v, open %v, decrypts %d", m.views, m.Asking(), m.open, *pay.decrypts)
	}
}

// A branch the person's keys cannot open says so in the view; the working
// copy stays ready.
func TestBranchThatCannotBeDecrypted(t *testing.T) {
	m, _, g := branchPane(t)
	g.blobs["blob-rotate"] = []byte(`{"to":"someone-else"}`)
	m, _ = viewRotate(t, m)
	v := view(m)
	if !strings.Contains(v, "origin/feat/rotate-payments: no age key for age1someone…else") {
		t.Errorf("view:\n%s", v)
	}
	m, _ = press(t, m, "esc")
	if l := lineWith(t, view(m), "payments dev"); !strings.Contains(l, "ready") {
		t.Errorf("the working copy is still ready: %q", l)
	}
}

func TestBranchKeyNeedsGit(t *testing.T) {
	m, _, _ := branchPane(t)
	m, _ = press(t, m, "down")
	m, _ = press(t, m, "down") // local env: in no repository
	m, cmd := m.Update(testkeys.Press("b"), true)
	if cmd != nil || m.pick.on {
		t.Error("b on a secret in no repository must do nothing")
	}
}

func TestBranchShortcuts(t *testing.T) {
	m, _, _ := branchPane(t)
	var keys []string
	for _, g := range m.Shortcuts() {
		for _, k := range g.Keys {
			keys = append(keys, g.Title+":"+k.Keys)
		}
	}
	got := strings.Join(keys, " ")
	for _, want := range []string{"Git:b", "Branches:enter", "Branches:s", "Branches:f", "Branches:/", "Branches:esc", "Branches:d"} {
		if !strings.Contains(got, want) {
			t.Errorf("shortcuts lack %s: %s", want, got)
		}
	}
	m, _ = press(t, m, "b")
	m = m.Click(components.ZoneID("branch", 1))
	if m.pick.cur != 1 {
		t.Errorf("a click selects a branch: %d", m.pick.cur)
	}
}

func TestChangedCell(t *testing.T) {
	cell := func(was, now string, n int) string { return ansi.Strip(changedCell(was, now, n)) }
	for _, tc := range []struct {
		was, now string
		n        int
		want     string
	}{
		{"correct-horse", "tr0ub4dor-3", 40, "correct-horse → tr0ub4dor-3"},
		// One character deep in a long token: both sides keep it in view.
		{"sk_live_" + strings.Repeat("x", 40) + "A" + strings.Repeat("y", 40), "sk_live_" + strings.Repeat("x", 40) + "B" + strings.Repeat("y", 40), 33,
			"…xxxxxxAyyyyyy… → …xxxxxxByyyyyy…"},
		// The short side takes what it needs; the long one the rest.
		{"a", "a" + strings.Repeat("b", 50), 20, "a → a" + strings.Repeat("b", 14) + "…"},
		// A change longer than its window shows how it starts.
		{"key=" + strings.Repeat("o", 40), "key=" + strings.Repeat("n", 40), 23, "…=" + strings.Repeat("o", 7) + "… → …=" + strings.Repeat("n", 7) + "…"},
		{"line one\nline two", "line one\nline 2", 40, "line one⏎line two → line one⏎line 2"},
	} {
		if got := cell(tc.was, tc.now, tc.n); got != tc.want {
			t.Errorf("changedCell(%.20q, %.20q, %d) =\n%q, want\n%q", tc.was, tc.now, tc.n, got, tc.want)
		}
		if w := lipgloss.Width(changedCell(tc.was, tc.now, tc.n)); w > max(tc.n, 7) {
			t.Errorf("%.20q: %d cells in %d", tc.was, w, tc.n)
		}
	}
	// The part that differs is lit up on both sides, the rest is not.
	lit := changedCell("pass-OLD-word", "pass-NEW-word", 40)
	if !strings.Contains(lit, lipgloss.NewStyle().Foreground(colorErr).Render("OLD")) ||
		!strings.Contains(lit, lipgloss.NewStyle().Foreground(colorOK).Bold(true).Render("NEW")) {
		t.Errorf("the change is not lit up: %q", lit)
	}
}
