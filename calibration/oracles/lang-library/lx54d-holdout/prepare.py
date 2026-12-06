"""Freeze Python delta witnesses before any product read."""
import argparse
import ast
import base64
from collections import defaultdict
from functools import lru_cache
import gzip
import hashlib
import json
from pathlib import Path

from skip_gate import predicted_skip
from native_history import DEFS, ancestors, KINDS, REGIONS, Stream, git_blob, is_exact, item_key, parse, py_ast

def target_names(target):
    if isinstance(target, (ast.Tuple, ast.List)):
        yield from target.elts
    else:
        yield target

def written_class_members(raw):
    """Track names which can meet an exact method at a P5 kind boundary."""
    tree, _ = py_ast(raw)
    if tree is None:
        return []
    nodes = tuple(ast.walk(tree))
    parents = {child: node for node in nodes for child in ast.iter_child_nodes(node)}
    members = set()
    for stmt in nodes:
        if not isinstance(stmt, (ast.Assign, ast.AnnAssign)):
            continue
        owners = [node for node in ancestors(stmt, parents) if isinstance(node, DEFS)]
        direct_class = owners and isinstance(owners[0], ast.ClassDef)
        method_class = len(owners) >= 2 and not direct_class and isinstance(owners[1], ast.ClassDef)
        for target in (stmt.targets if isinstance(stmt, ast.Assign) else (stmt.target,)):
            for name in target_names(target):
                if direct_class and isinstance(name, ast.Name):
                    if isinstance(stmt, ast.AnnAssign) and stmt.value is not None and parents[stmt] is owners[0]:
                        continue
                    members.add(f"{owners[0].name}.{name.id}")
                if (method_class and isinstance(name, ast.Attribute)
                    and isinstance(name.value, ast.Name) and name.value.id == "self"):
                    members.add(f"{owners[1].name}.{name.attr}")
    return sorted(members)

def snapshot(raw, grammar):
    skip = predicted_skip(raw)
    if skip:
        return {"src":base64.b64encode(raw).decode(), "members":[], "refused":False,
                "unusable":True, "grammar":"skipped", "fields":[], "skip":skip}, []
    status = grammar.cycle(base64.b64encode(raw)).decode().strip()
    if status not in {"ok", "grammar-error"}:
        raise ValueError(f"unexpected pinned grammar outcome: {status!r}")
    members,refused,unusable=parse(raw,status)
    out=[]
    for row in members:
        out.append({"name":row.name,"kind":KINDS[row.shape],"shape":row.shape,
            "line":row.line,"start":row.start,"end":row.end,"admitted":is_exact(row) and unusable is None})
    return {"src":base64.b64encode(raw).decode(),"members":out,"refused":bool(refused),
            "unusable":bool(raw) and unusable is not None, "grammar":status, "fields":written_class_members(raw)},members

def expected(old,new,usable,fields):
    groups=[defaultdict(list),defaultdict(list)]
    for side,items in zip(groups,(old,new)):
        for row in items:
            side[item_key(row)].append(row)
    before,after=groups
    names = [set(side) for side in fields]
    incomplete = [set(side) for side in fields]
    for i, items in enumerate((old, new)):
        for row in items:
            names[i].add(row.name)
            if not is_exact(row):
                incomplete[i].add(row.name)
    repeated=[0,0]
    entries=[]
    equal=[]
    blocked=[]
    repeat_ids=[]
    withheld=defaultdict(lambda: [0,0])
    def residual(reason,left,right):
        withheld[reason][0] += len(left)
        withheld[reason][1] += len(right)
    if not usable:
        residual("unusable-side",old,new)
        return entries,equal,repeated,blocked,repeat_ids,withheld
    for key in sorted(before.keys()|after.keys()):
        left,right=before.get(key,[]),after.get(key,[])
        if max(len(left),len(right))>1:
            repeat_ids.append({"kind":key[0],"name":key[1]})
            repeated[0]+=len(left)
            repeated[1]+=len(right)
            residual("unknown-occurrence",left,right)
            continue
        x=left[0] if left else None
        y=right[0] if right else None
        if not all(is_exact(row) for row in (x,y) if row):
            residual("no-fingerprint",left,right)
            continue
        name = key[1]
        missing_kind = (not left and name in names[0]) or (not right and name in names[1])
        if missing_kind and (name in incomplete[0] or name in incomplete[1]):
            blocked.append({"kind":key[0], "name":key[1]})
            residual("kind-changed",left,right)
            continue
        regions=[]
        if x and y:
            regions=sorted(k for k,a,b in zip(REGIONS,x.regions,y.regions) if a!=b)
        change=("changed" if regions else "equal") if x and y else "added" if y else "removed"
        statement = {"change":change,"kind":key[0],"name":key[1],"shape":(x or y).shape,
            "regions":regions,
            "before":None if x is None else [x.start,x.end],"after":None if y is None else [y.start,y.end]}
        (equal if change == "equal" else entries).append(statement)
    return entries,equal,repeated,blocked,repeat_ids,withheld

def document(subject,commit,path,before,after,target=None):
    old,old_members=before
    new,new_members=after
    entries,equal,repeat,blocked,repeat_ids,withheld=expected(old_members,new_members,not(old["unusable"] or new["unusable"]),
        (old["fields"],new["fields"]))
    if old.get("skip") or new.get("skip"):
        entries,equal,repeat,blocked,repeat_ids,withheld=[],[],[0,0],[],[],{}
    if target:
        witnessed=[row for row in entries if row["kind"]==target["kind"] and row["name"]==target["name"]]
        assert len(witnessed)==1 and witnessed[0]["regions"]==["context"],target
    return {"subject":subject,"commit":commit,"path":path,"before":old,"after":new,"entries":entries,"equal":equal,
            "repeat":repeat,"repeat_ids":repeat_ids,"kind_boundaries":blocked,"coverage_residuals":withheld,"seeded":target is not None,"target":target}

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("counts", type=Path)
    parser.add_argument("corpus", type=Path)
    parser.add_argument("out", type=Path)
    parser.add_argument("--subjects", nargs="+", default=("fastapi", "flask", "django"))
    parser.add_argument("--seed-dir", type=Path)
    parser.add_argument("--grammar", type=Path, required=True)
    args = parser.parse_args()
    counts, corpus, out = args.counts, args.corpus, args.out
    grammar = Stream([args.grammar])
    with gzip.GzipFile(filename=out,mode="wb",mtime=0) as school:
        def record(site):
            school.write((json.dumps(site,separators=(",",":"))+"\n").encode())
        for subject in args.subjects:
            repo=corpus/subject
            manifest=json.loads((counts/f"{subject}-input.json").read_text())
            blob=Stream(["git","-C",repo,"cat-file","--batch"])
            @lru_cache(maxsize=128)
            def observation(oid):
                return snapshot(git_blob(blob,oid),grammar)
            for commit,_,path,old,new,a,b in manifest["revisions"]:
                if a in {"100644","100755"} and b in {"100644","100755"}:
                    record(document(subject,commit,path,observation(old),observation(new)))
            blob.close()

        seed = args.seed_dir or counts/"t49-registered"
        receipt=json.loads((seed/"receipt.json").read_bytes())
        assert receipt["seed"]==54 and len(receipt["cases"])==80
        for row in receipt["cases"]:
            i=row["index"]
            snapshots = []
            for side in ("before", "after"):
                raw = (seed/f"{i:03d}-{side}.py").read_bytes()
                if hashlib.sha256(raw).hexdigest() != row[side][2]:
                    raise ValueError(f"seed receipt does not match {i:03d}-{side}.py")
                snapshots.append(snapshot(raw,grammar))
            a,b = snapshots
            record(document(row["subject"],row["commit"],row["path"],a,b,
                {key:row[key] for key in ("mode","kind","name")}))
    grammar.close()

if __name__=="__main__":
    main()
