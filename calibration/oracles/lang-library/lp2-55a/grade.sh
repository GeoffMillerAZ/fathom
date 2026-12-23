#!/bin/sh
# Fetch each pinned commit's .github folder and action files into a temporary
# folder, then grade them. Run from this folder.
set -eu
here=$(pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(cd ../../../.. && go build -o "$tmp/fathom-lang" ./cmd/fathom-lang)
sed -n 's/.*"repo": "\([^"]*\)", "commit": "\([^"]*\)".*/\1 \2/p' subjects.json |
while read -r repo commit; do
	dir="$tmp/repos/$(echo "$repo" | sed 's#/#__#')"
	git init -q "$dir"
	git -C "$dir" remote add origin "https://github.com/$repo.git"
	git -C "$dir" sparse-checkout set --no-cone '/.github/' 'action.yml' 'action.yaml'
	git -C "$dir" fetch -q --depth 1 --filter=blob:none origin "$commit"
	git -C "$dir" checkout -q FETCH_HEAD
done
cd "$here"
go run . -bin "$tmp/fathom-lang" "$tmp"/repos/*/
