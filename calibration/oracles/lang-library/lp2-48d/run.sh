#!/bin/sh
# Fetches the projects of pins.txt at their commits into a temporary folder, reads them with the native side and
# grades the reader against it. Nothing fetched or derived from it stays in the tree.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/corpus" "$tmp/tools"
subjects=
while read -r name url commit; do
	git init -q "$tmp/corpus/$name"
	git -C "$tmp/corpus/$name" fetch -q --depth 1 "$url" "$commit"
	git -C "$tmp/corpus/$name" checkout -q FETCH_HEAD
	subjects="$subjects $name"
done <"$here/pins.txt"
npm install --silent --ignore-scripts --prefix "$tmp/tools" aws-cdk-lib@2.279.0 constructs yaml@2
# shellcheck disable=SC2086
NODE_PATH="$tmp/tools/node_modules" node "$here/native.js" "$tmp/corpus" $subjects
echo "native.json sha256 $(shasum -a 256 "$tmp/corpus/native.json" | cut -d' ' -f1)"
cd "$root"
FATHOM_POLICY_CORPUS="$tmp/corpus" go test -count=1 -v ./pkg/lang/iac -run '^TestPolicyStatementsAgreeWithCDK$'
