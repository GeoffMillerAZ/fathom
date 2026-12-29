#!/usr/bin/env bash
# Tests use only local synthetic archives, never a published binary.
set -euo pipefail
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
cd "$(dirname "$0")/.."
export GOWORK=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
mkdir -p workspace/tmp
controller="$PWD/scripts/validate-release-archives.sh"
source "$controller"

test_notice_boundary() (
  src=$PWD
  work=$(mktemp -d "$PWD/workspace/tmp/archive-fixture.XXXXXXXX")
  cd "$work"
  lock=internal/extractor/tsengine/grammars/grammars.lock.json
  mkdir -p cmd/grammarnotice internal/extractor/tsengine/grammars internal/buildinfo scripts workspace/{tmp,sources,dist}
  printf 'module github.com/geoffmilleraz/fathom\n\ngo 1.26\n' >go.mod
  printf 'workspace/\n' >.gitignore
  cp "$src"/cmd/grammarnotice/{main,fetch}.go cmd/grammarnotice/
  cp "$src/internal/extractor/tsengine/grammarlock.go" internal/extractor/tsengine/
  cat >internal/extractor/tsengine/fixture.go <<'GO'
package tsengine

import "embed"

//go:embed grammars/grammars.lock.json
var grammarFS embed.FS
GO
  cp "$src"/scripts/{validate-release-archives.sh,check-release-archives.py} scripts/
  cp "$src/LICENSE.md" .
  printf 'package buildinfo\nconst Release = "v0.27.0"\n' >internal/buildinfo/buildinfo.go
  printf '## [0.27.0] - 2026-12-28\n' >CHANGELOG.md
  python3 - "$lock" <<'PY'
import hashlib,io,json,pathlib,sys,tarfile
b=io.BytesIO()
with tarfile.open(fileobj=b,mode='w:gz') as t:
    body=b'Copyright synthetic fixture authors\nSynthetic licence fixture\n'
    h=tarfile.TarInfo('fixture/LICENSE'); h.size=len(body); t.addfile(h,io.BytesIO(body))
raw=b.getvalue(); digest=hashlib.sha256(raw).hexdigest()
pathlib.Path('workspace/sources',digest+'.tar.gz').write_bytes(raw)
pathlib.Path(sys.argv[1]).write_text(json.dumps({'grammars':[{'blob':'fixture','repo':'fixture/grammar','commit':'a'*40,'licence':'MIT','tarball_sha256':digest}]}))
PY
  git init -q
  git add -- .gitignore go.mod LICENSE.md CHANGELOG.md scripts cmd internal
  git -c user.name=fixture -c user.email=test@example.invalid commit -qm fixture
  go build -trimpath -buildvcs=true -mod=readonly -o workspace/notice ./cmd/grammarnotice
  workspace/notice generate "$lock" workspace/sources workspace/expected
  write_archives() {
    python3 - "$1" <<'PY'
from pathlib import Path
import hashlib,io,sys,tarfile
mode=sys.argv[1]
expected=Path("workspace/expected").read_bytes()
raw={"valid":expected, "arbitrary":b"arbitrary\n", "stale":expected.replace(b"authors",b"former authors"), "stale_pair":b"changed set", "over_limit":b"over cap"}[mode]
if mode!="valid" and expected==raw: raise ValueError("ineffective mutant")
dist=Path("workspace/dist")
lines=[]
for system in ("darwin","linux"):
    for arch in ("amd64","arm64"):
        p=dist/f"fathom_0.27.0_{system}_{arch}.tar.gz"
        with tarfile.open(p, "w:gz") as f:
            info=tarfile.TarInfo("THIRD-PARTY-NOTICES.txt")
            info.size=len(raw)
            f.addfile(info,io.BytesIO(raw))
            if mode=="over_limit":
                for i in range(64):
                    f.addfile(tarfile.TarInfo("extra-"+str(i)))
        lines.append(hashlib.sha256(p.read_bytes()).hexdigest()+"  "+p.name+"\n")
(dist/"checksums.txt").write_text("".join(lines))
Path("workspace/supplied").write_bytes(raw)
PY
    bash scripts/validate-release-archives.sh make-manifest workspace/dist workspace/supplied workspace/$1-manifest.json
  }
  test_extracted_notice_equals_validated_bytes() {
    write_archives valid
    workspace/notice check "$lock" workspace/sources workspace/dist/*.tar.gz
    tar -xzf workspace/dist/fathom_0.27.0_linux_arm64.tar.gz -C workspace/tmp THIRD-PARTY-NOTICES.txt
    cmp workspace/expected workspace/tmp/THIRD-PARTY-NOTICES.txt
    # A synthetic handoff tests the binding checks only. It confers no release authority.
    manifest=workspace/valid-manifest.json
    receipt=workspace/binding-only.json
    python3 - "$manifest" "$receipt" <<'PYBIND'
import hashlib,json,pathlib,sys
p,r=map(pathlib.Path,sys.argv[1:])
r.write_text(json.dumps({"schema":"fathom.release-controller/v1",
 "manifest_sha256":hashlib.sha256(p.read_bytes()).hexdigest(),
 "checksums_sha256":pathlib.Path(str(p)+".checksums.sha256").read_text().strip()}))
PYBIND
    receipt_sha=$(shasum -a 256 "$receipt" | awk '{print $1}')
    distribution_ok() { bash scripts/validate-release-archives.sh verify-dist workspace/dist "$manifest" "$receipt" "$receipt_sha"; }
    distribution_ok
    printf x >> workspace/dist/checksums.txt
    if distribution_ok; then exit 1; fi
    write_archives stale_pair
    cp workspace/stale_pair-manifest.json "$manifest"
    cp workspace/stale_pair-manifest.json.checksums.sha256 "$manifest.checksums.sha256"
    if distribution_ok; then echo 'replacement archives accepted' >&2; exit 1; fi
    printf ' ' >>"$receipt"
    if distribution_ok; then echo 'changed receipt accepted' >&2; exit 1; fi
  }
  refusal() {
    write_archives "$1"
    if bash scripts/validate-release-archives.sh --manifest workspace/$1-manifest.json \
      --lock "$lock" --source-cache workspace/sources --notice-bin workspace/notice --out "workspace/$1.json" >"workspace/$1.log" 2>&1; then
      touch workspace/attested workspace/uploaded
    fi
    test ! -e workspace/attested && test ! -e workspace/uploaded
    test ! -e "workspace/$1.json"
    if [ "$1" = over_limit ]; then
      grep -q 'ArchiveLimitError' "workspace/$1.log"
      test ! -e "workspace/$1.json.evidence/notice-generation.exit"
    else
      grep -q 'notice-archive-check failed' "workspace/$1.log"
    fi
  }
  test_arbitrary_notice_matching_digest() { refusal arbitrary; }
  test_stale_notice_matching_digest() { refusal stale; }
  test_extracted_notice_equals_validated_bytes
  test_arbitrary_notice_matching_digest
  test_stale_notice_matching_digest
  refusal over_limit
)
test_notice_boundary
test_release_version() (
  set -eu
  source_root=$(pwd)
  fixture=$(mktemp -d "$source_root/workspace/tmp/version-fixture.XXXXXXXX")
  mkdir -p "$fixture/third_party/agentic-kit/cmd/release-notes" "$fixture/docs/changelog/unreleased"
  cp "$source_root"/third_party/agentic-kit/cmd/release-notes/*.go "$fixture/third_party/agentic-kit/cmd/release-notes/"
  printf 'module fixture\n\ngo 1.23\n' > "$fixture/go.mod"
  printf '# Changelog\n\n## [Unreleased]\n\nUnreleased changes wait as fragments under docs/changelog/unreleased/; fold later.\n\n## [v0.26.0] - 2026-01-01\n' > "$fixture/CHANGELOG.md"
  mkdir -p "$fixture/workspace/tmp"
  cd "$fixture"
  git init -q
  git -c user.name=test -c user.email=test@example.invalid add .
  git -c user.name=test -c user.email=test@example.invalid commit -qm baseline
  git tag v0.26.0
  for pair in 'Fixed:v0.26.1' 'Added:v0.27.0' 'Deprecated:v0.27.0' 'Breaking:v0.27.0'; do
    category=${pair%%:*}; expected=${pair#*:}
    printf '### %s\n\n- synthetic %s\n' "$category" "$category" > docs/changelog/unreleased/a.md
    release_version_record record-version record.json
    [ "$(jq -r .version record.json)" = "$expected" ] || { echo "computed_version_uses_fragments failed: $category" >&2; exit 1; }
    release_version_record verify-version record.json
  done
  printf '\n- changed\n' >> docs/changelog/unreleased/a.md
  if release_version_record verify-version record.json; then echo 'computed_version_rejects_stale_manifest failed' >&2; exit 1; fi
  printf 'invalid\n' > docs/changelog/unreleased/a.md
  if release_version_record record-version invalid.json; then echo 'computed_version_invalid_fragments_stop_before_roll failed' >&2; exit 1; fi
  [ ! -e invalid.json ] || exit 1
  printf '### Fixed\n\n- valid\n' > docs/changelog/unreleased/a.md
  mkdir -p bin
  printf '#!/bin/sh\nprintf "invalid output\\n"\n' > bin/go
  chmod +x bin/go
  if PATH="$fixture/bin:$PATH" release_version_record record-version invalid-output.json; then echo 'computed_version_invalid_tool_output failed' >&2; exit 1; fi
  [ ! -e invalid-output.json ] || exit 1
  release_version_record record-version record.json
  jq 'del(.fragments)' record.json > incomplete.json
  if release_version_record verify-version incomplete.json; then echo 'incomplete record accepted' >&2; exit 1; fi
  [ "$(git tag | wc -l | tr -d ' ')" = 1 ] || { echo 'computed_version_is_not_tag_authority failed' >&2; exit 1; }
  echo 'W5 version tests passed'
)
test_release_version

# Run the contract tests by path. Hyphenated modules are skipped by unittest
# discovery even with the exact file name as the pattern.
python3 -B scripts/check-release-archives_test.py
python3 -B - <<'PY'
from pathlib import Path
import re
s = Path(".github/workflows/release.yml").read_text()
publish, rehearsal = s.split("\n  dry-run:", 1)
for job in (publish, rehearsal):
    # Both jobs must exercise the same Arm runner. The deployment target
    # is independent of the hosted runner image.
    assert re.findall(r"^    runs-on: (\S+)$", job, re.M) == ["macos-26"], "release runner mismatch"
steps = ["scripts/validate-release-archives.sh --manifest", "scripts/grammar-notice.sh check",
         "scripts/validate-release-archives.sh verify-dist", "actions/attest-build-provenance@",
         "scripts/validate-release-archives.sh verify-dist", "gh release upload"]
pos = 0
for step in steps:
    pos = s.index(step, pos)+len(step)
assert "scripts/validate-release-archives.sh --manifest" in rehearsal
PY
