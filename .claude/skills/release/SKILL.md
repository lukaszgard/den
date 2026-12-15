---
name: release
description: This skill should be used when the user asks to "cut a release", "tag a new version", "release den", "prepare the changelog", or "publish vX.Y.Z".
---

# Release den

Releases are built by `.github/workflows/release.yaml` when a `v*.*.*` tag is pushed:
GoReleaser builds macOS/Linux/Windows × amd64/arm64 from the **tagged commit**, publishes
`checksums.txt` (the in-app updater verifies downloads against it), publishes the
release page, and attaches `latest.json` (for update checks) and the install scripts.
The same run builds the Linux packages (`den_linux_<arch>.deb`, `.rpm`, `.apk`,
`.pkg.tar.zst`) and, once the release is up, updates the package managers: the Homebrew
cask in `lukaszgard/homebrew-den`, the Scoop manifest in `lukaszgard/scoop-den`, and a
winget pull request from the fork `lukaszgard/winget-pkgs` into `microsoft/winget-pkgs`
(secrets `PACKAGES_GITHUB_TOKEN` and `WINGET_GITHUB_TOKEN`). Release candidates reach none
of the three. A package manager GoReleaser could not update is a **warning** on the run,
not a failure, with its manifest in the run's `package-manifests` artifact.

The release notes — on the release page and in `latest.json`, which the Updates pane
shows as "what's new" — are the tag's section of `CHANGELOG.md`, cut out by the
workflow. **A tag without a `## [X.Y.Z]` section fails the release** before anything is
published. `CHANGELOG.md` is also embedded in the binary (Updates pane, changelog view).

## Steps

`scripts/release.sh`, through make, runs the mechanical steps; the entry and the PR stay
with a person:

| Step | Command |
|------|---------|
| 2 pick the version | `make release-next [BASE=origin/main]` |
| 3 draft the entry | `make release-draft VERSION=X.Y.Z [REF=feature/<branch>]` |
| 4–5 check notes, `make check`, dry run | `make release-prep VERSION=X.Y.Z` |
| 6a optional: a release candidate | `make release-tag VERSION=X.Y.Z-rc.N` (on `chore/release-vX.Y.Z`, pushed; asks) |
| 7 tag the merged commit | `make release-tag VERSION=X.Y.Z` (on `main`; asks before pushing) |

If golangci-lint panics because the local Go is newer than it supports, run `release-prep`
with the toolchain `go.mod` names, e.g. `GOTOOLCHAIN=go1.27.1 make release-prep …`.
`release-prep` needs GoReleaser 2.19 or newer (the cask's install steps) and refuses an
older one: `brew upgrade goreleaser`.

1. Branch from an up-to-date `main` (`chore/release-vX.Y.Z`); `make check` passes on it.
2. Pick the version: run `make release-next`. It reads the commit types since the base
   and prints `last vX`, `bump minor — N feat, N fix, N breaking` and `next vX.Y.Z`
   (breaking → minor on 0.x, `feat` → minor, `fix`/`perf` → patch, nothing else → no
   release). Use that version unless the user names a higher one. A breaking change on
   0.x gets a `**Breaking:**` line at the top of the entry with the migration. A batch of
   Dependabot `build:` commits prints `next none`: the skill `release-deps` ships it as a
   patch.
3. Draft the entry with git-cliff (`cliff.toml` groups by `feat:`/`fix:`/…):
   - PRs are **squash-merged**, so `main` holds one commit per PR and
     `git cliff --unreleased` only sees PR titles. Draft from the individual commits
     instead, while their branch still exists:
     `git cliff vLAST..feature/<branch> --tag vX.Y.Z` (one run per merged branch), or
     from the PR descriptions on GitHub.
   - Rewrite the draft into sentences a user understands, grouped by area, leading with
     **behaviour changes**. Every `feat`/`fix` commit must map to a line; list them with
     `git log --format=%s vLAST..<branch> | grep -E ': (feat|fix)'` and tick them off.
   - Header format is exactly `## [X.Y.Z] - YYYY-MM-DD` (no `v`): the workflow matches it.
4. Check the notes the workflow will publish:
   `GITHUB_REF_NAME=vX.Y.Z` + the awk from the "Release notes from CHANGELOG.md" step,
   run against `CHANGELOG.md`; it must print the section and nothing of the next one.
5. Dry run: `goreleaser check && make snapshot`; confirm `dist/` holds every archive,
   `checksums.txt`, `skills/den/SKILL.md` and `completions/den.{bash,zsh,fish}` inside the
   archives, the eight `den_linux_<arch>.<ext>` packages in `checksums.txt`,
   `homebrew/Casks/den.rb` (its `xattr` postflight), `scoop/den.json` and `winget/`. (Snapshots skip the
   release notes; a non-snapshot `goreleaser release --skip=publish` on a local,
   deleted-afterwards tag writes them to `dist/CHANGELOG.md`.)
6. Commit, and — only when the user says so — push the branch and open a PR into `main`
   with the `open-pr` skill.
6a. Optional, for a release worth trying first (an updater change, a new transport): tag
   a **release candidate** from the pushed release PR branch, on the user's go-ahead:
   `make release-tag VERSION=X.Y.Z-rc.1`. It checks the branch is
   `chore/release-vX.Y.Z` and equals its origin, and that `CHANGELOG.md` there has the
   `## [X.Y.Z]` entry; the workflow publishes a GitHub **prerelease** (its notes are that
   entry under a "Release candidate" line, and it has no `latest.json`), and the
   `releases.json` index lists it. Testers with `updates.channel: prerelease` see it
   in the Updates pane (`v`, or the check) and in `den update`; nobody else does, and
   `releases/latest` ignores it. A fix found by the rc goes on the branch, pushed, then
   `-rc.2`. A PR's own snapshot build (CI job `snapshot`, artifact `den-pr-<n>`) is the
   step before: see `docs/updates/README.md`, "Testing a build before it is released".
7. After the PR is merged: `git switch main && git pull`, then tag **that** commit and
   push the tag, again only on the user's go-ahead:
   `git tag vX.Y.Z && git push origin vX.Y.Z` — or `make release-tag VERSION=X.Y.Z`,
   which checks `main` is `origin/main` and HEAD has the entry, then asks.
8. After the workflow: the release page shows the curated notes, the archives, the
   eight Linux packages and `checksums.txt`; `latest.json` among the assets has the version
   and the same notes; the `index` job uploaded `releases.json` to it; `den` from the
   previous version finds, shows and installs the new one (Updates pane, `i`), and `v`
   lists it. The package managers, for a release (not a candidate):
   - the run has no "package manager GoReleaser could not update" warning;
   - `lukaszgard/homebrew-den` has a commit `den vX.Y.Z` (`Casks/den.rb`), and
     `brew update && brew upgrade lukaszgard/den/den` installs it; `den --version` says so;
   - `lukaszgard/scoop-den` has a commit `den vX.Y.Z` (`den.json`);
   - a pull request "New version: lukaszgard.den X.Y.Z" is open on `microsoft/winget-pkgs`:
     give the user its link and watch it until Microsoft merges it (its validation bot may
     ask for changes).
   A warning means the token secret has expired or lacks access: fix it, then commit the
   manifest from the run's `package-manifests` artifact to its repository by hand
   (re-running the job collides with the uploaded release files).

A bad release is **yanked**, not deleted: a PR adding `"vX.Y.Z": "what is wrong — use
vX.Y.W"` to `.github/yanked.json`. Once merged, the `Release index` workflow rebuilds
`releases.json`; dens from 1.8.0 stop offering it and step a den running it down to the
newest good release. Older dens read only `latest.json`, so a yank of the newest release
is followed by a fix release.

Never push tags or branches without the user's explicit go-ahead.
