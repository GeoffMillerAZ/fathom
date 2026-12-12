#!/usr/bin/env bash
#
# kit-needs-check_test.sh — shell-level test for scripts/kit-needs-check.sh
# (LX-68 bar B3). On one scratch tree of the tracked module files and the two
# reduced kit mirrors (the mutations are of a mirror; the consumer is then
# the mirror's own command, read through -entry, and the reading of fathom's
# own packages stays kit-needs-check.sh's, in scripts-check), each mirror
# first passes; then each mutation, applied alone and undone, must
# flip the verdict from pass, with the signal it should raise: a deleted
# needed directory an import chain reaches and a deleted entry are absent; a
# stray non-Go file and a stray _test.go in a kept directory, a stray file in
# a new directory and one under .claude/ are unexplained; a declared line
# for a path that does not exist is a failed declaration; a replace line in
# the module file and a go.work at the root read unproven. One stated
# non-flip: a stray non-test Go file in a needed directory is proven by the
# unit rule (R1). Directories are chosen by SEED below, from sorted lists.
#
# The test declares every keep-list path but the entry's non-test Go files
# (a proven one is a redundant declaration, never a failure), which it gives
# reason b alone, so the view has something it is required to prove; it
# needs no five-platform listing. kit-needs-check.sh itself, run by
# scripts-check, reads kit-closure.sh's reasons. The grouping is pinned: a
# path with reasons a and c is declared, a path with reason a alone is not,
# and a reasons file with no a or b line fails although the check passes.
#
# LX-69a (-written): on the scratch tree, a stray non-Go mirror file named
# by a document outside the mirror is proven and proven_written grows; the
# file deleted, the check reads as before and the name is in
# written_missing; the naming line removed, or the name only in an excluded
# file, it is unexplained (bar B4). Then, on the tracked tree with
# kit-closure.sh's own reasons, kit-needs-check.sh passes, a written path
# makes exactly written_redundant declarations redundant per kit (bar B2,
# the count of issue 440's phase 1), and every file kept by a written path
# is a regular non-Go mirror file whose chain's line holds its path (B1).
#
# LX-69g (F192-R4): on the same tracked tree the check's declared count per
# kit equals declared_count. A pin that adds a file under a directory the
# builder keeps whole (a kit's fathom-pack, a directory on an include line,
# a directory a test walks) fails here, the declared files named, until the
# count is changed in the same change.
#
# Usage:
#   bash scripts/kit-needs-check_test.sh

set -euo pipefail
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd -P)"
cd "${REPO_ROOT}"

# The seed that picks the mutated directories.
SEED=68
# Bar B2 of LX-69a: the declarations a written path makes redundant on the
# tracked tree, per kit (issue 440, the phase 1 count C4). A change that
# names or stops naming a mirror file outside third_party moves it: the
# failure names the files, and the pin is updated with the reading.
written_redundant() { case "$1" in app-kit) echo 7 ;; agentic-kit) echo 17 ;; esac; }
# LX-69g: the files the check declares on the tracked tree, per kit (the
# reasons c, d, e and include of kit-closure.sh; LX-70a's reading, 7 and
# 21). The failure names the declared files; the pin moves with the reading.
declared_count() { case "$1" in app-kit) echo 7 ;; agentic-kit) echo 21 ;; esac; }

fail() {
  echo "FAIL: $1" >&2
  exit 1
}
pass=0
ok() {
  pass=$((pass + 1))
  echo "ok — $1"
}

start=$(date +%s)
TMP="$(mktemp -d "${TMPDIR:-/tmp}/kit-needs-check-test.XXXXXX")"
trap 'rm -rf "${TMP}"' EXIT
TREE="${TMP}/tree"
STASH="${TMP}/stash"
mkdir -p "${TREE}" "${STASH}" "${TMP}/out"
git ls-files -z -- go.mod go.sum third_party/app-kit third_party/agentic-kit \
  | while IFS= read -r -d '' f; do [ -e "${f}" ] || [ -L "${f}" ] && printf '%s\0' "${f}"; done > "${TMP}/tracked"
rsync -a --from0 --files-from="${TMP}/tracked" . "${TREE}/"
GOWORK=off go build -o "${TMP}/fathom-lang" ./cmd/fathom-lang

# pick <n> <i>: a seeded index in [1, n] for the i-th choice.
pick() {
  local h
  h="$(printf '%s-%s' "${SEED}" "$2" | cksum | cut -d' ' -f1)"
  echo $((h % $1 + 1))
}
# nth <file> <i>: the seeded line of a sorted list.
nth() {
  local n
  n="$(wc -l < "$1" | tr -d ' ')"
  [ "${n}" -gt 0 ] || fail "$1 is empty"
  sed -n "$(pick "${n}" "$2")p" "$1"
}

# run <kit> [reasons]: the check on the scratch tree; sets verdict and report.
run() {
  local kit="$1" reasons="${2:-${TMP}/${1}.reasons}"
  set +e
  bash scripts/kit-needs-check.sh --kit "${kit}" --tree "${TREE}" --reasons "${reasons}" --bin "${TMP}/fathom-lang" --out "${TMP}/out" > "${TMP}/run.log" 2>&1
  code=$?
  set -e
  report="${TMP}/out/${kit}.json"
  verdict="$(jq -r '.check.verdict' "${report}")"
}
# expect <kit> <verdict> <jq filter that must be true> <name>
expect() {
  local kit="$1" want="$2" filter="$3" name="$4"
  run "${kit}"
  [ "${verdict}" = "${want}" ] || { cat "${TMP}/run.log" >&2; fail "${kit} ${name}: verdict ${verdict}, want ${want}"; }
  if [ "${want}" = pass ]; then [ "${code}" -eq 0 ] || fail "${kit} ${name}: exit ${code} on pass"; else [ "${code}" -eq 1 ] || fail "${kit} ${name}: exit ${code}, want 1"; fi
  jq -e "${filter}" "${report}" > /dev/null || { jq '.check | del(.declared, .redundant_declarations)' "${report}" >&2; fail "${kit} ${name}: ${filter} does not hold"; }
  ok "${kit} ${name}: ${verdict}"
}
stash() { mkdir -p "${STASH}/$(dirname "$1")"; mv "${TREE}/$1" "${STASH}/$1"; }
unstash() { mv "${STASH}/$1" "${TREE}/$1"; }

flips=0
# cmd_of <kit>: the command kit-closure.sh's CMDS names for the kit, as
# kit-needs-check.sh reads it.
cmd_of() {
  awk -v k="  $1)" '$0 == k { f = 1; next } f && /CMDS=\(/ { sub(/.*CMDS=\(/, ""); sub(/\).*/, ""); print; exit }' scripts/kit-closure.sh
}
# A written non-Go proof cannot cover an a/b-only Go file that was not proven.
guard_kit=app-kit
guard_tree="${TMP}/guard"
guard_mirror="third_party/${guard_kit}"
guard_entry="${guard_mirror}/$(cmd_of "${guard_kit}")"
mkdir -p "${guard_tree}/${guard_entry}"
printf 'module example.com/fixture\n\ngo 1.27\n' > "${guard_tree}/go.mod"
printf 'package main\n\nfunc main() {}\n' > "${guard_tree}/${guard_entry}/main.go"
printf 'written only\n' > "${guard_tree}/${guard_mirror}/written.txt"
printf 'See %s/written.txt\n' "${guard_mirror}" > "${guard_tree}/name.md"
printf 'b\t%s/main.go\tentry\na\t%s/absent.go\tmissing Go member\n' "${guard_entry}" "${guard_entry}" > "${TMP}/guard.reasons"
guard_code=0
bash scripts/kit-needs-check.sh --kit "${guard_kit}" --tree "${guard_tree}" --reasons "${TMP}/guard.reasons" \
  --bin "${TMP}/fathom-lang" --out "${TMP}/out" > "${TMP}/guard.log" 2>&1 || guard_code=$?
jq -e '.check.verdict == "pass" and .check.counts.proven == 2 and .check.counts.proven_written == 1' \
  "${TMP}/out/${guard_kit}.json" > /dev/null || { cat "${TMP}/guard.log" >&2; fail "wrong a/b guard fixture counts"; }
[ "${guard_code}" -eq 1 ] && grep -q 'proves too little' "${TMP}/guard.log" \
  || { cat "${TMP}/guard.log" >&2; fail "written proof hid an unproven a/b-only Go file (exit ${guard_code})"; }
ok "written proof cannot cover an unproven a/b-only Go file"

# reasons_with <kit> <reason>: every keep-list path declared as include, the
# entry's non-test Go files given <reason> alone instead.
reasons_with() {
  awk -v e="$2" -v r="$3" '{
    d = $0; sub(/\/[^\/]*$/, "", d)
    if (d == e && $0 ~ /\.go$/ && $0 !~ /_test\.go$/) print r "\t" $0 "\ttest: the entry"
    else print "include\t" $0 "\ttest: every keep-list path"
  }' "third_party/$1.keep"
}

for kit in app-kit agentic-kit; do
  mirror="third_party/${kit}"
  entry="${mirror}/$(cmd_of "${kit}")"
  [ -d "${TREE}/${entry}" ] || fail "${kit}: no entry directory ${entry}"
  # The grouping: no a or b line at all fails, although the check passes.
  awk '{ print "include\t" $0 "\ttest: every keep-list path" }' "third_party/${kit}.keep" > "${TMP}/${kit}.reasons"
  run "${kit}"
  { [ "${verdict}" = pass ] && [ "${code}" -eq 1 ] && grep -q 'proves too little' "${TMP}/run.log"; } \
    || { cat "${TMP}/run.log" >&2; fail "${kit} no a or b line: verdict ${verdict} exit ${code}, want pass and exit 1"; }
  ok "${kit} no a or b line: fails"
  # A path with reason a alone is not declared, and is proven.
  reasons_with "${kit}" "${entry}" a > "${TMP}/${kit}.reasons"
  first="$(awk -F'\t' '$1 == "a" { print $2; exit }' "${TMP}/${kit}.reasons")"
  [ -n "${first}" ] || fail "${kit}: the entry ${entry} holds no non-test Go file in the keep list"
  expect "${kit}" pass "([.check.declared[], .check.redundant_declarations[] | select(.path == \"${first}\")] | length == 0) and ([.kept[] | select(.path == \"${first}\")] | length == 1)" "reason a alone is not declared"
  # A path with reasons a and c is declared (a redundant declaration).
  printf 'c\t%s\ttest: also written in a file\n' "${first}" >> "${TMP}/${kit}.reasons"
  expect "${kit}" pass "[.check.redundant_declarations[] | select(.path == \"${first}\")] | length == 1" "reasons a and c are declared"
  # The baseline: the entry's Go files kept for b alone.
  reasons_with "${kit}" "${entry}" b > "${TMP}/${kit}.reasons"
  expect "${kit}" pass '.check.counts.unexplained == 0 and .check.counts.absent == 0' "baseline"
  grep -q 'kept only for a or b' "${TMP}/run.log" || fail "${kit} baseline: no a or b count in the log"
  # needed: the needed directories an import chain reaches (the entry's own
  # excepted); needed-all: with the entry.
  jq -r --arg e "${entry}" '.needed_directories[] | select(. != $e)' "${report}" | LC_ALL=C sort > "${TMP}/needed"
  jq -r '.needed_directories[]' "${report}" | LC_ALL=C sort > "${TMP}/needed-all"
  sed 's|/[^/]*$||' "third_party/${kit}.keep" | LC_ALL=C sort -u > "${TMP}/kept-dirs"
  # Kept directories that are not needed: a stray non-test Go file there is
  # not a unit member of a needed directory.
  LC_ALL=C comm -23 "${TMP}/kept-dirs" "${TMP}/needed-all" > "${TMP}/kept-not-needed"

  # Two needed directories an import chain reaches, deleted: absent. On this
  # tree agentic-kit's command reaches no other mirror package, so only
  # app-kit's are deleted.
  [ -s "${TMP}/needed" ] || { [ "${kit}" = agentic-kit ] || fail "${kit}: the entry reaches no needed directory"; }
  for i in 1 2; do
    [ -s "${TMP}/needed" ] || break
    d="$(nth "${TMP}/needed" "${kit}-needed-${i}")"
    stash "${d}"
    expect "${kit}" fail "[.check.absent[] | select(.path == \"${d}\")] | length > 0" "delete needed ${d}"
    unstash "${d}"
    flips=$((flips + 1))
  done
  # Two stray non-Go files in kept directories: unexplained.
  for i in 1 2; do
    d="$(nth "${TMP}/kept-dirs" "${kit}-stray-${i}")"
    printf 'stray\n' > "${TREE}/${d}/zz-stray-${i}.txt"
    expect "${kit}" fail ".check.unexplained == [\"${d}/zz-stray-${i}.txt\"]" "stray file in ${d}"
    rm "${TREE}/${d}/zz-stray-${i}.txt"
    flips=$((flips + 1))
  done
  # A stray _test.go in a needed directory: unexplained (tests are never kept).
  d="$(nth "${TMP}/needed-all" "${kit}-test")"
  printf 'package x\n' > "${TREE}/${d}/zz_stray_test.go"
  expect "${kit}" fail ".check.unexplained == [\"${d}/zz_stray_test.go\"]" "stray _test.go in ${d}"
  rm "${TREE}/${d}/zz_stray_test.go"
  flips=$((flips + 1))
  # A stray file in a new directory, and one under .claude/: unexplained.
  # Only what the mutation created is removed: the mirror may hold .claude/.
  for p in "${mirror}/zz-new/n.txt" "${mirror}/.claude/zz-new/zz.md"; do
    top="${mirror}/${p#"${mirror}/"}"
    top="${top%/*}"
    [ -d "${TREE}/${mirror}/.claude" ] && had_claude=1 || had_claude=0
    mkdir -p "${TREE}/${top}"
    printf 'stray\n' > "${TREE}/${p}"
    expect "${kit}" fail ".check.unexplained == [\"${p}\"]" "stray ${p}"
    rm -r "${TREE}/${top}"
    [ "${had_claude}" -eq 1 ] || [ "${p}" = "${mirror}/zz-new/n.txt" ] || rmdir "${TREE}/${mirror}/.claude"
    flips=$((flips + 1))
  done
  # The entry directory deleted: absent, of kind entry.
  stash "${entry}"
  expect "${kit}" fail "[.check.absent[] | select(.kind == \"entry\" and .path == \"${entry}\")] | length == 1" "delete entry ${entry}"
  unstash "${entry}"
  flips=$((flips + 1))
  # A declared line for a path that does not exist: a failed declaration.
  cp "${TMP}/${kit}.reasons" "${TMP}/${kit}.reasons.bak"
  printf 'include\t%s/zz-missing.txt\ttest\n' "${mirror}" >> "${TMP}/${kit}.reasons"
  expect "${kit}" fail '[.check.failed_declarations[] | select(.why == "no provider file")] | length == 1' "declared missing path"
  mv "${TMP}/${kit}.reasons.bak" "${TMP}/${kit}.reasons"
  flips=$((flips + 1))
  # A replace line in the module file, and a go.work at the root: unproven.
  cp "${TREE}/go.mod" "${TMP}/go.mod.bak"
  printf '\nreplace example.org/zz => ./zz\n' >> "${TREE}/go.mod"
  expect "${kit}" unproven '.check.unexplained == [] and ([.stoppers[] | select(.cause == "outside-complete-set")] | length > 0)' "replace line"
  cp "${TMP}/go.mod.bak" "${TREE}/go.mod"
  flips=$((flips + 1))
  printf 'go 1.26\n\nuse .\n' > "${TREE}/go.work"
  expect "${kit}" unproven '[.stoppers[] | select(.file == "go.work")] | length == 1' "go.work at the root"
  rm "${TREE}/go.work"
  flips=$((flips + 1))
  # The stated non-flip (R1): a stray non-test Go file in a needed directory
  # is a member of its unit, so the check still passes.
  d="$(nth "${TMP}/needed-all" "${kit}-go")"
  pkg="$(sed -n 's/^package \([A-Za-z0-9_]*\).*/\1/p' "$(find "${TREE}/${d}" -maxdepth 1 -name '*.go' ! -name '*_test.go' | LC_ALL=C sort | head -n 1)" | head -n 1)"
  printf 'package %s\n' "${pkg}" > "${TREE}/${d}/zz_stray.go"
  expect "${kit}" pass '.check.counts.unexplained == 0' "stray non-test Go file in ${d} is proven (R1, not a flip)"
  rm "${TREE}/${d}/zz_stray.go"
  # And a stray Go file in a kept directory that is not needed is not.
  if [ -s "${TMP}/kept-not-needed" ]; then
    d="$(nth "${TMP}/kept-not-needed" "${kit}-go-unneeded")"
    printf 'package x\n' > "${TREE}/${d}/zz_stray.go"
    expect "${kit}" fail ".check.unexplained == [\"${d}/zz_stray.go\"]" "stray Go file in ${d}, not needed"
    rm "${TREE}/${d}/zz_stray.go"
    flips=$((flips + 1))
  fi
  # LX-69a (B4): a stray non-Go file named from the root by a document
  # outside the mirror is proven by a written path, and proven_written grows.
  w="${mirror}/zz-written.txt"
  printf 'w\n' > "${TREE}/${w}"
  mkdir -p "${TREE}/zz-docs"
  printf 'The file %s is named here.\n' "${w}" > "${TREE}/zz-docs/names.md"
  expect "${kit}" pass "([.kept[] | select(.path == \"${w}\" and .reason == \"written path\" and .chain == [{file: \"zz-docs/names.md\", line: 1, kind: \"written path\"}])] | length == 1) and .check.counts.proven_written == 1" "a stray file named by a document is proven by a written path"
  # Deleted: the check reads as before, and the name is in written_missing.
  rm "${TREE}/${w}"
  expect "${kit}" pass "([.written_missing[] | select(.path == \"${w}\" and .file == \"zz-docs/names.md\")] | length == 1) and .check.counts.proven_written == 0" "a named file deleted is written_missing"
  # The naming line removed: unexplained.
  printf 'w\n' > "${TREE}/${w}"
  printf 'nothing\n' > "${TREE}/zz-docs/names.md"
  expect "${kit}" fail ".check.unexplained == [\"${w}\"]" "the naming line removed"
  flips=$((flips + 1))
  # Named only in an excluded file (third_party is excluded): unexplained.
  printf '%s\n' "${w}" > "${TREE}/third_party/zz-list.txt"
  expect "${kit}" fail ".check.unexplained == [\"${w}\"] and (.written_exclude | index(\"third_party\"))" "named only in an excluded file"
  rm -r "${TREE}/${w}" "${TREE}/zz-docs" "${TREE}/third_party/zz-list.txt"
  flips=$((flips + 1))
  # The tree is back to the baseline.
  expect "${kit}" pass '.check.counts.unexplained == 0' "restored"
done
# LX-69a (B2, B1) and LX-70a (X6): the tracked tree with native keep reasons.
mkdir -p "${TMP}/real" "${TMP}/real/tree"
git ls-files -z | rsync -a --from0 --files-from=- . "${TMP}/real/tree/"
for kit in app-kit agentic-kit; do
  mirror="third_party/${kit}"
  reasons="${TMP}/real/${kit}.reasons"
  bash scripts/kit-closure.sh --kit "${kit}" --reasons > "${reasons}" \
    || fail "${kit}: could not read closure reasons"
  bash scripts/kit-needs-check.sh --kit "${kit}" --tree "${TMP}/real/tree" --reasons "${reasons}" \
    --bin "${TMP}/fathom-lang" --out "${TMP}/real" --exposure \
    > "${TMP}/real/${kit}.exposure.json" 2> "${TMP}/real/${kit}.log" \
    || { cat "${TMP}/real/${kit}.log" >&2; fail "${kit}: kit needs check on the tracked tree"; }
  report="${TMP}/real/${kit}.json"
  sizes="${TMP}/real/${kit}.sizes"
  link_count=0
  : > "${sizes}"
  while IFS= read -r -d '' entry; do
    mode="${entry%% *}"
    file="${entry#*$'\t'}"
    case "${mode}" in
      100644|100755) printf '%s\t%s\n' "${file}" "$(wc -c < "${TMP}/real/tree/${file}" | tr -d ' ')" >> "${sizes}" ;;
      120000) link_count=$((link_count + 1)) ;;
      *) fail "${kit}: unsupported tracked mode ${mode} for ${file}" ;;
    esac
  done < <(git ls-files -s -z -- "${mirror}")
  jq -e --argjson links "${link_count}" --rawfile sizes "${sizes}" --rawfile reasons "${reasons}" \
    --slurpfile printed "${TMP}/real/${kit}.exposure.json" '
    def totals_by_class:
      sort_by(.letters) | group_by(.letters) | map({
        letters: .[0].letters,
        files: (map(.files) | add),
        bytes: (map(.bytes) | add)
      });
    (reduce ($sizes | split("\n")[] | select(length > 0) | split("\t")) as $row
      ({}; .[$row[0]] = ($row[1] | tonumber))) as $bytes_by_path
    | (reduce ($reasons | split("\n")[] | select(length > 0) | split("\t")) as $row
      ({}; .[$row[1]] += [$row[0]])) as $letters_by_path
    | ([.check.declared[] | .path as $path | {
        letters: ($letters_by_path[$path] | unique),
        files: 1,
        bytes: $bytes_by_path[$path]
      }] | totals_by_class) as $expected
    | ([.exposure.declared_by_reason[] | {
        letters: ([.reason | scan("(^kit-closure\\.sh: |; )([a-e]|include) \\(") | .[1]] | unique),
        files, bytes
      }] | totals_by_class) as $actual
    | $printed == [[{provider, exposure}]]
    and .exposure.totals.files == ($bytes_by_path | length)
    and .exposure.totals.bytes == ($bytes_by_path | [.[]] | add // 0)
    and .exposure.totals.symlinks == $links
    and .exposure.totals.files == .check.counts.files
    and .exposure.totals.symlinks == .check.counts.symlinks
    and ([.exposure.totals.by_proof[] | select(.proof != "declared" and .proof != "unexplained") | .files] | add // 0) == .check.counts.proven
    and ([.exposure.totals.by_proof[] | select(.proof == "declared") | .files] | add // 0) == .check.counts.declared
    and ([.exposure.totals.by_proof[] | select(.proof == "unexplained") | .files] | add // 0) == .check.counts.unexplained
    and $actual == $expected
  ' "${report}" >/dev/null || fail "${kit}: exposure disagrees with git modes, wc, check counts or native declaration reasons"
  ok "${kit} X6: exposure matches git modes, wc, check counts and native declaration reasons"
  # LX-69g: the declared count is pinned, and a difference names the files.
  n="$(jq -r '.check.counts.declared' "${report}")"
  want="$(declared_count "${kit}")"
  [ "${n}" -eq "${want}" ] \
    || { jq -r '.check.declared[].path' "${report}" >&2; fail "${kit}: ${n} files declared, want ${want} (LX-69g): the declared files are listed above; change the pin with the reading"; }
  ok "${kit} LX-69g: ${n} files declared"
  red="$(jq -r '[.kept[] | select(.reason == "written path") | .path] as $w | [.check.redundant_declarations[] | select(.path as $p | $w | index($p)) | .path] | .[]' "${report}")"
  n="$(printf '%s' "${red}" | grep -c . || true)"
  want="$(written_redundant "${kit}")"
  [ "${n}" -eq "${want}" ] \
    || { printf '%s\n' "${red}" >&2; fail "${kit}: ${n} declarations redundant by a written path, want ${want} (bar B2)"; }
  ok "${kit} B2: ${n} declarations redundant by a written path"
  # B1: every written keep is a regular non-Go mirror file, and its chain's
  # line holds the path.
  chains=0
  while IFS=$'\t' read -r p f l; do
    case "${p}" in third_party/"${kit}"/*) ;; *) fail "${kit} B1: ${p} kept outside the mirror" ;; esac
    case "${p}" in *.go) fail "${kit} B1: a Go file kept by a written path: ${p}" ;; esac
    [ -f "${p}" ] && [ ! -L "${p}" ] || fail "${kit} B1: ${p} is not a regular file"
    sed -n "${l}p" "${f}" | grep -qF "${p}" || fail "${kit} B1: ${f}:${l} does not hold ${p}"
    chains=$((chains + 1))
  done < <(jq -r '.kept[] | select(.reason == "written path") | [.path, .chain[0].file, (.chain[0].line | tostring)] | @tsv' "${report}")
  [ "${chains}" -ge "${want}" ] || fail "${kit} B1: ${chains} written chains re-read"
  ok "${kit} B1: ${chains} written chains re-read"
done
[ "${flips}" -ge 20 ] || fail "${flips} mutations flipped pass, want at least 20"
echo "kit-needs-check_test: ${pass} checks passed, ${flips} mutations flipped pass, in $(( $(date +%s) - start ))s"
