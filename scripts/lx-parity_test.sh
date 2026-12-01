#!/usr/bin/env bash
# Exercise the normal gate, pre-push ordering and artifact command in local fixtures.
set -euo pipefail
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
scratch="$(mktemp -d "${TMPDIR:-/tmp}/fathom-lx-parity.XXXXXX")"
trap 'rm -rf "$scratch"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
export GOWORK=off

want_failure() {
  local pattern="$1"
  shift
  if "$@" >"$scratch/out" 2>&1; then
    echo "expected failure containing: $pattern" >&2
    return 1
  fi
  grep -F "$pattern" "$scratch/out" || { cat "$scratch/out" >&2; return 1; }
}

git init -q --bare "$scratch/remote.git"
git init -q -b main "$scratch/work"
cd "$scratch/work"
git remote add origin "$scratch/remote.git"
printf '## [0.26.0] — 2026-01-01\n' > CHANGELOG.md
git add CHANGELOG.md
git commit -qm pre-library
git tag v0.26.0
git push -q origin main v0.26.0

mkdir -p pkg/lang
cat >pkg/lang/capabilities.json <<'JSON'
{"facts":["check"],"dialects":{"other":[{"name":"check","state":"unmeasured","coverage":{"numerator":1,"denominator":5,"share":0.2}}]}}
JSON
printf '## [0.27.0] — 2026-02-01\n## [0.26.0] — 2026-01-01\n' > CHANGELOG.md
git add .
git commit -qm 'historical draft observation'
git tag -am synthetic v0.27.0
git push -q origin main v0.27.0

# Generate a fixed synthetic matrix so future debt closures on main do not
# change this release regression fixture.
(cd "$root" && go test ./internal/langcapgen -run '^TestWriteReleaseFixture$' -args -release-fixture "$scratch/work")
mkdir -p scripts/lib internal/langcapgen/check
cp "$root/go.mod" "$root/go.sum" .
cp "$root/internal/langcapgen/"*.go internal/langcapgen/
cp "$root/internal/langcapgen/check/main.go" internal/langcapgen/check/
cp "$root/scripts/prepush-refs.sh" "$root/scripts/fathom-go.sh" scripts/
cp "$root/scripts/lib/build-cache.sh" scripts/lib/
cp "$root/Taskfile.yml" .
printf '## [0.28.0] — 2026-03-01\n## [0.27.0] — 2026-02-01\n## [0.26.0] — 2026-01-01\n' > CHANGELOG.md
git add .
git commit -qm candidate
git tag -am synthetic v0.28.0
git push -q origin main
candidate=$(git rev-parse HEAD)
task lx-parity | grep -F '1 exact unmeasured pairs recorded'
debt=docs/bench/readings/library-excellence/lx-2-debt.json
printf '[]\n' > "$debt"
want_failure 'c/check: unlisted unmeasured pair' task lx-parity
git restore "$debt"

workflow="$root/.github/workflows/release.yml"
artifact_check=$(awk '
  /name: Check the tagged library release record/ { step=1; next }
  step && /^        run:/ {
    sub(/^        run: /, "")
    if ($0 != "|") { print; exit }
    body=1; next
  }
  body && /^          / { sub(/^          /, ""); print; next }
  body { exit }
' "$workflow")
[ -n "$artifact_check" ]
mkdir -p "$scratch/actions/lx-release-checker/internal"
cp -R "$root/internal/langcapgen" "$scratch/actions/lx-release-checker/internal/"
cp "$root/go.mod" "$root/go.sum" "$scratch/actions/lx-release-checker/"
artifact() {
  TAG="${1:-v0.28.0}" GITHUB_WORKSPACE="$scratch/actions" RUNNER_TEMP="$scratch" bash -ec "$artifact_check"
}
want_failure 'local target does not match the remote release tag' artifact

# Use the real verify prefix, ending at the tag-only shortcut. A stub marks
# entry into normal verification so this test cannot start the full gate.
hook=.git/hooks/pre-push
{
  printf '#!/bin/sh\n'
  sed -n '/^    verify:$/,/^        mkdir -p workspace\/tmp$/{/^    verify:$/d;/^        mkdir -p workspace\/tmp$/d;s/^        //p;}' "$root/lefthook.yml" |
    sed 's/"{1}"/"$1"/g'
  printf 'touch "%s/full-gate"\n' "$scratch"
} > "$hook"
chmod +x "$hook"

# The branch verify prefix must tolerate the old fixture layout. A release
# destination (even a branch-to-tag refspec) must require the helper.
mkdir "$scratch/no-helper"
cp "$hook" "$scratch/no-helper/hook"
branch_ref=$(printf 'refs/heads/main %s refs/heads/main %040d\n' "$candidate" 0)
short_tag_ref=$(printf 'refs/tags/v1 %s refs/tags/v1 %040d\n' "$candidate" 0)
tag_ref=$(printf 'refs/heads/main %s refs/tags/v0.28.0 %040d\n' "$candidate" 0)
failures=0
probe() {
  if ! "$@"; then
    printf 'failed fixture: %s\n' "$1" >&2
    failures=$((failures + 1))
  fi
}
branch_without_helper() {
  rm -f "$scratch/full-gate"
  (cd "$scratch/no-helper" && ./hook origin <<< "$1") && test -e "$scratch/full-gate"
}
probe branch_without_helper "$branch_ref"
probe branch_without_helper "$short_tag_ref"$'\n'"$branch_ref"
rm -f "$scratch/full-gate"
(cd "$scratch/no-helper" && want_failure 'scripts/prepush-refs.sh' ./hook origin <<< "$tag_ref")

# An advertised historical checkout predates the checker and has no library.
git worktree add -q --detach "$scratch/old" v0.26.0
test ! -e "$scratch/old/internal/langcapgen/check/main.go"
historical_artifact() { (cd "$scratch/old" && artifact v0.26.0); }
probe historical_artifact

# The new tag points to an already pushed commit, while HEAD has moved on.
# This is also a check that local draft tags are outside release history.
git tag v0.27.2
git commit -qm 'unrelated HEAD' --allow-empty
git push -q origin v0.28.0 >"$scratch/out" 2>&1
grep -F 'release v0.28.0 passed' "$scratch/out"
grep -F 'skipping validate and verify' "$scratch/out"
test ! -e "$scratch/full-gate"
want_failure 'release tag does not match the checkout HEAD' artifact
git checkout -q --detach "$candidate"
artifact

# Same destination and same peeled commit, different annotated tag object.
published_tag=$(git rev-parse v0.28.0)
git tag -fam 'different annotation' v0.28.0 "$candidate" >/dev/null
test "$(git rev-parse 'v0.28.0^{commit}')" = "$candidate"
test "$(git rev-parse v0.28.0)" != "$published_tag"
want_failure 'local target does not match the remote release tag' artifact
git update-ref refs/tags/v0.28.0 "$published_tag"

pre_push() { bash scripts/prepush-refs.sh release origin; }
tag_line() {
  printf 'refs/tags/%s %s refs/tags/%s %040d\n' "$1" "$(git rev-parse "$1")" "$1" 0
}
refuses_tag() {
  want_failure "$2" pre_push < <(tag_line "$1")
}
git tag v0.25.99 "$candidate"
probe refuses_tag v0.25.99 'latest release heading is v0.28.0'

# The target names v0.27.0 in its changelog. Both input orders must reject
# the deletion and addition together.
git --git-dir="$scratch/remote.git" update-ref -d refs/tags/v0.28.0
delete_line=$(printf '(delete) %040d refs/tags/v0.27.0 %s\n' 0 "$(git rev-parse v0.27.0)")
mixed_delete() {
  want_failure 'recorded tag v0.27.0 is missing' pre_push <<< "$1"
}
probe mixed_delete "$(tag_line v0.28.0)"$'\n'"$delete_line"
probe mixed_delete "$delete_line"$'\n'"$(tag_line v0.28.0)"
git --git-dir="$scratch/remote.git" update-ref -d refs/tags/v0.27.0
stale_heading_ref=$(printf 'refs/heads/main %s refs/tags/v0.27.0 %040d\n' "$candidate" 0)
stale_heading() {
  want_failure 'latest release heading is v0.28.0' pre_push <<< "$stale_heading_ref"
}
probe stale_heading

# A new old-numbered tag with its own valid heading still runs parity.
# An already advertised old-numbered tag on that library tree does too.
git checkout -qb old-number-library "$candidate"
printf '## [0.25.98] — 2026-01-01\n' > CHANGELOG.md
printf '[]\n' > "$debt"
git commit -qam 'old version on a library tree'
git tag v0.25.98
probe refuses_tag v0.25.98 'c/check: unlisted unmeasured pair'
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.25.98:refs/tags/v0.25.98
published_old_number() {
  want_failure 'c/check: unlisted unmeasured pair' artifact v0.25.98
}
probe published_old_number
git --git-dir="$scratch/remote.git" update-ref -d refs/tags/v0.25.98

# Supply the required earlier tag in this same push. It passes on its own,
# but establishes check coverage for the later candidate.
git checkout -qb pending-earlier "$candidate"
printf '## [0.27.0] — 2026-02-01\n' > CHANGELOG.md
git commit -qam 'pending earlier release'
earlier_tag=$(git rev-parse v0.27.0)
git tag -f v0.27.0 >/dev/null
pre_push < <(tag_line v0.27.0)
pending_tags() {
  want_failure 'v0.28.0: c/check still owes LX-3; fact shipped in v0.27.0' pre_push <<< "$1"
}
probe pending_tags "$(tag_line v0.28.0)"$'\n'"$(tag_line v0.27.0)"
git update-ref refs/tags/v0.27.0 "$earlier_tag"
git checkout -q --detach "$candidate"
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.27.0:refs/tags/v0.27.0

# Add an earlier shipped tag in another dialect. The artifact retry and
# tag-only hook must both reject the same fact by its release record.
git checkout -qb history v0.27.0
cat >pkg/lang/capabilities.json <<'JSON'
{"facts":["check"],"dialects":{"other":[{"name":"check","state":"proven","reason":"synthetic shipped check"}]}}
JSON
printf '## [0.27.1] — 2026-02-02\n## [0.27.0] — 2026-02-01\n' > CHANGELOG.md
git add pkg/lang/capabilities.json CHANGELOG.md
git commit -qm shipped
git tag -am synthetic v0.27.1
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.27.1:refs/tags/v0.27.1
# A newer release was published after the original candidate. It must not
# invalidate that artifact retry, but it blocks a newly cut maintenance tag.
git checkout -qb later v0.27.1
printf '## [0.29.0] — 2026-04-01\n' > CHANGELOG.md
git commit -qam 'later release'
git tag v0.29.0
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.29.0:refs/tags/v0.29.0
git checkout -q --detach "$candidate"
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.28.0:refs/tags/v0.28.0
git --git-dir="$scratch/remote.git" update-ref -d refs/tags/v0.27.1
probe artifact v0.28.0
git checkout -qb undated v0.29.0
printf '## [0.30.0] — 2026-03-01\n' > CHANGELOG.md
git commit -qam 'same-day release'
git tag v0.30.0
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.30.0:refs/tags/v0.30.0
git checkout -q --detach "$candidate"
ambiguous_artifact() {
  want_failure 'cannot establish publication order for v0.30.0' artifact
}
probe ambiguous_artifact
git --git-dir="$scratch/remote.git" update-ref -d refs/tags/v0.30.0
git --git-dir="$scratch/remote.git" update-ref -d refs/tags/v0.28.0
probe refuses_tag v0.28.0 'c/check still owes LX-3; fact shipped in v0.29.0'
git --git-dir="$scratch/remote.git" update-ref -d refs/tags/v0.29.0
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.27.1:refs/tags/v0.27.1
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.28.0:refs/tags/v0.28.0
git checkout -q --detach "$candidate"
rejection='c/check still owes LX-3; fact shipped in v0.27.1'
want_failure "$rejection" artifact
git --git-dir="$scratch/remote.git" update-ref -d refs/tags/v0.28.0
want_failure "$rejection" git push -q origin v0.28.0
if git --git-dir="$scratch/remote.git" show-ref --verify --quiet refs/tags/v0.28.0; then
  echo 'rejected tag reached the fixture remote' >&2
  exit 1
fi
git --git-dir="$scratch/remote.git" fetch -q --no-tags "$scratch/work" refs/tags/v0.28.0:refs/tags/v0.28.0

# A remote advertising a history object missing in the client fails closed.
git init -q -b main "$scratch/corrupt"
git -C "$scratch/corrupt" commit -qm 'unfetched object' --allow-empty
git -C "$scratch/corrupt" push -q "$scratch/remote.git" HEAD:refs/tags/v0.27.3
want_failure 'release history is incomplete: fetch the objects for v0.27.3' artifact

git clone -q --depth 1 --branch v0.28.0 "file://$scratch/remote.git" "$scratch/shallow" 2>/dev/null
(cd "$scratch/shallow" && want_failure 'release history requires a full, non-shallow clone' artifact)

# Unrelated branch pushes and deletes never invoke the release check.
printf 'refs/heads/main %s refs/heads/main %040d\n' "$candidate" 0 | bash scripts/prepush-refs.sh release missing
printf '(delete) %040d refs/tags/v0.28.0 %s\n' 0 "$candidate" | bash scripts/prepush-refs.sh release missing
test "$failures" -eq 0
echo 'lx-parity test: ok'
