#!/usr/bin/env bash
# Sources each file of tree in a scratch copy and records the functions bash
# holds afterwards, then its builtins and keywords. Run from this folder.
set -euo pipefail
scratch=$(mktemp -d)
cp -R tree/. "$scratch"
{
  (cd "$scratch" && find . -type f | sed 's|^\./||' | LC_ALL=C sort) | while read -r file; do
    (cd "$scratch" && bash --norc --noprofile -c '. "$0" >/dev/null; declare -F' "$file") |
      awk -v file="$file" '{ print "function", file, $3 }'
  done
  compgen -b -k | awk '{ print "builtin", $1 }'
} >bash.txt
rm -rf "$scratch"
