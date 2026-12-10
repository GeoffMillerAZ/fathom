"""Count physical edit sites once per A5 shape."""

from collections import Counter, defaultdict
import hashlib
import json
from pathlib import Path
import sys

from grade import records
from seed_short import native_rows

MIN_SITES = 10
MIN_SUPPLY = 30


def site_key(case):
    return case["source_id"], *case["site"]


def aggregate(witnesses, shapes):
    grades = Counter()
    sites = defaultdict(set)
    for case in witnesses:
        anchor = case["before"].get("start",case.get("anchor"))
        for shape in shapes[case["source_id"],anchor]:
            grades[shape] += 1
            sites[shape].add(site_key(case))
    return grades,sites


def verify(supply, sites):
    short={shape:len(sites[shape]) for shape in supply if supply[shape]>=MIN_SUPPLY
           and len(sites[shape])<MIN_SITES}
    if short:
        raise ValueError(f"A5 distinct site floor missed: {short}")


def control():
    rows=[{"case":"trailing-comma","source_id":"subject:0","site":[i,i],"before":{"start":i+20}}
          for i in range(9)]
    rows.append({"case":"trailing-comma","source_id":"subject:0","site":[8,8],"before":{"start":5}})
    shapes={("subject:0",row["before"]["start"]):["chain"] for row in rows}
    grades,sites=aggregate(rows,shapes)
    assert grades["chain"]==10 and len(sites["chain"])==9
    try:
        verify({"chain":30},sites)
    except ValueError as error:
        return str(error)
    raise AssertionError("duplicate ancestor replay satisfied the distinct site floor")


def main(q, pools, receipt):
    proof=q/"t61-proof"
    shapes={(row["id"],f["start"]):f["shape"]+["value/"+f["value"]]
            for row,_,_,facts in native_rows(q) for f in facts}
    sources=[proof/f"{pool}-witnesses.jsonl" for pool in pools]
    supply=Counter(s for ss in shapes.values() for s in ss)
    grades,sites=aggregate((row for source in sources for row in records(source)), shapes)
    hashes={}
    for source in sources:
        with source.open("rb") as handle:
            hashes[source.name]=hashlib.file_digest(handle,"sha256").hexdigest()
    site_rows={shape:sorted(list(sites[shape])) for shape in sorted(supply)}
    qualifying={shape:{"native":n,"a2_grades":grades[shape],"a2_sites":len(sites[shape]),
                       "graded":n>=MIN_SUPPLY} for shape,n in sorted(supply.items())}
    receipt.write_text(json.dumps({"input_sha256":hashes,"counts":qualifying,"sites":site_rows,
                                   "rejected_ancestor_control":control()},indent=2,sort_keys=True)+"\n")
    print(json.dumps(qualifying,indent=2,sort_keys=True))
    verify(supply,sites)


if __name__=="__main__":
    q=Path(sys.argv[1])
    receipt=Path(sys.argv[2])
    main(q,sys.argv[3:] or ["unique","shapes","short"],receipt)
