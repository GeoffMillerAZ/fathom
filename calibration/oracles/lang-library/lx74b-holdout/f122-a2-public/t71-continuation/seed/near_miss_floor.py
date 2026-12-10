"""Verify near-miss floors against physical source edit sites."""

from collections import Counter, defaultdict
import json
from pathlib import Path
import sys

from grade import records

KINDS={"number","operator","string","optional","quoted","attribute","list-comma"}


def verify(witnesses,kinds=KINDS):
    sites, symbols=defaultdict(set),defaultdict(set)
    row_counts=Counter()
    for row in witnesses:
        kind=row["case"]
        if kind not in kinds:
            continue
        # The observed field need not own the edit at its innermost depth.
        # The edit site, unlike the field anchor, identifies one mutation.
        sites[kind].add((row["source_id"],tuple(row["site"])))
        symbols[kind].add((row["source_id"],row["before"].get("start",row.get("anchor"))))
        row_counts[kind]+=1
    counts={kind:{"rows":row_counts[kind],"sites":len(sites[kind]),"symbols":len(symbols[kind])}
            for kind in sorted(kinds)}
    invalid=[kind for kind,r in counts.items() if r["sites"]<50 or r["symbols"]<30]
    if invalid:
        raise ValueError(f"source site or symbol floor missed: {invalid}; {counts}")
    return counts


def control():
    witnesses=[{"case":"number","source_id":"subject:0","site":[i,i+1],"before":{"start":i+100}}
               for i in range(50)]
    assert verify(witnesses,{"number"})["number"]=={"rows":50,"sites":50,"symbols":50}
    witnesses[-1]["site"]=witnesses[-2]["site"]
    try:
        verify(witnesses,{"number"})
    except ValueError as error:
        return str(error)
    raise AssertionError("a second symbol at the same edit satisfied the floor")


if __name__=="__main__":
    p=Path(sys.argv[1])
    control_result=control()
    counts=verify([*records(p/"unique-witnesses.jsonl"),*records(p/"short-witnesses.jsonl")])
    print(json.dumps({"near_miss":counts,"rejected_duplicate_control":control_result},sort_keys=True))
