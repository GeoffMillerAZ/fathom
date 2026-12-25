#!/usr/bin/env bash
# test-pkgs.sh — the packages `task test` runs under `go test -race -p 4`,
# and their split by TEST_PART (HK-9; docs/usage.md "The gate"). The one
# source of the package formula: every package of the module except
# cmd/fathom and cmd/fathom-lang (shards, scripts/test-shards.sh),
# internal/fusion/perfgate (its own step, without -race) and the kit mirrors
# under third_party/ (ADR-070). `task test` calls it after
# `export CGO_ENABLED=1`, the setting go list then sees.
#
#   bash scripts/test-pkgs.sh select PART   the packages TEST_PART=PART runs, one
#                                           per line: '' (unset) the whole formula
#                                           in go list's order; shards, lang-shards, lang-shards:K and
#                                           none nothing; pkgs:K part K, sorted
#   bash scripts/test-pkgs.sh parts         the TEST_PART values CI must run, each
#                                           once: none, shards, lang-shards:1 .. lang-shards:M,
#                                           pkgs:1 .. pkgs:N
#   bash scripts/test-pkgs.sh count         N, the number of package parts
#   bash scripts/test-pkgs.sh lang-count    M, the number of cmd/fathom-lang parts
#   bash scripts/test-pkgs.sh part LIST WEIGHTS N K
#                                           part K of N of the import paths in
#                                           LIST, sorted
#   bash scripts/test-pkgs.sh weights RUN OUT LOG...
#                                           rewrite OUT from the `test` step's
#                                           `ok <pkg> <s>s` lines of CI job logs
#
# The split reuses scripts/test-shards.sh's planner (`plan LIST WEIGHTS N`):
# greedy longest-first by the measured seconds in scripts/test-pkgs.weights.tsv,
# a package missing from the file weighing the median, ties to the name, so the
# same list and weights give the same parts on every machine, and a package
# added later lands in a part with no edit anywhere. Parts are disjoint and
# their union is the formula's output (scripts/test-pkgs_test.sh).
#
# Env (the script test's fixtures): TEST_PKGS_LIST (a file standing in for
# the module package list before filtering), TEST_PKGS_WEIGHTS (default
# scripts/test-pkgs.weights.tsv), TEST_PKGS_PARTS (default 4).
# Bash 3.2-compatible (macOS /bin/bash).

set -euo pipefail
export LC_ALL=C

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd -P)"
PARTS=4
LANG_PARTS=2
DEFAULT_WEIGHTS="${SCRIPT_DIR}/test-pkgs.weights.tsv"

die() {
  echo "test-pkgs: $*" >&2
  exit 1
}

parts_n() {
  local n="${TEST_PKGS_PARTS:-$PARTS}"
  case "$n" in '' | *[!0-9]* | 0) die "TEST_PKGS_PARTS must be a positive integer, got '$n'" ;; esac
  echo "$n"
}

# formula — the packages `go test -race -p 4` runs when TEST_PART is unset.
formula() {
  local module
  module="$(awk '$1 == "module" { print $2; exit }' "$ROOT/go.mod")"
  [ -n "$module" ] || die "no module line in $ROOT/go.mod"
  {
    if [ -n "${TEST_PKGS_LIST:-}" ]; then
      cat "$TEST_PKGS_LIST"
    else
      (cd "$ROOT" && bash "${SCRIPT_DIR}/fathom-go.sh" list ./...)
    fi
  } | awk -v module="$module" '
    $0 != module "/cmd/fathom" &&
    $0 != module "/cmd/fathom-lang" &&
    $0 != module "/internal/fusion/perfgate" &&
    index($0, module "/third_party/") != 1
  '
}

# part LIST WEIGHTS N K
part() {
  local list="$1" weights="$2" n="$3" k="$4"
  case "$n" in '' | *[!0-9]* | 0) die "part: N must be a positive integer, got '$n'" ;; esac
  case "$k" in '' | *[!0-9]* | 0) die "part: K must be in 1..$n, got '$k'" ;; esac
  [ "$k" -le "$n" ] || die "part: K must be in 1..$n, got '$k'"
  bash "${SCRIPT_DIR}/test-shards.sh" plan "$list" "$weights" "$n" |
    awk -F'\t' -v k="$k" '$1 == k { print $3 }' | sort
}

select_part() {
  local p="$1" n k tmp
  n="$(parts_n)"
  case "$p" in
    '') formula ;;
    shards | lang-shards | none) ;;
    lang-shards:*)
      k="${p#lang-shards:}"
      case "$k" in '' | *[!0-9]* | 0) die "TEST_PART '$p': K must be in 1..$LANG_PARTS" ;; esac
      [ "$k" -le "$LANG_PARTS" ] || die "TEST_PART '$p': K must be in 1..$LANG_PARTS"
      ;;
    pkgs:*)
      k="${p#pkgs:}"
      case "$k" in '' | *[!0-9]* | 0) die "TEST_PART '$p': K must be in 1..$n" ;; esac
      [ "$k" -le "$n" ] || die "TEST_PART '$p': K must be in 1..$n"
      tmp="$(mktemp "${TMPDIR:-/tmp}/fathom-test-pkgs.XXXXXX")"
      if ! formula >"$tmp"; then
        rm -f "$tmp"
        die "the package formula failed"
      fi
      part "$tmp" "${TEST_PKGS_WEIGHTS:-$DEFAULT_WEIGHTS}" "$n" "$k" || {
        rm -f "$tmp"
        exit 1
      }
      rm -f "$tmp"
      ;;
    *) die "TEST_PART must be unset, none, shards, lang-shards, lang-shards:1..$LANG_PARTS or pkgs:1..$n, got '$p'" ;;
  esac
}

# weights RUN OUT LOG... — the test step's package seconds of CI job logs.
weights() {
  local run="$1" out="$2" tmp
  shift 2
  [ "$#" -gt 0 ] || die "weights: no log"
  tmp="$(mktemp "${out}.XXXXXX")"
  {
    echo "# scripts/test-pkgs.weights.tsv — each package's seconds in the gate's test step"
    echo "# (go test's \`ok <pkg> <s>s\` lines), read by scripts/test-pkgs.sh to split the"
    echo "# packages into TEST_PART=pkgs:K; a package missing here weighs the median."
    echo "# Measured from CI run ${run} (the newest green run of main). Refresh with"
    echo "#   gh api repos/{owner}/{repo}/actions/jobs/<job id>/logs > workspace/tmp/ci-<job id>.log"
    echo "#   bash scripts/test-pkgs.sh weights <run id> scripts/test-pkgs.weights.tsv workspace/tmp/ci-*.log"
    echo "# with every job of that run whose log holds the test step's package lines."
    cat "$@" | sed -e 's/\x1b\[[0-9;]*m//g' -e 's/^[0-9-]*T[0-9:.]*Z //' |
      awk '
        { line = $0; prefix = "" }
        match(line, /^\[[^]]*\] /) { prefix = substr(line, 2, RLENGTH - 3); line = substr(line, RLENGTH + 1) }
        prefix != "" && prefix != "test" { next }
        line ~ /\tshard [0-9]/ { next }
        line ~ /^ok[ \t]+[^ \t]+[ \t]+[0-9.]+s([ \t]|$)/ {
          split(line, f, /[ \t]+/)
          s = f[3]; sub(/s$/, "", s)
          s = sprintf("%.3f", s); sub(/0+$/, "", s); sub(/\.$/, "", s)
          w[f[2]] = s
        }
        END { for (p in w) printf "%s\t%s\n", p, w[p] }
      ' | sort -t "$(printf '\t')" -k1,1
  } >"$tmp"
  [ "$(grep -vc '^#' "$tmp")" -gt 0 ] || {
    rm -f "$tmp"
    die "weights: no test-step ok lines in $*"
  }
  mv "$tmp" "$out"
  echo "test-pkgs: wrote $(grep -vc '^#' "$out") weights to $out"
}

case "${1:-}" in
  select)
    [ "$#" -eq 2 ] || die "usage: test-pkgs.sh select PART"
    select_part "$2"
    ;;
  parts)
    n="$(parts_n)"
    echo none
    echo shards
    k=1
    while [ "$k" -le "$LANG_PARTS" ]; do
      echo "lang-shards:$k"
      k=$((k + 1))
    done
    k=1
    while [ "$k" -le "$n" ]; do
      echo "pkgs:$k"
      k=$((k + 1))
    done
    ;;
  count) parts_n ;;
  lang-count) echo "$LANG_PARTS" ;;
  part)
    [ "$#" -eq 5 ] || die "usage: test-pkgs.sh part LIST WEIGHTS N K"
    part "$2" "$3" "$4" "$5"
    ;;
  weights)
    [ "$#" -ge 4 ] || die "usage: test-pkgs.sh weights RUN OUT LOG..."
    shift
    weights "$@"
    ;;
  *) die "usage: test-pkgs.sh select PART | parts | count | lang-count | part LIST WEIGHTS N K | weights RUN OUT LOG..." ;;
esac
