#!/usr/bin/env bash
# LIB-1. This controller never publishes or tags. It checks the build from
# a clean checkout, using only local inputs. It executes the matching host
# binaries. Use it only with trusted local builds. See docs/contracts/lib-1-release.md.
set -euo pipefail

# The distribution's checksum file is itself an attestation subject. Preserve
# its exact bytes as well as checking each line against the corresponding file.
release_distribution() {
  python3 -B - "$@" <<'PY'
import hashlib, json, re, sys
from pathlib import Path

def digest(p):
    if not p.is_file() or p.is_symlink():
        raise ValueError("expected regular file")
    h = hashlib.sha256()
    with p.open("rb") as f:
        for b in iter(lambda: f.read(1 << 20), b""):
            h.update(b)
    return h.hexdigest()

def run(mode, directory, *args):
    root = Path(directory).resolve(strict=True)
    manifest = Path(args[-1] if mode=='make-manifest' else args[0])
    sidecar = Path(str(manifest) + ".checksums.sha256")
    sums = root / "checksums.txt"
    actual = digest(sums)
    if sums.stat().st_size > 8192:
        raise ValueError("oversize checksum file")
    by_name = {}
    for line in sums.read_text().splitlines():
        match = re.fullmatch(r"([a-f0-9]{64})  (fathom_[a-zA-Z0-9._+-]+\.tar\.gz)", line)
        if not match or match[2] in by_name:
            raise ValueError("unexpected checksum record")
        by_name[match[2]] = match[1]
    files = list(root.glob("fathom_*.tar.gz"))
    if len(files) != 4 or {f.name for f in files} != set(by_name):
        raise ValueError("expected four checksummed archive targets")
    rows = []
    for osname in ("darwin", "linux"):
        for arch in ("amd64", "arm64"):
            p, = [f for f in files if f.name.endswith(f"_{osname}_{arch}.tar.gz")]
            if p.stat().st_size > 256 * 1024**2 or digest(p) != by_name[p.name]:
                raise ValueError("archive checksum or size")
            rows.append(dict(os=osname,arch=arch,path=str(p),sha256=by_name[p.name]))
    if mode == "make-manifest":
        notice, commit, tree, version, _ = args
        doc = dict(schema="fathom.release-archives/v1",version=version,commit=commit,
                   tree=tree,archives=rows,notice_sha256=digest(Path(notice)))
        with manifest.open("x") as f:
            json.dump(doc, f, indent=2)
            f.write("\n")
        with sidecar.open("x") as f:
            f.write(actual + "\n")
    else:
        _, filename, expected = args
        receipt = Path(filename).read_bytes()
        if hashlib.sha256(receipt).hexdigest() != expected:
            raise ValueError("validation receipt changed")
        evidence = json.loads(receipt)
        data = manifest.read_bytes()
        if (evidence["schema"] != "fathom.release-controller/v1" or
            evidence["manifest_sha256"] != hashlib.sha256(data).hexdigest() or
            evidence["checksums_sha256"] != actual or
            json.loads(data)["archives"] != rows):
            raise ValueError("distribution changed after validation")
try:
    run(*sys.argv[1:])
except (OSError, ValueError, KeyError, TypeError) as e:
    sys.exit("distribution check failed: " + type(e).__name__)
PY
}

release_candidate() {
  commit=$(git rev-parse --verify 'HEAD^{commit}')
  tree=$(git rev-parse --verify 'HEAD^{tree}')
  version=$(sed -n 's/^const Release = "\(v[0-9]*\.[0-9]*\.[0-9]*\)"$/\1/p' internal/buildinfo/buildinfo.go)
  [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || return 1
  heading=$(sed -n 's/^## \[\([0-9][0-9.]*\)\] .*/v\1/p' CHANGELOG.md | sed -n '1p')
  if [ "$heading" != "$version" ] || [ -n "$(git status --porcelain --untracked-files=normal)" ]; then
    echo "expected a clean release tree and matching changelog" >&2
    return 1
  fi
}

release_archive_inputs() {
  # Use the checker's closed manifest grammar before reading any archive.
  python3 -B - "$manifest" "$commit" "$tree" "$version" "$host" "${1:-}" <<'PY'
import gzip, hashlib, runpy, sys
from pathlib import Path
checker = runpy.run_path("scripts/check-release-archives.py")
try:
    manifest = Path(sys.argv[1])
    data = checker["load_manifest"](manifest)
    digest = hashlib.sha256(manifest.read_bytes()).hexdigest()
    sums = Path(str(manifest)+".checksums.sha256")
    bound = sums.read_text().strip() if sums.is_file() else ""

    if [data[k] for k in ("commit", "tree", "version")] != sys.argv[2:5]:
        raise ValueError("manifest source mismatch")
    files = []
    for row in data["archives"]:
        p = Path(row["path"])
        if p.is_symlink() or not p.is_file() or p.stat().st_size > 256 * 1024**2:
            raise ValueError("invalid archive input")
        if checker["sha256_file"](p) != row["sha256"]:
            raise ValueError("digest mismatch")
        # Bound the stream before the grammar tool opens it. This pass
        # grants no metadata or notice verdict.
        if sys.argv[6] == "bound":
            with gzip.open(p, "rb") as src:
                checker["ArchiveReader"](src).members()
        p = str(p.resolve(strict=True))
        if "\n" in p or "\r" in p:
            raise ValueError("invalid path")
        files.append(p)
        if row["os"] + "/" + row["arch"] == sys.argv[5]:
            native = p
    if len(set(files)) != 4:
        raise ValueError("expected four distinct files")
    print(digest, bound, native, *files, sep="\n")
except Exception as e:
    sys.exit("manifest refused: " + type(e).__name__)
PY
}

release_notice_provenance() {
  python3 -B - "$commit" "$tree" "$lock" "$cache" "$generator" "$notice" <<'PY'
import hashlib,json,sys
from pathlib import Path
commit,tree=sys.argv[1:3]
lock,cache,generator,notice=map(Path,sys.argv[3:])
def digest(path):
    if path.is_symlink() or not path.is_file():
        sys.exit("expected regular notice input")
    h=hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda:f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()
sources=[]
for grammar in sorted(json.loads(lock.read_bytes())["grammars"],key=lambda g:g["blob"]):
    want=grammar["tarball_sha256"]
    got=digest(cache/(want+".tar.gz"))
    if got != want:
        sys.exit("source digest mismatch")
    sources.append(dict(grammar=grammar["blob"],pin=grammar["commit"],tarball_sha256=want,actual_sha256=got))
print(json.dumps(dict(schema="fathom.notice-provenance/v1",commit=commit,tree=tree,
                      generator_commit=commit,generator_sha256=digest(generator),
                      lock_sha256=digest(lock),source_archives=sources,notice_sha256=digest(notice)),
                 sort_keys=True,indent=2))
PY
}

release_step() {
  local step="$1" rc=0
  shift
  "$@" >"$evidence/$step.stdout" 2>"$evidence/$step.stderr" || rc=$?
  printf '%d\n' "$rc" >"$evidence/$step.exit"
  if [ "$rc" -ne 0 ]; then
    echo "$step failed" >&2
    return "$rc"
  fi
}

release_native_smoke() {
  local dir="$evidence/native" golden=cmd/fathom-lang/testdata/golden
  local catalog=pkg/lang/iac/testdata/registry.opentofu.org_example_widget.v1.iaccat.zip
  mkdir "$dir"
  # Only the metadata-checked host archive is extracted. The other three
  # targets have static evidence; none is described as having run.
  tar -xzf "$native" -C "$dir" fathom fathom-lang THIRD-PARTY-NOTICES.txt
  cmp "$notice" "$dir/THIRD-PARTY-NOTICES.txt"
  release_step version "$dir/fathom" version
  release_step dialects "$dir/fathom-lang" dialects
  release_step extract "$dir/fathom-lang" extract -root "$golden/src" a.go
  release_step resources "$dir/fathom-lang" resources -root "$golden/src" main.tf
  release_step contract "$dir/fathom-lang" contract -catalog "$catalog" -version 1.0.0 widget_thing
  python3 -B - "$evidence" "$golden" "$catalog" "$version" "$commit" <<'PY'
import hashlib,json,re,sys,zipfile
from pathlib import Path
base,golden,catalog=map(Path,sys.argv[1:4])
version,commit=sys.argv[4:]
def require(ok,name):
    if not ok:
        sys.exit("native smoke mismatch: "+name)
def result(name):
    return json.loads((base/(name+".stdout")).read_bytes())
def reference(name):
    return json.loads((golden/(name+".json")).read_bytes())
raw=(base/"version.stdout").read_text().strip()
m=re.fullmatch(r"fathom "+re.escape(version)+r" @ ([0-9a-f]{12,40}) \[[^]]+\]",raw)
require(m and commit.startswith(m[1]),"version")
for verb,path in (("extract","a.go"),("resources","main.tf")):
    want=reference(verb)
    got=result(verb)
    for section in ("files","coverage"):
        if section in want:
            want[section]=[f for f in want[section] if f["path"]==path]
    require(len(want["files"])==1,verb+" golden")
    if verb=="extract":
        r=got["files"][0]["result"]
        require(re.fullmatch("L[1-4]|none",r["level"]),"level")
        r["level"]="<level>"
    # Exact equality also rejects resource values in a default read.
    require(got==want,verb)
want=reference("dialects")
got=result("dialects")
ids={d["id"] for d in want["dialects"]}
got["dialects"]=[d for d in got["dialects"] if d["id"] in ids]
for row in got["dialects"]:
    for field in ("matches","level","grade","cohort_state","cohorts","capabilities"):
        if field in row:
            row[field]={list:"<array>",str:"<string>",dict:"<object>"}.get(type(row[field]))
require(got==want,"dialects")
# The golden is for the latest version. Honor the explicitly pinned older
# catalog entry, including its own digest and subset of attributes.
want=reference("contract-type")
got=result("contract")
with zipfile.ZipFile(catalog) as z:
    digest=json.loads(z.read("versions/1.0.0.json"))["resources"]["widget_thing"]
    blob=z.read("blobs/"+digest)
    require(hashlib.sha256(blob).hexdigest()==digest,"catalog digest")
c=want["contract"]
c.update(version="1.0.0",digest=digest)
available=json.loads(blob)["block"]["attributes"]
c["attributes"]=[x for x in c["attributes"] if x["path"].split(".")[0] in available or x["block"] or "." in x["path"]]
require(want==got,"contract")
inputs=[catalog,golden/"src/a.go",golden/"src/main.tf"]+[golden/(k+".json") for k in ("extract","resources","dialects","contract-type")]
(base/"fixtures.json").write_text(json.dumps({str(p):hashlib.sha256(p.read_bytes()).hexdigest() for p in inputs},sort_keys=True)+"\n")
PY
}

release_validate() (
  local manifest="" lock="" cache="" generator="" output=""
  while [ "$#" -gt 0 ]; do
    [ "$#" -ge 2 ] || return 2
    case $1 in
      --manifest) [ -z "$manifest" ] || return 2; manifest=$2 ;;
      --lock) [ -z "$lock" ] || return 2; lock=$2 ;;
      --source-cache) [ -z "$cache" ] || return 2; cache=$2 ;;
      --notice-bin) [ -z "$generator" ] || return 2; generator=$2 ;;
      --out) [ -z "$output" ] || return 2; output=$2 ;;
      *) return 2 ;;
    esac
    shift 2
  done
  [ -f "$manifest" ] && [ -d "$cache" ] && [ -x "$generator" ] && [ -n "$output" ] || return 2
  [ ! -e "$output" ] && [ ! -L "$output" ] || { echo 'choose a fresh result path' >&2; return 2; }
  [ "$lock" -ef internal/extractor/tsengine/grammars/grammars.lock.json ] || return 2
  release_candidate
  local evidence="$output.evidence" host native notice f
  mkdir -m 700 "$evidence"
  host=$(go env GOHOSTOS)/$(go env GOHOSTARCH)
  # Bind the complete manifest, not just file names. No later reread may
  # substitute a different set of archive bytes or checksum sidecar.
  release_archive_inputs bound >"$evidence/archives" || return 2
  local archives=()
  {
    IFS= read -r manifest_sha
    IFS= read -r checksums_sha
    IFS= read -r native
    while IFS= read -r f; do archives+=("$f"); done
  } <"$evidence/archives"
  [ "${#archives[@]}" -eq 4 ] || return 2
  # Verify the caller's generator against a fresh build from this commit,
  # and execute the private build rather than an untrusted path.
  go build -trimpath -buildvcs=true -mod=readonly -o "$evidence/generator" ./cmd/grammarnotice
  cmp "$generator" "$evidence/generator" || return 2
  generator="$evidence/generator"
  notice="$evidence/THIRD-PARTY-NOTICES.txt"
  release_step notice-generation "$generator" generate "$lock" "$cache" "$notice"
  release_step notice-archive-check "$generator" check "$lock" "$cache" "${archives[@]}"
  release_notice_provenance >"$evidence/notice-provenance.json"
  release_step metadata python3 -B scripts/check-release-archives.py --manifest "$manifest" \
    --notice "$notice" --notice-provenance "$evidence/notice-provenance.json" --license LICENSE.md \
    --lock "$lock" --out "$evidence/metadata.json"
  release_archive_inputs >"$evidence/verified"
  cmp "$evidence/archives" "$evidence/verified"
  release_native_smoke
  release_candidate
  release_archive_inputs >"$evidence/final"
  cmp "$evidence/archives" "$evidence/final"
  python3 -B - "$output" "$evidence" "$host" "$commit" "$tree" "$version" "$manifest_sha" "$checksums_sha" "$manifest" <<'PY'
import hashlib,json,sys
from pathlib import Path
out,base=map(Path,sys.argv[1:3])
host,commit,tree,version,manifest_sha,checksums_sha,manifest=sys.argv[3:]
def sha(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()
steps=[]
for name in ("notice-generation","notice-archive-check","metadata","version","dialects","extract","resources","contract"):
    code=int((base/(name+".exit")).read_text())
    if code!=0:
        sys.exit("incomplete release validation")
    steps.append(dict(check=name,exit=code,stdout_sha256=sha(base/(name+".stdout")),stderr_sha256=sha(base/(name+".stderr"))))
metadata=json.loads((base/"metadata.json").read_bytes())
raw=Path(manifest).read_bytes()
if hashlib.sha256(raw).hexdigest()!=manifest_sha:
    sys.exit("release manifest changed")
checks=("archive-checksum","archive-layout","project-license","notice-bytes",
        "fathom-format","fathom-build-info","fathom-lang-format","fathom-lang-build-info")
required=sorted((a["sha256"],c) for a in json.loads(raw)["archives"] for c in checks)
actual=sorted((c["archive_sha256"],c["check"]) for c in metadata["checks"] if c["passed"] is True)
if ((metadata["commit"],metadata["tree"],metadata["version"]) != (commit,tree,version)
    or actual!=required or len(metadata["checks"])!=len(required)):
    sys.exit("metadata did not pass for this candidate")
receipt={"schema":"fathom.release-controller/v1","commit":commit,"tree":tree,"version":version,
         "manifest_sha256":manifest_sha,"checksums_sha256":checksums_sha,
         "steps":steps,"native_target":host,"metadata_sha256":sha(base/"metadata.json"),
         "fixtures_sha256":sha(base/"fixtures.json"),"provenance_sha256":sha(base/"notice-provenance.json")}
with out.open("x") as f:
    json.dump(receipt,f,indent=2,sort_keys=True)
    f.write("\n")
PY
)
# Capture the pinned release tool's result. Run from the candidate repository root.
release_version_record() (
  set -u
  [ "$#" = 2 ] || { echo 'usage: release_version_record record-version|verify-version RECORD' >&2; return 2; }
  mode=$1; record=$2
  case "$mode" in record-version|verify-version) ;; *) echo 'unknown version operation' >&2; return 2;; esac
  [ "$mode" != verify-version ] || [ -f "$record" ] || { echo 'missing version record' >&2; return 1; }
  python3 - "$record" <<'PYGUARD' || return 1
import os, sys
p=os.path.realpath(sys.argv[1]); root=os.path.realpath('.')
protected=[os.path.join(root,'CHANGELOG.md'),os.path.join(root,'docs/changelog/unreleased'),os.path.join(root,'third_party/agentic-kit/cmd/release-notes'),os.path.join(root,'internal/buildinfo/buildinfo.go')]
if any(p==x or p.startswith(x+os.sep) for x in protected):
    print('release-version: record overlaps protected input',file=sys.stderr); sys.exit(1)
PYGUARD
  tmp=$(mktemp -d "$(pwd)/workspace/tmp/release-version.XXXXXXXX") || return 1
  trap 'rm -rf "$tmp"' EXIT
  commit=$(git rev-parse --verify HEAD^{commit}) || return 1
  tree=$(git rev-parse --verify HEAD^{tree}) || return 1
  baseline=$(git describe --tags --abbrev=0 --match 'v[0-9]*' HEAD) || return 1
  snapshot() {
    python3 - "$commit" "$tree" "$baseline" <<'PY'
import hashlib, json, os, re, sys
from pathlib import Path
try:
    commit, tree, baseline = sys.argv[1:]
    if not re.fullmatch(r'v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)', baseline): raise ValueError('invalid baseline tag')
    p = Path('CHANGELOG.md'); data = p.read_bytes(); text = data.decode('utf-8')
    heads = re.findall(r'^## \[([^]]+)\]', text, re.M)
    if len(heads) < 2 or heads[0] != 'Unreleased' or heads[1].removeprefix('v') != baseline[1:]: raise ValueError('baseline does not match changelog')
    sec = text.split('## [Unreleased]', 1)[1].split('\n## [', 1)[0]
    pointers = re.findall(r'^Unreleased changes wait as fragments under ([^\s;]+)', sec, re.M)
    if len(pointers) != 1 or pointers[0].rstrip('/.') != 'docs/changelog/unreleased': raise ValueError('missing or unexpected fragment pointer')
    directory = Path('docs/changelog/unreleased')
    entries = sorted(directory.iterdir(), key=lambda p: os.fsencode(p.name))
    fragments = [p for p in entries if p.name.endswith('.md') and not p.is_dir()]
    if not fragments or any(p.is_symlink() or not p.is_file() for p in fragments): raise ValueError('missing or invalid fragments')
    tool = Path('third_party/agentic-kit/cmd/release-notes')
    files = sorted(tool.glob('*.go'), key=lambda p: os.fsencode(p.name))
    if not files: raise ValueError('missing pinned tool source')
    files += [p for p in (Path('go.mod'), Path('go.sum'), Path('third_party/agentic-kit/.vendor-commit')) if p.is_file()]
    def digest(path): return hashlib.sha256(path.read_bytes()).hexdigest()
    def items(paths): return [{'path':str(p), 'sha256':digest(p)} for p in paths]
    print(json.dumps({'schema':'fathom.release-version/v1','source_commit':commit,'source_tree':tree,'baseline_tag':baseline,'changelog_sha256':digest(p),'tool_files':items(files),'fragments':items(fragments)},sort_keys=True))
except (OSError, UnicodeError, ValueError) as e:
    print('release-version: ' + str(e), file=sys.stderr); sys.exit(1)
PY
  }
  snapshot > "$tmp/before" || return 1
  check_exit=0
  GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go run ./third_party/agentic-kit/cmd/release-notes -root . -check > "$tmp/check.out" 2> "$tmp/check.err" || check_exit=$?
  fold_exit=0
  GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go run ./third_party/agentic-kit/cmd/release-notes -root . Unreleased > "$tmp/fold.out" 2> "$tmp/fold.err" || fold_exit=$?
  [ "$(git rev-parse --verify HEAD^{commit})" = "$commit" ] || return 1
  [ "$(git rev-parse --verify HEAD^{tree})" = "$tree" ] || return 1
  snapshot > "$tmp/after" || return 1
  python3 - "$tmp" "$check_exit" "$fold_exit" "$mode" "$record" <<'PY'
import json, pathlib, re, sys
try:
    tmp=pathlib.Path(sys.argv[1]); check_exit=int(sys.argv[2]); fold_exit=int(sys.argv[3]); mode=sys.argv[4]; record=pathlib.Path(sys.argv[5])
    before=json.loads((tmp/'before').read_text()); after=json.loads((tmp/'after').read_text())
    if before != after: raise ValueError('inputs changed during computation')
    check_out=(tmp/'check.out').read_text(); check_err=(tmp/'check.err').read_text(); fold_out=(tmp/'fold.out').read_text(); fold_err=(tmp/'fold.err').read_text()
    if check_exit or fold_exit: raise ValueError('release-notes check or fold failed: '+check_err+fold_err)
    matches=re.findall(r'^Release impact: (.+)$',fold_out,re.M)
    if len(matches)!=1 or not fold_out.startswith('## [Unreleased]\n'): raise ValueError('invalid release-notes fold output')
    impact=matches[0]; major,minor,patch=map(int,before['baseline_tag'][1:].split('.'))
    if impact=='patch': patch+=1
    elif impact=='minor': minor+=1; patch=0
    elif impact=='major (pre-1.0: breaking bumps minor)' and major==0: minor+=1; patch=0
    elif impact=='major' and major>0: major+=1; minor=patch=0
    else: raise ValueError('invalid impact for baseline')
    before.update(check={'argv':['go','run','./third_party/agentic-kit/cmd/release-notes','-root','.','-check'],'stdout':check_out,'stderr':check_err,'exit':check_exit}, fold={'argv':['go','run','./third_party/agentic-kit/cmd/release-notes','-root','.','Unreleased'],'stdout':fold_out,'stderr':fold_err,'exit':fold_exit}, impact=impact, version=f'v{major}.{minor}.{patch}')
    if mode=='verify-version':
        if json.loads(record.read_text()) != before: raise ValueError('stale or incomplete version record')
    else: record.write_text(json.dumps(before,indent=2,sort_keys=True)+'\n')
except (OSError, UnicodeError, ValueError, json.JSONDecodeError) as e:
    print('release-version: '+str(e),file=sys.stderr); sys.exit(1)
PY
)

release_main() {
  cd "$(dirname "$0")/.."
  umask 077
  export GOPROXY=off GOWORK=off GOSUMDB=off GOTOOLCHAIN=local
  mkdir -p workspace/tmp
  case "$1" in
    record-version|verify-version) release_version_record "$@" ;;
    make-manifest)
      [ "$#" = 4 ] || return 2
      release_candidate
      release_distribution "$1" "$2" "$3" "$commit" "$tree" "$version" "$4"
      ;;
    verify-dist)
      [ "$#" = 5 ] || return 2
      release_distribution "$@"
      ;;
    --*) release_validate "$@" ;;
    *) return 2 ;;
  esac
}
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  [ "$#" -gt 0 ] || { echo "expected record-version, verify-version, make-manifest, verify-dist or --manifest" >&2; exit 2; }
  release_main "$@"
fi
