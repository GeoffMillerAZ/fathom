#!/usr/bin/env bash
#
# kit-closure.sh — a kit mirror holds only fathom's closure (ADR-070 decision
# 8 and docs/plans/distribution.md DS-4 for app-kit; ADR-120 and DS-5 for
# agentic-kit). Computes the keep list, never hand-lists it, and writes it to
# the committed manifest third_party/<kit>.keep (one repository-relative path
# per line, byte-sorted). Since ADR-070 a mirror is packages of fathom's
# module, so whatever it holds ships in every module zip the Go proxy caches;
# the closure keeps the kit's data, docs, spikes and other apps out of it.
#
# The closure, from the tree as it stands:
#   (a) every kit package in `go list -deps -test` of fathom's own packages
#       (third_party/ excluded from the roots);
#   (b) every kit package in `go list -deps` of each command fathom runs out
#       of the mirror (app-kit: cmd/appkit, which scripts/ui-css.sh builds;
#       agentic-kit: cmd/release-notes, which Taskfile.yml's changelog-check
#       runs); (a) and (b) are taken for five fixed GOOS/GOARCH pairs, and
#       each package contributes its non-test Go files (constraint-ignored
#       ones too, so no platform loses a file), its other compiled files and
#       its go:embed targets;
#   (c) every mirror path a non-Go file outside third_party/ names: a file
#       keeps itself, a glob keeps what it matches, a directory must already
#       hold a kept file; a name the mirror does not hold fails, so a new
#       reference to a pruned path cannot pass unseen. A glob over the mirror
#       root (third_party/<kit>/**) is a scope, not a reference: it keeps
#       nothing;
#   (d) the copy's provenance and identity files and fathom-pack/;
#   (e) the kit files a test of fathom reads by path (the test files
#       internal/decide/hexagonal_test.go parses, the schemas two tests
#       compile), which (a) never keeps, and the kit packages (with their
#       dependencies) every kept _test.go imports, so `go mod tidy` still
#       resolves the module;
#   and the committed include list third_party/<kit>.include, when the kit
#   has one: each line a path or glob inside the mirror, a tab, the reason;
#   a line matching nothing or more than 50 files fails.
# A symlink in the mirror is kept only while its target directory keeps a
# file; --prune removes it otherwise and --check fails on it.
#
# Usage:
#   bash scripts/kit-closure.sh [--kit app-kit|agentic-kit] MODE
#   (no mode)   print the computed closure
#   --reasons   print "<reason>\t<path>\t<source>" for every reason a path is kept
#   --count     print the counts a reading records (before, kept, by reason,
#               directory and extension), CEILING when the closure keeps more
#               than half of the mirror; writes and prunes nothing
#   --write     write third_party/<kit>.keep
#   --check     exit 1 when the manifest differs from the closure, or the
#               mirror holds a file outside it / lacks one
#   --prune     delete mirror files outside the manifest (sync-kit)
# The kit defaults to app-kit.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd -P)"
cd "${REPO_ROOT}"

fail() {
  echo "kit-closure: $*" >&2
  exit 1
}
usage() {
  echo "kit-closure: usage: kit-closure.sh [--kit app-kit|agentic-kit] [--reasons|--count|--write|--check|--prune]" >&2
  exit 2
}

kit="app-kit"
mode="print"
while [ "$#" -gt 0 ]; do
  case "$1" in
    --kit) [ "$#" -ge 2 ] || usage; kit="$2"; shift ;;
    --reasons) mode="reasons" ;;
    --count) mode="count" ;;
    --write) mode="write" ;;
    --check) mode="check" ;;
    --prune) mode="prune" ;;
    *) usage ;;
  esac
  shift
done

MIRROR="third_party/${kit}"
MANIFEST="third_party/${kit}.keep"
INCLUDE="third_party/${kit}.include"
# Per kit:
#   CMDS         commands fathom runs out of the mirror (source b)
#   ROOT_FILES   provenance and identity files (source d), besides fathom-pack/
#   RENAMED      root names fathom's prose cites that ADR-070 renamed (the
#                copy's go.mod & co. are kept as *.upstream): history, not a file
#   CITED        mirror names cited outside third_party/ that are not mirror
#                files, each "name|reason"
#   SCAN_EXCLUDE pathspecs the reference scan (source c) skips, each "pathspec|reason"
#   TEST_READS   kit files a test of fathom reads by path (source e), each
#                "kind|mirror path|reader": kind file keeps the file, tests
#                keeps the directory's *_test.go, imported-tests keeps the
#                *_test.go of every direct subpackage of the directory the
#                reader's package imports (decisiontest excepted)
case "${kit}" in
  app-kit)
    CMDS=(cmd/appkit)
    ROOT_FILES=(AGENTS.md CLAUDE.md LICENSE.md README.md .vendor-commit go.mod.upstream go.sum.upstream)
    RENAMED=(go.mod go.sum)
    CITED=()
    SCAN_EXCLUDE=()
    TEST_READS=()
    ;;
  agentic-kit)
    CMDS=(cmd/release-notes)
    ROOT_FILES=(AGENTS.md LICENSE.md README.md .vendor-commit go.mod.upstream go.work.upstream go.work.sum.upstream)
    RENAMED=(go.mod go.work go.work.sum)
    CITED=(
      "LICENSE|ADR.md (ADR-019, 2026-09-29 amendment) quotes the license file by its upstream name of that day"
      ".../coverage|.fathom/config.toml's comment elides the path to a coverage directory"
    )
    SCAN_EXCLUDE=(
      "scripts/vendor-check_test.sh|its fixture sibling's file names, not the mirror's"
      "testdata|fixtures name kit paths as data"
      "**/testdata/**|fixtures name kit paths as data"
    )
    TEST_READS=(
      "tests|foundations/decision|internal/decide/hexagonal_test.go"
      "imported-tests|foundations/decision|internal/decide/hexagonal_test.go"
      "file|foundations/evidence/evidence-producer/schema.cue|internal/semantic/producers_test.go"
      "file|foundations/quality/scenario-bank/schema.cue|schema/labs/schema_test.go"
    )
    ;;
  *) usage ;;
esac
# Fixed platforms, so the closure is the same on every host: no platform's
# build may lose a package.
PLATFORMS=(darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64)
# An include line may keep at most this many files.
INCLUDE_MAX=50

[ -d "${MIRROR}" ] || fail "${MIRROR} does not exist — run: task sync-kit"
# Scratch lives under the gitignored workspace/ (AGENTS.md), so the reference
# scan below never reads it.
mkdir -p workspace/tmp
WORK="$(mktemp -d workspace/tmp/kit-closure.XXXXXX)"
trap 'rm -rf "${WORK}"' EXIT

# Files a package contributes, absolute; test files never.
FILES_TMPL='{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredGoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CXXFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .MFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .HFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .FFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SwigFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SwigCXXFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SysoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredOtherFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}'

golist() {
  # One go list, its failure fatal (a process substitution would swallow it).
  local platform="$1" out="$2"
  shift 2
  GOWORK=off GOFLAGS=-mod=readonly CGO_ENABLED=1 GOOS="${platform%/*}" GOARCH="${platform#*/}" go list "$@" > "${out}" 2> "${out}.err" \
    || fail "${platform} go list $1 failed: $(head -n 3 "${out}.err")"
}

# kit_files <reason> <source> <pkg-list-file> appends the files the listed
# packages contribute, tagged, to ${WORK}/tagged.
kit_files() {
  local reason="$1" source="$2" list="$3" platform pkgs=()
  while IFS= read -r p; do pkgs+=("${p}"); done < "${list}"
  [ "${#pkgs[@]}" -gt 0 ] || return 0
  for platform in "${PLATFORMS[@]}"; do
    golist "${platform}" "${WORK}/f" -f "${FILES_TMPL}" "${pkgs[@]}"
    { grep -v '_test\.go$' "${WORK}/f" || true; } | sed "s|^${REPO_ROOT}/||" | { grep "^${MIRROR}/" || true; } \
      | sed "s|^|${reason}	|; s|\$|	${source}|" >> "${WORK}/tagged"
  done
}

# go_closure tags the kit files of (a) and (b).
go_closure() {
  local mod kitpath platform c
  mod="$(GOWORK=off go list -m -f '{{.Path}}')" || fail "go list -m failed"
  kitpath="${mod}/${MIRROR}"
  : > "${WORK}/deps-a"
  : > "${WORK}/deps-b"
  for platform in "${PLATFORMS[@]}"; do
    local roots=()
    golist "${platform}" "${WORK}/roots" ./...
    while IFS= read -r p; do roots+=("${p}"); done < <(grep -v "^${mod}/third_party/" "${WORK}/roots")
    [ "${#roots[@]}" -gt 0 ] || fail "go list found no packages of ${mod}"
    golist "${platform}" "${WORK}/d" -deps -test -f '{{.ImportPath}}' "${roots[@]}"
    cat "${WORK}/d" >> "${WORK}/deps-a"
    for c in "${CMDS[@]}"; do
      golist "${platform}" "${WORK}/d" -deps -f '{{.ImportPath}}' "./${MIRROR}/${c}"
      cat "${WORK}/d" >> "${WORK}/deps-b"
    done
  done
  sed 's/ \[.*\]$//' "${WORK}/deps-a" | { grep "^${kitpath}/" || true; } | LC_ALL=C sort -u > "${WORK}/pkgs-a"
  sed 's/ \[.*\]$//' "${WORK}/deps-b" | { grep "^${kitpath}/" || true; } | LC_ALL=C sort -u > "${WORK}/pkgs-b"
  [ -s "${WORK}/pkgs-a" ] || [ -s "${WORK}/pkgs-b" ] || fail "no ${kit} package in fathom's build closure"
  kit_files a "go list -deps -test ./..." "${WORK}/pkgs-a"
  kit_files b "go list -deps ${CMDS[*]}" "${WORK}/pkgs-b"
}

in_list() {
  local want="$1" r
  shift
  for r in "$@"; do [ "${want}" = "${r}" ] && return 0; done
  return 1
}

# The reference scan's pathspecs: the repository outside third_party/, Go
# files excluded (they are read by go list), and the kit's own exclusions.
scan_pathspecs() {
  local e
  printf '%s\n' . ':!third_party' ':!*.go'
  for e in ${SCAN_EXCLUDE[@]+"${SCAN_EXCLUDE[@]}"}; do printf ':!%s\n' "${e%%|*}"; done
}

# Mirror paths named by the repository's own non-Go files, normalized, as
# "<naming file>\t<path>".
references() {
  local specs=()
  while IFS= read -r s; do specs+=("${s}"); done < <(scan_pathspecs)
  git grep --untracked -oE "${MIRROR}/[^][[:space:]\"'\`():,;<>|#{}\$\\]+" -- "${specs[@]}" \
    | sed -E 's/[.]+$//; s|/+$||; s|^([^:]*):|\1	|' | LC_ALL=C sort -u
}

# A glob over the mirror root is a scope (third_party/<kit>/**), not a reference.
is_scope() {
  local rest="${1#"${MIRROR}/"}"
  [[ "${rest}" =~ ^[*/]+$ ]]
}

# Resolve the references against the mirror into ${WORK}/tagged (files) and
# ${WORK}/dirs, ${WORK}/scopes, ${WORK}/cited; directories are checked last,
# against the finished closure.
resolve_references() {
  local src ref match found names=() c
  for c in ${CITED[@]+"${CITED[@]}"}; do names+=("${MIRROR}/${c%%|*}"); done
  : > "${WORK}/dirs"
  : > "${WORK}/scopes"
  : > "${WORK}/cited"
  while IFS=$'\t' read -r src ref; do
    if [[ "${ref}" == *'*'* ]] && is_scope "${ref}"; then
      printf '%s\t%s\n' "${ref}" "${src}" >> "${WORK}/scopes"
    elif [[ "${ref}" == *'*'* ]] && ! in_list "${ref}" ${names[@]+"${names[@]}"}; then
      found=0
      while IFS= read -r match; do
        [ -f "${match}" ] && { printf 'c\t%s\t%s\n' "${match}" "${src}" >> "${WORK}/tagged"; found=1; }
      done < <(compgen -G "${ref}" || true)
      [ "${found}" -eq 1 ] || fail "${ref} (named in ${src}) matches nothing in the mirror — run: task sync-kit, or fix the reference"
    elif [ -f "${ref}" ]; then
      printf 'c\t%s\t%s\n' "${ref}" "${src}" >> "${WORK}/tagged"
    elif [ -d "${ref}" ]; then
      printf '%s\t%s\n' "${ref}" "${src}" >> "${WORK}/dirs"
    elif in_list "${ref#"${MIRROR}/"}" ${RENAMED[@]+"${RENAMED[@]}"} || in_list "${ref}" ${names[@]+"${names[@]}"}; then
      printf '%s\t%s\n' "${ref}" "${src}" >> "${WORK}/cited"
    else
      fail "${ref} is named in ${src} but the mirror does not hold it — run: task sync-kit, or fix the reference"
    fi
  done < <(references)
}

# test_reads tags source (e).
test_reads() {
  local entry kind rel reader dir f n platform p sub
  for entry in ${TEST_READS[@]+"${TEST_READS[@]}"}; do
    IFS='|' read -r kind rel reader <<< "${entry}"
    [ -f "${reader}" ] || fail "${reader} (the reader of ${MIRROR}/${rel}) does not exist — update TEST_READS"
    dir="${MIRROR}/${rel}"
    case "${kind}" in
      file)
        [ -f "${dir}" ] || fail "${dir} (read by ${reader}) is missing — run: task sync-kit"
        printf 'e\t%s\t%s\n' "${dir}" "${reader}" >> "${WORK}/tagged"
        ;;
      tests)
        n=0
        for f in "${dir}"/*_test.go; do
          [ -f "${f}" ] || continue
          printf 'e\t%s\t%s\n' "${f}" "${reader}" >> "${WORK}/tagged"
          n=$((n + 1))
        done
        [ "${n}" -gt 0 ] || fail "${dir} holds no _test.go for ${reader} to read — run: task sync-kit"
        ;;
      imported-tests)
        local mod
        mod="$(GOWORK=off go list -m -f '{{.Path}}')" || fail "go list -m failed"
        : > "${WORK}/imports"
        for platform in "${PLATFORMS[@]}"; do
          golist "${platform}" "${WORK}/i" -f '{{join .Imports "\n"}}' "./$(dirname "${reader}")"
          cat "${WORK}/i" >> "${WORK}/imports"
        done
        n=0
        while IFS= read -r p; do
          sub="${p#"${mod}/${dir}/"}"
          [ "${sub}" != "${p}" ] && [ "${sub}" != "decisiontest" ] && [[ "${sub}" != */* ]] || continue
          for f in "${dir}/${sub}"/*_test.go; do
            [ -f "${f}" ] || continue
            printf 'e\t%s\t%s\n' "${f}" "${reader}" >> "${WORK}/tagged"
          done
          n=$((n + 1))
        done < <(LC_ALL=C sort -u "${WORK}/imports")
        [ "${n}" -gt 0 ] || fail "$(dirname "${reader}") imports no subpackage of ${dir} — update TEST_READS"
        ;;
      *) fail "TEST_READS kind ${kind} is unknown" ;;
    esac
  done
}

# test_imports tags the files of every kit package a kept _test.go imports,
# with their dependencies: the mirror is packages of fathom's module, so
# `go mod tidy` loads every kept test file and fails on an import the mirror
# no longer holds. The imports are read from the kept files themselves (an
# awk over their import declarations), so a full copy and a pruned one give
# the same answer.
test_imports() {
  local mod kitpath platform pkgs=()
  mod="$(GOWORK=off go list -m -f '{{.Path}}')" || fail "go list -m failed"
  kitpath="${mod}/${MIRROR}"
  cut -f2 "${WORK}/tagged" | { grep '_test\.go$' || true; } | LC_ALL=C sort -u > "${WORK}/kept-tests"
  [ -s "${WORK}/kept-tests" ] || return 0
  while IFS= read -r f; do
    awk '/^(func|type|var|const)[ (]/ { exit }
      /^import[ \t]*\(/ { block = 1; next }
      block && /^\)/ { block = 0; next }
      block || /^import[ \t]/ { if (match($0, /"[^"]+"/)) print substr($0, RSTART + 1, RLENGTH - 2) }' "${f}"
  done < "${WORK}/kept-tests" | { grep "^${kitpath}/" || true; } | LC_ALL=C sort -u > "${WORK}/test-imports"
  [ -s "${WORK}/test-imports" ] || return 0
  while IFS= read -r p; do pkgs+=("${p}"); done < "${WORK}/test-imports"
  : > "${WORK}/deps-t"
  for platform in "${PLATFORMS[@]}"; do
    golist "${platform}" "${WORK}/d" -deps -f '{{.ImportPath}}' "${pkgs[@]}"
    cat "${WORK}/d" >> "${WORK}/deps-t"
  done
  { grep "^${kitpath}/" "${WORK}/deps-t" || true; } | LC_ALL=C sort -u > "${WORK}/pkgs-t"
  kit_files e "imported by a kept _test.go (go mod tidy)" "${WORK}/pkgs-t"
}

# include_list tags the committed include list's files.
include_list() {
  local line pat reason n
  [ -f "${INCLUDE}" ] || return 0
  while IFS= read -r line || [ -n "${line}" ]; do
    [ -n "${line}" ] || continue
    [[ "${line}" == *$'\t'* ]] || fail "${INCLUDE}: '${line}' has no tab-separated reason"
    pat="${line%%$'\t'*}"
    reason="${line#*$'\t'}"
    pat="${pat%/}"
    [ -n "${pat}" ] && [ -n "${reason}" ] || fail "${INCLUDE}: '${line}' needs a path and a reason"
    case "${pat}" in
      .|/*|*..*|'*'*|'?'*|'['*) fail "${INCLUDE}: ${pat} is the mirror root or a glob over it" ;;
    esac
    : > "${WORK}/inc"
    while IFS= read -r m; do
      if [ -d "${m}" ]; then find "${m}" -type f >> "${WORK}/inc"; elif [ -f "${m}" ]; then printf '%s\n' "${m}" >> "${WORK}/inc"; fi
    done < <(compgen -G "${MIRROR}/${pat}" || true)
    n="$(LC_ALL=C sort -u "${WORK}/inc" | wc -l | tr -d ' ')"
    [ "${n}" -gt 0 ] || fail "${INCLUDE}: ${pat} matches nothing in the mirror"
    [ "${n}" -le "${INCLUDE_MAX}" ] || fail "${INCLUDE}: ${pat} matches ${n} files, more than ${INCLUDE_MAX}"
    LC_ALL=C sort -u "${WORK}/inc" | sed "s|^|include	|; s|\$|	${INCLUDE}: ${reason}|" >> "${WORK}/tagged"
  done < "${INCLUDE}"
}

# compute writes the tagged closure to ${WORK}/tagged and the closure to
# ${WORK}/closure (files, so a failure exits here instead of vanishing
# inside a process substitution).
compute() {
  local f d src
  : > "${WORK}/tagged"
  go_closure
  resolve_references
  for f in "${ROOT_FILES[@]}"; do
    [ -f "${MIRROR}/${f}" ] || fail "${MIRROR}/${f} is missing — run: task sync-kit"
    printf 'd\t%s\t%s\n' "${MIRROR}/${f}" "provenance and identity" >> "${WORK}/tagged"
  done
  [ -d "${MIRROR}/fathom-pack" ] || fail "${MIRROR}/fathom-pack is missing — run: task sync-kit"
  find "${MIRROR}/fathom-pack" -type f | sed 's|^|d	|; s|$|	fathom-pack/|' >> "${WORK}/tagged"
  test_reads
  include_list
  test_imports
  LC_ALL=C sort -u "${WORK}/tagged" > "${WORK}/tagged.s"
  mv "${WORK}/tagged.s" "${WORK}/tagged"
  cut -f2 "${WORK}/tagged" | LC_ALL=C sort -u > "${WORK}/closure"
  while IFS=$'\t' read -r d src; do
    grep -q "^${d}/" "${WORK}/closure" \
      || fail "${d} is named in ${src} but no file under it is in the closure — name its files, or fix the reference"
  done < "${WORK}/dirs"
}

# normalize <path> collapses . and .. segments of a relative path.
normalize() {
  local IFS=/ seg out=()
  for seg in $1; do
    case "${seg}" in
      ''|.) ;;
      ..) [ "${#out[@]}" -gt 0 ] && unset 'out[${#out[@]}-1]' ;;
      *) out+=("${seg}") ;;
    esac
  done
  printf '%s\n' "${out[*]}"
}

# symlinks prints "<keep|drop>\t<link>\t<target>" for every symlink in the
# mirror against the closure in <closure-file>: kept while its target
# directory holds a closure file.
symlinks() {
  local closure="$1" l t
  while IFS= read -r l; do
    t="$(normalize "$(dirname "${l}")/$(readlink "${l}")")"
    if grep -q "^${t}/" "${closure}"; then printf 'keep\t%s\t%s\n' "${l}" "${t}"; else printf 'drop\t%s\t%s\n' "${l}" "${t}"; fi
  done < <(find "${MIRROR}" -type l | LC_ALL=C sort)
}

mirror_files() {
  find "${MIRROR}" -type f | LC_ALL=C sort
}

# count prints the reading: every count by the first reason a path is kept,
# in the order a, b, c, d, e, include.
count() {
  local total kept rank
  total="$(find "${MIRROR}" -type f -o -type l | wc -l | tr -d ' ')"
  kept="$(wc -l < "${WORK}/closure" | tr -d ' ')"
  awk -F'\t' 'BEGIN{o["a"]=1;o["b"]=2;o["c"]=3;o["d"]=4;o["e"]=5;o["include"]=6}
    {if(!($2 in r)||o[$1]<o[r[$2]])r[$2]=$1} END{for(p in r)print r[p]"\t"p}' "${WORK}/tagged" | LC_ALL=C sort -k2 > "${WORK}/first"
  echo "kit: ${kit}"
  echo "mirror files before (regular files and symlinks): ${total}"
  echo "closure keeps: ${kept}"
  echo "removed: $((total - kept - $(symlinks "${WORK}/closure" | grep -c '^keep' || true)))"
  echo ""
  echo "kept by first reason (a, b, c, d, e, include):"
  for rank in a b c d e include; do
    printf '  %-8s %s\n' "${rank}" "$(awk -F'\t' -v r="${rank}" '$1==r' "${WORK}/first" | wc -l | tr -d ' ')"
  done
  echo "kept by every reason that names the path:"
  for rank in a b c d e include; do
    printf '  %-8s %s\n' "${rank}" "$(awk -F'\t' -v r="${rank}" '$1==r' "${WORK}/tagged" | cut -f2 | LC_ALL=C sort -u | wc -l | tr -d ' ')"
  done
  echo ""
  echo "kept by top-level directory (mirror-relative), kept of before:"
  LC_ALL=C join -t$'\t' -a1 -e 0 -o 0,1.2,2.2 \
    <(find "${MIRROR}" -type f -o -type l | sed "s|^${MIRROR}/||" | awk -F/ '{print (NF>1?$1"/":$1)}' | LC_ALL=C sort | uniq -c | awk '{print $2"\t"$1}' | LC_ALL=C sort) \
    <(sed "s|^${MIRROR}/||" "${WORK}/closure" | awk -F/ '{print (NF>1?$1"/":$1)}' | LC_ALL=C sort | uniq -c | awk '{print $2"\t"$1}' | LC_ALL=C sort) \
    | awk -F'\t' '{printf "  %-28s %5d of %5d\n", $1, $3, $2}'
  echo ""
  echo "kept by extension:"
  sed "s|^${MIRROR}/||" "${WORK}/closure" | awk -F/ '{n=$NF; i=match(n,/\.[^.]+$/); print (i>1?substr(n,i):"(none)")}' \
    | LC_ALL=C sort | uniq -c | sort -k1,1nr -k2 | awk '{printf "  %-12s %5d\n", $2, $1}'
  echo ""
  echo "symlinks:"
  symlinks "${WORK}/closure" | sed "s|${MIRROR}/||g" | awk -F'\t' '{printf "  %s %s -> %s\n", $1, $2, $3}'
  echo "scopes (globs over the mirror root, keep nothing):"
  sed "s|^${MIRROR}/||" "${WORK}/scopes" | LC_ALL=C sort -u | awk -F'\t' '{printf "  %s in %s\n", $1, $2}'
  echo "cited names that are not mirror files:"
  sed "s|^${MIRROR}/||" "${WORK}/cited" | LC_ALL=C sort -u | awk -F'\t' '{printf "  %s in %s\n", $1, $2}'
  echo ""
  if [ $((kept * 2)) -gt "${total}" ]; then
    echo "verdict: CEILING — the closure keeps ${kept} of ${total}, more than half; nothing is pruned"
  else
    echo "verdict: under half — the closure keeps ${kept} of ${total}"
  fi
}

case "${mode}" in
  print)
    compute
    cat "${WORK}/closure"
    ;;
  reasons)
    compute
    cat "${WORK}/tagged"
    ;;
  count)
    compute
    count
    ;;
  write)
    compute
    cp "${WORK}/closure" "${MANIFEST}.tmp"
    mv -f "${MANIFEST}.tmp" "${MANIFEST}"
    echo "kit-closure: wrote ${MANIFEST} ($(wc -l < "${MANIFEST}" | tr -d ' ') paths)"
    ;;
  check)
    [ -f "${MANIFEST}" ] || fail "${MANIFEST} is missing — run: bash scripts/kit-closure.sh --kit ${kit} --write"
    compute
    rc=0
    if ! diff "${WORK}/closure" "${MANIFEST}" > "${WORK}/diff"; then
      echo "kit-closure: ${MANIFEST} differs from the computed closure (< computed, > manifest):" >&2
      head -n 40 "${WORK}/diff" >&2
      echo "kit-closure: run: bash scripts/kit-closure.sh --kit ${kit} --write (after task sync-kit when the closure grew)" >&2
      rc=1
    fi
    extra="$(LC_ALL=C comm -23 <(mirror_files) "${MANIFEST}")"
    missing="$(LC_ALL=C comm -13 <(mirror_files) "${MANIFEST}")"
    dropped="$(symlinks "${MANIFEST}" | { grep '^drop' || true; } | cut -f2)"
    if [ -n "${extra}" ]; then
      echo "kit-closure: ${MIRROR} holds $(printf '%s\n' "${extra}" | wc -l | tr -d ' ') file(s) outside ${MANIFEST}, first: $(printf '%s\n' "${extra}" | head -n 1) — run: bash scripts/kit-closure.sh --kit ${kit} --prune" >&2
      rc=1
    fi
    if [ -n "${dropped}" ]; then
      echo "kit-closure: ${MIRROR} holds a symlink whose target keeps no file: $(printf '%s\n' "${dropped}" | head -n 1) — run: bash scripts/kit-closure.sh --kit ${kit} --prune" >&2
      rc=1
    fi
    if [ -n "${missing}" ]; then
      echo "kit-closure: ${MIRROR} lacks $(printf '%s\n' "${missing}" | wc -l | tr -d ' ') manifest file(s), first: $(printf '%s\n' "${missing}" | head -n 1) — run: task sync-kit" >&2
      rc=1
    fi
    [ "${rc}" -eq 0 ] && echo "kit-closure: ${MANIFEST} is the computed closure ($(wc -l < "${MANIFEST}" | tr -d ' ') paths) and the mirror holds exactly it"
    exit "${rc}"
    ;;
  prune)
    [ -f "${MANIFEST}" ] || fail "${MANIFEST} is missing — run: bash scripts/kit-closure.sh --kit ${kit} --write"
    n=0
    while IFS= read -r f; do
      rm -f "${f}"
      n=$((n + 1))
    done < <(LC_ALL=C comm -23 <(mirror_files) "${MANIFEST}")
    while IFS= read -r f; do
      rm -f "${f}"
      n=$((n + 1))
    done < <(symlinks "${MANIFEST}" | { grep '^drop' || true; } | cut -f2)
    find "${MIRROR}" -type d -empty -delete
    echo "kit-closure: removed ${n} file(s) outside ${MANIFEST}"
    ;;
esac
