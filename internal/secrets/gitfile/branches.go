package gitfile

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// FetchAllTimeout bounds FetchAll: every branch of a remote takes longer
// than the one Fetch brings, but a fetch still going after a minute is stuck
// on the network.
const FetchAllTimeout = 60 * time.Second

// Branch is one branch of a remote as the last fetch left it, and the file
// as it is there. A team's pull requests are such branches: reading the file
// from one shows what the pull request does to the secret, with nothing
// checked out.
type Branch struct {
	Ref     string    // refs/remotes/origin/feat-x
	Short   string    // origin/feat-x
	OID     string    // the commit at its tip
	When    time.Time // that commit's date
	Author  string
	Subject string
	Blob    string // the file there; "" when the branch does not have it
	Changed bool   // Blob is not the base branch's
}

// remoteRefs is where git keeps remote's branches.
func remoteRefs(remote string) string { return "refs/remotes/" + remote + "/" }

// Branches lists remote's branches, newest first, with the blob of path (the
// file in the repository, slash-separated) on each, and on the base branch.
// It is offline and costs two processes however many branches there are:
// one for-each-ref and one cat-file reading every branch's blob from stdin.
// base is a full ref, such as BaseRef returns; "" compares with nothing, so
// every branch that has the file is changed.
func (g Git) Branches(ctx context.Context, repo, path, remote, base string) (Branch, []Branch, error) {
	if strings.ContainsAny(path, "\n\x00") {
		return Branch{}, nil, fmt.Errorf("git: cannot look up %q on other branches", path)
	}
	patterns := []string{remoteRefs(remote)}
	if base != "" && !strings.HasPrefix(base, remoteRefs(remote)) {
		patterns = append(patterns, base) // a local branch named by git.branch
	}
	args := append([]string{"-C", repo, "for-each-ref", "--sort=-committerdate",
		"--format=%(refname)%00%(objectname)%00%(objecttype)%00%(committerdate:unix)%00%(authorname)%00%(symref)%00%(subject)"}, patterns...)
	out, err := g.runner().Run(ctx, args...)
	if err != nil {
		return Branch{}, nil, err
	}
	var all []Branch
	for line := range strings.SplitSeq(strings.TrimRight(string(out), "\n"), "\n") {
		p := strings.SplitN(line, "\x00", 7)
		// <remote>/HEAD only points at another branch, which is listed anyway.
		if len(p) != 7 || p[2] != "commit" || p[5] != "" {
			continue
		}
		b := Branch{Ref: p[0], Short: shortRef(p[0]), OID: p[1], Author: printable(p[4]), Subject: printable(p[6])}
		if sec, err := strconv.ParseInt(p[3], 10, 64); err == nil {
			b.When = time.Unix(sec, 0)
		}
		all = append(all, b)
	}
	if err := g.blobsOf(ctx, repo, path, all); err != nil {
		return Branch{}, nil, err
	}
	var baseBranch Branch
	list := make([]Branch, 0, len(all))
	for _, b := range all {
		if b.Ref == base {
			baseBranch = b
		}
		if strings.HasPrefix(b.Ref, remoteRefs(remote)) {
			list = append(list, b)
		}
	}
	if base != "" && baseBranch.Ref == "" {
		return Branch{}, nil, fmt.Errorf("%s has not been fetched", shortRef(base))
	}
	for i := range list {
		list[i].Changed = list[i].Blob != baseBranch.Blob
	}
	return baseBranch, list, nil
}

// blobsOf sets the Blob of each branch: what path is at its tip, or "" when
// it is not there or is a folder.
func (g Git) blobsOf(ctx context.Context, repo, path string, branches []Branch) error {
	if len(branches) == 0 {
		return nil
	}
	var in strings.Builder
	for _, b := range branches {
		in.WriteString(b.OID + ":" + path + "\n")
	}
	out, err := g.runner().RunInput(ctx, strings.NewReader(in.String()), "-C", repo, "cat-file", "--batch-check=%(objectname) %(objecttype)")
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(branches) {
		return fmt.Errorf("git cat-file: %d answers for %d branches", len(lines), len(branches))
	}
	for i, line := range lines {
		// "<oid> blob", or "<what was asked> missing" when it is not there.
		if oid, typ, ok := strings.Cut(line, " "); ok && typ == "blob" && isOID(oid) {
			branches[i].Blob = oid
		}
	}
	return nil
}

// printable drops the control characters of s, a commit's subject or
// author: whoever pushes a branch writes them, and an escape sequence among
// them would reach the person's terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

var oidPattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// isOID reports whether s is a full object id, SHA-1 or SHA-256, so it can
// never be read as an option or a revision expression.
func isOID(s string) bool { return oidPattern.MatchString(s) }

// BaseRef is the branch the files of remote's other branches are compared
// with, as a full ref: the upstream of gitBranch (git.branch) when it is set
// and fetched, then the branch remote/HEAD points at, remote/main,
// remote/master, and last upstream, the ref the file itself is compared with.
func (g Git) BaseRef(ctx context.Context, repo, remote, gitBranch, upstream string) (string, error) {
	exists := func(ref string) bool { return ref != "" && g.revParse(ctx, repo, ref+"^{commit}") != "" }
	if gitBranch != "" {
		if up, _, _, err := g.upstreamOf(ctx, repo, gitBranch, true); err == nil && exists(up) {
			return up, nil
		}
	}
	if out, err := g.runner().Run(ctx, "-C", repo, "symbolic-ref", "-q", remoteRefs(remote)+"HEAD"); err == nil {
		if ref := strings.TrimSpace(string(out)); exists(ref) {
			return ref, nil
		}
	}
	for _, name := range []string{"main", "master"} {
		if ref := remoteRefs(remote) + name; exists(ref) {
			return ref, nil
		}
	}
	if exists(upstream) {
		return upstream, nil
	}
	return "", fmt.Errorf("no base branch: %s has no HEAD, main or master fetched; set git.branch", remote)
}

// FetchAll brings every branch of remote up to date and drops the ones it
// no longer has (merged or deleted pull requests): no tags, no submodules.
// Like Fetch, it never asks for a password.
func (g Git) FetchAll(ctx context.Context, repo, remote string) error {
	if remote == "" || remote == "." {
		return errors.New("no remote to fetch")
	}
	ctx, cancel := context.WithTimeout(ctx, FetchAllTimeout)
	defer cancel()
	refspec := "+refs/heads/*:" + remoteRefs(remote) + "*"
	_, err := g.runner().Run(ctx, "-C", repo, "fetch", "--quiet", "--prune", "--no-tags", "--recurse-submodules=no", "--", remote, refspec)
	if err != nil && ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("git fetch: no answer from %s in %s", remote, FetchAllTimeout)
	}
	return err
}

// ReadBlob is the content of the blob oid: a file's ciphertext as a branch
// has it, which sops then decrypts from memory.
func (g Git) ReadBlob(ctx context.Context, repo, oid string) ([]byte, error) {
	if !isOID(oid) {
		return nil, fmt.Errorf("git cat-file: %q is not an object id", oid)
	}
	return g.runner().Run(ctx, "-C", repo, "cat-file", "blob", oid)
}

// LastChange is the newest commit of base..oid that changes path, and how
// many of them do: what a branch did to the file since it left base.
func (g Git) LastChange(ctx context.Context, repo, base, oid, path string) (Commit, int, error) {
	n, c, err := g.newer(ctx, repo, base, oid, path)
	return c, n, err
}
