"""T48 native witnesses and file-level supply, with the registered Git history."""
import argparse
import ast
from collections import Counter, defaultdict
from dataclasses import dataclass
from functools import lru_cache
import hashlib
import json
from pathlib import Path
import re
import subprocess
import tokenize
import warnings

from native_count import DEFS, Source

KINDS = {"function": "PythonFunc", "method": "PythonFunc", "class": "PythonClass", "assignment": "PythonVar"}
REGIONS = ("signature", "body", "context")
REGULAR = {"100644", "100755"}
BLOCKS = (ast.If, ast.Try, ast.TryStar, ast.For, ast.AsyncFor, ast.While, ast.Match, ast.With, ast.AsyncWith)

@dataclass(frozen=True)
class Occurrence:
    shape: str
    name: str
    native_name: str
    regions: tuple | None
    tags: tuple
    line: int
    start: int | None
    end: int | None

class Stream:
    def __init__(self, args):
        self.proc = subprocess.Popen(args, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    def cycle(self, row):
        self.proc.stdin.write(row + b'\n')
        self.proc.stdin.flush()
        return self.proc.stdout.readline()
    def close(self):
        self.proc.stdin.close()
        if self.proc.wait():
            raise RuntimeError("input process failed")

def git(root, *args):
    return subprocess.check_output(["git", "-C", root, *args])

def freeze(root, pin):
    selected = git(root, "log", "--first-parent", "-n", "200", "--format=%H", pin, "--", "*.py").decode().splitlines()
    if len(selected) != 200:
        raise ValueError(f"{root.name}: insufficient history: {len(selected)}")
    # The ruling explicitly includes the pin even when the path filter skips it.
    commits = list(dict.fromkeys([pin, *selected]))
    parents = git(root, "rev-list", "--parents", "--no-walk=unsorted", *commits).decode().splitlines()
    revisions = []
    for full in parents:
        c, p, *_ = full.split()
        records = git(root, "diff", "--no-renames", "--diff-filter=M", "--raw", "--no-abbrev", "-z", p, c, "--", "*.py").split(b'\0')
        for meta, raw in zip(records[::2], records[1::2]):
            m1, m2, before, after, status = meta.decode().split()
            assert status == 'M'
            revisions.append([c, p, raw.decode('utf-8'), before, after, m1[1:], m2])
    return {"pin": pin, "selected_commits": selected, "including_pin": commits, "revisions": revisions}

def git_blob(stream, oid):
    report = stream.cycle(oid.encode())
    ref, kind, size = report.split()
    assert ref == oid.encode() and kind == b"blob"
    body = stream.proc.stdout.read(int(size))
    assert stream.proc.stdout.read(1) == b"\n"
    return body

def py_ast(raw):
    try:
        with warnings.catch_warnings():
            warnings.simplefilter("ignore", SyntaxWarning)
            tree = ast.parse(raw)
            compile(tree, "<native>", "exec", dont_inherit=True)
        return tree, None
    except (SyntaxError, ValueError) as exc:
        return None, type(exc).__name__

def head_name(n, src):
    if src is None:
        return n.name if isinstance(n, DEFS) else (n.targets[0] if isinstance(n, ast.Assign) else n.target).id
    start, end = src.start(n), src.end(n)
    if isinstance(n, DEFS):
        prefix = [t for t in src.slice(start, min(end, src.start(n.body[0]))) if t.raw]
        key = b'class' if isinstance(n, ast.ClassDef) else b'def'
        i = next(i for i, t in enumerate(prefix) if t.raw == key)
        return prefix[i+1].raw.decode()
    target = n.targets[0] if isinstance(n, ast.Assign) else n.target
    return src.src[src.start(target):src.end(target)].decode()

def assignments(tree):
    return [n for n in tree.body
            if (isinstance(n, ast.Assign) and len(n.targets)==1 and isinstance(n.targets[0], ast.Name))
            or (isinstance(n, ast.AnnAssign) and isinstance(n.target, ast.Name))]

def ancestors(n, parents):
    up = parents.get(n)
    while up is not None:
        yield up
        up = parents.get(up)

def blocking_module_targets(node, chain, src):
    if any(isinstance(parent, DEFS) for parent in chain):
        return ()
    if isinstance(node, ast.AnnAssign):
        if node.value is None or not node.simple:
            return ()
        target = node.target
    else:
        target = node.targets[0]
    if isinstance(target, ast.Name):
        # The AST also uses Name for a parenthesized assignment target.
        return (target,) if src.start(target) == src.start(node) else ()
    if not isinstance(target, ast.Tuple):
        return ()
    # A bare item in a written pattern list is an occurrence. CPython
    # discards its surrounding parentheses, so recover the written depth.
    depth = 0
    bare = set()
    for token in src.slice(src.start(target), src.end(target)):
        if token.raw in (b"(", b"[", b"{"):
            depth += 1
        elif token.raw in (b")", b"]", b"}"):
            depth -= 1
        elif depth == 0 and token.kind == tokenize.NAME:
            bare.add(token.start)
    return tuple(item for item in target.elts if isinstance(item, ast.Name) and src.start(item) in bare)

def names(tree, src):
    all_nodes = list(ast.walk(tree))
    parents = {child: node for node in all_nodes for child in ast.iter_child_nodes(node)}
    defs = [n for n in all_nodes if isinstance(n, DEFS)]
    written = {n: head_name(n,src) for n in defs}
    regions = {(x.start,x.end): tuple(x.regions[k] for k in REGIONS) for x in src.candidates()} if src else {}
    direct = set(assignments(tree))
    blockers = {}
    if src:
        for node in all_nodes:
            if not isinstance(node, (ast.Assign, ast.AnnAssign)) or node in direct:
                continue
            targets = blocking_module_targets(node, list(ancestors(node, parents)), src)
            if targets:
                blockers[node] = targets
    for n in sorted(defs + list(direct) + list(blockers), key=lambda n: (n.lineno,n.col_offset)):
        if n in blockers:
            reason = "shared-spec" if parents[n] is tree else "conditional"
            for target in blockers[n]:
                written_name = src.src[src.start(target):src.end(target)].decode()
                yield Occurrence("assignment", written_name, written_name, None, (reason,),
                                 n.lineno, None, None)
            continue
        chain = list(ancestors(n,parents))
        owner = next((p for p in chain if isinstance(p,DEFS)), None)
        if isinstance(n, ast.ClassDef):
            shape = "class"
        elif isinstance(n, DEFS):
            shape = "method" if isinstance(owner,ast.ClassDef) else "function"
        else:
            shape = "assignment"
        raw_name = written[n] if n in written else head_name(n, src)
        public = f"{written[owner]}.{raw_name}" if shape=="method" else raw_name
        normalized = n.name if n in written else (n.targets[0] if isinstance(n,ast.Assign) else n.target).id
        tags = []
        for d in getattr(n,"decorator_list", []):
            expr = d.func if isinstance(d,ast.Call) else d
            leaf = expr.id if isinstance(expr,ast.Name) else expr.attr if isinstance(expr,ast.Attribute) else ""
            if leaf in {"property","setter","deleter","getter"}:
                tags.append("property-pair")
            if leaf == "overload":
                tags.append("overload")
        if any(isinstance(p,BLOCKS) for p in chain if not isinstance(p,DEFS)):
            tags.append("conditional")
        if any(isinstance(p,(ast.FunctionDef,ast.AsyncFunctionDef)) for p in chain):
            tags.append("nested-helper" if shape in ("function","method") else "nested-class")
        exact_regions = regions.get((src.start(n),src.end(n))) if src else None
        if exact_regions is None and src and isinstance(n,ast.AnnAssign) and n.value is None:
            start,end = src.start(n),src.end(n)
            exact_regions = (src.stream(start,end), None, (src.futures,None,()))
            tags.append("annotation-without-value")
        if normalized != raw_name:
            tags.append("written-spelling-differs-from-ast")
        yield Occurrence(shape,public,raw_name,exact_regions,tuple(tags),n.lineno,
                         src.start(n) if src else None, src.end(n) if src else None)

def parse(raw, grammar):
    tree, failure = py_ast(raw)
    if failure:
        return [], failure, "cpython-refused"
    try:
        src = Source(raw)
        rows = list(names(tree,src))
    except (ValueError, tokenize.TokenError, IndentationError, UnicodeError) as error:
        return list(names(tree,None)), None, type(error).__name__
    if grammar != "ok":
        return rows,None,grammar
    if not any(row.regions is not None and "annotation-without-value" not in row.tags for row in rows):
        return rows,None,"no-exact-occurrence"
    return rows,None,None

def item_key(row):
    return (KINDS[row.shape],row.name)

def classify_repeat(rows):
    tags = {tag for row in rows for tag in row.tags}
    for cause in ("property-pair","overload","conditional","nested-helper","nested-class"):
        if cause in tags:
            return cause
    if all(row.shape=="assignment" for row in rows):
        return "rebinding"
    return "other"

def is_exact(row):
    return row.regions is not None and 'annotation-without-value' not in row.tags

def read_pair(stats, a, b, path):
    sides = (a,b)
    stats["c1:file-revisions"] += 1
    owner = re.split(r"[/\\]",path)[-1].rsplit(".",1)[0]
    if not owner:
        stats["c3:empty-owner-revisions"] += 1
    if not owner.isidentifier():
        stats["c3:non-identifier-owner-revisions"] += 1
    if path.endswith('/__init__.py') or path=="__init__.py":
        stats["c3:package-init-revisions"] += 1
    groups = []
    for side,(rows,refused,unusable) in zip(("before","after"),sides):
        by_id = defaultdict(list)
        for row in rows:
            stats[f"c1:{side}:{row.shape}"] += 1
            if is_exact(row) and (unusable is None or unusable=="no-exact-occurrence"):
                stats[f"c2:exact:{side}:{row.shape}"] += 1
            if not owner or not row.name:
                stats[f"c3:unknown:{side}:{row.shape}"] += 1
            else:
                by_id[item_key(row)].append(row)
            for tag in row.tags:
                stats[f"c3:tag:{tag}"] += 1
        if unusable:
            stats[f"c6:{side}:{unusable}"] += 1
        groups.append(by_id)
    reasons = [side[2] for side in sides]
    if any(reasons):
        kind = "cpython-refused" if any(side[1] for side in sides) else "cpython-accepted"
        stats[f"c6:file-unusable:{kind}"] += 1
    if any(side[1] for side in sides):
        return
    before,after = groups
    def contextual_names(group):
        result = {}
        for (_,name), rows in group.items():
            result[name] = result.get(name, True) and all(is_exact(row) for row in rows)
        return result
    before_names, after_names = contextual_names(before), contextual_names(after)
    edits = ungraded = repeats = 0
    for identity in sorted(before.keys() | after.keys()):
        old, new = before.get(identity,[]), after.get(identity,[])
        if max(len(old),len(new))>1:
            cause = classify_repeat(old+new)
            stats[f"c4:{cause}:groups"] += 1
            stats[f"c4:{cause}:before"] += len(old)
            stats[f"c4:{cause}:after"] += len(new)
            repeats += 1
            continue
        x = old[0] if old else None
        y = new[0] if new else None
        shape = (x or y).shape
        if not x or not y:
            outcome = "removed" if x else "added"
        elif x.regions is None or y.regions is None:
            stats[f"c1:ungraded:{shape}"] += 1
            ungraded += 1
            continue
        else:
            changed = tuple(k for k,p,q in zip(REGIONS,x.regions,y.regions) if p!=q)
            outcome = "changed" if changed else "equal"
            if changed == ("context",):
                stats[f"c1:context-only:{shape}"] += 1
        stats[f"c1:{outcome}:{shape}"] += 1
        if outcome != "equal":
            edits += 1
        name = identity[1]
        kind_boundary = (not old and name in before_names) or (not new and name in after_names)
        kind_refused = kind_boundary and not (before_names[name] and after_names[name])
        if kind_refused:
            stats[f"c3:kind-boundary-refused:{outcome}:{shape}"] += 1
        if not kind_refused and not any(reasons) and owner and all(is_exact(row) for row in (x,y) if row):
            stats[f"c2:admitted:{outcome}:{shape}"] += 1
            if outcome=="changed" and changed==("context",):
                stats[f"c2:admitted:context-only:{shape}"] += 1
    if repeats:
        stats["c4:file-revisions"] += 1
    if edits == 0 and ungraded == 0 and owner:
        stats["c5:no-once-per-side-change"] += 1
        if not repeats:
            stats["c5:no-once-per-side-change:no-repeats"] += 1
        if not any(reasons):
            stats["c5:no-once-per-side-change:usable"] += 1

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("mode",choices=("freeze","count"))
    ap.add_argument("root",type=Path)
    ap.add_argument("pin")
    ap.add_argument("manifest",type=Path)
    ap.add_argument("--grammar",type=Path)
    args = ap.parse_args()
    if args.mode=="freeze":
        args.manifest.write_text(json.dumps(freeze(args.root,args.pin),indent=2)+"\n")
        return
    raw_manifest = args.manifest.read_bytes()
    manifest = json.loads(raw_manifest)
    assert manifest["pin"] == args.pin
    blob = Stream(["git","-C",args.root,"cat-file","--batch"])
    grammar = Stream([args.grammar]) if args.grammar else None
    @lru_cache(maxsize=128)
    def inspect(oid):
        import base64
        raw = git_blob(blob,oid)
        outcome = grammar.cycle(base64.b64encode(raw)).decode().strip() if grammar else "ok"
        if outcome not in {"ok","grammar-error"}:
            raise RuntimeError("unknown grammar response")
        return parse(raw,outcome)
    stats = Counter()
    for c,p,path,a,b,m1,m2 in manifest["revisions"]:
        if m1 not in REGULAR or m2 not in REGULAR:
            stats["nonregular-revisions"] += 1
            continue
        read_pair(stats,inspect(a),inspect(b),path)
    blob.close()
    if grammar:
        grammar.close()
    print(json.dumps({"pin":args.pin,"frozen_sha256":hashlib.sha256(raw_manifest).hexdigest(),
                      "grammar":bool(grammar),"counts":dict(sorted(stats.items()))},indent=2))

if __name__ == "__main__":
    main()
