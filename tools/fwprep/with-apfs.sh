#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later

# Run a Go subcommand with the fast APFS reader. The version and checksum are
# pinned in go.mod and go.sum. Keep the shared module cache read-only and allow
# host and Android builds to run at the same time.
set -eu
cd "$(dirname "$0")"
command=$1
shift
module=github.com/blacktop/go-apfs
# The iPhone Duo's fork keeps go-apfs in the tree (go.mod: replace => ./go-apfs), so that a plain
# `go build` builds it too: it is the upstream module with the patches below applied (since the
# merge of 2026-12-21, which brought the SHA3-256 seal the Duo's cryptex needs). Make it again
# after a merge that changes them: the module as go.mod pins it, then these three patches.
if grep -q "^replace $module => ./go-apfs" go.mod; then
	exec go "$command" "$@"
fi
go mod download "$module"
src=$(go list -m -f '{{.Dir}}' "$module")
test -f "$src/reader.go"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$src" "$tmp/apfs"
chmod -R u+w "$tmp/apfs"
patch -s -f -F 0 -d "$tmp/apfs" -p1 < go-apfs.patch
if [ -f go-apfs-owner.patch ]; then
	patch -s -f -F 0 -d "$tmp/apfs" -p1 < go-apfs-owner.patch
fi
if [ -f go-apfs-meta.patch ]; then
	patch -s -f -F 0 -d "$tmp/apfs" -p1 < go-apfs-meta.patch
fi
# Go records replacements in the executable even with -trimpath. Use a relative
# path so the binary contains neither a local directory nor a random suffix.
mkdir "$tmp/fwprep"
cp -R go.mod go.sum *.go aea "$tmp/fwprep/"
cd "$tmp/fwprep"
go mod edit -replace="$module=../apfs"
go "$command" "$@"
