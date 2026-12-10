"""A3 native edit witnesses and full-document span/value projections."""

import base64
from collections import Counter
import hashlib
import json
from pathlib import Path
import random
import sys

from grade import fmt
from lexer import LexicalError, scan
from seed_pairs import field_edits, node
from seed_short import native_rows, streams

SEED = 746103
KINDS = {"leaf", "optional", "comment", "reindent", "insert"}


def candidates(raw, tokens, starts, facts, f):
    anchor, end = f["start"], f["end"]
    if not any(anchor < s["start"] < end for s in facts):
        for kind, lo, hi, new in field_edits(raw, tokens, starts, f):
            if kind == "number":
                new = str(int(raw[lo:hi])+1).encode()
            if kind in {"string", "number"}:
                yield "leaf", [(lo, hi, new)], None
                break
    for kind, lo, hi, new in field_edits(raw, tokens, starts, f):
        if kind == "optional":
            yield kind, [(lo, hi, new)], None
            break
    line = raw.rfind(b"\n", 0, anchor)+1
    indent = raw[line:anchor]
    if not indent.strip():
        yield "comment", [(line, line, indent+b"// lx74b edited comment\n")], None
    if f["value"] != "struct":
        return
    if not {"multiline-string", "attribute"} & set(f["shape"]):
        positions = [i+1 for i in range(anchor, end) if raw[i]==10]
        if positions:
            yield "reindent", [(i,i,b"  ") for i in positions], None
    brace = next(t for t in tokens if anchor < t.start < end and t.text == b"{")
    name = f"lx74b_added_{anchor}"
    if name.encode() not in raw:
        added = (f'{f["name"]}.{name}', "CUEField", brace.end+1)
        yield "insert", [(brace.end,brace.end,b" "+name.encode()+b": 1,")], added


def shifted(anchor, edits):
    return anchor + sum(len(rep) - (end-start) for start,end,rep in edits if end <= anchor)


def changed_source(source, edits):
    for start,end,replacement in reversed(edits):
        source = source[:start]+replacement+source[end:]
    return source


def projections(old_tokens, new_tokens, old_starts, new_starts, facts, edits, owner, kind, added):
    before, after = [], []
    for f in facts:
        a = f["start"]
        b = shifted(a, edits)
        native = node(old_tokens,old_starts,a)
        changed = node(new_tokens,new_starts,b)
        signature_changed = kind == "optional" and a == owner["start"]
        body_changed = kind in {"leaf", "optional", "insert"} and a < edits[0][0] < native[1]
        if kind == "optional" and a == owner["start"]:
            body_changed = False
        if (native[2]!=changed[2]) != signature_changed or (native[3]!=changed[3]) != body_changed:
            raise ValueError("unexpected native stream change")
        for result, data in ((before,native),(after,changed)):
            result.append((f["name"], f["kind"], data[0], data[1], streams(data)))
    if added:
        name, typ, anchor = added
        native = node(new_tokens, new_starts, anchor)
        after.append((name, typ, anchor, native[1], streams(native)))
    return before, after


def evidence(q):
    rng = random.Random(SEED)
    cue = q/"native/bin/cue-v0.16.1"
    rows = list(native_rows(q))
    rng.shuffle(rows)
    accepted = Counter()
    rejected = Counter()
    manifest = []
    output = q/"t61-proof"
    with (output/"edits-witnesses.jsonl").open("w") as out:
        for row, source, tokens, facts in rows:
            if len(source) > 16000 or not facts:
                continue
            starts = [t.start for t in tokens]
            rng.shuffle(facts)
            for owner in facts:
                if all(accepted[k] == 80 for k in KINDS):
                    break
                for kind, edits, new in candidates(source,tokens,starts,facts,owner):
                    if accepted[kind] >= 80:
                        continue
                    changed = changed_source(source,edits)
                    try:
                        new_tokens = scan(changed)
                        newer = [t.start for t in new_tokens]
                        before,after = projections(tokens,new_tokens,starts,newer,facts,edits,owner,kind,new)
                    except (LexicalError, IndexError, ValueError):
                        rejected[kind,"native-projection"] += 1
                        continue
                    if fmt(cue,changed)[0] is None:
                        rejected[kind,"native-refused"] += 1
                        continue
                    site = {"id":row["id"],"path":row["path"],"case":kind,"symbol":owner["name"],
                            "edits":[(i,j,r.decode()) for i,j,r in edits],
                            "before_sha256":hashlib.sha256(source).hexdigest(),
                            "after_sha256":hashlib.sha256(changed).hexdigest()}
                    manifest.append(site)
                    payload = {**site, "before":{"src":base64.b64encode(source).decode(),"facts":before},
                               "after":{"src":base64.b64encode(changed).decode(),"facts":after}}
                    out.write(json.dumps(payload,separators=(",",":"))+"\n")
                    accepted[kind] += 1
            if all(accepted[k] == 80 for k in KINDS):
                break
    totals = {"seed":SEED,"counts":dict(accepted),"rejected":{"/".join(k):v for k,v in rejected.items()}}
    (output/"edits-manifest.json").write_text(json.dumps({**totals,"sites":manifest},indent=2)+"\n")
    print(json.dumps(totals,sort_keys=True))
    if any(accepted[k] != 80 for k in KINDS):
        raise SystemExit("incomplete A3 supply")


if __name__=="__main__":
    evidence(Path(sys.argv[1]))
