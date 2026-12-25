#!/bin/sh
# fetch.sh POOL DIR: probe each pool repo without blobs, keep pairs touching js/ts/py, fetch those in full.
POOL=$1; D=$2
: > $D/qualify.tsv
grep -v '^#' $POOL | awk -F'\t' '{print $1"\t"$2}' | sort -u | while IFS="$(printf '\t')" read -r repo url; do
  p=$D/probe/$repo.git
  git init -q --bare $p; git -C $p remote add origin $url
  grep -v '^#' $POOL | awk -F'\t' -v r=$repo '$1==r{print $4"\n"$5}' | sort -u | xargs git -C $p fetch -q --depth 1 --filter=blob:none origin || { echo "PROBEFAIL $repo"; continue; }
  grep -v '^#' $POOL | awk -F'\t' -v r=$repo '$1==r{print $4" "$5}' | while read -r a b; do
    if git -C $p diff --no-renames --name-only $a $b | grep -qE '\.(pyi?|[mc]?[jt]sx?)$'; then printf '%s\t%s\t%s\t%s\n' $repo $url $a $b >> $D/qualify.tsv; fi
  done
  rm -rf $p
  if grep -q "^$repo	" $D/qualify.tsv; then
    g=$D/repos/$repo.git; git init -q --bare $g
    awk -F'\t' -v r=$repo '$1==r{print $3"\n"$4}' $D/qualify.tsv | sort -u | xargs git -C $g fetch -q --depth 1 $url || echo "FETCHFAIL $repo"
  fi
  echo "done $repo"
done
