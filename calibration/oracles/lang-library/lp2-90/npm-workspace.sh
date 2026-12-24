#!/bin/sh
# Records what npm reads from the workspace fixture. Run from the repository root with an empty scratch folder as $1.
set -eu
fixture=pkg/lang/deps/testdata/npm-workspace
cp -R "$fixture"/. "$1"
cd "$1"
npm --version
npm ls --json --package-lock-only --all
