"""Add source sites for three T61 A2 strata after retaining the first read."""

from collections import Counter, defaultdict
import hashlib
import json
from pathlib import Path
import random
import sys

from grade import fmt, records
from lexer import LexicalError, scan
from seed_pairs import add, field_edits, node
from seed_short import native_rows

KINDS = {"number","operator","string"}
MINIMUM = 50
SEED = 7474


def source_key(row):
    return row["source_id"],tuple(row["site"])


def section_key(row):
    return row["source_id"],row["before"]["start"]


def counted(pool):
    sites, symbols = defaultdict(set), defaultdict(set)
    for row in pool:
        kind = row["case"]
        if kind in KINDS:
            sites[kind].add(source_key(row))
            symbols[kind].add(section_key(row))
    return {k:{"sites":len(sites[k]),"symbols":len(symbols[k])} for k in sorted(KINDS)}


def evidence(q):
    proof=q/"t61-proof"
    before=list(records(proof/"pairs-witnesses.jsonl"))
    selected, displaced=[],[]
    sites, symbols = defaultdict(set), defaultdict(set)
    for w in before:
        kind=w["case"]
        if kind not in KINDS:
            selected.append(w)
            continue
        key=source_key(w)
        if key in sites[kind]:
            displaced.append(w)
            continue
        sites[kind].add(key)
        symbols[kind].add(section_key(w))
        selected.append(w)
    old_sites=counted(selected)
    rows=list(native_rows(q))
    rng=random.Random(SEED)
    rng.shuffle(rows)
    rejects=Counter()
    supplements=[]
    cue=q/"native/bin/cue-v0.16.1"
    for row,raw,tokens,facts in rows:
        starts=[t.start for t in tokens]
        rng.shuffle(facts)
        for fact in facts:
            anchor=fact["start"]
            if all(len(sites[k])>=MINIMUM for k in KINDS):
                break
            old=node(tokens,starts,anchor)
            for kind, lo, hi, replacement in field_edits(raw,tokens,starts,fact):
                key=row["id"],(lo,hi)
                section=row["id"],anchor
                if kind not in KINDS or len(sites[kind])>=MINIMUM or key in sites[kind] or section in symbols[kind]:
                    continue
                changed=raw[:lo]+replacement+raw[hi:]
                try:
                    new_tokens=scan(changed)
                    new=node(new_tokens,[t.start for t in new_tokens],anchor)
                except (LexicalError, IndexError):
                    rejects[kind,"lexical"]+=1
                    continue
                if old[2:]==new[2:]:
                    rejects[kind,"equal-streams"]+=1
                    continue
                if fmt(cue,changed)[0] is None:
                    rejects[kind,"native-refused"]+=1
                    continue
                add(supplements,row,fact,kind,raw,changed,(lo,hi),old,new,anchor)
                sites[kind].add(key)
                symbols[kind].add(section)
        if all(len(sites[k])>=MINIMUM for k in KINDS):
            break
    revised=selected+supplements
    assert all(v["sites"]==50 and v["symbols"]>=30 for v in counted(revised).values())
    with (proof/"unique-witnesses.jsonl").open("w") as handle:
        for w in revised:
            handle.write(json.dumps(w,separators=(",",":"))+"\n")
    copies=[{**w,**{side:{k:v for k,v in w[side].items() if k!="src"} for side in ("before","after")}}
            for w in supplements]
    manifest={"seed":SEED,"first_unique":old_sites,"graded":counted(revised),
              "displaced_duplicate_sites":dict(Counter(w["case"] for w in displaced)),
              "supplements":copies,"rejected":{"/".join(k):v for k,v in rejects.items()},
              "initial_manifest_sha256":hashlib.sha256((proof/"pairs-manifest.json").read_bytes()).hexdigest()}
    (proof/"unique-manifest.json").write_text(json.dumps(manifest,indent=2)+"\n")
    print(json.dumps({k:v for k,v in manifest.items() if k!="supplements"},sort_keys=True))


if __name__=="__main__":
    evidence(Path(sys.argv[1]))
