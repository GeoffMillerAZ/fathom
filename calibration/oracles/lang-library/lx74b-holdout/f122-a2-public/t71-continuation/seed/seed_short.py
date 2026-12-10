"""Freeze natural-first T61 A2 attribute and comma witnesses before product reads."""
import base64
from bisect import bisect_left
from collections import defaultdict
import hashlib
import json
from pathlib import Path
import random
import subprocess
import sys

from lexer import CLOSE, OPEN, LexicalError, field, scan
from spans import observe
from native_preflight import checked_sources, classify, sha
import t71_binding
from spans import static_count

SEED = 7461
OPS = {b"-", b"+", b"!", b"*", b"<", b">", b"=~", b"(", b"["}

def native_rows(q):
    t71_binding.check_inputs(q/"frozen",q/"wire")
    proof=json.loads((q/"wire/native-capture.json").read_bytes())
    if proof["sources_sha256"]!=sha((q/"frozen/sources.ndjson").read_bytes()) or proof["lsp_sha256"]!=sha((q/"wire/lsp.ndjson").read_bytes()):
        raise ValueError("stale native capture")
    lsp_rows=list(map(json.loads,(q/"wire/lsp.ndjson").open()))
    lsp = {x["id"]:x for x in lsp_rows}
    rows=checked_sources(q/"frozen")
    if len(lsp)!=len(lsp_rows) or set(lsp)!={r["id"] for r in rows}:
        raise ValueError("missing/extra native LSP evidence")
    cue=q/"native/bin/cue-v0.16.1"
    for row in rows:
        source = base64.b64decode(row["src"])
        cause,tokens=classify(row,source,lsp[row["id"]],cue)
        if cause.startswith("gap-"):
            raise ValueError("unclassified native source; disclose gap")
        if cause!="eligible":
            continue
        observed=observe(source,lsp[row["id"]],tokens)
        if observed["failures"] or len(observed["fields"])!=static_count(lsp[row["id"]].get("symbols")):
            raise ValueError("native span gap; disclose before seed selection")
        facts=observed["fields"]
        yield row,source,tokens,facts

def plain_value(source, anchor):
    tokens=scan(source)
    offsets=[t.start for t in tokens]
    i=bisect_left(offsets,anchor)
    while tokens[i].inserted:
        i+=1
    alias=i+1<len(tokens) and tokens[i].kind=="ident" and tokens[i+1].text==b"="
    return field(tokens,anchor,alias,offsets)

def formats(cue, raw):
    return subprocess.run([cue,"fmt","-"],input=raw,stdout=subprocess.DEVNULL,
                          stderr=subprocess.DEVNULL,timeout=20).returncode==0

def streams(pair):
    return [[(k,v.decode()) for k,v in r] for r in pair[2:]]

def trial(cue, row, owner, kind, phase, a, b, site):
    if not formats(cue,a) or not formats(cue,b):
        return None
    try:
        left,right=(plain_value(src,owner["start"]) for src in (a,b))
    except (LexicalError,IndexError):
        return None
    if left[2]!=right[2] or left[3]==right[3]:
        return None
    data={"case":kind,"origin":phase,"source_id":row["id"],"path":row["path"],
          "symbol":owner["name"],"kind":owner["kind"],"shape":owner["shape"],
          "anchor":owner["start"],"site":site,
          "before":{"end":left[1],"streams":streams(left),"src":base64.b64encode(a).decode()},
          "after":{"end":right[1],"streams":streams(right),"src":base64.b64encode(b).decode()}}
    return data

def owner_at(facts, t):
    return min((f for f in facts if f["start"]<=t.start and t.end<=f["end"]),
               default=None,key=lambda f:f["end"]-f["start"])

def identify(tokens, source):
    brackets=defaultdict(list)
    for i,t in enumerate(tokens):
        stack=brackets[t.scope]
        if t.text in OPEN:
            stack.append(t.text)
        elif t.text in CLOSE and stack and OPEN[stack[-1]]==t.text:
            stack.pop()
        if t.kind=="attr":
            yield "attribute", t
        if t.text==b"," and not t.inserted and stack and stack[-1]==b"[" and 0<i<len(tokens)-1:
            if tokens[i+1].text in OPS and b"\n" not in source[tokens[i-1].end:tokens[i+1].start]:
                yield "list-comma", t

def main(q):
    cue=q/"native/bin/cue-v0.16.1"
    receipt=q/"t61-proof"
    sites=defaultdict(list)
    rejects=defaultdict(int)
    candidates=defaultdict(list)
    for row,source,tokens,facts in native_rows(q):
        for kind,t in identify(tokens,source):
            owner=owner_at(facts,t)
            if not owner:
                continue
            replacement=(b"@lx74b_changed"+t.text[t.text.index(b"("):]) if kind=="attribute" else b""
            mutation=source[:t.start]+replacement+source[t.end:]
            pair=trial(cue,row,owner,kind,"natural",source,mutation,[t.start,t.end])
            if pair:
                sites[kind].append(pair)
            else:
                rejects[kind]+=1
        for owner in facts:
            if owner["value"] in ("scalar","list","struct"):
                candidates["attribute"].append((row,source,owner))
            if owner["value"]=="struct":
                candidates["list-comma"].append((row,source,owner))
    rng=random.Random(SEED)
    for kind in ("attribute","list-comma"):
        rng.shuffle(candidates[kind])
        selected=sites[kind]
        symbols={(data["source_id"],data["anchor"]) for data in selected}
        for row,source,owner in candidates[kind]:
            if len(selected)>=50 and len(symbols)>=30:
                break
            key=row["id"],owner["start"]
            if key in symbols:
                continue
            if kind=="attribute":
                at=owner["end"]
                a,b=[source[:at]+s+source[at:] for s in (b" @lx74b_seed(old)",b" @lx74b_seed(new)")]
            else:
                _,_,sig,body=plain_value(source,owner["start"])
                toks=scan(source)
                colon=next(t for t in toks if t.start>owner["start"] and t.text==b":")
                first=next(t for t in toks if t.start>=colon.end)
                if first.text!=b"{":
                    continue
                at=first.end
                a,b=[source[:at]+s+source[at:] for s in (b" lx74bSeed: [5, -2], ",b" lx74bSeed: [5 -2], ")]
            pair=trial(cue,row,owner,kind,"seeded",a,b,[at,at])
            if not pair:
                rejects[kind+":seeded"]+=1
                continue
            selected.append(pair)
            symbols.add(key)
        if len(selected)<50 or len(symbols)<30:
            raise ValueError(f"{kind}: short {len(selected)} sites and {len(symbols)} symbols")
    with (receipt/"short-witnesses.jsonl").open("x") as out:
        for kind in sorted(sites):
            for row in sites[kind]:
                out.write(json.dumps(row,separators=(",",":"))+"\n")
    manifest={"seed":SEED,"counts":{},"sites":{},"rejected":rejects}
    for kind, selected in sorted(sites.items()):
        manifest["counts"][kind]={mode:sum(x["origin"]==mode for x in selected)
                                  for mode in ("natural","seeded")}
        manifest["sites"][kind]=[
            {k:x[k] for k in ("origin","source_id","path","symbol","anchor","site","shape")} |
            {s+"_sha256":hashlib.sha256(base64.b64decode(x[s]["src"])).hexdigest() for s in ("before","after")}
            for x in selected]
    (receipt/"short-preregistered.json").write_text(json.dumps(manifest,indent=2,sort_keys=True)+"\n")
    print(json.dumps(manifest["counts"],sort_keys=True))

if __name__=="__main__":
    main(Path(sys.argv[1]))
