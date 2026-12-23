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
#   (e) the kit files a test of fathom reads by path (the test files with a
#       decisiontest.RunConformance call, the adapters read from
#       every non-test .go file of internal/decide whatever its build
#       constraints; the schemas two tests compile), which (a) never keeps;
#       and, to a fixed point, for every kept _test.go (from any source): the
#       non-test files of its own package, the files of its directory it
#       names by a string literal, and the kit
#       packages (with their dependencies) it imports; and the .cue files
#       of every package of the kit's own CUE module a kept .cue file
#       imports, with cue.mod/module.cue, so the reduced
#       mirror builds and vets and `go mod tidy` still resolves the module.
#       A kept test does not keep its testdata/ unless another reason does;
#   and the committed include list third_party/<kit>.include, when the kit
#   has one: each line a path or glob inside the mirror, a tab, the reason;
#   a line matching nothing or more than 50 files fails, and so does a glob
#   character in its first segment.
# A reference that passes through a symlink keeps the regular file it
# reaches, never the symlinked path, and fails naming the symlink when the
# mirror lacks that file. A symlink in the mirror is kept only while its
# target is a kept file or a directory that keeps one; --prune removes it
# otherwise and --check fails on it. --check also runs go build and go vet
# over the reduced mirror.
#
# A stylesheet source glob keeps production Go files and supplies no reason
# for a _test.go file. Another reason can still keep that test file.
#
# Root discovery tolerates package errors because sync presents the full
# rewritten mirror, including packages outside the consumer's dependencies.
# The consumer roots and the kit command are traversed strictly.
#
# Usage:
#   bash scripts/kit-closure.sh [--kit app-kit|agentic-kit] MODE
#   (no mode)   print the computed closure
#   --reasons   print "<reason>\t<path>\t<source>" for every reason a path is kept
#   --count     print the counts a reading records (before, kept, by reason,
#               directory and extension), CEILING when the closure keeps more
#               than half of the mirror; writes and prunes nothing
#   --write     write third_party/<kit>.keep
#   --check     exit 1 when the manifest differs from the closure, the
#               mirror holds a file outside it / lacks one, or the reduced
#               mirror fails go build or go vet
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
#                "kind|mirror path|reader": file keeps the named file;
#                conformance keeps actual call sites in the directory and
#                its direct adapter packages imported by the reader's package
case "${kit}" in
  app-kit)
    CMDS=(cmd/appkit)
    ROOT_FILES=(AGENTS.md CLAUDE.md LICENSE.md README.md .vendor-commit go.mod.upstream go.sum.upstream)
    RENAMED=(go.mod go.sum)
    CITED=()
    SCAN_EXCLUDE=(
      "pkg/lang/view/testdata/conservation/removals.tsv|a record of removed tests names their old paths as data"
    )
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
      "conformance|foundations/decision|internal/decide/hexagonal_test.go"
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
    golist "${platform}" "${WORK}/roots" -e -f '{{.ImportPath}}' ./...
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

# stylesheet_source recognizes a whole @source directive or a literal
# SOURCE_DECLARATIONS entry in the stylesheet build script. An ordinary
# mention on the same line, including a comment, keeps its existing meaning.
stylesheet_source() {
  local mode
  case "$1" in
    *.css) mode=css ;;
    scripts/ui-css.sh) mode=script ;;
    *) return 1 ;;
  esac
  awk -v at="$2" -v mode="${mode}" '
    # A quoted /* is part of a source glob, not a comment.
    function plain_css_line(line,    i,c,n,clean,was_quoted) {
      was_quoted = quote != ""
      for (i = 1; i <= length(line); i++) {
        c = substr(line, i, 1)
        n = substr(line, i + 1, 1)
        if (comment) {
          if (c == "*" && n == "/") { comment = 0; i++ }
        } else if (quote != "") {
          clean = clean c
          if (c == "\\" && n != "") { clean = clean n; i++ }
          else if (c == quote) quote = ""
        } else if (c == "/" && n == "*") {
          comment = 1; i++
        } else {
          if (c == "\"" || c == sprintf("%c", 39)) quote = c
          clean = clean c
        }
      }
      return !was_quoted && clean == line && quote == "" && !comment
    }
    function css_source(line,    q) {
      if (line !~ /^[[:space:]]*@source[[:space:]]+/ || line !~ /;[[:space:]]*$/) return 0
      sub(/^[[:space:]]*@source[[:space:]]+/, "", line)
      sub(/[[:space:]]*;[[:space:]]*$/, "", line)
      q = substr(line, 1, 1)
      return (q == "\"" || q == sprintf("%c", 39)) && substr(line, length(line), 1) == q &&
             index(substr(line, 2, length(line) - 2), q) == 0
    }
    mode == "script" {
      if (/^SOURCE_DECLARATIONS=\([[:space:]]*$/) sources = 1
      else if (sources && /^[[:space:]]*\)[[:space:]]*$/) sources = 0
      if (/^render_expected_input\(\)[[:space:]]*\{/) expected = 1
      if (expected && /^[[:space:]]*cat <<.*EOF/) { css = 1; next }
      if (css && /^EOF$/) { css = 0; expected = 0 }
    }
    (mode == "css" || css) {
      directive = plain_css_line($0) && css_source($0)
    }
    NR == at {
      source = ((mode == "css" || css) && directive) || (sources && $0 ~ /^[[:space:]]*"[^"]+"[[:space:]]*$/)
      exit
    }
    END { exit !source }
  ' "$1"
}

# Mirror paths named by the repository's own non-Go files, normalized, as
# "<naming file>\t<path>\t<source role>".
references() {
  local specs=() src at ref role
  while IFS= read -r s; do specs+=("${s}"); done < <(scan_pathspecs)
  git grep --untracked -noE "${MIRROR}/[^][[:space:]\"'\`():,;<>|#{}\$\\]+" -- "${specs[@]}" \
    | sed -E 's/[.]+$//; s|/+$||; s|^([^:]*):([0-9]+):|\1\t\2\t|' \
    | while IFS=$'\t' read -r src at ref; do
        role=ordinary
        if [[ "${ref}" == *'*'* ]] && stylesheet_source "${src}" "${at}"; then
          role=stylesheet
        fi
        printf '%s\t%s\t%s\n' "${src}" "${ref}" "${role}"
      done | LC_ALL=C sort -u
}

# A glob over the mirror root is a scope (third_party/<kit>/**), not a reference.
is_scope() {
  local rest="${1#"${MIRROR}/"}"
  [[ "${rest}" =~ ^[*/]+$ ]]
}

# is_file: a regular file, not a symlink to one.
is_file() { [ -f "$1" ] && [ ! -L "$1" ]; }

# first_link <path> prints the first symlink on <path> (the path itself counts).
first_link() {
  local IFS=/ seg cur=""
  for seg in $1; do
    cur="${cur:+${cur}/}${seg}"
    [ -L "${cur}" ] && { printf '%s\n' "${cur}"; return 0; }
  done
  printf '%s\n' "$1"
}

# resolve_links <path> prints <path> with every symlink on it (a directory on
# the way or the path itself) replaced by the path it reaches, normalized and
# repository-relative; at most 8 hops.
resolve_links() {
  local p="$1" hops=0 link rest
  while link="$(first_link "${p}")" && [ -L "${link}" ] && [ "${hops}" -lt 8 ]; do
    rest="${p#"${link}"}"
    p="$(normalize "$(dirname "${link}")/$(readlink "${link}")")${rest}"
    hops=$((hops + 1))
  done
  printf '%s\n' "${p}"
}

# Resolve the references against the mirror into ${WORK}/tagged (files) and
# ${WORK}/dirs, ${WORK}/scopes, ${WORK}/cited; directories are checked last,
# against the finished closure.
resolve_references() {
  local src ref role match found real names=() c
  for c in ${CITED[@]+"${CITED[@]}"}; do names+=("${MIRROR}/${c%%|*}"); done
  : > "${WORK}/dirs"
  : > "${WORK}/scopes"
  : > "${WORK}/cited"
  while IFS=$'\t' read -r src ref role; do
    if [[ "${ref}" == *'*'* ]] && is_scope "${ref}"; then
      printf '%s\t%s\n' "${ref}" "${src}" >> "${WORK}/scopes"
    elif [[ "${ref}" == *'*'* ]] && ! in_list "${ref}" ${names[@]+"${names[@]}"}; then
      found=0
      while IFS= read -r match; do
        match="$(resolve_links "${match}")"
        if is_file "${match}"; then
          found=1
          if [ "${role}" = stylesheet ] && [[ "${match}" == *_test.go ]]; then
            continue
          fi
          printf 'c\t%s\t%s\n' "${match}" "${src}" >> "${WORK}/tagged"
        fi
      done < <(compgen -G "${ref}" || true)
      [ "${found}" -eq 1 ] || fail "${ref} (named in ${src}) matches nothing in the mirror — run: task sync-kit, or fix the reference"
    elif real="$(resolve_links "${ref}")" && [ "${real}" != "${ref}" ]; then
      # A path through a symlink keeps the regular file it reaches, never the
      # symlinked path (the keep list holds regular files only).
      if is_file "${real}"; then
        printf 'c\t%s\t%s\n' "${real}" "${src}" >> "${WORK}/tagged"
      elif [ -d "${real}" ] && [ ! -L "${real}" ]; then
        printf '%s\t%s\n' "${real}" "${src}" >> "${WORK}/dirs"
      else
        fail "${ref} is named in ${src} and passes through the symlink $(first_link "${ref}") to ${real}, which the mirror does not hold as a regular file — run: task sync-kit, or name the path the symlink reaches"
      fi
    elif is_file "${ref}"; then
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

# go_imports reads Go file paths on stdin and prints the import paths their
# import declarations name (an awk over the declarations, so a file a build
# constraint excludes is read too).
go_imports() {
  local f
  while IFS= read -r f; do
    awk '/^(func|type|var|const)[ (]/ { exit }
      /^import[ \t]*\(/ { block = 1; next }
      block && /^\)/ { block = 0; next }
      block || /^import[ \t]/ { if (match($0, /"[^"]+"/)) print substr($0, RSTART + 1, RLENGTH - 2) }' "${f}"
  done
}

# tag_conformance uses the same AST predicate as the consumer test.
tag_conformance() {
  local selector="$1" dir="$2" import_path="$3" reader="$4"
  if ! "${selector}" -conformance-dir "${dir}" -conformance-import "${import_path}" > "${WORK}/calling"; then
    fail "could not scan conformance test calls under ${dir}"
  fi
  [ -s "${WORK}/calling" ] || fail "${dir} holds no test calling decisiontest.RunConformance for ${reader}"
  awk -v source="${reader}" '{ print "e\t" $0 "\t" source }' "${WORK}/calling" >> "${WORK}/tagged"
}

# test_reads tags source (e).
test_reads() {
  local entry kind rel reader dir mod p sub selector
  for entry in ${TEST_READS[@]+"${TEST_READS[@]}"}; do
    IFS='|' read -r kind rel reader <<< "${entry}"
    [ -f "${reader}" ] || fail "${reader} (the reader of ${MIRROR}/${rel}) does not exist — update TEST_READS"
    dir="${MIRROR}/${rel}"
    case "${kind}" in
      file)
        [ -f "${dir}" ] || fail "${dir} (read by ${reader}) is missing — run: task sync-kit"
        printf 'e\t%s\t%s\n' "${dir}" "${reader}" >> "${WORK}/tagged"
        ;;
      conformance)
        mod="$(GOWORK=off go list -m -f '{{.Path}}')" || fail "go list -m failed"
        selector="${KITREWRITE:-}"
        if [ -z "${selector}" ]; then
          selector="${WORK}/kitrewrite"
          GOWORK=off GOFLAGS=-mod=readonly go build -o "${selector}" ./cmd/kitrewrite
        fi
        tag_conformance "${selector}" "${dir}" "${mod}/${dir}/decisiontest" "${reader}"
        # Read imports in all the consumer package's non-test files, even
        # when the current build constraints would exclude an adapter.
        find "$(dirname "${reader}")" -maxdepth 1 -type f -name '*.go' ! -name '*_test.go' \
          | LC_ALL=C sort | go_imports > "${WORK}/imports"
        while IFS= read -r p; do
          sub="${p#"${mod}/${dir}/"}"
          [ "${sub}" != "${p}" ] && [ "${sub}" != "decisiontest" ] && [[ "${sub}" != */* ]] || continue
          tag_conformance "${selector}" "${dir}/${sub}" "${mod}/${dir}/decisiontest" "${reader}"
        done < <(LC_ALL=C sort -u "${WORK}/imports")
        ;;
      *) fail "TEST_READS kind ${kind} is unknown" ;;
    esac
  done
}

# test_imports closes the closure over its kept test and CUE files, to a
# fixed point.
# A kept _test.go keeps the non-test files of its own package and the kit
# packages it imports, with their dependencies, so the reduced mirror builds
# and vets and `go mod tidy` resolves. Testdata follows other closure
# sources. The imports come from the kept files, so a full copy and a
# pruned copy give the same answer.
test_imports() {
  local mod kitpath cuemod="" platform d n prev=-1 pkgs=()
  mod="$(GOWORK=off go list -m -f '{{.Path}}')" || fail "go list -m failed"
  kitpath="${mod}/${MIRROR}"
  if [ -f "${MIRROR}/cue.mod/module.cue" ]; then
    cuemod="$(sed -n 's/^module:[[:space:]]*"\([^"@]*\).*/\1/p' "${MIRROR}/cue.mod/module.cue" | head -n 1)"
  fi
  while :; do
    n="$(cut -f2 "${WORK}/tagged" | LC_ALL=C sort -u | wc -l | tr -d ' ')"
    [ "${n}" -ne "${prev}" ] || return 0
    prev="${n}"
    cut -f2 "${WORK}/tagged" | { grep '_test\.go$' || true; } | { grep -v '/testdata/' || true; } \
      | LC_ALL=C sort -u > "${WORK}/kept-tests"
    : > "${WORK}/test-pkgs"
    while IFS= read -r d; do
      # A file of the directory the test names by a string literal (a
      # schema it runs cue vet on, say) is read by path when it runs.
      sed -n "s|^\(${d}/[^/]*_test\.go\)\$|\1|p" "${WORK}/kept-tests" | while IFS= read -r t; do
        { grep -oE '"[^"/][^"]*"' "${t}" || true; } | tr -d '"' | LC_ALL=C sort -u | while IFS= read -r lit; do
          [[ "${lit}" == *..* ]] || ! is_file "${d}/${lit}" || printf 'e\t%s\t%s\n' "$(normalize "${d}/${lit}")" "${t}"
        done
      done >> "${WORK}/tagged"
      if find "${d}" -maxdepth 1 -type f -name '*.go' ! -name '*_test.go' | grep -q .; then
        printf '%s/%s\n' "${mod}" "${d}" >> "${WORK}/test-pkgs"
      fi
    done < <(sed 's|/[^/]*$||' "${WORK}/kept-tests" | LC_ALL=C sort -u)
    # A kept .cue file that imports a package of the kit's own CUE module
    # keeps that package's .cue files and the module file, so cue resolves it.
    if [ -n "${cuemod}" ]; then
      cut -f2 "${WORK}/tagged" | { grep '\.cue$' || true; } | LC_ALL=C sort -u | go_imports \
        | sed 's/:.*$//' | { grep "^${cuemod}/" || true; } | LC_ALL=C sort -u | while IFS= read -r p; do
          d="${MIRROR}/${p#"${cuemod}/"}"
          [ -d "${d}" ] || fail "${d} (a CUE package a kept .cue file imports) is missing — run: task sync-kit"
          find "${d}" -maxdepth 1 -type f -name '*.cue' | LC_ALL=C sort \
            | sed "s|^|e	|; s|\$|	imported by a kept .cue file (${p})|"
          printf 'e\t%s\t%s\n' "${MIRROR}/cue.mod/module.cue" "the CUE module a kept .cue file imports from"
        done >> "${WORK}/tagged"
    fi
    go_imports < "${WORK}/kept-tests" | { grep "^${kitpath}/" || true; } >> "${WORK}/test-pkgs"
    LC_ALL=C sort -u -o "${WORK}/test-pkgs" "${WORK}/test-pkgs"
    [ -s "${WORK}/test-pkgs" ] || continue
    pkgs=()
    while IFS= read -r p; do pkgs+=("${p}"); done < "${WORK}/test-pkgs"
    : > "${WORK}/deps-t"
    for platform in "${PLATFORMS[@]}"; do
      golist "${platform}" "${WORK}/d" -e -deps -f '{{.ImportPath}}' "${pkgs[@]}"
      cat "${WORK}/d" >> "${WORK}/deps-t"
    done
    { grep "^${kitpath}/" "${WORK}/deps-t" || true; } | LC_ALL=C sort -u > "${WORK}/pkgs-t"
    kit_files e "a kept _test.go's own package or import (build, vet, go mod tidy)" "${WORK}/pkgs-t"
  done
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
      .|/*|*..*) fail "${INCLUDE}: ${pat} is the mirror root or a glob over it" ;;
    esac
    case "${pat%%/*}" in
      *[][*?]*) fail "${INCLUDE}: ${pat} is the mirror root or a glob over it (a glob character in its first segment)" ;;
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
# mirror against the closure in <closure-file>: kept while its target is a
# closure file or a directory that holds one.
symlinks() {
  local closure="$1" l t
  while IFS= read -r l; do
    t="$(resolve_links "${l}")"
    if awk -v t="${t}" '$0 == t || index($0, t "/") == 1 { f = 1; exit } END { exit !f }' "${closure}"; then printf 'keep\t%s\t%s\n' "${l}" "${t}"; else printf 'drop\t%s\t%s\n' "${l}" "${t}"; fi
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
  echo "kept by top-level directory (mirror-relative), kept (kept symlinks included) of before:"
  LC_ALL=C join -t$'\t' -a1 -e 0 -o 0,1.2,2.2 \
    <(find "${MIRROR}" -type f -o -type l | sed "s|^${MIRROR}/||" | awk -F/ '{print (NF>1?$1"/":$1)}' | LC_ALL=C sort | uniq -c | awk '{print $2"\t"$1}' | LC_ALL=C sort) \
    <({ cat "${WORK}/closure"; symlinks "${WORK}/closure" | { grep '^keep' || true; } | cut -f2; } | sed "s|^${MIRROR}/||" | awk -F/ '{print (NF>1?$1"/":$1)}' | LC_ALL=C sort | uniq -c | awk '{print $2"\t"$1}' | LC_ALL=C sort) \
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
    # The reduced mirror builds and vets on its own (ADR-120): a kept file
    # whose package or import the closure dropped fails here, not at a
    # stranger's go build.
    for step in build vet; do
      if ! GOWORK=off GOFLAGS=-mod=readonly go "${step}" "./${MIRROR}/..." > "${WORK}/${step}.log" 2>&1; then
        echo "kit-closure: go ${step} ./${MIRROR}/... fails on the reduced mirror:" >&2
        head -n 20 "${WORK}/${step}.log" >&2
        rc=1
      fi
    done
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
