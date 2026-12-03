#!/usr/bin/env bash
#
# kit-closure_test.sh — shell-level test for scripts/kit-closure.sh (DS-4, DS-5).
#
# Builds a throwaway consumer module (a git repo laid out like fathom, with a
# small third_party/app-kit mirror) under a temp dir and asserts the computed
# closure: the packages the consumer and the mirror's cmd/appkit reach, their
# go:embed targets, a test-only import, the non-Go paths the consumer names,
# the root files and fathom-pack/; never an unused package, a test file or a
# data directory nobody names. Then the modes: --write/--prune/--check agree,
# and --check fails on a stray file, a stale manifest and a dangling reference.
# Then a second consumer with an agentic-kit mirror (--kit agentic-kit): its
# command, read-by-path test files and schemas, cited and renamed names, a
# scope, fixture exclusions, the include list's limits and the symlink rule.
#
# Usage:
#   bash scripts/kit-closure_test.sh

set -euo pipefail
# A git hook exports GIT_DIR to its children: scrub it so this test's scratch repositories
# never write the pushing repository's index (O48, O1505).
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

fail() {
  echo "FAIL: $1" >&2
  exit 1
}

pass=0
ok() {
  pass=$((pass + 1))
  echo "ok — $1"
}

TMP=$(mktemp -d)
trap 'rm -rf "${TMP}"' EXIT

C="${TMP}/consumer"
# The mirror prefix is spelled through a variable: kit-closure.sh reads every
# non-Go file of the real repository, this one included, for mirror paths.
KP="third_party/app-kit"
K="${C}/${KP}"
M=example.com/consumer
mkdir -p "${C}/scripts" "${C}/cmd/app" "${C}/docs" \
  "${K}/ui/card" "${K}/ui/unused" "${K}/ui/helper" "${K}/internal/tw" "${K}/cmd/appkit" \
  "${K}/data/assets" "${K}/docs" "${K}/fathom-pack/layers" "${K}/cue/tokens"
cp "${SCRIPT_DIR}/kit-closure.sh" "${C}/scripts/kit-closure.sh"
printf 'module %s\n\ngo 1.26\n' "${M}" > "${C}/go.mod"

# The consumer imports ui/card; its test imports ui/helper.
printf 'package main\n\nimport _ "%s/%s/ui/card"\n\nfunc main() {}\n' "${M}" "${KP}" > "${C}/cmd/app/main.go"
printf 'package main\n\nimport (\n\t"testing"\n\n\t_ "%s/%s/ui/helper"\n)\n\nfunc TestX(t *testing.T) {}\n' "${M}" "${KP}" > "${C}/cmd/app/main_test.go"
# A doc names one non-Go mirror file, a glob and a renamed name.
printf 'Tokens: %s/cue/tokens/kit.cue; sources %s/ui/card/*.go.\nOld pin: %s/go.mod.\n' "${KP}" "${KP}" "${KP}" > "${C}/docs/notes.md"

# ui/card embeds a stylesheet; its test file must not be kept.
printf 'package card\n\nimport _ "embed"\n\n//go:embed card.css\nvar CSS string\n' > "${K}/ui/card/card.go"
printf '.card{}\n' > "${K}/ui/card/card.css"
printf 'package card\n\nimport "testing"\n\nfunc TestCard(t *testing.T) {}\n' > "${K}/ui/card/card_test.go"
printf 'package card\n' > "${K}/ui/card/card_windows.go"
printf 'package helper\n' > "${K}/ui/helper/helper.go"
printf 'package unused\n' > "${K}/ui/unused/unused.go"
printf 'package tw\n' > "${K}/internal/tw/tw.go"
printf 'package main\n\nimport _ "%s/%s/internal/tw"\n\nfunc main() {}\n' "${M}" "${KP}" > "${K}/cmd/appkit/main.go"
printf '{}\n' > "${K}/data/assets/manifest.json"
printf '# docs\n' > "${K}/docs/guide.md"
printf 'tokens: {}\n' > "${K}/cue/tokens/kit.cue"
printf 'pack\n' > "${K}/fathom-pack/layers/a.cue"
for f in AGENTS.md CLAUDE.md LICENSE.md README.md ROADMAP.md; do printf '%s\n' "${f}" > "${K}/${f}"; done
printf 'module github.com/geoffmilleraz/app-kit\n' > "${K}/go.mod.upstream"
printf '\n' > "${K}/go.sum.upstream"
printf '0123456789abcdef0123456789abcdef01234567\n' > "${K}/.vendor-commit"

printf 'workspace/\n' > "${C}/.gitignore"
( cd "${C}" && git init -q && git add -A )

run() { ( cd "${C}" && GOWORK=off bash scripts/kit-closure.sh "$@" ) > "${TMP}/out" 2> "${TMP}/err"; }

run || fail "print mode failed: $(cat "${TMP}/err")"
for f in .vendor-commit AGENTS.md CLAUDE.md LICENSE.md README.md cmd/appkit/main.go cue/tokens/kit.cue fathom-pack/layers/a.cue go.mod.upstream go.sum.upstream internal/tw/tw.go ui/card/card.css ui/card/card.go ui/card/card_test.go ui/card/card_windows.go ui/helper/helper.go; do
  printf '%s/%s\n' "${KP}" "${f}"
done > "${TMP}/want"
diff "${TMP}/want" "${TMP}/out" > "${TMP}/d" || fail "computed closure differs (< want, > got): $(cat "${TMP}/d")"
ok "closure: imported, test-imported and cmd/appkit packages, embeds, every-GOOS files, named paths, root files; a glob keeps the test file it names"

# card_test.go is kept only because the doc's glob names it; without the glob it goes.
printf 'Tokens: %s/cue/tokens/kit.cue.\n' "${KP}" > "${C}/docs/notes.md"
run || fail "print mode failed: $(cat "${TMP}/err")"
grep -q 'card_test.go' "${TMP}/out" && fail "a test file nobody names is in the closure"
ok "a package's test files are not its build closure"

run --check && fail "--check passed with no manifest"
grep -q 'missing' "${TMP}/err" || fail "--check without a manifest should say it is missing"
ok "--check without a manifest fails"

run --write || fail "--write failed: $(cat "${TMP}/err")"
run --check && fail "--check passed while the mirror holds files outside the manifest"
grep -q -- '--prune' "${TMP}/err" || fail "a stray-file failure should say run --prune"
ok "--check fails while the mirror holds unlisted files"

run --prune || fail "--prune failed: $(cat "${TMP}/err")"
[ ! -e "${K}/data" ] && [ ! -e "${K}/docs" ] && [ ! -e "${K}/ui/unused" ] && [ ! -e "${K}/ROADMAP.md" ] \
  || fail "--prune left an unlisted path"
run --check || fail "--check failed after --write and --prune: $(cat "${TMP}/err")"
ok "--prune removes data, docs, an unused package and narrative files; --check then passes"

printf 'x\n' > "${K}/ui/card/stray.txt"
run --check && fail "--check passed with a stray file in the mirror"
rm "${K}/ui/card/stray.txt"
ok "--check fails on a stray mirror file"

printf '%s/ui/card/card.go\n' "${KP}" >> "${C}/third_party/app-kit.keep"
LC_ALL=C sort -o "${C}/third_party/app-kit.keep" "${C}/third_party/app-kit.keep"
printf '%s/zzz.txt\n' "${KP}" >> "${C}/third_party/app-kit.keep"
run --check && fail "--check passed with a stale manifest"
grep -q 'differs from the computed closure' "${TMP}/err" || fail "a stale manifest should say it differs"
run --write || fail "--write failed"
ok "--check fails on a stale manifest"

printf 'See %s/docs/guide.md.\n' "${KP}" >> "${C}/docs/notes.md"
run --check && fail "--check passed while a doc names a pruned path"
grep -q 'docs/guide.md' "${TMP}/err" || fail "a dangling reference should be named"
ok "--check fails when a doc names a path the mirror does not hold"

# ─── agentic-kit (DS-5): the same script, per-kit sources ───────────────────
# A second consumer laid out like fathom for the agentic-kit mirror: its
# internal/decide imports the kit's decision package and one adapter, and the
# readers TEST_READS names exist; the mirror holds a command fathom runs
# (cmd/release-notes), the files those readers read, an include-listed
# directory, the .agents/skills symlink, the renamed root files, and what the
# closure must drop.
A="${TMP}/agentic"
AKP="third_party/agentic-kit"
AK="${A}/${AKP}"
AM=example.com/agentic
mkdir -p "${A}/scripts" "${A}/internal/decide" "${A}/internal/semantic" "${A}/schema/labs" "${A}/docs" "${A}/testdata" \
  "${AK}/foundations/decision/llm" "${AK}/foundations/decision/decisiontest" "${AK}/foundations/decision/unused" \
  "${AK}/foundations/evidence/evidence-producer" "${AK}/foundations/quality/scenario-bank" \
  "${AK}/cmd/release-notes" "${AK}/cmd/other" "${AK}/docs/project-intent" "${AK}/.claude/skills/rel" \
  "${AK}/.agents" "${AK}/fathom-pack/scripts"
cp "${SCRIPT_DIR}/kit-closure.sh" "${A}/scripts/kit-closure.sh"
printf 'module %s\n\ngo 1.26\n' "${AM}" > "${A}/go.mod"
printf 'package decide\n\nimport (\n\t_ "%s/%s/foundations/decision"\n\t_ "%s/%s/foundations/decision/llm"\n)\n' "${AM}" "${AKP}" "${AM}" "${AKP}" > "${A}/internal/decide/decide.go"
printf 'package decide\n' > "${A}/internal/decide/hexagonal_test.go"
printf 'package semantic\n' > "${A}/internal/semantic/producers_test.go"
printf 'package labs\n' > "${A}/schema/labs/schema_test.go"
printf 'package decision\n' > "${AK}/foundations/decision/decision.go"
# The decision package's test imports decisiontest: kept for go mod tidy.
printf 'package decision\n\nimport _ "%s/%s/foundations/decision/decisiontest"\n' "${AM}" "${AKP}" > "${AK}/foundations/decision/decision_test.go"
printf 'package llm\n\nimport _ "%s/%s/foundations/decision"\n' "${AM}" "${AKP}" > "${AK}/foundations/decision/llm/llm.go"
printf 'package llm\n' > "${AK}/foundations/decision/llm/llm_test.go"
printf 'package decisiontest\n' > "${AK}/foundations/decision/decisiontest/dt.go"
printf 'package decisiontest\n' > "${AK}/foundations/decision/decisiontest/dt_test.go"
printf 'package unused\n' > "${AK}/foundations/decision/unused/u.go"
printf 'package unused\n' > "${AK}/foundations/decision/unused/u_test.go"
printf 'x: 1\n' > "${AK}/foundations/evidence/evidence-producer/schema.cue"
printf 'x: 1\n' > "${AK}/foundations/quality/scenario-bank/schema.cue"
printf 'package main\n\nfunc main() {}\n' > "${AK}/cmd/release-notes/main.go"
printf 'package main\n\nfunc main() {}\n' > "${AK}/cmd/other/main.go"
printf '# changes\n' > "${AK}/docs/project-intent/changes.md"
printf '# operating\n' > "${AK}/docs/project-intent/operating.md"
printf '# catalog\n' > "${AK}/docs/catalog.md"
printf '# skill\n' > "${AK}/.claude/skills/rel/SKILL.md"
ln -s ../.claude/skills "${AK}/.agents/skills"
printf 'pack\n' > "${AK}/fathom-pack/scripts/push-check.sh"
for f in AGENTS.md LICENSE.md README.md TRACKING.md; do printf '%s\n' "${f}" > "${AK}/${f}"; done
printf 'module github.com/geoffmilleraz/agentic-kit\n' > "${AK}/go.mod.upstream"
printf 'go 1.26\n\nuse .\n' > "${AK}/go.work.upstream"
printf '\n' > "${AK}/go.work.sum.upstream"
printf '0123456789abcdef0123456789abcdef01234567\n' > "${AK}/.vendor-commit"
# Examples nobody names: the closure drops them (and so keeps under half).
mkdir -p "${AK}/examples"
for i in $(seq 1 15); do printf '%s\n' "${i}" > "${AK}/examples/e${i}.md"; done
# The repository's prose: a skill by name, the license by its old name, a
# renamed root file, a scope over the mirror root; fixtures name paths the
# mirror never holds.
printf 'Release: %s/.claude/skills/rel/SKILL.md. License: %s/LICENSE. Pin: %s/go.mod. Scope: %s/**.\n' "${AKP}" "${AKP}" "${AKP}" "${AKP}" > "${A}/docs/notes.md"
printf '%s/not-in-the-mirror.txt\n' "${AKP}" > "${A}/testdata/names.txt"
printf '# %s/fixture-only.go\n' "${AKP}" > "${A}/scripts/vendor-check_test.sh"
printf 'docs/project-intent/\tthe practice the router sends readers to\n' > "${A}/third_party/agentic-kit.include"
printf 'workspace/\n' > "${A}/.gitignore"
( cd "${A}" && git init -q && git add -A )

arun() { ( cd "${A}" && GOWORK=off bash scripts/kit-closure.sh --kit agentic-kit "$@" ) > "${TMP}/out" 2> "${TMP}/err"; }

arun || fail "agentic-kit print mode failed: $(cat "${TMP}/err")"
for f in .claude/skills/rel/SKILL.md .vendor-commit AGENTS.md LICENSE.md README.md cmd/release-notes/main.go \
  docs/project-intent/changes.md docs/project-intent/operating.md fathom-pack/scripts/push-check.sh \
  foundations/decision/decision.go foundations/decision/decision_test.go foundations/decision/decisiontest/dt.go \
  foundations/decision/llm/llm.go foundations/decision/llm/llm_test.go \
  foundations/evidence/evidence-producer/schema.cue foundations/quality/scenario-bank/schema.cue \
  go.mod.upstream go.work.sum.upstream go.work.upstream; do
  printf '%s/%s\n' "${AKP}" "${f}"
done | LC_ALL=C sort > "${TMP}/want"
diff "${TMP}/want" "${TMP}/out" > "${TMP}/d" || fail "agentic-kit closure differs (< want, > got): $(cat "${TMP}/d")"
ok "agentic-kit: fathom's packages, cmd/release-notes, a named skill, the renamed root files, the read-by-path tests and schemas, a package a kept test imports, the include list; a scope, a cited old name and fixture names keep nothing"

arun --count || fail "agentic-kit --count failed: $(cat "${TMP}/err")"
grep -q 'closure keeps: 19' "${TMP}/out" && grep -q 'keep .agents/skills -> .claude/skills' "${TMP}/out" && grep -q 'verdict: under half' "${TMP}/out" \
  || fail "agentic-kit --count reading is wrong: $(cat "${TMP}/out")"
[ ! -e "${A}/third_party/agentic-kit.keep" ] && [ -e "${AK}/TRACKING.md" ] || fail "--count wrote or pruned"
ok "--count reports the closure, the kept symlink and the verdict, and writes and prunes nothing"

arun --write || fail "agentic-kit --write failed: $(cat "${TMP}/err")"
arun --prune || fail "agentic-kit --prune failed: $(cat "${TMP}/err")"
[ ! -e "${AK}/TRACKING.md" ] && [ ! -e "${AK}/examples" ] && [ ! -e "${AK}/cmd/other" ] && [ ! -e "${AK}/docs/catalog.md" ] \
  && [ ! -e "${AK}/foundations/decision/unused" ] && [ ! -e "${AK}/foundations/decision/decisiontest/dt_test.go" ] \
  || fail "agentic-kit --prune left an unlisted path"
[ -L "${AK}/.agents/skills" ] || fail "--prune removed the symlink whose target keeps a file"
arun --check || fail "agentic-kit --check failed after --write and --prune: $(cat "${TMP}/err")"
( cd "${A}" && GOWORK=off bash scripts/kit-closure.sh --check ) > /dev/null 2>&1 && fail "the default kit is not app-kit"
ok "agentic-kit --write, --prune and --check agree; the symlink stays; the default kit is still app-kit"

printf 'Release: see the changelog. License: %s/LICENSE.\n' "${AKP}" > "${A}/docs/notes.md"
arun --write || fail "agentic-kit --write failed: $(cat "${TMP}/err")"
arun --check && fail "--check passed with a symlink whose target keeps no file"
grep -q '.agents/skills' "${TMP}/err" || fail "a dangling symlink should be named"
arun --prune || fail "agentic-kit --prune failed"
[ ! -L "${AK}/.agents/skills" ] || fail "--prune kept a symlink whose target keeps no file"
arun --check || fail "agentic-kit --check failed after the symlink prune: $(cat "${TMP}/err")"
ok "a symlink whose target keeps no file fails --check and --prune removes it"

INC="${A}/third_party/agentic-kit.include"
printf 'docs/nothing-here\tno such directory\n' >> "${INC}"
arun && fail "an include line matching nothing passed"
grep -q 'matches nothing' "${TMP}/err" || fail "an empty include line should say it matches nothing"
printf 'docs/project-intent/\tthe practice\n*\tthe root\n' > "${INC}"
arun && fail "an include line over the mirror root passed"
grep -q 'mirror root' "${TMP}/err" || fail "a root include line should be named"
mkdir -p "${AK}/docs/big"
for i in $(seq 1 51); do printf '%s\n' "${i}" > "${AK}/docs/big/f${i}.md"; done
printf 'docs/big\ttoo many\n' > "${INC}"
arun && fail "an include line matching 51 files passed"
grep -q 'more than 50' "${TMP}/err" || fail "a wide include line should say it matches more than 50"
printf 'docs/big\n' > "${INC}"
arun && fail "an include line with no reason passed"
ok "an include line fails when it matches nothing, covers the mirror root, matches more than 50 files or carries no reason"

echo ""
echo "kit-closure_test.sh: ${pass}/${pass} checks passed"
