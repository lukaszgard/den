package gitfile

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// branch pushes a branch off main with body as the secret (or, when body is
// "", with the secret deleted), committed at date (seconds since 1970).
func (c *clone) branch(name, body, msg string, date int) {
	c.t.Helper()
	c.git("checkout", "-q", "-B", name, "origin/main")
	if body == "" {
		c.git("rm", "-q", secret)
	} else {
		c.write(secret, body)
		c.git("add", "-A")
	}
	cmd := exec.Command("git", "-c", "user.name=Ben", "-c", "user.email=ben@example.com", "commit", "-q", "--allow-empty", "-m", msg)
	cmd.Dir = c.dir
	stamp := "@" + strconv.Itoa(date) + " +0000"
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+stamp, "GIT_AUTHOR_DATE="+stamp)
	if out, err := cmd.CombinedOutput(); err != nil {
		c.t.Fatalf("commit: %v\n%s", err, out)
	}
	c.git("push", "-q", "origin", name)
	c.git("checkout", "-q", "main")
}

// fetchAll is FetchAll of mine's origin.
func (c *clone) fetchAll() {
	c.t.Helper()
	if err := (Git{}).FetchAll(context.Background(), c.dir, "origin"); err != nil {
		c.t.Fatal(err)
	}
}

func TestBranchesListsTheRemoteWithTheFileOnEach(t *testing.T) {
	_, teammate, mine := setup(t)
	teammate.branch("feat/rotate", "password: two\n", "rotate the password", 2_000_000_000)
	teammate.branch("feat/unrelated", "password: one\n", "touch nothing", 1_900_000_000)
	teammate.branch("feat/drop", "", "drop the secret", 1_800_000_000)
	mine.fetchAll()

	base, err := Git{}.BaseRef(context.Background(), mine.dir, "origin", "", "refs/remotes/origin/main")
	if err != nil || base != "refs/remotes/origin/main" {
		t.Fatalf("BaseRef = %q, %v", base, err)
	}
	b, list, err := Git{}.Branches(context.Background(), mine.dir, secret, "origin", base)
	if err != nil {
		t.Fatal(err)
	}
	if b.Short != "origin/main" || b.Blob == "" || b.Changed {
		t.Errorf("base = %+v", b)
	}
	var names []string
	for _, br := range list {
		names = append(names, br.Short)
	}
	// Newest first; origin/HEAD only points at origin/main, so it is left out.
	if got := strings.Join(names, ","); got != "origin/feat/rotate,origin/feat/unrelated,origin/feat/drop,origin/main" {
		t.Fatalf("branches = %s", got)
	}
	rotate, unrelated, drop, main := list[0], list[1], list[2], list[3]
	if !rotate.Changed || rotate.Blob == b.Blob || rotate.Subject != "rotate the password" || rotate.Author != "Ben" || rotate.When.Unix() != 2_000_000_000 {
		t.Errorf("rotate = %+v", rotate)
	}
	if unrelated.Changed || unrelated.Blob != b.Blob {
		t.Errorf("a branch that leaves the file alone is not changed: %+v", unrelated)
	}
	if !drop.Changed || drop.Blob != "" {
		t.Errorf("a branch without the file: %+v", drop)
	}
	if main.Changed || main.Ref != "refs/remotes/origin/main" {
		t.Errorf("the base itself: %+v", main)
	}

	body, err := Git{}.ReadBlob(context.Background(), mine.dir, rotate.Blob)
	if err != nil || string(body) != "password: two\n" {
		t.Errorf("ReadBlob = %q, %v", body, err)
	}
	if _, err := (Git{}).ReadBlob(context.Background(), mine.dir, "--output=/tmp/x"); err == nil {
		t.Error("ReadBlob takes object ids only")
	}

	last, n, err := Git{}.LastChange(context.Background(), mine.dir, base, rotate.OID, secret)
	if err != nil || n != 1 || last.Subject != "rotate the password" || last.Author != "Ben" {
		t.Errorf("LastChange = %+v, %d, %v", last, n, err)
	}
	if _, n, _ := (Git{}).LastChange(context.Background(), mine.dir, base, unrelated.OID, secret); n != 0 {
		t.Errorf("a branch that leaves the file alone changed it %d times", n)
	}
	if head := mine.git("rev-parse", "--abbrev-ref", "HEAD"); head != "main" || mine.git("status", "--porcelain") != "" {
		t.Errorf("the clone moved: on %s, status %q", head, mine.git("status", "--porcelain"))
	}
}

// Every branch's blob comes from one cat-file, however many branches.
func TestBranchesRunsTwoProcesses(t *testing.T) {
	_, teammate, mine := setup(t)
	for i := range 5 {
		teammate.branch("b"+strconv.Itoa(i), "password: "+strconv.Itoa(i)+"\n", "b", 1_700_000_000+i)
	}
	mine.fetchAll()
	log := filepath.Join(t.TempDir(), "git.log")
	wrapper := filepath.Join(t.TempDir(), "git")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	_, list, err := Git{Bin: wrapper}.Branches(context.Background(), mine.dir, secret, "origin", "refs/remotes/origin/main")
	if err != nil || len(list) != 6 {
		t.Fatalf("%d branches, %v", len(list), err)
	}
	calls, _ := os.ReadFile(log)
	if got := strings.Count(string(calls), "\n"); got != 2 || !strings.Contains(string(calls), "cat-file --batch-check") {
		t.Errorf("git ran %d times, want for-each-ref and one cat-file:\n%s", got, calls)
	}
}

func TestBaseRefOrder(t *testing.T) {
	_, teammate, mine := setup(t)
	teammate.git("push", "-q", "origin", "main:release", "main:master")
	mine.fetchAll()
	ctx := context.Background()
	base := func(gitBranch, upstream string) string {
		t.Helper()
		ref, err := Git{}.BaseRef(ctx, mine.dir, "origin", gitBranch, upstream)
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}
	if got := base("release", ""); got != "refs/remotes/origin/release" {
		t.Errorf("git.branch's upstream comes first: %s", got)
	}
	if got := base("never-fetched", ""); got != "refs/remotes/origin/main" {
		t.Errorf("a git.branch never fetched falls through to origin/HEAD: %s", got)
	}
	mine.git("remote", "set-head", "origin", "release")
	if got := base("", ""); got != "refs/remotes/origin/release" {
		t.Errorf("origin/HEAD: %s", got)
	}
	mine.git("remote", "set-head", "origin", "--delete")
	if got := base("", ""); got != "refs/remotes/origin/main" {
		t.Errorf("then origin/main: %s", got)
	}
	mine.git("update-ref", "-d", "refs/remotes/origin/main")
	if got := base("", ""); got != "refs/remotes/origin/master" {
		t.Errorf("then origin/master: %s", got)
	}
	mine.git("update-ref", "-d", "refs/remotes/origin/master")
	if got := base("", "refs/remotes/origin/release"); got != "refs/remotes/origin/release" {
		t.Errorf("last, the file's own upstream: %s", got)
	}
	if _, err := (Git{}).BaseRef(ctx, mine.dir, "origin", "", ""); err == nil || !strings.Contains(err.Error(), "set git.branch") {
		t.Errorf("no base at all: %v", err)
	}
}

func TestFetchAllAddsAndPrunes(t *testing.T) {
	_, teammate, mine := setup(t)
	teammate.branch("feat/x", "password: x\n", "x", 1_700_000_000)
	ctx := context.Background()
	if _, list, _ := (Git{}).Branches(ctx, mine.dir, secret, "origin", "refs/remotes/origin/main"); len(list) != 1 {
		t.Fatalf("before a fetch, den knows only what the clone has: %d branches", len(list))
	}
	mine.fetchAll()
	if _, list, _ := (Git{}).Branches(ctx, mine.dir, secret, "origin", "refs/remotes/origin/main"); len(list) != 2 {
		t.Fatalf("after FetchAll: %d branches, want main and feat/x", len(list))
	}
	teammate.git("push", "-q", "origin", "--delete", "feat/x")
	mine.fetchAll()
	_, list, _ := Git{}.Branches(ctx, mine.dir, secret, "origin", "refs/remotes/origin/main")
	if len(list) != 1 || list[0].Short != "origin/main" {
		t.Errorf("a deleted branch must be pruned: %+v", list)
	}

	if err := (Git{}).FetchAll(ctx, mine.dir, "."); err == nil {
		t.Error("a local upstream has nothing to fetch")
	}
	mine.git("remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	if err := (Git{}).FetchAll(ctx, mine.dir, "origin"); err == nil || strings.Contains(err.Error(), "\n") {
		t.Errorf("a failed fetch is one line: %v", err)
	}
}

func TestBranchesWithABaseNotFetched(t *testing.T) {
	_, _, mine := setup(t)
	if _, _, err := (Git{}).Branches(context.Background(), mine.dir, secret, "origin", "refs/remotes/origin/nope"); err == nil {
		t.Error("a base that is not there must say so")
	}
	// git.branch naming a local branch: it is the base, but not listed.
	mine.git("branch", "-q", "local-base")
	b, list, err := Git{}.Branches(context.Background(), mine.dir, secret, "origin", "refs/heads/local-base")
	if err != nil || b.Short != "local-base" || len(list) != 1 || list[0].Changed {
		t.Errorf("local base = %+v, list %+v, %v", b, list, err)
	}
}

// Whoever pushes a branch writes its commit's subject and author: an escape
// sequence among them never reaches the terminal.
func TestBranchesDropControlCharacters(t *testing.T) {
	_, teammate, mine := setup(t)
	teammate.branch("feat/x", "password: x\n", "rotate \x1b[2J\x1b]52;c;cHduZWQ=\x07it", 1_700_000_000)
	mine.fetchAll()
	_, list, err := Git{}.Branches(context.Background(), mine.dir, secret, "origin", "refs/remotes/origin/main")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range list {
		if strings.ContainsAny(b.Subject+b.Author, "\x1b\x07") {
			t.Errorf("%s: subject %q", b.Short, b.Subject)
		}
	}
	k := slices.IndexFunc(list, func(b Branch) bool { return b.Short == "origin/feat/x" })
	if k < 0 || list[k].Subject != "rotate [2J]52;c;cHduZWQ=it" {
		t.Fatalf("branches = %+v", list)
	}
	last, _, _ := Git{}.LastChange(context.Background(), mine.dir, "refs/remotes/origin/main", list[k].OID, secret)
	if strings.ContainsAny(last.Subject, "\x1b\x07") {
		t.Errorf("LastChange subject %q", last.Subject)
	}
}
