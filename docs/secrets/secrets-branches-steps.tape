# The recording of a SOPS file read as another git branch has it, shared by
# secrets-branches.tape (the README's GIF) and secrets-branches-hd.tape (the site
# video). Sourced after their Output line and settings; it has neither of its own.

Env SOPS_AGE_KEY_FILE "/tmp/den-secrets-git/demo-age.key"
Env XDG_STATE_HOME "/tmp/den-secrets-git/state"

# A teammate opened two pull requests: one rotates a password and adds a key, one
# leaves the file alone. b lists the branches, f fetches them, enter reads the pull
# request's version with its changes marked, d keeps only those, and b goes back to
# the working copy, which never moved. Needs git and sops; no AWS and no network:
# docs/secrets/demo/git-demo.sh makes the repositories in /tmp/den-secrets-git, with
# a bare one as the remote. Run from the repository root:
# make tape TAPE=secrets-branches.

# The repositories, the build and the launch are hidden; the recording opens on the
# Secrets pane.
Hide
Type "docs/secrets/demo/git-demo.sh && cp docs/secrets/demo/demo-age.key docs/secrets/demo/demo.enc.yaml /tmp/den-secrets-git/ && mv /tmp/den-secrets-git/demo.enc.yaml /tmp/den-secrets-git/local.enc.yaml && go build -o ./den ./cmd/den && clear"
Enter
Type "./den -c docs/secrets/git-den.yaml"
Enter
Wait+Screen@60s /Secrets/
Show
Sleep 2s

# ── The list: payments dev is in the infra repository ────────────────────────
Enter
Sleep 3.5s   # Look: the pane has focus

# ── b: the branch picker; the clone knows no pull request yet ────────────────
# Notice: only the working copy, and nothing that changes the file.
Sleep 1s     # Act
Type "b"
Wait+Screen@20s /No branch of origin changes this file/
Sleep 3s     # Read: compared with origin/main, never fetched

# ── f: fetch every branch of the remote ──────────────────────────────────────
# Notice: the pull request shows up, ~ changed, with its age, author and subject.
Sleep 1s     # Act
Type "f"
Wait+Screen@30s /1 changing the file/
Sleep 4s     # Read: the pull request's row

# ── s: every branch, then back to the ones that change the file ──────────────
Sleep 1s     # Act
Type "s"
Sleep 3.5s   # Read: feat/unrelated has the same file, main is the base
Type "s"
Sleep 1s     # Back

# ── enter: the pull request's version, marked against main ───────────────────
# Notice: the banner says it is not your working copy; ~ changed, + added, and
# the changed password shows the old value beside the new one.
Down
Sleep 1s     # Act
Enter
Wait+Screen@30s /not your working copy/
Sleep 3.5s   # Look: the banner and the marks
Type "a"
Sleep 4.5s   # Read: the old password → the new one, the new webhook secret

# ── d: only what the pull request changed ────────────────────────────────────
Sleep 1s     # Act
Type "d"
Sleep 3s     # Read: two keys

# ── b, then the working copy: back to your own file ──────────────────────────
Sleep 1s     # Act
Type "b"
Sleep 3.5s   # Look: the picker marks the branch on screen with ●
Up
Sleep 700ms  # Transit
Enter
Wait+Screen@30s /back to the working copy/
Sleep 3s     # Read: no banner, no marks

# ── End ───────────────────────────────────────────────────────────────────────
Hide
Type "q"
Sleep 500ms
