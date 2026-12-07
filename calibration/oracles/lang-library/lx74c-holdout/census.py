"""Native-only T62 K1–K10 aggregation over the registered Git inputs."""
import argparse
import base64
from collections import Counter, defaultdict
from contextlib import contextmanager
import json
from pathlib import Path
import re
import subprocess

# The written package rule treats ASCII whitespace as the authority delimiter.
SPACE = r"\t\n\f\r "
AUTHORITY = rf"""[^/\\?#{SPACE}"'<>]*"""
SCHEME = re.compile(rf"(?P<scheme>[A-Za-z][A-Za-z0-9+.\-]*):(?P<slashes>//?)(?P<account>{AUTHORITY})@")
RELATIVE = re.compile(rf"(?P<boundary>^|[^A-Za-z0-9+\-:/])//{AUTHORITY}@")
BARE = re.compile(rf"""(?P<boundary>^|[{SPACE}"'=,(\[{{>|;])(?P<kind>[A-Za-z0-9._~%+\-]+):[^{SPACE}/\\?#"'<>@]*@(?=[A-Za-z0-9\[])""")
DIGEST = re.compile(r"(?:sha256|sha384|sha512):[0-9A-Fa-f]+")
URI = frozenset(("mailto","sip","sips","xmpp","im","acct","tel","callto","skype"))
CHANGELOG = re.compile(r"^change[-_ ]?log(?:[._ -]|$)", re.I)

def scrubbed(name):
    def scheme(match):
        label = match["scheme"].lower()
        tail = name[match.end():]
        keep = len(label) == 1 or (
            (label in ("ssh","git") or label.endswith("+ssh")) and match["account"] == "git"
        ) or (label in ("docker","oci") and DIGEST.match(tail))
        return match[0] if keep else match["scheme"] + ":" + match["slashes"]
    normalized = SCHEME.sub(scheme, name)
    normalized = RELATIVE.sub(lambda m: m["boundary"] + "//", normalized)
    def bare(match):
        keep = match["kind"].lower() in URI or DIGEST.match(normalized[match.end():])
        return match[0] if keep else match["boundary"]
    return BARE.sub(bare, normalized)

@contextmanager
def process(args):
    p = subprocess.Popen(args, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    try:
        yield p
    finally:
        p.stdin.close()
        if p.wait() != 0:
            raise RuntimeError(f"{args[0]} failed")

def cycle(process, request):
    process.stdin.write(request+b"\n")
    process.stdin.flush()
    return process.stdout.readline()

def blob(reader, oid):
    identity, kind, length = cycle(reader, oid.encode("ascii")).split()
    if identity.decode("ascii") != oid or kind != b"blob":
        raise ValueError("unverified blob response")
    data = reader.stdout.read(int(length))
    if len(data) != int(length) or reader.stdout.read(1) != b"\n":
        raise ValueError("short batch response")
    return data

def snapshot(reader, path, raw):
    request = json.dumps({"path":path,"source":base64.b64encode(raw).decode("ascii")})
    return json.loads(cycle(reader, request.encode()))

def groups(rows, key):
    by_name = defaultdict(list)
    for row in rows:
        by_name[key(row)].append(row)
    return by_name

def region(row):
    return row["level"], row["name"], row["body"]

def before_after(groups):
    for name in sorted(groups[0].keys() | groups[1].keys()):
        yield name, groups[0].get(name, []), groups[1].get(name, [])

def observations(groups):
    results = Counter()
    added, removed = [], []
    for _, old, new in before_after(groups):
        if len(old)>1 or len(new)>1:
            continue
        if not old:
            results["added"] += 1
            added.append(new[0])
            continue
        if not new:
            results["removed"] += 1
            removed.append(old[0])
            continue
        a,b = old[0],new[0]
        if a["level"] != b["level"] or a["body"] != b["body"]:
            results["changed"] += 1
            kind = "both" if a["level"] != b["level"] and a["body"] != b["body"] else (
                "level" if a["level"] != b["level"] else "body")
            results["changed:"+kind] += 1
            results["changed:one-empty"] += bool(a["body"]) != bool(b["body"])
        else:
            results["equal"] += 1
    return results,added,removed

def repeat_counts(stats, by_name, snapshots, bucket):
    outlines = [groups(side["sections"], lambda x:tuple(x["outline"])) for side in snapshots]
    for _, old, new in before_after(by_name):
        if len(old)<2 and len(new)<2:
            continue
        for i, rows in enumerate((old,new)):
            side = ("before","after")[i]
            stats[f"K3:{bucket}:occurrences:{side}"] += len(rows)
            for row in rows:
                key = tuple(row["outline"])
                if len(outlines[i][key]) == 1 and len(outlines[1-i].get(key, [])) <= 1:
                    stats[f"K3:{bucket}:outline-unique:{side}"] += 1

def scrub_counts(stats, snapshots, raw_groups, usable):
    sections = [x["sections"] for x in snapshots]
    translated = [groups(s, lambda x:scrubbed(x["name"])) for s in sections]
    for i, side in enumerate(("before","after")):
        stats[f"K9:scrubbed:{side}"] += sum(scrubbed(x["name"]) != x["name"] for x in sections[i])
    safe_rows = [[], []]
    for _, old, new in before_after(translated):
        if len(old)>1 or len(new)>1:
            # Count collapses that create a new repeat, in addition to raw repeats.
            rows = old + new
            if all(len(raw_groups[i].get(row["name"],[]))<=1 for i in range(2) for row in rows):
                stats["K9:scrub-created-repeat"] += 1
                stats["K9:scrub-repeat-before"] += len(old)
                stats["K9:scrub-repeat-after"] += len(new)
        elif old and new and old[0]["name"] != new[0]["name"]:
            kind = "M8" if old[0]["level"] == new[0]["level"] else "cross-level-collision"
            stats["K9:"+kind] += 1
            if usable:
                stats["K9:usable:"+kind] += 1
        else:
            safe_rows[0].extend(old)
            safe_rows[1].extend(new)
    return [groups(side,lambda row:row["name"]) for side in safe_rows]

def silent_causes(raw, snapshots, indexed):
    if raw[0].replace(b"\r\n", b"\n") == raw[1].replace(b"\r\n", b"\n"):
        return "line-endings"
    if raw[0]+b"\n"==raw[1] or raw[0]==raw[1]+b"\n":
        return "final-line-ending"
    a,b = snapshots
    causes = []
    if a["prefix"] != b["prefix"]:
        causes.append("outside-text")
    if any((len(x)>1 or len(y)>1) and [region(r) for r in x]!=[region(r) for r in y]
           for _,x,y in before_after(indexed)):
        causes.append("repeat-content")
    matched = [(x[0],y[0]) for _,x,y in before_after(indexed) if len(x)==len(y)==1]
    if any(x["rawBody"]!=y["rawBody"] for x,y in matched):
        causes.append("body-edge-blanks")
    if any(x["heading"]!=y["heading"] for x,y in matched):
        causes.append("heading-layout")
    a_names,b_names = [[r["name"] for r in x["sections"]] for x in snapshots]
    if a_names!=b_names and Counter(a_names)==Counter(b_names):
        causes.append("section-order")
    return "+".join(causes) if causes else "other-layout"

def grade_revision(stats, path, raw, snapshots):
    stats["K1:revisions"] += 1
    usable = all(s["usable"] for s in snapshots)
    for i, label in enumerate(("before","after")):
        snap = snapshots[i]
        sections = snap["sections"]
        stats[f"K1:{label}:sections"] += len(sections)
        stats[f"K2:{label}:sections-on-usable-side"] += len(sections) if snap["usable"] else 0
        if not snap["usable"]:
            stats[f"K2:{label}:unusable"] += 1
            if snap["headingless"]:
                stats[f"K2:{label}:headingless:{Path(path).suffix}:{snap['headingless']}"] += 1
            if snap["skip"]:
                stats[f"K2:{label}:skip:{snap['skip']}"] += 1
        for cause in snap["withholds"]:
            stats[f"K8:{label}:{cause}"] += 1
        stats[f"K6:{label}:empty-bodies"] += sum(not s["body"] for s in sections)
        stats["K7:DocChunk"] += len(sections)
    indexed = [groups(x["sections"],lambda y:y["name"]) for x in snapshots]
    changes,added,removed = observations(indexed)
    for key,n in changes.items():
        stats[f"K1:{key}"] += n
        if usable:
            stats[f"K2:before-name-projection:{key}"] += n
    stats["K2:usable-revisions"] += usable
    stats["K2:whole-residual-revisions"] += not usable
    changelog = bool(CHANGELOG.match(Path(path).stem))
    repeat_counts(stats,indexed,snapshots,"changelog" if changelog else "other")
    safe = scrub_counts(stats,snapshots,indexed,usable)
    if usable:
        comparable, _, _ = observations(safe)
        for key,n in comparable.items():
            stats[f"K2:admitted:{key}"] += n
    if not any(changes[c] for c in ("added","removed","changed")):
        stats["K4:silent:"+silent_causes(raw,snapshots,indexed)] += 1
    aa,rr = [Counter(tuple(s["body"]) for s in side) for side in (added,removed)]
    stats["K5:potential-retitle-pairs"] += sum(aa[k]*rr[k] for k in aa.keys() & rr.keys())
    stats["K5:unique-retitle-pairs"] += sum(aa[k]==rr[k]==1 for k in aa.keys() & rr.keys())
    stats["K6:changed-one-empty"] += changes["changed:one-empty"]
    causes = {c for side in snapshots for c in side["withholds"]}
    for cause in causes:
        stats["K10:withhold:"+cause] += 1
    stats["K10:crlf"] += any(s["crlf"] for s in snapshots)
    stats["K10:front-matter"] += any(s["frontMatter"] for s in snapshots)
    stats["K10:headingless"] += any(s["headingless"] is not None for s in snapshots)
    stats["K10:changelog"] += changelog

def grade_subject(parser, selection):
    stats = Counter()
    with process(["git","-C",selection["root"],"cat-file","--batch"]) as blobs:
        for site in selection["files"]:
            path = site["path"]
            raw = [blob(blobs, site[s]) for s in ("before","after")]
            snapshots = [snapshot(parser,path,s) for s in raw]
            grade_revision(stats,path,raw,snapshots)
    return stats

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("node", type=Path)
    p.add_argument("oracle", type=Path)
    p.add_argument("selection", type=Path)
    p.add_argument("output", type=Path)
    a=p.parse_args()
    plan=json.loads(a.selection.read_bytes())
    pool=Counter()
    per_subject={}
    with process([a.node, Path(__file__).with_name("native_side.cjs"), a.oracle]) as parser:
        for subject in plan["selection"]:
            stats=grade_subject(parser,subject)
            per_subject[subject["name"]]=stats
            pool.update(stats)
    offered=pool["K1:before:sections"]+pool["K1:after:sections"]
    admitted=pool["K2:before:sections-on-usable-side"]+pool["K2:after:sections-on-usable-side"]
    with a.output.open("x") as out:
        json.dump({"per_subject":per_subject,"pooled":pool,
            "preliminary_floors":{"admission": bool(offered and 2*admitted>=offered),
                "admitted_changed":pool["K2:admitted:changed"]>=300}},
            out,sort_keys=True,indent=2)
        out.write("\n")

if __name__=="__main__":
    main()
