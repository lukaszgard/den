package secrets

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/lukaszgard/den/internal/secrets"
	"github.com/lukaszgard/den/internal/secrets/gitfile"
	"github.com/lukaszgard/den/internal/tui/components"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Reading a secret as another git branch has it: b lists the remote's
// branches, and picking one reads the file from git's objects, with nothing
// checked out, marked against the base branch. The choice is per item and
// lasts the session; only the decrypted values go with Hide.

// gitSource is where git finds an item's file, and what its branches are
// compared with.
type gitSource struct {
	repo      string // the working copy's top folder
	path      string // the file in it, slash-separated
	remote    string // whose branches are listed
	gitBranch string // git.branch; "" when not set
	upstream  string // the ref the file is compared with: the last resort for a base
	head      string // what is checked out, for the working copy's row
	branch    string
}

// branchView is the branch an item is read from in place of its working copy.
type branchView struct {
	source                    gitSource
	ref, short, oid, blob     string // the branch, its tip, the file there
	base, baseShort, baseBlob string // the base branch, and the file there ("" when it lacks it)
	last                      gitfile.Commit
	lastN                     int // commits of base..oid that change the file
	// trusted are the keys the base does not name that the person agreed
	// to decrypt with, so reading the same branch again does not ask again.
	trusted []string
}

func newView(src gitSource, b, base gitfile.Branch) branchView {
	return branchView{source: src, ref: b.Ref, short: b.Short, oid: b.OID, blob: b.Blob,
		base: base.Ref, baseShort: base.Short, baseBlob: base.Blob}
}

// name is the branch without its remote: feat-x for origin/feat-x.
func (v branchView) name() string {
	return strings.TrimPrefix(v.short, v.source.remote+"/")
}

func (v branchView) baseName() string {
	if v.baseShort == "" {
		return "the base branch"
	}
	return v.baseShort
}

// summary is the details box's Viewing row.
func (v branchView) summary(now time.Time) string {
	s := v.short + " @ " + shortOID(v.oid)
	if v.lastN == 0 {
		return s + " · no commit of its own changes the file"
	}
	c := v.last
	return s + fmt.Sprintf(" · %s: %s %s (%s, %s)", plural(v.lastN, "commit", "commits"), c.Short, c.Subject, c.Author, ago(c.When, now))
}

// branchPicker is the list b opens: the remote's branches, for one item.
type branchPicker struct {
	on      bool
	item    int
	src     gitSource
	loading string // what runs, such as "fetching origin…"; "" when nothing does
	err     string
	base    gitfile.Branch
	list    []gitfile.Branch
	all     bool // s: every branch, not only those that change the file
	cur     int  // index into visibleBranches()
	query   string
}

type (
	// branchesMsg lists the branches for the item b or f was pressed on
	// and for every item viewing a branch of the same working copy, so a
	// branch merged or pushed to since is noticed.
	branchesMsg struct {
		gen      uint64
		item     int
		pick     bool // the picker waits for it
		fetched  bool // FetchAll ran first
		fetchErr error
		lists    map[int]branchList
	}
	branchList struct {
		base gitfile.Branch
		list []gitfile.Branch
		err  error
	}
	// branchReadyMsg is a branch checked before it is decrypted: the keys
	// its file names that the base's does not.
	branchReadyMsg struct {
		gen, focus uint64
		item       int
		view       branchView
		added      []string
		open       bool // open the file once read
		err        error
	}
)

// gitSourceOf is where git finds item i's file, or why it cannot be read
// from another branch.
func (m Model) gitSourceOf(i int) (gitSource, string) {
	if _, ok := m.items[i].(secrets.GitVersioned); !ok || m.git == nil {
		return gitSource{}, "cannot be read from another branch"
	}
	st, checked := m.gitStates[i]
	switch {
	case !checked:
		return gitSource{}, "still checking git…"
	case st.Path == "" && st.Err != "":
		return gitSource{}, st.Err
	case st.Path == "":
		return gitSource{}, "not in git"
	}
	remote := st.Remote
	if remote == "" || remote == "." {
		remote = "origin"
	}
	_, spec := m.items[i].(secrets.GitTracked).GitFile()
	return gitSource{repo: st.Repo, path: st.Path, remote: remote, gitBranch: spec.Branch,
		upstream: st.UpstreamRef, head: st.Head, branch: st.Branch}, ""
}

// openPicker is b: list the branches of the selected item's remote,
// offline.
func (m Model) openPicker() (Model, tea.Cmd) {
	i, ok := m.selectedIndex()
	if !ok || !m.gitActions(i) {
		return m, nil
	}
	src, why := m.gitSourceOf(i)
	if why != "" {
		return m, flash(m.items[i].Name()+": "+why, true)
	}
	m.typing = false
	m.pick = branchPicker{on: true, item: i, src: src, loading: "listing the branches of " + src.remote + "…"}
	return m, m.branchesCmd(i, src, true, false)
}

// branchesCmd lists the branches for item, and for every item viewing a
// branch of the same working copy, after fetching them all when fetch.
func (m Model) branchesCmd(item int, src gitSource, pick, fetch bool) tea.Cmd {
	if m.git == nil {
		return nil
	}
	targets := map[int]gitSource{item: src}
	for j, v := range m.views {
		if v.source.repo == src.repo {
			targets[j] = v.source
		}
	}
	gen, c := m.gen, m.git
	return func() tea.Msg {
		ctx := context.Background()
		msg := branchesMsg{gen: gen, item: item, pick: pick, fetched: fetch, lists: map[int]branchList{}}
		if fetch {
			msg.fetchErr = c.FetchAll(ctx, src.repo, src.remote)
		}
		for j, s := range targets {
			var l branchList
			base, err := c.BaseRef(ctx, s.repo, s.remote, s.gitBranch, s.upstream)
			if err == nil {
				l.base, l.list, err = c.Branches(ctx, s.repo, s.path, s.remote, base)
			}
			l.err = err
			msg.lists[j] = l
		}
		return msg
	}
}

// fetchAll is f on a viewed branch or in the picker: every branch of the
// remote, since the one on screen is not the upstream f fetches otherwise.
func (m Model) fetchAll(i int, src gitSource, pick bool) (Model, tea.Cmd) {
	what := "fetching every branch of " + src.remote + "…"
	if m.fetchingAll {
		return m, flash("already "+what, false)
	}
	m.fetchingAll = true
	if pick {
		m.pick.loading, m.pick.err = what, ""
	}
	return m, tea.Batch(flash(what, false), m.branchesCmd(i, src, pick, true))
}

func (m Model) branchesListed(msg branchesMsg) (Model, tea.Cmd) {
	if msg.gen != m.gen {
		return m, nil // for the pane a config reload has replaced
	}
	var cmds []tea.Cmd
	if msg.fetched {
		m.fetchingAll = false
		var c tea.Cmd
		m, c = m.recheckGit(localCheck) // the upstreams moved too
		cmds = append(cmds, c)
		if msg.fetchErr != nil {
			cmds = append(cmds, flash(m.items[msg.item].Name()+": "+msg.fetchErr.Error(), true))
		}
	}
	if msg.pick && m.pick.on && m.pick.item == msg.item {
		l := msg.lists[msg.item]
		m.pick.loading, m.pick.err = "", ""
		if l.err != nil {
			m.pick.err = l.err.Error()
		}
		m.pick.base, m.pick.list = l.base, l.list
		m.pick.cur = m.shownRow()
	}
	for _, j := range slices.Sorted(maps.Keys(msg.lists)) {
		if v, viewing := m.views[j]; viewing && msg.lists[j].err == nil {
			var c tea.Cmd
			m, c = m.reconcileView(j, v, msg.lists[j], msg.fetched && j == msg.item)
			cmds = append(cmds, c)
		}
	}
	return m, tea.Batch(cmds...)
}

// reconcileView follows item j's branch to what the refs say now: gone
// (merged or deleted) falls back to the working copy, moved is read again
// at its new tip, checked first like any other pick. asked is set when f
// was pressed on it, which hears that nothing changed.
func (m Model) reconcileView(j int, v branchView, l branchList, asked bool) (Model, tea.Cmd) {
	name := m.items[j].Name()
	k := slices.IndexFunc(l.list, func(b gitfile.Branch) bool { return b.Ref == v.ref })
	switch {
	case k < 0:
		m, c := m.dropView(j)
		return m, tea.Batch(c, flash(v.short+" is gone, merged or deleted: "+name+" shows the working copy again", true))
	case l.list[k].Blob == "":
		m, c := m.dropView(j)
		return m, tea.Batch(c, flash(name+" is no longer on "+v.short+": back to the working copy", true))
	}
	now := l.list[k]
	if now.OID == v.oid && now.Blob == v.blob && l.base.Ref == v.base && l.base.Blob == v.baseBlob {
		if asked {
			return m, flash(v.short+" has nothing new", false)
		}
		return m, nil
	}
	what := v.short + " moved to " + shortOID(now.OID)
	if now.OID == v.oid {
		what = l.base.Short + " moved"
	}
	nv := newView(v.source, now, l.base)
	nv.trusted = v.trusted
	m, c := m.checkBranch(j, nv, false)
	return m, tea.Batch(c, flash(what+": reading "+name+" again", false))
}

// dropView goes back to item j's working copy, and reads it if it is open.
func (m Model) dropView(j int) (Model, tea.Cmd) {
	delete(m.views, j)
	if i, ok := m.selectedIndex(); ok && i == j && m.open && !m.browsing {
		m.changesOnly = false
		m = m.startRead()
		return m, m.readCmd(j)
	}
	return m, nil
}

// handlePickKey drives the picker. / is the pane's, as in every list.
func (m Model) handlePickKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		if m.pick.query != "" {
			m.pick.query, m.pick.cur = "", 0
			return m, nil
		}
		m.pick = branchPicker{}
	case "up", "k":
		if m.pick.cur > 0 {
			m.pick.cur--
		}
	case "down", "j":
		if m.pick.cur < len(m.visibleBranches())-1 {
			m.pick.cur++
		}
	case "enter":
		return m.pickRow()
	case "s":
		m.pick.all = !m.pick.all
		m.pick.cur = m.shownRow()
	case "f":
		return m.fetchAll(m.pick.item, m.pick.src, true)
	}
	return m, nil
}

// viewedRef is the branch the picker's item shows; "" for the working copy.
func (m Model) viewedRef() string {
	return m.views[m.pick.item].ref
}

// visibleBranches are the picker's rows: -1 for the working copy, then
// indexes into pick.list. Without s only the branches that change the file
// are listed, and the one on screen.
func (m Model) visibleBranches() []int {
	q := m.pick.query
	var out []int
	if components.ContainsFold("working copy", q) {
		out = append(out, -1)
	}
	shown := m.viewedRef()
	for k, b := range m.pick.list {
		if !m.pick.all && !b.Changed && b.Ref != shown {
			continue
		}
		if components.ContainsFold(b.Short, q) || components.ContainsFold(b.Author, q) || components.ContainsFold(b.Subject, q) {
			out = append(out, k)
		}
	}
	return out
}

// shownRow is the row of what the item shows now, so enter keeps it.
func (m Model) shownRow() int {
	shown := m.viewedRef()
	for r, k := range m.visibleBranches() {
		if (k < 0 && shown == "") || (k >= 0 && m.pick.list[k].Ref == shown) {
			return r
		}
	}
	return 0
}

// pickRow is enter in the picker: the working copy, or a branch to check
// and then read.
func (m Model) pickRow() (Model, tea.Cmd) {
	vis := m.visibleBranches()
	if m.pick.cur < 0 || m.pick.cur >= len(vis) {
		return m, nil
	}
	p := m.pick
	name := m.items[p.item].Name()
	if vis[p.cur] < 0 {
		m.pick = branchPicker{}
		if _, viewing := m.views[p.item]; !viewing {
			return m, nil
		}
		m, c := m.dropView(p.item)
		return m, tea.Batch(c, flash(name+": back to the working copy", false))
	}
	b := p.list[vis[p.cur]]
	if b.Blob == "" {
		return m, flash(name+" is not on "+b.Short, true)
	}
	m.pick = branchPicker{}
	v := newView(p.src, b, p.base)
	if old, viewing := m.views[p.item]; viewing && old.ref == v.ref {
		v.trusted = old.trusted
	}
	m, c := m.checkBranch(p.item, v, true)
	return m, tea.Batch(flash("reading "+name+" on "+b.Short+"…", false), c)
}

// checkBranch reads the ciphertext of v and of its base from git and
// compares the keys they send sops to, before anything is decrypted.
func (m Model) checkBranch(i int, v branchView, open bool) (Model, tea.Cmd) {
	gv, ok := m.items[i].(secrets.GitVersioned)
	if !ok || m.git == nil {
		return m, nil
	}
	gen, focus, c := m.gen, m.focus, m.git
	return m, func() tea.Msg {
		ctx := context.Background()
		msg := branchReadyMsg{gen: gen, focus: focus, item: i, view: v, open: open}
		blob, base, err := ciphertexts(ctx, c, v)
		if err != nil {
			msg.err = err
			return msg
		}
		msg.added = gv.KeysAdded(base, blob)
		// The details row only: a failure leaves it out.
		msg.view.last, msg.view.lastN, _ = c.LastChange(ctx, v.source.repo, v.base, v.oid, v.source.path)
		return msg
	}
}

// ciphertexts are v's file on its branch and on the base, nil when the
// base lacks it.
func ciphertexts(ctx context.Context, c GitChecker, v branchView) (blob, base []byte, err error) {
	if blob, err = c.ReadBlob(ctx, v.source.repo, v.blob); err != nil {
		return nil, nil, err
	}
	if v.baseBlob != "" {
		if base, err = c.ReadBlob(ctx, v.source.repo, v.baseBlob); err != nil {
			return nil, nil, err
		}
	}
	return blob, base, nil
}

func (m Model) branchReady(msg branchReadyMsg) (Model, tea.Cmd) {
	// Started before the pane lost focus (or was replaced): nothing is
	// decrypted, or asked, off screen.
	if msg.gen != m.gen || msg.focus != m.focus {
		return m, nil
	}
	name := m.items[msg.item].Name()
	if msg.err != nil {
		return m, flash(name+": "+msg.err.Error(), true)
	}
	if slices.ContainsFunc(msg.added, func(k string) bool { return !slices.Contains(msg.view.trusted, k) }) {
		m.pick = branchPicker{} // the question takes the screen
		m.ask = &gitQuestion{kind: askKeys, item: msg.item, view: msg.view, keys: msg.added, open: msg.open}
		return m, nil
	}
	return m.applyView(msg.item, msg.view, msg.open)
}

// answerKeys takes y or anything else to the question about new keys.
func (m Model) answerKeys(q gitQuestion, yes bool) (Model, tea.Cmd) {
	name := m.items[q.item].Name()
	if yes {
		q.view.trusted = q.keys
		return m.applyView(q.item, q.view, q.open)
	}
	// The branch moved to a tip the person would not decrypt: its old
	// version is not left on screen as if it were current.
	if old, viewing := m.views[q.item]; viewing && old.ref == q.view.ref {
		m, c := m.dropView(q.item)
		return m, tea.Batch(c, flash(name+": "+q.view.short+" not decrypted, back to the working copy", false))
	}
	return m, flash(name+": "+q.view.short+" not decrypted", false)
}

// applyView shows item i as branch v: read again if it is open, opened if
// asked to and it is still the one selected.
func (m Model) applyView(i int, v branchView, open bool) (Model, tea.Cmd) {
	m.views[i] = v
	sel, ok := m.selectedIndex()
	switch {
	case !ok || sel != i:
		return m, nil
	case m.open && !m.browsing:
		m = m.startRead()
		return m, m.readCmd(i)
	case open && !m.open:
		return m.openSelected()
	}
	return m, nil
}

// branchReadCmd decrypts item i as branch v has it, and as the base has
// it, and marks what the branch changed.
func (m Model) branchReadCmd(i int, v branchView) tea.Cmd {
	seq, c := m.seq, m.git
	gv, ok := m.items[i].(secrets.GitVersioned)
	return func() tea.Msg {
		msg := readMsg{seq: seq, item: i, branch: true}
		if !ok || c == nil {
			msg.err = errors.New("cannot be read from another branch")
			return msg
		}
		msg.fields, msg.marks, msg.err = readBranch(context.Background(), c, gv, v)
		return msg
	}
}

func readBranch(ctx context.Context, c GitChecker, it secrets.GitVersioned, v branchView) ([]secrets.Field, []secrets.Mark, error) {
	blob, baseBlob, err := ciphertexts(ctx, c, v)
	if err != nil {
		return nil, nil, err
	}
	if st := it.ProbeBlob(blob); !st.Ready {
		return nil, nil, fmt.Errorf("%s: %s", v.short, st.Reason)
	}
	fields, err := it.ReadBlob(ctx, blob)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", v.short, err)
	}
	var base []secrets.Field
	if baseBlob != nil {
		if base, err = it.ReadBlob(ctx, baseBlob); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", v.baseShort, err)
		}
	}
	out, marks := secrets.Diff(base, fields)
	return out, marks, nil
}

// ── View ──────────────────────────────────────────────────────────────────────

// viewBadge is the list's word on the branch item i shows, if not its
// working copy.
func (m Model) viewBadge(i int) string {
	v, viewing := m.views[i]
	if !viewing {
		return ""
	}
	return lipgloss.NewStyle().Foreground(colorHead).Render("⎇ " + v.name())
}

// viewBanner is the two lines under the location of a file read from
// another branch: which, and what it changed.
func (m Model) viewBanner(v branchView, width int) []string {
	first := lipgloss.NewStyle().Foreground(colorHead).Bold(true).
		Render(fmt.Sprintf("⎇ viewing %s @ %s, not your working copy", v.short, shortOID(v.oid)))
	keys := []components.HelpKey{hintKey("b", "branch")}
	second := ""
	if m.marks != nil {
		second = lipgloss.NewStyle().Foreground(colorMuted).Render(changeCounts(m.marks)+" vs "+v.baseName()) + "   "
		d := hintKey("d", "changes only")
		if m.changesOnly {
			d = hintKey("d", "all keys")
		}
		keys = append(keys, d)
	}
	second += components.Hints(keys...)
	cut := func(s string) string { return "  " + ansi.Truncate(s, max(width-4, 1), "…") }
	return []string{cut(first), cut(second)}
}

// changeCounts is "2 added, 1 changed, 1 removed", leaving out what is none.
func changeCounts(marks []secrets.Mark) string {
	n := map[secrets.Change]int{}
	for _, mk := range marks {
		n[mk.Change]++
	}
	var parts []string
	for _, c := range []struct {
		c    secrets.Change
		word string
	}{{secrets.Added, "added"}, {secrets.Changed, "changed"}, {secrets.Removed, "removed"}} {
		if n[c.c] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n[c.c], c.word))
		}
	}
	if len(parts) == 0 {
		return "no changes"
	}
	return strings.Join(parts, ", ")
}

// markWidth is the width of the mark column: none for the working copy.
func (m Model) markWidth() int {
	if m.marks == nil {
		return 0
	}
	return 2
}

// markCell is field fi's mark and the space after it: + added, ~ changed,
// − removed against the base branch.
func (m Model) markCell(fi int) string {
	if m.marks == nil {
		return ""
	}
	if fi < len(m.marks) {
		switch m.marks[fi].Change {
		case secrets.Added:
			return lipgloss.NewStyle().Foreground(colorOK).Render("+") + " "
		case secrets.Changed:
			return lipgloss.NewStyle().Foreground(colorAccent).Render("~") + " "
		case secrets.Removed:
			return lipgloss.NewStyle().Foreground(colorErr).Render("−") + " "
		}
	}
	return "  "
}

// cellValue is the i-th visible value (field fi) as the pane shows it, n
// cells at most: shownValue, dimmed for a removed key (its value is the
// base's), and for a changed key the base's value, an arrow and the
// branch's.
func (m Model) cellValue(i, fi, n int) string {
	var mk secrets.Mark
	if fi < len(m.marks) {
		mk = m.marks[fi]
	}
	switch mk.Change {
	case secrets.Removed:
		return lipgloss.NewStyle().Foreground(colorDim).Render(m.shownValue(i, m.fields[fi].Value, n))
	case secrets.Changed:
		if m.revealAll || (i == m.fieldCur && m.revealed) {
			return changedCell(mk.Was, m.fields[fi].Value, n)
		}
		return mask + changeArrow + mask
	}
	return m.shownValue(i, m.fields[fi].Value, n)
}

// changeArrow stands between a changed key's old value and its new one.
const changeArrow = " → "

// changedCell is a changed value as the base had it and as the branch has
// it, n cells at most, the part that differs lit up on both sides. A side
// too long for its share is cut to a window around that part, so a one
// character edit deep in a long token stays in view.
func changedCell(was, now string, n int) string {
	old := []rune(strings.ReplaceAll(was, "\n", "⏎"))
	cur := []rune(strings.ReplaceAll(now, "\n", "⏎"))
	// What both share at the start and at the end is not the change.
	pre := 0
	for pre < len(old) && pre < len(cur) && old[pre] == cur[pre] {
		pre++
	}
	suf := 0
	for suf < len(old)-pre && suf < len(cur)-pre && old[len(old)-1-suf] == cur[len(cur)-1-suf] {
		suf++
	}
	// Each side gets half of the room, or what the other leaves.
	room := max(n-len([]rune(changeArrow)), 2)
	wOld, wCur := room/2, room-room/2
	switch {
	case len(old)+len(cur) <= room:
		wOld, wCur = len(old), len(cur)
	case len(old) < wOld:
		wOld, wCur = len(old), room-len(old)
	case len(cur) < wCur:
		wOld, wCur = room-len(cur), len(cur)
	}
	dim := lipgloss.NewStyle().Foreground(colorDim)
	return diffSide(old, pre, len(old)-suf, wOld, dim, lipgloss.NewStyle().Foreground(colorErr)) +
		dim.Render(changeArrow) +
		diffSide(cur, pre, len(cur)-suf, wCur, lipgloss.NewStyle(), lipgloss.NewStyle().Foreground(colorOK).Bold(true))
}

// diffSide is rs in w cells at most with [from, to) lit up in lit and the
// rest in plain: all of it when it fits, else a window around [from, to)
// with … where it was cut.
func diffSide(rs []rune, from, to, w int, plain, lit lipgloss.Style) string {
	a, b := 0, len(rs)
	if len(rs) > w {
		// Centre a change that fits; show the start of one that does not,
		// after a little of what comes before it. Then fit the window in.
		a = max(from-(w-(to-from))/2, 0)
		if to-from >= w {
			a = max(from-w/4, 0)
		}
		b = min(a+w, len(rs))
		a = max(b-w, 0)
	}
	lead, trail := a > 0, b < len(rs)
	if lead {
		a++
	}
	if trail {
		b--
	}
	span := func(x, y int, st lipgloss.Style) string {
		x, y = max(x, a), min(y, b)
		if x >= y {
			return ""
		}
		return st.Render(string(rs[x:y]))
	}
	out := span(a, from, plain) + span(from, to, lit) + span(to, b, plain)
	if lead {
		out = plain.Render("…") + out
	}
	if trail {
		out += plain.Render("…")
	}
	return out
}

func (m Model) renderPicker(width, height int, focused bool) string {
	p := m.pick
	dim := lipgloss.NewStyle().Foreground(colorDim)
	muted := lipgloss.NewStyle().Foreground(colorMuted)
	now := time.Now()
	sub := p.src.path
	if p.base.Short != "" {
		sub += " · compared with " + p.base.Short
	}
	if st := m.gitStates[p.item]; !st.FetchedAt.IsZero() {
		sub += " · fetched " + ago(st.FetchedAt, now)
	} else {
		sub += " · never fetched"
	}
	rows := []string{"", title("Branches") + dim.Render(m.items[p.item].Name()),
		dim.Padding(0, 2).Render(truncate(sub, width-4))}
	changed := 0
	for _, b := range p.list {
		if b.Changed {
			changed++
		}
	}
	count := fmt.Sprintf("%s of %s, %d changing the file", plural(len(p.list), "branch", "branches"), p.src.remote, changed)
	if p.loading != "" {
		count = lipgloss.NewStyle().Foreground(colorAccent).Render(p.loading)
	}
	rows = append(rows, muted.Padding(0, 2).Render(count), "")

	vis := m.visibleBranches()
	visible := max(height-len(rows)-2, 1)
	switch {
	case p.err != "":
		rows = append(rows, lipgloss.NewStyle().Foreground(colorErr).Padding(0, 2).Width(width-2).Render(p.err))
	default:
		rows = append(rows, m.renderBranchRows(vis, width, visible, focused)...)
		if p.loading == "" && !p.all && changed == 0 && p.query == "" {
			rows = append(rows, "", dim.Padding(0, 2).Render("No branch of "+p.src.remote+" changes this file."),
				"  "+components.Hints(hintKey("s", "all branches"), hintKey("f", "fetch")))
		}
	}
	bodyH := max(height-2, 0)
	for len(rows) < bodyH {
		rows = append(rows, "")
	}
	rows = append(rows[:bodyH], m.renderSearch(p.query, len(vis), focused))
	which := hintKey("s", "all branches")
	if p.all {
		which = hintKey("s", "changed only")
	}
	hint := components.HintLine(width, focused, hintKey("↑↓", "navigate"), hintKey("enter", "view"), which,
		hintKey("f", "fetch all"), hintKey("/", "filter"), hintKey("esc", "back"))
	return lipgloss.JoinVertical(lipgloss.Left, append(rows, hint)...)
}

// renderBranchRows are the picker's rows: the working copy, then each
// branch with what it does to the file, its age, author and subject.
func (m Model) renderBranchRows(vis []int, width, visible int, focused bool) []string {
	p := m.pick
	dim := lipgloss.NewStyle().Foreground(colorDim)
	nameW := 12
	for _, k := range vis {
		if k >= 0 {
			nameW = max(nameW, len([]rune(p.list[k].Short)))
		}
	}
	nameW = min(nameW, max(width/3, 12))
	shown := m.viewedRef()
	now := time.Now()
	start := max(p.cur-visible+1, 0)
	end := min(start+visible, len(vis))
	var rows []string
	for r := start; r < end; r++ {
		k := vis[r]
		dot := "  "
		if (k < 0 && shown == "") || (k >= 0 && p.list[k].Ref == shown) {
			dot = lipgloss.NewStyle().Foreground(colorOK).Render("●") + " "
		}
		var line string
		if k < 0 {
			at := p.src.branch
			if at == "" {
				at = "detached"
			}
			line = "  " + dot + "working copy " + dim.Render("("+at+" @ "+shortOID(p.src.head)+")")
		} else {
			b := p.list[k]
			state := dim.Render("same file")
			switch {
			case b.Blob == "":
				state = dim.Render("not on this branch")
			case b.Ref == p.base.Ref:
				state = dim.Render("base")
			case b.Changed:
				state = lipgloss.NewStyle().Foreground(colorAccent).Render("~ changed")
			}
			line = "  " + dot + padRight(truncate(b.Short, nameW), nameW) + "  " + padRight(state, 20) +
				dim.Render(padRight(ago(b.When, now), 8)) + lipgloss.NewStyle().Foreground(colorMuted).Render(b.Author) + "  " + b.Subject
		}
		line = ansi.Truncate(line, max(width-2, 1), "…")
		if focused && r == p.cur {
			line = selectedStyle(width).Render(line)
		}
		rows = append(rows, components.Zone(components.ZoneID("branch", r), components.MarkMatches(line, p.query)))
	}
	return rows
}

// padRight pads s, which may carry colour, to w cells.
func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
}

func shortOID(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}
