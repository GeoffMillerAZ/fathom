"""Supply ten A2 whitespace sites on each natural shape when available."""

from collections import Counter
import json
from pathlib import Path
import sys

from grade import fmt, records
from lexer import scan
from seed_pairs import add, field_edits, node
from seed_short import native_rows


def run(q):
    proof = q/"t61-proof"
    already = list(records(proof/"pairs-witnesses.jsonl"))
    used = {(s["source_id"],s["before"]["start"]) for s in already if s["case"]=="whitespace"}
    seen = Counter()
    for s in already:
        seen.update(s["shape"])
    supply = Counter()
    rows = list(native_rows(q))
    for _,_,_,facts in rows:
        for f in facts:
            supply.update(f["shape"])
    target = {k for k,v in supply.items() if v >= 30}
    samples = []
    cue = q/"native/bin/cue-v0.16.1"
    for row, raw, tokens, facts in rows:
        narrow = {k for k in target if seen[k] < 10}
        if not narrow:
            break
        starts = [t.start for t in tokens]
        for f in facts:
            anchor = f["start"]
            if not narrow.intersection(f["shape"]) or (row["id"],anchor) in used:
                continue
            _,lo,hi,new = next(e for e in field_edits(raw,tokens,starts,f) if e[0]=="whitespace")
            updated = raw[:lo]+new+raw[hi:]
            new_tokens = scan(updated)
            a,b = node(tokens,starts,anchor),node(new_tokens,[t.start for t in new_tokens],anchor)
            if a[2:] != b[2:] or fmt(cue,updated)[0] is None:
                continue
            add(samples,row,f,"whitespace",raw,updated,(lo,hi),a,b,anchor)
            used.add((row["id"],anchor))
            seen.update(f["shape"])
            narrow = {k for k in target if seen[k]<10}
    with (proof/"shapes-witnesses.jsonl").open("w") as file:
        for record in samples:
            file.write(json.dumps(record,separators=(",",":"))+"\n")
    print(json.dumps({"supply":supply,"a2":seen,"added":len(samples)},sort_keys=True))
    if any(seen[k]<10 for k in target):
        raise SystemExit("incomplete shape supply")


if __name__ == "__main__":
    run(Path(sys.argv[1]))
