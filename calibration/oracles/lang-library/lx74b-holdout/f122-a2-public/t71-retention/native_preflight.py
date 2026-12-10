"""Blind LX-74b H1 native freeze, LSP capture, and supply accounting.

No product reader is imported or invoked. This program is deliberately split
into freeze, collect, and grade stages so receipts can be hashed between stages.
"""
import argparse
import base64
from collections import Counter, defaultdict
import hashlib
import json
import os
import re
import stat
from pathlib import Path, PurePosixPath
import subprocess

from lexer import LexicalError, scan
from spans import observe, static_count

PINS = {"catalog": "bb2a97c2eef1378c32ff22c94b6f45a99e056fff",
        "dagger": "ea275a3bafbc5b5c611e0b81bf2dd8a8add72f6b"}
FALLBACK = ("declcd", "73ef7ecd515b11eb4cfc7595408d5bfe06a4ed79")
CAUSES = ("module", "bom", "cr", "incomplete", "experiment", "generated")
CUE_SHA = "e409bdc550f462421f525b09fcaaffc42a30faadaeee5c3305073dd53bd26af1"
LSP_SHA = "f784d761b4702ea81a59c9fad8a3ec4f0a7031e4cfd61e5eca98c011d717c446"


def sha(data):
    return hashlib.sha256(data).hexdigest()


def git(repo, *argv):
    return subprocess.check_output(["git", "-C", str(repo), *argv])


def records(path):
    with path.open("rb") as inp:
        for line in inp:
            yield json.loads(line)


def write_rows(path, rows):
    with path.open("xb") as out:
        for row in rows:
            out.write(json.dumps(row, sort_keys=True, separators=(",", ":")).encode()+b"\n")


def tracked(repo, pin):
    if git(repo, "rev-parse", "--verify", f"{pin}^{{commit}}").decode().strip() != pin:
        raise ValueError("registered pin does not resolve exactly")
    for entry in git(repo, "ls-tree", "--full-tree", "-rz", pin).split(b"\0"):
        if not entry:
            continue
        meta, path = entry.split(b"\t", 1)
        mode, kind, blob = meta.split()
        if mode not in (b"100644", b"100755") or kind != b"blob" or not path.endswith(b".cue"):
            continue
        name = path.decode("utf-8")
        parts = PurePosixPath(name).parts
        if PurePosixPath(name).is_absolute() or ".." in parts:
            raise ValueError("unsafe tracked path")
        yield name, blob.decode()


def in_cue_mod(path):
    return "cue.mod" in PurePosixPath(path).parts[:-1]


def excluded_library(path):
    parts=PurePosixPath(path).parts
    return any(parts[i]=="cue.mod" and parts[i+1] in ("pkg","gen","usr")
               for i in range(len(parts)-2))


def dialect(path, raw, timoni_roots):
    parts=PurePosixPath(path).parts
    if not in_cue_mod(path):
        if parts[-1]=="timoni.cue" or re.search(rb"(?m)^bundle:\s*\{",raw) or (
                re.search(rb"(?m)^runtime:\s*\{",raw) and b'"v1alpha1"' in raw):
            return "timoni"
        if (PurePosixPath(".") in timoni_roots or
                any(PurePosixPath(*parts[:i]) in timoni_roots for i in range(1,len(parts)))):
            return "timoni"
    return "cue"


def freeze(repos, out):
    out=out.resolve()
    if stat.S_IMODE(out.parent.stat().st_mode)!=0o700:
        raise ValueError("frozen custody parent must be mode 0700")
    out.mkdir()
    source_rows = []
    receipt = {"pins": {}, "files": {}, "source_sha256": None}
    for subject, (repo, pin) in repos.items():
        if pin != PINS.get(subject) and (subject, pin) != FALLBACK:
            raise ValueError("unregistered subject/pin")
        receipt["pins"][subject] = pin
        receipt["files"][subject] = 0
        # A full Git worktree gives the native CUE server its exact module and
        # sibling context. Selection below is independent of that checkout.
        full_tree=out/"trees"/subject
        full_tree.parent.mkdir(parents=True,exist_ok=True)
        subprocess.run(["git","-C",str(repo),"worktree","add","--detach","-q",str(full_tree),pin],check=True)
        sites=list(tracked(repo,pin))
        timoni_roots={PurePosixPath(path).parent for path,_ in sites
                      if PurePosixPath(path).name=="timoni.cue" and not in_cue_mod(path)}
        for path, blob in sites:
            raw = git(repo, "cat-file", "blob", blob)
            if hashlib.sha1(f"blob {len(raw)}\0".encode()+raw).hexdigest() != blob:
                raise ValueError("Git blob digest mismatch")
            physical = full_tree/path
            if physical.read_bytes()!=raw:
                raise ValueError("worktree differs from pinned Git blob")
            if excluded_library(path) or dialect(path,raw,timoni_roots)!="cue":
                continue
            identity = f"{subject}:{receipt['files'][subject]}"
            source_rows.append({"id": identity, "subject": subject, "path": path,
                                "physical": path, "blob": blob, "sha256": sha(raw),
                                "src": base64.b64encode(raw).decode()})
            receipt["files"][subject] += 1
    write_rows(out/"sources.ndjson", source_rows)
    receipt["source_sha256"] = sha((out/"sources.ndjson").read_bytes())
    (out/"freeze.json").write_text(json.dumps(receipt, sort_keys=True, indent=2)+"\n")


def checked_sources(frozen):
    rows = list(records(frozen/"sources.ndjson"))
    if len(rows) != len({r["id"] for r in rows}):
        raise ValueError("duplicate frozen source")
    receipt = json.loads((frozen/"freeze.json").read_bytes())
    if sha((frozen/"sources.ndjson").read_bytes()) != receipt["source_sha256"]:
        raise ValueError("stale frozen receipt")
    for row in rows:
        raw = base64.b64decode(row["src"], validate=True)
        if sha(raw) != row["sha256"] or (frozen/"trees"/row["subject"]/row["physical"]).read_bytes() != raw:
            raise ValueError("stale frozen tree")
    if Counter(r["subject"] for r in rows) != receipt["files"]:
        raise ValueError("zero/missing source accounting")
    return rows


def collect(frozen, output, cue, lsp, cue_sha, lsp_sha):
    rows = checked_sources(frozen)
    if (cue_sha,lsp_sha)!=(CUE_SHA,LSP_SHA) or not rows or not all(
            sha(Path(p).read_bytes()) == want for p,want in ((cue,cue_sha),(lsp,lsp_sha))):
        raise ValueError("missing source or unbound native binary")
    output.mkdir()
    combined = []
    for subject in sorted({r["subject"] for r in rows}):
        selected = [r for r in rows if r["subject"] == subject]
        root = (frozen/"trees"/subject).resolve()
        sub = output/subject
        sub.mkdir()
        write_rows(sub/"lsp.in.ndjson", ({"id":r["id"], "path":r["physical"]} for r in selected))
        env = {**os.environ, "CUE_CACHE_DIR": str((output/"cache").resolve()), "CUE_REGISTRY": "none"}
        with (sub/"lsp.in.ndjson").open("rb") as inp, (sub/"lsp.out.ndjson").open("xb") as stdout, (sub/"lsp.log").open("xb") as stderr:
            subprocess.run([str(lsp), "-cue", str(cue), "-root", str(root)], stdin=inp,
                           stdout=stdout, stderr=stderr, env=env, timeout=600, check=True)
        got = list(records(sub/"lsp.out.ndjson"))
        if len(got) != len(selected) or {r["id"] for r in got} != {r["id"] for r in selected}:
            raise ValueError("missing/extra native LSP response")
        combined.extend(got)
    write_rows(output/"lsp.ndjson", combined)
    proof = {"sources_sha256": sha((frozen/"sources.ndjson").read_bytes()),
             "lsp_sha256": sha((output/"lsp.ndjson").read_bytes()),
             "cue_sha256": cue_sha, "lsp_binary_sha256": lsp_sha}
    (output/"native-capture.json").write_text(json.dumps(proof, sort_keys=True, indent=2)+"\n")


def diagnostic_class(stderr):
    """A bounded class only: no stderr text, identifiers, literals, or paths."""
    lower=stderr[:4096].lower()
    if any(x in lower for x in (b"permission denied",b"no such file",b"input/output error")):
        return "input-output"
    if any(x in lower for x in (b"out of memory",b"resource temporarily unavailable")):
        return "resource-limit"
    if any(x in lower for x in (b"expected ",b"unexpected ",b"invalid ",b"missing ",b"illegal ",b"syntax error")):
        return "parse-candidate"
    return "unclassified-refusal"


def classify(row, raw, lsp, cue, formatter_receipt=None):
    # extractFile checks binary and size before the dialect gate or reader.
    # No CUE model-container exemption can match a .cue path.
    if b"\0" in raw[:8000]:
        return "binary", None
    if len(raw)>2*1024*1024:
        return "oversize", None
    if generated_or_minified(raw):
        return "generated", None
    if row["path"].endswith("cue.mod/module.cue"):
        return "module", None
    if raw.startswith(b"\xef\xbb\xbf"):
        return "bom", None
    if b"\r" in raw:
        return "cr", None
    if lsp.get("error"):
        return "gap-lsp", None
    try:
        tokens = scan(raw)
    except (LexicalError, UnicodeDecodeError):
        return "gap-lexer", None
    if any(t.kind == "attr" and t.text.split(b"(",1)[0] == b"@experiment" for t in tokens):
        return "experiment", tokens
    # The independent CUE formatter is a syntax veto, not a product result.
    parsed = subprocess.run([str(cue), "fmt", "-"], input=raw, capture_output=True, timeout=45)
    if formatter_receipt is not None:
        formatter_receipt.update({"formatter_exit":parsed.returncode,
                                  "formatter_diagnostic_class":"accepted" if parsed.returncode==0 else diagnostic_class(parsed.stderr),
                                  "formatter_stderr_sha256":sha(parsed.stderr),
                                  "formatter_stderr_bytes":len(parsed.stderr)})
    if parsed.returncode:
        return "gap-syntax", tokens
    return "eligible", tokens


def generated_or_minified(raw):
    """CUE portion of langclass IsGeneratedOrMinified, independent bytes."""
    marker=re.compile(rb"code generated .*\bdo not edit\b",re.I)
    first=raw.split(b"\n",3)[:3]
    if any(marker.search(line.lstrip(b" \t")) for line in first
           if line.lstrip(b" \t").startswith(b"//")):
        return True
    head=raw[:2048]
    if any((marker.search(line) or re.search(rb"@generated\b",line))
           for line in (part.lstrip(b" \t") for part in head.split(b"\n"))
           if line.startswith((b"//",b"/*",b"*"))):
        return True
    head=raw[:65536]
    if not head:
        return False
    lines=head.count(b"\n")+(0 if head.endswith(b"\n") else 1)
    return len(head)>500*lines


def grade(frozen, capture, cue, cue_sha, file_receipt=None):
    if file_receipt is not None:
        parent=Path(file_receipt).parent
        if stat.S_IMODE(parent.stat().st_mode)!=0o700:
            raise ValueError("native result receipt parent must be mode 0700")
    sources = checked_sources(frozen)
    proof = json.loads((capture/"native-capture.json").read_bytes())
    lsp_bytes = (capture/"lsp.ndjson").read_bytes()
    if proof["sources_sha256"] != sha((frozen/"sources.ndjson").read_bytes()) or proof["lsp_sha256"] != sha(lsp_bytes):
        raise ValueError("stale native evidence")
    if cue_sha!=CUE_SHA or proof["cue_sha256"] != cue_sha or proof["lsp_binary_sha256"]!=LSP_SHA or sha(Path(cue).read_bytes()) != cue_sha:
        raise ValueError("unbound CUE runtime")
    lsp_rows = list(records(capture/"lsp.ndjson"))
    lsp = {r["id"]:r for r in lsp_rows}
    if len(lsp) != len(lsp_rows) or set(lsp) != {r["id"] for r in sources}:
        raise ValueError("missing/extra native evidence")
    counts = defaultdict(lambda: {"files":0,"native":0,"admitted":0,"admitted_files":0,
                                  "gap_native":0,
                                  "package_import_files":0,
                                  "gaps":Counter(),"causes":Counter(),"skipped":Counter(),
                                  "withheld":Counter(),"shape":Counter()})
    admitted = []
    native_results = []
    for row in sources:
        subject = row["subject"]
        c = counts[subject]
        c["files"] += 1
        raw = base64.b64decode(row["src"],validate=True)
        source_result={"id":row["id"],"source_sha256":row["sha256"],
                       "source_bytes":len(raw),"formatter_exit":None,
                       "formatter_diagnostic_class":"not-invoked",
                       "formatter_stderr_sha256":None,"formatter_stderr_bytes":0}
        native_results.append(source_result)
        native = lsp[row["id"]]
        offered = static_count(native.get("symbols"))
        cause,tokens = classify(row,raw,native,cue,source_result)
        source_result["classification"]=cause
        source_result["result"]=cause
        source_result["lsp_static_offered"]=offered
        if tokens and any(t.scope == () and t.text in (b"package", b"import")
                          and i+1 < len(tokens) and tokens[i+1].text != b":"
                          for i,t in enumerate(tokens)):
            c["package_import_files"] += 1
        if cause.startswith("gap-"):
            c["gaps"][cause] += 1
            c["native"] += offered
            c["gap_native"] += offered
            continue
        if cause not in ("generated","binary","oversize"):
            c["native"] += offered
        if cause != "eligible":
            c["causes"][cause] += 1
            c["skipped" if cause in ("binary","oversize","generated") else "withheld"][cause] += 1
            continue
        result = observe(raw,native,tokens)
        if result["failures"] or len(result["fields"]) != offered:
            c["gaps"]["native-span"] += 1
            c["gap_native"] += offered
            source_result["result"]="native-span"
            continue
        c["admitted"] += offered
        c["admitted_files"] += bool(offered)
        source_result["result"]="admitted"
        for fact in result["fields"]:
            c["shape"].update(fact["shape"])
            admitted.append({"source_id":row["id"],**fact})
    summary = {s:{**{k:v for k,v in c.items() if k not in ("gaps","causes","skipped","withheld","shape")},
                  "gaps":dict(c["gaps"]),"causes":dict(c["causes"]),
                  "skipped":dict(c["skipped"]),"withheld":dict(c["withheld"]),"shape":dict(c["shape"]),
                  "native_population_unbounded":any(k in c["gaps"] for k in ("gap-lsp","gap-syntax","gap-lexer")),
                  "admission_lower_bound":0 if any(k in c["gaps"] for k in ("gap-lsp","gap-syntax","gap-lexer")) else c["admitted"]/c["native"] if c["native"] else None,
                  "admission_upper_bound":None if any(k in c["gaps"] for k in ("gap-lsp","gap-syntax","gap-lexer")) else (c["admitted"]+c["gap_native"])/c["native"] if c["native"] else None}
             for s,c in counts.items()}
    pooled={"files":sum(c["files"] for c in counts.values()),
            "native":sum(c["native"] for c in counts.values()),
            "admitted":sum(c["admitted"] for c in counts.values()),
            "gap_native":sum(c["gap_native"] for c in counts.values()),
            "admitted_files":sum(c["admitted_files"] for c in counts.values()),
            "package_import_files":sum(c["package_import_files"] for c in counts.values()),
            "causes":dict(sum((c["causes"] for c in counts.values()),Counter())),
            "skipped":dict(sum((c["skipped"] for c in counts.values()),Counter())),
            "withheld":dict(sum((c["withheld"] for c in counts.values()),Counter())),
            "gaps":dict(sum((c["gaps"] for c in counts.values()),Counter())),
            "shape":dict(sum((c["shape"] for c in counts.values()),Counter()))}
    pooled["native_population_unbounded"]=any(v["native_population_unbounded"] for v in summary.values())
    pooled["admission_lower_bound"]=0 if pooled["native_population_unbounded"] else pooled["admitted"]/pooled["native"] if pooled["native"] else None
    pooled["admission_upper_bound"]=None if pooled["native_population_unbounded"] else (pooled["admitted"]+pooled["gap_native"])/pooled["native"] if pooled["native"] else None
    pooled["hold_product"]=bool(pooled["gaps"])
    pooled["a1_native_floor_possible"]=(pooled["admitted"]>=5000 and pooled["admitted_files"]>=100 and not pooled["gaps"])
    pooled["a4_package_import_floor_possible"]=pooled["package_import_files"]>=30
    if file_receipt is not None:
        if len(native_results)!=len(sources) or {r["id"] for r in native_results}!={r["id"] for r in sources}:
            raise ValueError("native file receipt does not cover selected sources")
        descriptor=os.open(file_receipt,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600)
        os.fchmod(descriptor,0o600)
        with os.fdopen(descriptor,"wb") as sink:
            for result in native_results:
                sink.write(json.dumps(result,sort_keys=True,separators=(",",":")).encode()+b"\n")
    summary["pooled"]=pooled
    return summary, admitted


def main():
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="command",required=True)
    fr = sub.add_parser("freeze")
    fr.add_argument("output",type=Path)
    fr.add_argument("--catalog-repo",type=Path,required=True)
    fr.add_argument("--dagger-repo",type=Path,required=True)
    co = sub.add_parser("collect")
    co.add_argument("frozen",type=Path)
    co.add_argument("output",type=Path)
    co.add_argument("--cue",type=Path,required=True)
    co.add_argument("--lsp",type=Path,required=True)
    co.add_argument("--cue-sha",required=True)
    co.add_argument("--lsp-sha",required=True)
    gr = sub.add_parser("grade")
    gr.add_argument("frozen",type=Path)
    gr.add_argument("capture",type=Path)
    gr.add_argument("--cue",type=Path,required=True)
    gr.add_argument("--cue-sha",required=True)
    gr.add_argument("--file-receipt",type=Path)
    args = ap.parse_args()
    if args.command == "freeze":
        freeze({"catalog":(args.catalog_repo,PINS["catalog"]),"dagger":(args.dagger_repo,PINS["dagger"])},args.output)
    elif args.command == "collect":
        collect(args.frozen,args.output,args.cue,args.lsp,args.cue_sha,args.lsp_sha)
    else:
        print(json.dumps(grade(args.frozen,args.capture,args.cue,args.cue_sha,args.file_receipt)[0],sort_keys=True))


if __name__ == "__main__":
    main()
