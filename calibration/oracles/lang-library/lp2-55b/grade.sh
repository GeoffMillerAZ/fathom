#!/bin/sh
# Grade the pinned commits against records.json, which holds what the native
# tools report on them. Needs node, git and go. The work folder keeps each
# fetched repository and record, so a second start goes on from there.
#   sh grade.sh [WORKDIR]            grade, no native tool runs
#   sh grade.sh -record [WORKDIR]    rewrite records.json, then grade
#   sh grade.sh -fixtures            rewrite the fixture records
# The last two also need npm, uvx and Scorecard v5.7.0 (on PATH or in
# SCORECARD).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$here/../../../..
tools=$(mktemp -d)
trap 'rm -rf "$tools"' EXIT
cp "$here"/oracle.mjs "$here"/hook.mjs "$here"/package.json "$tools"
oracle() { node --import "$tools/hook.mjs" "$tools/oracle.mjs" "$@"; }
mode=fetch
case "${1:-}" in
-fixtures | -record)
	(cd "$tools" && npm install --no-audit --no-fund --ignore-scripts >/dev/null)
	if [ "$1" = -fixtures ]; then
		oracle fixtures "$root/internal/extractor/testdata/ghatriggers"
		exit
	fi
	mode=record
	shift
	;;
esac
work=${1:-$(mktemp -d)}
mkdir -p "$work"
(cd "$root" && go build -o "$tools/fathom-lang" ./cmd/fathom-lang)
oracle $mode "$here/subjects.json" "$work" 0 & a=$!
oracle $mode "$here/subjects.json" "$work" 1 & b=$!
oracle $mode "$here/subjects.json" "$work" 2 & c=$!
failed=0
for shard in $a $b $c; do wait "$shard" || failed=1; done
[ $failed = 0 ]
if [ $mode = record ]; then
	oracle collect "$here/subjects.json" "$work" "$here/records.json"
fi
oracle corpus "$tools/fathom-lang" "$here/subjects.json" "$work" "$here/records.json"
