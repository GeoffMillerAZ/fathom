"""Stream exact public reader receipts through the frozen Markdown delta grader."""

import argparse
import gzip
import hashlib
import json
from collections import Counter, defaultdict
from pathlib import Path
import subprocess

from t63_grade import grade


def write_record(stream, record):
    stream.write(json.dumps(record,separators=(",",":"))+"\n")


def coverage(counter, witness, result):
    document=result["document"]
    sides=witness["sides"]
    counter["files"]+=1
    offered=sum(len(side["sections"]) for side in sides)
    residual=sum(r["before"]+r["after"] for r in document["residuals"] if r["record"]=="symbol")
    counter["sections"]+=offered
    counter["section_residuals"]+=residual
    if not document["entries"]:
        counter["files_without_entries"]+=1
        if offered==residual:
            counter["files_residual_only"]+=1
    counter["partial"]+=document["partial"]
    for entry in document["entries"]:
        counter[entry["kind"]]+=1
    for r in document["residuals"]:
        if r["record"]=="symbol":
            counter["residual/"+r["reason"]]+=r["before"]+r["after"]


def run(args):
    if args.preflight is not None:
        report = json.loads(args.preflight.read_bytes())
        if report["mode"]!="holdout" or not report["ready"]:
            raise ValueError("holdout native preflight is not ready")
        with args.input.open("rb") as file:
            digest = hashlib.file_digest(file,"sha256").hexdigest()
        if report["witness_sha256"]!=digest:
            raise ValueError("the witness does not match the native preflight")
        with args.once.open("x") as receipt:
            receipt.write(digest+"\n")
    cohorts=defaultdict(Counter)
    errors=Counter()
    with (gzip.open(args.input,"rt") as inputs,
          subprocess.Popen([args.adapter], stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True) as adapter,
          args.failures.open("w") as failures):
        for i,line in enumerate(inputs):
            witness=json.loads(line)
            write_record(adapter.stdin,{"id":i,"path":witness["path"],"source":witness["source"]})
            adapter.stdin.flush()
            line=adapter.stdout.readline()
            if not line:
                raise RuntimeError(f"missing reader receipt {i}")
            observed=json.loads(line)
            if observed["id"]!=i:
                raise RuntimeError("reader receipt is out of order")
            problems=grade(witness,observed)
            if any(side["skip"] for side in witness["sides"]):
                doc=observed["document"]
                residue={"record":"<document>","reason":"outside-exact-scope",
                         "before":int(bool(witness["source"][0])),"after":int(bool(witness["source"][1]))}
                if not doc["partial"] or doc["residuals"].count(residue)!=1:
                    problems["skipped-document-coverage"]+=1
            coverage(cohorts[witness["identity"]["class"]],witness,observed)
            if problems:
                errors.update(problems)
                write_record(failures,{"id":i,"path":witness["path"],"identity":witness["identity"],
                                       "problems":problems,"expected":witness.get("document"),
                                       "actual":observed["document"]})
        adapter.stdin.close()
        if adapter.stdout.readline() or adapter.wait():
            raise RuntimeError("unexpected product receipt or failed adapter")
    print(json.dumps({"cohorts":cohorts,"problem_counts":errors},sort_keys=True,indent=2))
    if errors:
        raise SystemExit(1)


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    for name in ("input","adapter","failures"):
        p.add_argument(name,type=Path)
    p.add_argument("--preflight",type=Path)
    p.add_argument("--once",type=Path)
    a=p.parse_args()
    if (a.preflight is None)!=(a.once is None):
        p.error("use --preflight and --once together")
    run(a)
