#!/usr/bin/env bash
#
# kit-needs-check.sh — the second reading of each kit mirror (LX-68, ADR-120
# addendum; docs/design/minimal-vendoring.md step 4): `fathom-lang needs
# -check` on the reduced mirror as it is, beside scripts/kit-closure.sh.
#
# For each kit it:
#   1. groups the lines of `kit-closure.sh --kit K --reasons` by path: a path
#      whose every reason is (a) or (b) (fathom's package closure, a command
#      fathom runs out of the mirror), and a path with any reason among (c),
#      (d), (e) or include;
#   2. writes the second group to a scratch declared file, the reasons joined
#      as the reason;
#   3. runs `fathom-lang needs -root <scratch> -provider third_party/K
#      -entry third_party/K/<cmd> -check -declared <file> -written
#      -written-exclude ...` on a scratch copy of the tracked tree (an
#      untracked go.work and the ignored workspace/ are not read), <cmd>
#      being the command kit-closure.sh's CMDS names; the exclusions are
#      third_party and the kit's SCAN_EXCLUDE pathspecs of kit-closure.sh,
#      a `**/testdata/**` pathspec expanded to the outermost directories
#      named testdata outside third_party (-written-exclude takes paths);
#   4. fails unless the verdict is pass, printing the unexplained and absent
#      lists when it is not, and fails unless at least one path is kept only
#      for a or b and the check's proven count is at least that many: a
#      reading where the view proves nothing it is required to prove is no
#      second reading. It prints proven_written and the declarations a
#      written path makes redundant (LX-69a): every (c) path stays declared,
#      and the declared file shrinks only when relative spellings land.
#
# What stays independent: the view's proof, without a toolchain, of every
# file kept only for reason a or b, and absent under the any-tag rule; and,
# under -written, of each non-Go file a file outside the mirror names from
# the root (a name, not a use). Files with reasons c, d, e or include are
# otherwise trusted from kit-closure.sh: for them the check says only that
# they exist. It writes, deletes and copies nothing
# in the repository; kit-closure.sh is not changed.
#
# Usage:
#   bash scripts/kit-needs-check.sh [--kit app-kit|agentic-kit] [--exposure]
# --exposure prints a JSON array of both kits' exposure reports.
# Test seams (scripts/kit-needs-check_test.sh): --tree DIR reads an existing
# scratch copy, --reasons FILE takes step 1's input from FILE, --bin PATH
# runs a built fathom-lang, --out DIR keeps each report as DIR/<kit>.json.

set -euo pipefail
# A git hook exports GIT_DIR to its children: scrub it so git below reads
# this repository, not the pushing one (O48, O1505).
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd -P)"
cd "${REPO_ROOT}"

fail() {
  echo "kit-needs-check: $*" >&2
  exit 1
}
usage() {
  echo "kit-needs-check: usage: kit-needs-check.sh [--kit app-kit|agentic-kit] [--exposure] [--tree DIR] [--reasons FILE] [--bin PATH] [--out DIR]" >&2
  exit 2
}

kits=(app-kit agentic-kit)
tree=""
reasons=""
bin=""
out=""
exposure_args=()
summary_fd=1
while [ "$#" -gt 0 ]; do
  case "$1" in
    --kit) [ "$#" -ge 2 ] || usage; kits=("$2"); shift ;;
    --tree) [ "$#" -ge 2 ] || usage; tree="$2"; shift ;;
    --reasons) [ "$#" -ge 2 ] || usage; reasons="$2"; shift ;;
    --bin) [ "$#" -ge 2 ] || usage; bin="$2"; shift ;;
    --out) [ "$#" -ge 2 ] || usage; out="$2"; shift ;;
    --exposure) exposure_args=(-exposure); summary_fd=2 ;;
    *) usage ;;
  esac
  shift
done
for k in "${kits[@]}"; do
  case "${k}" in app-kit|agentic-kit) ;; *) usage ;; esac
done
[ -z "${reasons}" ] || [ "${#kits[@]}" -eq 1 ] || fail "--reasons reads one kit: name it with --kit"

# Scratch outside the module (as clean-clone-check.sh), so no go command and
# no reference scan of the repository walks it.
WORK="$(mktemp -d "${TMPDIR:-/tmp}/kit-needs-check.XXXXXX")"
trap 'rm -rf "${WORK}"' EXIT

# cmd_of <kit>: the command kit-closure.sh's CMDS names for the kit (b).
cmd_of() {
  local c
  c="$(awk -v k="  $1)" '$0 == k { f = 1; next } f && /CMDS=\(/ { sub(/.*CMDS=\(/, ""); sub(/\).*/, ""); print; exit }' scripts/kit-closure.sh)"
  [ -n "${c}" ] && [[ "${c}" != *" "* ]] || fail "kit-closure.sh names no single command for $1 (CMDS)"
  printf '%s\n' "${c}"
}

# excludes_of <kit> <tree>: the -written-exclude paths, one per line:
# third_party and the kit's SCAN_EXCLUDE pathspecs; **/testdata/** becomes
# each outermost directory named testdata of the tree outside third_party.
excludes_of() {
  local e
  printf 'third_party\n'
  awk -v k="  $1)" '$0 == k { f = 1; next } f && /SCAN_EXCLUDE=\(\)/ { exit } f && /SCAN_EXCLUDE=\(/ { s = 1; next } s && /^ *\)/ { exit } s { sub(/^ *"/, ""); sub(/\|.*/, ""); print }' scripts/kit-closure.sh \
    | while IFS= read -r e; do
      case "${e}" in
        '**/testdata/**')
          (cd "$2" && find . -path ./third_party -prune -o -type d -name testdata -print -prune) | sed 's|^\./||' ;;
        *'*'* | *'?'* | *'['*) fail "kit-closure.sh SCAN_EXCLUDE ${e}: a pattern -written-exclude cannot take" ;;
        *) printf '%s\n' "${e}" ;;
      esac
    done
}

# Step 1, both kits side by side (each repeats the five-platform listing),
# while the view is built and the tracked tree copied.
pids=()
for k in "${kits[@]}"; do
  if [ -n "${reasons}" ]; then
    cp "${reasons}" "${WORK}/${k}.reasons"
  else
    bash scripts/kit-closure.sh --kit "${k}" --reasons > "${WORK}/${k}.reasons" 2> "${WORK}/${k}.reasons.err" &
    pids+=("$!")
  fi
done
build=""
if [ -z "${bin}" ]; then
  bin="${WORK}/fathom-lang"
  GOWORK=off go build -o "${bin}" ./cmd/fathom-lang > "${WORK}/build.err" 2>&1 &
  build="$!"
fi
if [ -z "${tree}" ]; then
  tree="${WORK}/tree"
  mkdir -p "${tree}"
  git ls-files -z | while IFS= read -r -d '' f; do [ -e "${f}" ] || [ -L "${f}" ] && printf '%s\0' "${f}"; done > "${WORK}/tracked"
  rsync -a --from0 --files-from="${WORK}/tracked" . "${tree}/"
fi
if [ -n "${build}" ]; then
  wait "${build}" || { cat "${WORK}/build.err" >&2; fail "go build ./cmd/fathom-lang failed"; }
fi
for p in ${pids[@]+"${pids[@]}"}; do
  wait "${p}" || { cat "${WORK}"/*.reasons.err >&2; fail "kit-closure.sh --reasons failed"; }
done

rc=0
reports=()
for k in "${kits[@]}"; do
  mirror="third_party/${k}"
  cmd="$(cmd_of "${k}")"
  # Step 2: a path whose every reason is a or b is the view's to prove; any
  # other reason declares it, the reasons joined as the reason.
  awk -F'\t' '
    { if (!($2 in seen)) { order[n++] = $2; seen[$2] = 1 }
      if ($1 != "a" && $1 != "b") other[$2] = 1
      r = $1 " (" $3 ")"
      if (index("; " why[$2] "; ", "; " r "; ") == 0) why[$2] = (why[$2] == "" ? r : why[$2] "; " r) }
    END { for (i = 0; i < n; i++) { p = order[i]; if (p in other) printf "%s\tkit-closure.sh: %s\n", p, why[p] } }
  ' "${WORK}/${k}.reasons" | LC_ALL=C sort > "${WORK}/${k}.declared"
  # Step 3.
  report="${WORK}/${k}.json"
  reports+=("${report}")
  excludes_of "${k}" "${tree}" | LC_ALL=C sort -u > "${WORK}/${k}.exclude"
  exclude_args=()
  while IFS= read -r e; do exclude_args+=(-written-exclude "${e}"); done < "${WORK}/${k}.exclude"
  set +e
  "${bin}" needs -root "${tree}" -provider "${mirror}" -entry "${mirror}/${cmd}" -check -declared "${WORK}/${k}.declared" \
    -written "${exclude_args[@]}" ${exposure_args[@]+"${exposure_args[@]}"} > "${report}" 2> "${WORK}/${k}.err"
  code=$?
  set -e
  [ -z "${out}" ] || cp "${report}" "${out}/${k}.json"
  if [ "${code}" -eq 2 ] || ! jq -e '.check' "${report}" > /dev/null 2>&1; then
    cat "${WORK}/${k}.err" >&2
    fail "${k}: needs -check did not run (exit ${code})"
  fi
  # Step 4.
  verdict="$(jq -r '.check.verdict' "${report}")"
  counts="$(jq -r '.check.counts | "files \(.files), symlinks \(.symlinks), proven \(.proven) (written \(.proven_written)), declared \(.declared) (Go \(.declared_go)), redundant \(.redundant), unexplained \(.unexplained), absent \(.absent), failed declarations \(.failed_declarations)"' "${report}")"
  # LX-69a: the declarations a written path makes redundant.
  written="$(jq -r '[.kept[] | select(.reason == "written path") | .path] as $w | [.check.redundant_declarations[] | select(.path as $p | $w | index($p))] | length' "${report}")"
  ab="$(awk -F'\t' '$1 == "a" || $1 == "b" { print $2 }' "${WORK}/${k}.reasons" | LC_ALL=C sort -u | LC_ALL=C comm -23 - <(cut -f1 "${WORK}/${k}.declared") | wc -l | tr -d ' ')"
  proven="$(jq -r '.check.counts | .proven - .proven_written' "${report}")"
  if [ "${verdict}" = "pass" ] && [ "${code}" -eq 0 ]; then
    if [ "${ab}" -ge 1 ] && [ "${proven}" -ge "${ab}" ]; then
      echo "kit-needs-check: ${mirror} passes: ${counts}; ${ab} kept only for a or b; ${written} declarations redundant by a written path" >&"${summary_fd}"
      continue
    fi
    rc=1
    echo "kit-needs-check: ${mirror} reads pass but proves too little: ${ab} kept only for a or b (want at least 1), proven excluding written paths ${proven} (want at least ${ab})" >&2
    continue
  fi
  rc=1
  echo "kit-needs-check: ${mirror} reads ${verdict} (exit ${code}): ${counts}" >&2
  jq -r '.stoppers[] | "  stopper \(.cause) \(.file):\(.line) \(.detail // "")"' "${report}" >&2
  jq -r '.check.unexplained[] | "  unexplained \(.)"' "${report}" >&2
  jq -r '.check.absent[] | "  absent \(.path) (\(.kind) at \(.file):\(.line))"' "${report}" >&2
  jq -r '.check.failed_declarations[] | "  failed declaration line \(.line) \(.path): \(.why)"' "${report}" >&2
done
if [ "${summary_fd}" -eq 2 ]; then
  jq --slurp 'map({provider, exposure})' "${reports[@]}"
fi
exit "${rc}"
