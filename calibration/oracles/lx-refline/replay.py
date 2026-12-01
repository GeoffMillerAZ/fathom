"""Replay pinned public subjects through before/after fathom-lang binaries.

Run from the repository root with one argument, the artifact directory
containing subjects/ and the two binaries. The LX-10 handback specifies the
scope and layout. This script emits receipts and keeps JSONL results local.
"""
import collections
import concurrent.futures
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

base = Path(sys.argv[1]).resolve()
approved = Path(sys.argv[2]).resolve() if len(sys.argv) > 2 else base
before = approved / "fathom-lang-before"
after = base / "fathom-lang"
exts = dict(go=".go", java=".java", c=".c .h", cpp=".cc .cpp .cxx .c++ .hpp .hh .hxx .h", csharp=".cs", python=".py .pyi",
            javascript=".js .jsx .mjs .cjs", typescript=".ts .tsx .mts .cts", rust=".rs")
aliases = {"fastapi":"fastapi/fastapi","flask":"pallets/flask"}

def paths(root, dialect, sha):
    assert subprocess.check_output(["git","-C",root,"rev-parse","HEAD"], text=True).strip() == sha
    assert not subprocess.check_output(["git","-C",root,"status","--porcelain=v1","--ignored"])
    entries = subprocess.check_output(["git","-C",root,"ls-files","-s","-z"])
    return [os.fsdecode(p.split(b'\t',1)[1]) for p in entries.split(b'\0') if p.startswith((b'100644 ',b'100755 ')) and Path(os.fsdecode(p.split(b'\t',1)[1])).suffix in exts[dialect].split()]

def read(exe, root, batch):
    p = subprocess.run([str(exe), "extract", "-in-process","-root",str(root),"--",*batch], capture_output=True, check=False)
    doc = json.loads(p.stdout)
    assert len(doc["files"]) == len(batch)
    assert sorted(file["path"] for file in doc["files"]) == sorted(batch)
    return doc["files"]

def dispatch(result):
    return (result["dialect"], result["skipped"]) if result else None

def selection_digest(tracked):
    return hashlib.sha256(b"".join(os.fsencode(path) + b"\0" for path in tracked)).hexdigest()

def replay(job):
    dialect, s = job
    root = approved/"subjects"/aliases.get(s["name"],s["name"]).replace("/","-")
    tracked = paths(root,dialect,s["sha"])
    selection = selection_digest(tracked)
    counts = collections.Counter()
    hist = {"old":hashlib.sha256(),"masked":hashlib.sha256()}
    all_after = base/"public"/f'{dialect}-{root.name}.jsonl'
    with all_after.open('w') as out:
        for i in range(0,len(tracked),100):
            batch = tracked[i:i+100]
            for left,right in zip(read(before,root,batch),read(after,root,batch)):
                assert left["path"] == right["path"]
                r = right["result"]
                previous = left["result"]
                counts["dispatch_diffs"] += dispatch(previous) != dispatch(r) or left["error"] != right["error"]
                if not r or r["skipped"] or r["dialect"] != dialect:
                    counts["excluded"] += 1
                    continue
                counts["files"] += 1
                counts["incomplete"] += bool(r["incomplete"])
                refs = r["references"]
                counts["references"] += len(refs)
                counts["unlocated"] += sum(not ref.get("lines") for ref in refs)
                assert all(ref["line"] == ref["lines"][0] and ref["lines"] == sorted(ref["lines"])
                           for ref in refs if "lines" in ref)
                counts["locations"] += sum(len(ref.get("lines",[])) for ref in refs)
                out.write(json.dumps(right,separators=(",",":"))+"\n")
                same_count = previous is not None and len(previous["references"]) == len(refs)
                counts["count_diffs"] += not same_count
                for index, ref in enumerate(refs):
                    if "lines" in ref:
                        del ref["lines"]
                        if same_count:
                            ref["line"] = previous["references"][index]["line"]
                counts["masked_diffs"] += left != right
                for label,file in (("old",left),("masked",right)):
                    hist[label].update(json.dumps(file,sort_keys=True,separators=(",",":")).encode()+b'\n')
    selected_after = paths(root,dialect,s["sha"])
    assert selected_after == tracked
    counts["tracked"] = len(tracked)
    return dialect,s["name"],{"sha": s["sha"], "selection_before": selection,
                                "selection_after": selection_digest(selected_after), **counts, **{k:v.hexdigest() for k,v in hist.items()}}

(base/"public").mkdir(exist_ok=True)
jobs = [(d,s) for d in exts for s in json.loads(Path(f"docs/bench/readings/lang/{d}.json").read_text())["subjects"]]
failed = False
with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
    for result in pool.map(replay,jobs):
        print(json.dumps(result),flush=True)
        receipt = result[2]
        failed |= any(receipt.get(key, 0) for key in ("dispatch_diffs", "count_diffs", "masked_diffs", "incomplete"))
raise SystemExit(int(failed))
