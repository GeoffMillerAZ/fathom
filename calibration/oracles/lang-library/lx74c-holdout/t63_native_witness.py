"""Freeze Markdown history and seeded expectations before the product reads them."""
import argparse
import base64
from collections import Counter, defaultdict
import gzip
import hashlib
import json
from pathlib import Path

from census import blob, process, scrubbed, snapshot
from check_b6_native import predicted

def witness(parser, identity, path, inputs):
    sides=[snapshot(parser,path,raw) for raw in inputs]
    output={"identity":identity,"path":path,"source":[base64.b64encode(x).decode() for x in inputs],
            "sha256":[hashlib.sha256(x).hexdigest() for x in inputs],
            "sides":[{"skip":s["skip"],"usable":s["usable"],"withholds":s["withholds"],
                      "sections":[{"name":scrubbed(r["name"]),"level":r["level"],"line":r["start"],
                                   "end_line":r["end"],"empty":not r["body"]} for r in s["sections"]]}
                     for s in sides]}
    if not any(s["skip"] for s in sides):
        req={"transport":"sdk","paths":{"before":path,"after":path}}
        output["document"], output["regions"] = predicted(path,req,sides)
    return output

def history(parser, plan):
    for subject in plan["selection"]:
        with process(["git","-C",subject["root"],"cat-file","--batch"]) as reader:
            for site in subject["files"]:
                identity={"subject":subject["name"],"commit":site["commit"],"class":"history"}
                raw=[blob(reader,site[side]) for side in ("before","after")]
                yield witness(parser,identity,site["path"],raw)

def seeded(parser, root):
    plan=json.loads((root/"manifest.json").read_bytes())
    for label,cases in plan["seeded"].items():
        for site in cases:
            raw=[(root/f"{site['key']}.{side}.md").read_bytes() for side in ("before","after")]
            identity={"subject":site["site"]["subject"],"commit":site["site"]["commit"],"class":label}
            row=witness(parser,identity,site["path"],raw)
            assert row["sha256"]==site["sha256"]
            assert row["document"]==site["expected"] and row["regions"]==site["changes"]
            yield row

def main():
    p=argparse.ArgumentParser(description=__doc__)
    for name in ("node","instrument","input","seeds","output"):
        p.add_argument(name,type=Path)
    a=p.parse_args()
    plan=json.loads(a.input.read_bytes())
    counter=defaultdict(Counter)
    with process([a.node,Path(__file__).with_name("native_side.cjs"),a.instrument]) as parser,           gzip.GzipFile(filename=a.output,mode="xb",mtime=0) as out:
        for generator,source in ((history,plan),(seeded,a.seeds)):
            for row in generator(parser,source):
                bar=counter[row["identity"]["class"]]
                bar["revisions"]+=1
                for side,snap in enumerate(row["sides"]):
                    bar[f"sections:{side}"]+=len(snap["sections"])
                    if snap["skip"]:
                        bar[f"skip:{side}:{snap['skip']}"]+=1
                if "document" in row:
                    for e in row["document"]["entries"]:
                        bar[e["kind"]]+=1
                    for residual in row["document"]["residuals"]:
                        bar["residual:"+residual["reason"]+":before"]+=residual["before"]
                        bar["residual:"+residual["reason"]+":after"]+=residual["after"]
                out.write((json.dumps(row,separators=(",",":"))+"\n").encode())
    print(json.dumps(counter,sort_keys=True,indent=2))

if __name__=="__main__":
    main()
