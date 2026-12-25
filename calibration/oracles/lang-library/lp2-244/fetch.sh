#!/bin/sh
# sh fetch.sh PINS SCRATCH. Fetches each subject into SCRATCH/clones and each import of the protobuf
# files into SCRATCH/deps, without running anything of theirs.
set -u
python3 -I -c 'import json,sys
p=json.load(open(sys.argv[1]))
for d,k in (("clones","subjects"),("deps","imports")):
    for s in p[k]: print(d+"/"+s["name"].replace("/","__"), s["commit"], s["url"])' "$1" |
while read -r name commit url; do
  tree=$2/$name
  [ -f "$tree/.done" ] && continue
  rm -rf "$tree"
  git init -q "$tree" && git -C "$tree" -c core.hooksPath=/dev/null fetch -q --depth 1 "$url" "$commit" </dev/null &&
    git -C "$tree" -c core.hooksPath=/dev/null -c core.symlinks=false checkout -q FETCH_HEAD && touch "$tree/.done" ||
    echo "FAILED $name"
done
