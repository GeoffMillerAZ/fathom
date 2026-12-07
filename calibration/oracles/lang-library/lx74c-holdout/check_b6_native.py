"""Check preregistered B6 document projections against the landed native oracle."""
import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path

from census import before_after, groups, process, scrubbed, snapshot

def written_heading(row):
    return row["heading"][0].encode().lstrip(b" ").lstrip(b"#")

def predicted(path, fixture, sides):
    out = {"path":path,"partial":False,"entries":[],"residuals":[{
        "record":"<document>", "reason":"outside-exact-scope",
        "before":int(sides[0]["present"]),"after":int(sides[1]["present"]),
    }]}
    after = Path(path).stem
    counts = Counter()
    regions = []
    if not all(side["usable"] for side in sides):
        counts["no-fingerprint",0] = len(sides[0]["sections"])
        counts["no-fingerprint",1] = len(sides[1]["sections"])
    elif fixture["transport"] == "sdk" and Path(fixture["paths"]["before"]).stem != after:
        counts["unknown-identity",0] = len(sides[0]["sections"])
        counts["unknown-identity",1] = len(sides[1]["sections"])
    else:
        indexed = [groups(s["sections"],lambda row:scrubbed(row["name"])) for s in sides]
        for name,old,new in before_after(indexed):
            if max(len(old),len(new)) > 1:
                counts["unknown-occurrence",0] += len(old)
                counts["unknown-occurrence",1] += len(new)
                continue
            a,b = old[0] if old else None,new[0] if new else None
            identity = {"dialect":"markdown","kind":"DocChunk","name":name,"owner":after,"occurrence":1}
            if a and b:
                changed_level = a["level"] != b["level"]
                unknown = (not changed_level and a["name"] != b["name"]) or (
                    changed_level and written_heading(a) != written_heading(b))
                if unknown:
                    counts["unknown-identity",0] += 1
                    counts["unknown-identity",1] += 1
                    continue
                differing = [region for region,k in (("signature","level"),("body","body")) if a[k]!=b[k]]
                if not differing:
                    continue
                kind = "changed"
                regions.append((name,differing))
            else:
                kind = "added" if b else "removed"
            item = {"kind":kind,"identity":identity}
            for s,row in (("before",a),("after",b)):
                if row:
                    item[s] = {"signature":f"h{row['level']}","line":row["start"],"end_line":row["end"]}
            out["entries"].append(item)
    for reason in sorted({reason for reason,_ in counts}):
        b,a = counts[reason,0],counts[reason,1]
        if b or a:
            out["residuals"].append({"record":"symbol","reason":reason,"before":b,"after":a})
    return out,dict(regions)

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("node",type=Path)
    p.add_argument("oracle",type=Path)
    p.add_argument("fixtures",type=Path)
    a=p.parse_args()
    cases=json.loads((a.fixtures/"manifest.json").read_bytes())
    matched=0
    with process([a.node,Path(__file__).with_name("native_side.cjs"),a.oracle]) as parser:
        for fixture in cases:
            root=a.fixtures/fixture["label"]
            sides=[]
            for s in ("before","after"):
                input=fixture["inputs"][s]
                src=(root/input["file"]).read_bytes()
                assert hashlib.sha256(src).hexdigest() == input["sha256"], fixture["label"]
                assert len(src)==input["bytes"], fixture["label"]
                sides.append(snapshot(parser,fixture["paths"][s],src))
            result,regions=predicted(fixture["paths"]["after"],fixture,sides)
            expected=json.loads((a.fixtures/fixture["expectation"]).read_bytes())
            assert result==expected, (fixture["label"],result,expected)
            assert regions==fixture["regions"], (fixture["label"],regions,fixture["regions"])
            matched+=1
    print(json.dumps({"native_fixture_projections":matched, "disagreements":0}))

if __name__=="__main__":
    main()
