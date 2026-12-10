"""T71/T73 source-bound status receipt from frozen inputs; no formatter call."""
import base64
from collections import Counter
import json
import os
from pathlib import Path
import stat
import sys

import native_preflight as p
import t71_binding


def write_exclusive(path,data):
    if stat.S_IMODE(path.parent.stat().st_mode)!=0o700:
        raise ValueError("native status custody must be 0700")
    fd=os.open(path,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600)
    os.fchmod(fd,0o600)
    with os.fdopen(fd,"wb") as sink:
        sink.write(data)


def run(q):
    q=Path(q).resolve()
    if stat.S_IMODE(q.stat().st_mode)!=0o700:
        raise ValueError("native status custody root must be 0700")
    frozen,capture=q/"frozen",q/"wire"
    approved=t71_binding.check_inputs(frozen,capture)
    sources=p.checked_sources(frozen)
    lsp_rows=list(p.records(capture/"lsp.ndjson"))
    lsp={r["id"]:r for r in lsp_rows}
    if len(lsp)!=len(lsp_rows) or set(lsp)!={r["id"] for r in sources}:
        raise ValueError("native status LSP population changed")
    result=[]
    for row in sources:
        raw=base64.b64decode(row["src"],validate=True)
        item={"id":row["id"],"source_sha256":row["sha256"],"source_bytes":len(raw)}
        p.classify(row,raw,lsp[row["id"]],None,item)
        result.append(item)
    counts=Counter((r["id"].split(":",1)[0],r["classification"]) for r in result)
    if len(result)!=852 or counts!={('catalog','eligible'):389,('catalog','incomplete'):3,
                                   ('dagger','eligible'):455,('dagger','module'):5}:
        raise ValueError("T71 native source gate population changed")
    if {r["id"] for r in result if r["classification"]=="incomplete"}!=set(approved):
        raise ValueError("T71 natural incomplete slots changed")
    status=b"".join((json.dumps(r,sort_keys=True,separators=(",",":"))+"\n").encode() for r in result)
    binding,_,_=t71_binding.load()
    diagnosis={"sources_sha256":binding["sources_sha256"],
               "cases":[{"id":r["id"],"sha256":r["source_sha256"],"diagnostic_class":"parse"}
                        for r in result if r["classification"]=="incomplete"]}
    write_exclusive(q/"NATIVE-SOURCE-STATUS.ndjson",status)
    write_exclusive(q/"T71-DIAGNOSIS.json",(json.dumps(diagnosis,sort_keys=True,indent=2)+"\n").encode())
    print(json.dumps({"selected":len(result),"classification":{f"{s}/{c}":n for (s,c),n in counts.items()},
                      "diagnosed":len(diagnosis["cases"]),"formatter_calls_on_frozen":0},sort_keys=True))


if __name__=="__main__":
    run(sys.argv[1])
