"""Select T49-R7 native-only context mutations from the frozen development files."""
import argparse
import ast
import base64
from collections import Counter, defaultdict
import hashlib
import json
from pathlib import Path
import random
import re
import tokenize

from skip_gate import predicted_skip
from native_history import KINDS, Stream, ancestors, git_blob, is_exact, item_key, names
from native_count import DEFS, Source

GROUPS = ("add", "remove", "reorder", "enclosing-class")
SEED = 54

def newline(raw):
    return next((m.group() for m in re.finditer(br"\r\n|\r|\n",raw)),b"\n")

def line_span(src,row):
    return src.offsets[row-1], src.offsets[row]

def decorator_line(src,dec):
    if dec.lineno!=dec.end_lineno:
        return None
    start,end=line_span(src,dec.lineno)
    return (start,end) if src.src[start:end].lstrip(b" \t").startswith(b"@") else None

def mutation(src,node,ancestors_of,kind):
    raw=src.src
    decorators=getattr(node,"decorator_list",[])
    if kind=="add":
        at=src.first_statement(node)
        row=max(i for i,v in enumerate(src.offsets[:-1]) if v<=at)
        start=src.offsets[row]
        prefix=raw[start:at]
        if prefix.strip(b" \t"):
            return None
        return start,start,prefix+b"@__fathom_context_probe__"+newline(raw)
    if kind=="remove":
        span=decorator_line(src,decorators[0]) if decorators else None
        return (*span,b"") if span else None
    if kind=="reorder":
        if len(decorators)<2:
            return None
        a,b=[decorator_line(src,d) for d in decorators[:2]]
        if not a or not b or a[1]!=b[0] or raw[slice(*a)]==raw[slice(*b)]:
            return None
        return a[0],b[1],raw[slice(*b)]+raw[slice(*a)]
    parent=next((p for p in ancestors_of if isinstance(p,ast.ClassDef)),None)
    if parent is None:
        return None
    tokens=iter(t for t in src.slice(src.start(parent),src.end(parent)) if t.raw)
    if next(tokens).raw!=b"class":
        raise ValueError("native class keyword missing")
    name=next(tokens)
    return name.start,name.end,b"__FathomContextProbe"

def inspect(raw):
    try:
        source=Source(raw)
        ast_nodes=list(ast.walk(source.tree))
        parents={child:node for node in ast_nodes for child in ast.iter_child_nodes(node)}
        order=sorted((n for n in ast_nodes if isinstance(n,DEFS)),key=lambda n:(n.lineno,n.col_offset))
        candidates=list(names(source.tree,source))
        frequencies=Counter(item_key(c) for c in candidates)
        indexed=defaultdict(list)
        for row in candidates:
            if row.shape!="assignment":
                indexed[(row.line,row.native_name,row.shape=="class")].append(row)
        # Match by shape, name and raw line to the byte-ranged AST node once.
        scope=[]
        for node in order:
            choices=indexed[(node.lineno,raw_name(source,node),isinstance(node,ast.ClassDef))]
            if len(choices)==1 and frequencies[item_key(choices[0])]==1 and is_exact(choices[0]):
                scope.append((node,choices[0]))
        return source,candidates,parents,scope
    except (SyntaxError,ValueError,UnicodeError,tokenize.TokenError):
        return None

def raw_name(source,node):
    # Inherit the same written-name projection as C3.
    from native_history import head_name
    return head_name(node,source)

def digest(raw):
    return hashlib.sha256(raw).hexdigest()

def stratified_draw(groups, cap, floor):
    """Reserve one allotment per mode, then use remaining eligible supply."""
    drawn = {group: 0 for group in groups}
    for group, candidates in groups.items():
        for _ in range(cap):
            row = next(candidates, None)
            if row is None:
                break
            drawn[group] += 1
            yield group, row
    retained = sum(drawn.values())
    while retained < floor:
        prior = retained
        for group, candidates in groups.items():
            row = next(candidates, None)
            if row is None:
                continue
            retained += 1
            yield group, row
            if retained == floor:
                break
        if prior == retained:
            raise ValueError(f"native supply {retained} below pooled floor {floor}: {drawn}")

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("counts", type=Path)
    parser.add_argument("corpus", type=Path)
    parser.add_argument("out", type=Path)
    parser.add_argument("--subjects", nargs="+", default=("fastapi", "flask", "django"))
    args = parser.parse_args()
    root, corpus, out = args.counts, args.corpus, args.out
    out.mkdir()
    rng=random.Random(SEED)
    slots={}
    entries=[]
    for label in args.subjects:
        repo=corpus/label
        slots[label]=Stream(["git","-C",repo,"cat-file","--batch"])
        frozen=json.loads((root/f"{label}-input.json").read_bytes())
        entries.extend((label,path,c,b) for c,_,path,_,b,_,mode in frozen["revisions"] if mode in {"100644","100755"})
    entries.sort()
    grammar=Stream([root/"grammar"])
    def accepted(raw):
        return grammar.cycle(base64.b64encode(raw))==b"ok\n"
    seen=set()
    summary=[]
    failures={}
    def candidates(kind):
        cohort=entries.copy()
        rng.shuffle(cohort)
        stats=Counter()
        failures[kind]=stats
        for label,path,commit,blob in cohort:
            raw=git_blob(slots[label],blob)
            skip = predicted_skip(raw)
            if skip:
                stats["original-skip:"+skip]+=1
                continue
            probe=inspect(raw)
            if not probe or not probe[3] or not accepted(raw):
                stats["original-refusal-or-no-candidate"]+=1
                continue
            source,_,parents,scope=probe
            rng.shuffle(scope)
            for node,entry in scope:
                uid=(label,blob,source.start(node))
                if uid in seen:
                    stats["previously-selected"]+=1
                    continue
                edit=mutation(source,node,list(ancestors(node,parents)),kind)
                if not edit:
                    stats["no-site"]+=1
                    continue
                start,end,insert=edit
                trial=raw[:start]+insert+raw[end:]
                skip = predicted_skip(trial)
                if skip:
                    stats["variant-skip:"+skip]+=1
                    continue
                altered=inspect(trial)
                if not altered:
                    stats["variant-native-refused"]+=1
                    continue
                key=item_key(entry)
                before_shape=entry.shape
                matches=[(n,e) for n,e in altered[3] if item_key(e)==key and e.shape==before_shape]
                if len(matches)!=1:
                    stats["identity-unpaired"]+=1
                    continue
                after_node,after=matches[0]
                if tuple(k for k,v,w in zip(("signature","body","context"),entry.regions,after.regions) if v!=w)!=("context",):
                    stats["orientation-not-context-only"]+=1
                    continue
                if not accepted(trial):
                    stats["variant-grammar-refused"]+=1
                    continue
                seen.add(uid)
                yield label,path,commit,blob,source,node,entry,start,end,raw,trial,altered,after_node
                break
    groups = {kind: candidates(kind) for kind in GROUPS}
    for kind,row in stratified_draw(groups, 20, 80):
        label,path,commit,blob,source,node,entry,start,end,raw,trial,altered,after_node = row
        index=len(summary)
        for side,data in (("before",raw),("after",trial)):
            (out/f"{index:03d}-{side}.py").write_bytes(data)
        summary.append(dict(index=index,mode=kind,subject=label,path=path,commit=commit,blob=blob,
            kind=KINDS[entry.shape],name=entry.name,regions=["context"],changes=[start,end],
            before=[source.start(node),source.end(node),digest(raw)],
            after=[altered[0].start(after_node),altered[0].end(after_node),digest(trial)]))
    for stream in slots.values():
        stream.close()
    grammar.close()
    (out/"receipt.json").write_text(json.dumps({"seed":SEED,"rejected":failures,"cases":summary},indent=2)+"\n")

if __name__=="__main__":
    main()
