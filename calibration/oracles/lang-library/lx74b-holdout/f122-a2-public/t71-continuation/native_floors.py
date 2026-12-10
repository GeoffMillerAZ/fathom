"""One public native-only H2 supply orchestration. Product grade is separate."""
import argparse
import base64
from collections import Counter, defaultdict
from fractions import Fraction
import hashlib
import json
import os
import stat
from pathlib import Path
import subprocess
import sys

from native_preflight import CUE_SHA, LSP_SHA, checked_sources, grade, records, sha
from spans import static_count
import t71_binding

SEED_ORDER=("seed_pairs","supplement_sites","seed_short","seed_edits","seed_shape",
            "near_miss_floor","shape_coverage")
EQUAL=("formatter","comment","whitespace","line-end","trailing-comma")
NEAR=("string","number","operator","list-comma","optional","quoted","attribute")
EDITS=("leaf","optional","comment","reindent","insert")
CAUSES=("incomplete","bom","cr","experiment")


def seed_commands(q):
    scripts=Path(__file__).resolve().parent/"seed"
    return [[sys.executable,str(scripts/(name+".py")),
             str(q/"t61-proof" if name=="near_miss_floor" else q)]
            + ([str(q/"t61-proof/A5-native-sites.json")] if name=="shape_coverage" else [])
            for name in SEED_ORDER]


def a4_payload(cause,i):
    valid=f"package demox\nf{i}: {i+11}\nkeep{i}: true\n".encode()
    return {"incomplete":valid+b"broken: [\n", "bom":b"\xef\xbb\xbf"+valid,
            "cr":valid.replace(b"\n",b"\r\n",1),
            "experiment":valid+f"extra{i}: 1 @experiment(x{i})\n".encode()}[cause]


def a4_seeds(proof, cue):
    out=[]
    for cause in CAUSES:
        for i in range(10):
            raw=a4_payload(cause,i)
            result=subprocess.run([str(cue),"fmt","-"],input=raw,capture_output=True,timeout=45)
            if (result.returncode==0)!=(cause!="incomplete"):
                raise ValueError("native A4 seed syntax classification changed")
            out.append({"id":f"a4:{cause}:{i}","subject":"synthetic","cause":cause,
                        "sha256":sha(raw),"src":base64.b64encode(raw).decode(),
                        "native_fmt_accepted":result.returncode==0})
    if len({r["id"] for r in out})!=len(out) or len({r["sha256"] for r in out})!=len(out) or any(
            len({r["sha256"] for r in out if r["cause"]==c})!=10
            for c in CAUSES):
        raise ValueError("duplicate A4 native seed")
    with (proof/"a4-native-seeds.jsonl").open("x") as sink:
        for row in out:
            sink.write(json.dumps(row,sort_keys=True,separators=(",",":"))+"\n")
    return dict(Counter(r["cause"] for r in out))


def reuse_a4(proof):
    """Reuse the already sealed native A4 seeds without a second fmt pass."""
    path=os.environ.get("T71_A4_REUSE")
    want=os.environ.get("T71_A4_REUSE_SHA256")
    if not path or not want:
        raise ValueError("T71 A4 reuse path/digest missing")
    source=Path(path).resolve()
    if (stat.S_IMODE(source.parent.stat().st_mode)!=0o700 or
        stat.S_IMODE(source.stat().st_mode)!=0o600):
        raise ValueError("T71 A4 source custody changed")
    raw=source.read_bytes()
    if sha(raw)!=want:
        raise ValueError("T71 A4 seed receipt digest changed")
    rows=[json.loads(line) for line in raw.splitlines()]
    counts=Counter(r["cause"] for r in rows)
    if (len(rows)!=40 or counts!=dict.fromkeys(CAUSES,10) or
        len({r["id"] for r in rows})!=40 or len({r["sha256"] for r in rows})!=40):
        raise ValueError("T71 A4 seed supply changed")
    for row in rows:
        decoded=base64.b64decode(row["src"],validate=True)
        if (row["id"] not in {f"a4:{row['cause']}:{i}" for i in range(10)} or
            row["subject"]!="synthetic" or sha(decoded)!=row["sha256"] or
            row["native_fmt_accepted"]!=(row["cause"]!="incomplete")):
            raise ValueError("T71 A4 seed bytes/status changed")
    destination=proof/"a4-native-seeds.jsonl"
    fd=os.open(destination,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600)
    os.fchmod(fd,0o600)
    with os.fdopen(fd,"wb") as sink:
        sink.write(raw)
    return dict(counts)


def read_if(path):
    return list(records(path)) if path.exists() else []


def count_sites(rows,kind,subject):
    pool=[r for r in rows if r["case"]==kind and r["source_id"].split(":",1)[0]==subject]
    sites={(r["source_id"],tuple(r["site"])) for r in pool}
    symbols={(r["source_id"],r["before"].get("start",r.get("anchor"))) for r in pool}
    return {"rows":len(pool),"sites":len(sites),"symbols":len(symbols)}


def floor_report(q,summary,facts,a4_counts,stage):
    proof=q/"t61-proof"
    a2=read_if(proof/"unique-witnesses.jsonl")+read_if(proof/"short-witnesses.jsonl")
    a3=read_if(proof/"edits-witnesses.jsonl")
    a5=read_if(proof/"shapes-witnesses.jsonl")
    all_a2=a2+a5
    by_key={(f["source_id"],f["start"]):f for f in facts}
    subjects=[s for s in summary if s!="pooled"]
    def evaluate(subject):
        ids=subjects if subject=="pooled" else [subject]
        c=summary[subject] if subject=="pooled" else summary[subject]
        equal={k:sum(r["case"]==k and r["source_id"].split(":",1)[0] in ids for r in a2) for k in EQUAL}
        near={k:{"rows":0,"sites":0,"symbols":0} for k in NEAR}
        for k in NEAR:
            subset=[r for r in a2 if r["source_id"].split(":",1)[0] in ids]
            sites={(r["source_id"],tuple(r["site"])) for r in subset if r["case"]==k}
            syms={(r["source_id"],r["before"].get("start",r.get("anchor"))) for r in subset if r["case"]==k}
            near[k]={"rows":sum(r["case"]==k for r in subset),"sites":len(sites),"symbols":len(syms)}
        edits={k:sum(r["case"]==k and r["id"].split(":",1)[0] in ids for r in a3) for k in EDITS}
        seeded=a4_counts if subject=="pooled" else {}
        native_shapes=Counter()
        for f in facts:
            if f["source_id"].split(":",1)[0] in ids:
                native_shapes.update(f["shape"]+["value/"+f["value"]])
        a5_sites=defaultdict(set)
        for r in all_a2:
            if r["source_id"].split(":",1)[0] not in ids:
                continue
            anchor=r["before"].get("start",r.get("anchor"))
            fact=by_key.get((r["source_id"],anchor))
            if fact is None:
                continue
            for shape in fact["shape"]+["value/"+fact["value"]]:
                a5_sites[shape].add((r["source_id"],tuple(r["site"])))
        shapes={k:{"native":v,"a2_sites":len(a5_sites[k]),"met":len(a5_sites[k])>=10}
                for k,v in sorted(native_shapes.items()) if v>=30}
        bars={"A1":c["admitted"]>=5000 and c["admitted_files"]>=100 and not c["gaps"],
              "A2":sum(equal.values())>=300
                    and all(n["sites"]>=50 and n["symbols"]>=30 for n in near.values()),
              "A3":all(v>=80 for v in edits.values()),
              "A4":c["package_import_files"]>=30 and c["causes"].get("module",0)>=5
                    and all(seeded.get(k,0)>=10 for k in CAUSES),
              "A5":all(v["met"] for v in shapes.values()) and bool(shapes)}
        return {"bars_native_supply_met":bars if subject=="pooled" else None,
                "unpaid":[k for k,v in bars.items() if not v] if subject=="pooled" else [],
                "a1":{"files":c["admitted_files"],"symbols":c["admitted"]},
                "a2":{"equal":equal,"near":near},"a3":edits,
                "a4":{"package_import_files":c["package_import_files"],
                      "natural_module_files":c["causes"].get("module",0),"seeded":seeded},
                "a5":shapes,"admission_lower_bound":c["admission_lower_bound"],
                "admission_upper_bound":c["admission_upper_bound"],
                "native_population_unbounded":c["native_population_unbounded"]}
    subject_report={s:evaluate(s) for s in subjects}
    pooled_report=evaluate("pooled")
    hold=(summary["pooled"]["hold_product"] or bool(pooled_report["unpaid"]))
    return {"stages":stage,"subjects":subject_report,"pooled":pooled_report,
            "hold_product":bool(hold)}


def run(q,cue):
    q=q.resolve(); cue=cue.resolve()
    if stat.S_IMODE(q.stat().st_mode)!=0o700:
        raise ValueError("native custody root must be mode 0700")
    statuses=list(records(q/"NATIVE-SOURCE-STATUS.ndjson"))
    diagnosis=json.loads((q/"T71-DIAGNOSIS.json").read_bytes())
    if len(statuses)!=852 or len({r["id"] for r in statuses})!=852 or len(diagnosis["cases"])!=3:
        raise ValueError("T71 source-status/diagnosis receipt incomplete")
    binding,_,approved=t71_binding.load()
    if diagnosis["sources_sha256"]!=binding["sources_sha256"] or {
            (c["id"],c["sha256"],c["diagnostic_class"]) for c in diagnosis["cases"]}!={
            (slot,item[0],"parse") for slot,item in approved.items()}:
        raise ValueError("T71 source-status/diagnosis receipt unbound")
    if sha(cue.read_bytes())!=CUE_SHA:
        raise ValueError("unbound native CUE executable")
    summary,facts=grade(q/"frozen",q/"wire",cue,CUE_SHA)
    approved=t71_binding.check_inputs(q/"frozen",q/"wire")
    lsp={r["id"]:r for r in records(q/"wire/lsp.ndjson")}
    observed_incomplete=sum(static_count(lsp[slot].get("symbols")) for slot in approved)
    identified_bytes=sum(size for _,size in approved.values())
    admitted=summary["pooled"]["admitted"]
    other_withheld=summary["pooled"]["native"]-admitted-observed_incomplete
    observed,lower=t71_binding.bounds(admitted,other_withheld,identified_bytes,observed_incomplete)
    if min(observed[1],lower[1])<=0 or summary["pooled"]["withheld"].get("incomplete")!=3:
        raise ValueError("T71 admission population changed")
    proof=q/"t61-proof"
    proof.mkdir()
    runtime=q/"native/bin"
    runtime.mkdir(parents=True)
    (runtime/"cue-v0.16.1").symlink_to(cue)
    a4_counts=reuse_a4(proof)
    stages={}
    if summary["pooled"]["hold_product"]:
        stages={name:"held-native-gap" for name in SEED_ORDER}
    else:
        for name,command in zip(SEED_ORDER,seed_commands(q)):
            result=subprocess.run(command,capture_output=True,text=True,timeout=3600)
            (proof/(name+".log")).write_text(result.stdout+result.stderr)
            stages[name]="complete" if result.returncode==0 else "unpaid"
    report=floor_report(q,summary,facts,a4_counts,stages)
    report["t71_admission"]={"observed":{"numerator":observed[0],"denominator":observed[1],
                                              "share":float(Fraction(*observed))},
                            "conservative_lower":{"numerator":lower[0],"denominator":lower[1],
                                                  "share":float(Fraction(*lower))},
                            "identified_blob_bytes":identified_bytes,
                            "other_withheld_native_fields":other_withheld,
                            "identified_observed_native_fields":observed_incomplete,
                            "bar_met":Fraction(*lower)>=Fraction(7,10)}
    report["hold_product"]=report["hold_product"] or not report["t71_admission"]["bar_met"]
    source_dir=Path(__file__).resolve().parent
    scripts=[source_dir/"native_preflight.py",source_dir/"native_floors.py",
             *sorted((source_dir/"seed").glob("*.py"))]
    report["instrument_sha256"]={str(p.relative_to(source_dir)):sha(p.read_bytes())
                                  for p in scripts if not p.is_symlink()}
    report["native_runtime_sha256"]={"cue":CUE_SHA,"lsp":LSP_SHA}
    report["t71_source_status_sha256"]=sha((q/"NATIVE-SOURCE-STATUS.ndjson").read_bytes())
    report["t71_diagnosis_sha256"]=sha((q/"T71-DIAGNOSIS.json").read_bytes())
    report["seed_argv"]={name:cmd for name,cmd in zip(SEED_ORDER,seed_commands(q))}
    (q/"NATIVE-FLOORS.json").write_text(json.dumps(report,sort_keys=True,indent=2)+"\n")
    receipts=[q/"frozen/sources.ndjson",q/"frozen/freeze.json",
              *sorted((q/"wire").rglob("*")),*sorted(proof.rglob("*")),
              q/"NATIVE-SOURCE-STATUS.ndjson",q/"T71-DIAGNOSIS.json",
              q/"NATIVE-FLOORS.json",q/"native/bin/cue-v0.16.1"]
    artifacts={str(p.relative_to(q)):sha(p.read_bytes()) for p in receipts if p.is_file()}
    (q/"NATIVE-ARTIFACT-SHA256.json").write_text(json.dumps(artifacts,sort_keys=True,indent=2)+"\n")
    print(json.dumps(report,sort_keys=True))


if __name__=="__main__":
    ap=argparse.ArgumentParser()
    ap.add_argument("q",type=Path)
    ap.add_argument("--cue",type=Path,required=True)
    args=ap.parse_args()
    run(args.q,args.cue)
