#!/bin/sh
# Fetches each subject at its pinned revision. Argument: an empty directory for the checkouts.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
sed -n 's/.*"subject": "\([^"]*\)", "repository": "\([^"]*\)", "revision": "\([^"]*\)".*/\1 \2 \3/p' "$here/subjects.json" |
while read -r name repository revision; do
	git init -q "$1/$name"
	git -C "$1/$name" fetch -q --depth 1 "https://github.com/$repository" "$revision"
	git -C "$1/$name" checkout -q --detach FETCH_HEAD
done
