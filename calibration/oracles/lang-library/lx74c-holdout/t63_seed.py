"""Freeze T63 Markdown shape supply and its native document expectations."""
import argparse
import base64
from collections import Counter, defaultdict
import hashlib
import json
from pathlib import Path
import random
import re

from census import blob, before_after, groups, process, scrubbed, snapshot
from check_b6_native import predicted, written_heading

SEED=7463

def snapshots(parser,path,sources):
    return [snapshot(parser,path,x) for x in sources]

def level_region(source,row,new_level,heading=None):
    lines=source.splitlines(keepends=True)
    i=row["start"]-1
    old=lines[i]
    line_end=b"\r\n" if old.endswith(b"\r\n") else b"\n" if old.endswith(b"\n") else b""
    if heading is None:
        marker=re.match(rb"([ ]{0,3})#{1,6}(?=[ \t\r\n]|$)",old)
        if marker is None:
            raise ValueError("native ATX marker is missing")
        replacement=marker[1]+b"#"*new_level+old[marker.end():]
    else:
        replacement=b"#"*new_level+b" "+heading+line_end
    return b"".join([*lines[:i],replacement,*lines[i+1:]])

def empty_body(source,row):
    lines=source.splitlines(keepends=True)
    return b"".join(lines[:row["start"]]+lines[row["end"]:])

def seed_case(parser,path,site,kind,source_pair,target):
    side=snapshots(parser,path,source_pair)
    request={"transport":"cmd","paths":{"before":path,"after":path}}
    doc,changes=predicted(path,request,side)
    case={"kind":kind,"path":path,"site":site,"bytes":source_pair,"expected":doc,"changes":changes}
    wanted=changes.get(target.get("name"),[])
    if kind=="level-only" and wanted != ["signature"]:
        return None
    if kind=="empty-body" and wanted != ["body"]:
        return None
    if kind in ("level-closing-hash","level-userinfo") and not any(x["reason"]=="unknown-identity" for x in doc["residuals"]):
        return None
    if kind=="crlf" and (doc["entries"] or not side[1]["crlf"]):
        return None
    if kind=="crlf-body" and (not all(s["crlf"] for s in side) or wanted != ["body"]
                              or len(doc["entries"]) != 1):
        return None
    if kind in ("empty-heading","bom") and not any(x["reason"]=="no-fingerprint" for x in doc["residuals"]):
        return None
    return case

def natural_and_candidates(parser,plan):
    natural=defaultdict(list)
    candidates=[]
    for subject in plan["selection"]:
        with process(["git","-C",subject["root"],"cat-file","--batch"]) as reader:
            for item in subject["files"]:
                source_pair=[blob(reader,item[x]) for x in ("before","after")]
                side=snapshots(parser,item["path"],source_pair)
                if not all(x["usable"] for x in side):
                    continue
                maps=[groups(x["sections"],lambda r:scrubbed(r["name"])) for x in side]
                for name,a,b in before_after(maps):
                    if len(a)==len(b)==1 and a[0]["name"]==b[0]["name"]:
                        x,y=a[0],b[0]
                        site={"subject":subject["name"],"commit":item["commit"],"anchor":x["start"],"name":name}
                        if x["level"]!=y["level"] and x["body"]==y["body"]:
                            natural["level-only"].append(site | {"attested":written_heading(x)==written_heading(y)})
                        if bool(x["body"])!=bool(y["body"]):
                            natural["empty-body"].append(site)
                for row in side[1]["sections"]:
                    name=scrubbed(row["name"])
                    if len(maps[1][name])==1 and row["body"] and name==row["name"]:
                        candidates.append((subject["name"],item,source_pair[1],row))
                        break
    return natural,candidates

def freeze(parser,plan,mode):
    natural,candidates=natural_and_candidates(parser,plan)
    rng=random.Random(SEED)
    rng.shuffle(candidates)
    floors={"level-only":30-sum(x["attested"] for x in natural["level-only"]),
            "empty-body":30-len(natural["empty-body"])}
    if mode=="development":
        floors.update({"level-closing-hash":10,"level-userinfo":10,"crlf":15,"crlf-body":15,
                       "empty-heading":10,"bom":10})
    selected=defaultdict(list)
    rejects=Counter()
    for subject,item,raw,row in candidates:
        path=item["path"]
        new_level=row["level"]+1 if row["level"]<6 else 5
        site={"subject":subject,"commit":item["commit"],"anchor":row["start"],
              "original_sha256":hashlib.sha256(raw).hexdigest(),"original_name":row["name"]}
        for kind,target in floors.items():
            if len(selected[kind])>=target:
                continue
            if kind=="level-only":
                a,b=raw,level_region(raw,row,new_level)
                intended=row
            elif kind=="empty-body":
                a,b=raw,empty_body(raw,row)
                intended=row
            elif kind=="level-closing-hash":
                a=level_region(raw,row,1,b"lx74c synthetic heading ##")
                b=level_region(raw,row,2,b"lx74c synthetic heading ###")
                intended={}
            elif kind=="level-userinfo":
                a=level_region(raw,row,1,b"lx74c https://fixture-a@example.invalid/api")
                b=level_region(raw,row,2,b"lx74c https://fixture-b@example.invalid/api")
                intended={}
            elif kind=="crlf":
                a,b=raw,raw.replace(b"\n",b"\r\n")
                intended={}
            elif kind=="crlf-body":
                lines=raw.splitlines(keepends=True)
                insert=row["start"]
                edited=b"".join([*lines[:insert],b"\nLX-74c body witness.\n",*lines[insert:]])
                a,b=(data.replace(b"\r\n",b"\n").replace(b"\n",b"\r\n") for data in (raw,edited))
                intended=row
            elif kind=="empty-heading":
                a,b=raw,level_region(raw,row,1,b"")
                intended={}
            else:
                a,b=raw,b"\xef\xbb\xbf\n"+raw
                intended={}
            witness=seed_case(parser,path,site,kind,[a,b],intended)
            if witness is None:
                rejects[kind]+=1
            else:
                selected[kind].append(witness)
        if all(len(selected[k])>=n for k,n in floors.items()):
            break
    if any(len(selected[k])<n for k,n in floors.items()):
        raise ValueError(f"short seeded stratum: {[(k,len(selected[k]),n) for k,n in floors.items()]}")
    return natural,selected,rejects

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("node",type=Path)
    p.add_argument("oracle",type=Path)
    p.add_argument("input",type=Path)
    p.add_argument("output",type=Path)
    p.add_argument("--mode",choices=("development","holdout"),default="development")
    a=p.parse_args()
    plan=json.loads(a.input.read_bytes())
    with process([a.node,Path(__file__).with_name("native_side.cjs"),a.oracle]) as parser:
        natural,selected,rejects=freeze(parser,plan,a.mode)
    a.output.mkdir()
    manifest={"seed":SEED,"natural":natural,"seeded":{},"rejects":rejects}
    for kind,cases in selected.items():
        manifest["seeded"][kind]=[]
        for i,item in enumerate(cases):
            key=f"{kind}-{i:02d}"
            before,after=item.pop("bytes")
            for mode,data in (("before",before),("after",after)):
                (a.output/f"{key}.{mode}.md").write_bytes(data)
            manifest["seeded"][kind].append(item | {"key":key,"sha256":[hashlib.sha256(x).hexdigest() for x in (before,after)]})
    (a.output/"manifest.json").write_text(json.dumps(manifest,indent=2,sort_keys=True)+"\n")
    print(json.dumps({"natural":{k:len(v) for k,v in natural.items()},
                      "seeded":{k:len(v) for k,v in selected.items()},"rejects":rejects},sort_keys=True))

if __name__=="__main__":
    main()
