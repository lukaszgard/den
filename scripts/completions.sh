#!/bin/sh
# completions.sh — write den's shell completions to completions/den.bash,
# den.zsh and den.fish, from Cobra's `den completion <shell>`.
#
# GoReleaser runs it before a release build (before.hooks): the archives carry
# the files, and the Homebrew cask and the Linux packages install them where
# each shell looks. `den completion` reads no den.yaml, so it runs anywhere.
# completions/ is generated, and ignored by git.
set -eu

cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

go build -o "$tmp/den" ./cmd/den
rm -rf completions
mkdir completions
for shell in bash zsh fish; do
	"$tmp/den" completion "$shell" >"completions/den.$shell"
done
