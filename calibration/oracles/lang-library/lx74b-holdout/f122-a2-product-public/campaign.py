"""Bound, single-process LX-74b SDK campaign. Private inputs stay in a 0700 root."""
import argparse
import base64
from collections import Counter, defaultdict
import hashlib
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
from fractions import Fraction

HERE = Path(__file__).resolve().parent
PUBLIC = HERE.parent / "f122-a2-public" / "t71-continuation"
sys.path.insert(0, str(PUBLIC))
sys.path.insert(0, str(PUBLIC / "seed"))
from native_preflight import checked_sources, records, sha
from lexer import scan, field
from spans import observe, static_count
from seed.near_miss_floor import verify as near_verify
from seed.shape_coverage import aggregate as shape_aggregate, verify as shape_verify

LAND = "6304a2131145cc9a0406c2ead68f0b97222517dc"
LAND_TREE = "57e6c1899e3ba1b1bcd69bfb81363d1254ed764d"
ADDITIONS = {"node", "body_fingerprint", "signature_fingerprint", "context", "fingerprint_withheld"}
EQUAL = {"formatter", "comment", "whitespace", "line-end", "trailing-comma"}
NEAR = {"string", "number", "operator", "list-comma", "optional", "quoted", "attribute"}
EDITS = {"leaf", "optional", "comment", "reindent", "insert"}
CAUSES = {"incomplete", "bom", "cr", "experiment"}
STATUS = {"eligible", "incomplete", "module", "bom", "cr", "experiment", "binary", "oversize", "generated"}
SKIPS = {"binary", "oversize", "generated"}
PUBLIC_SHA = "0570c058ac901ea4369dfce63adf8809c6062e52769830984987499765c0a546"
FINAL_SHA = "94e507d64d3a19bb41f594e3bdf0436e084e096b016c7e341ce6e52dd8f4c137"
FINAL_MANIFEST_SHA = "7cd49dfffc740c67296bf61c8452851edffd9e9e59cbca740a7da899a3f5f32b"
REPAIRED_LOG_SHA = "1abbe6f5c28aaca74e75292273387d1288973f383815fb77b8c7572faa1324b6"
REQUIRED_NATIVE = {"frozen/sources.ndjson", "frozen/freeze.json", "wire/lsp.ndjson",
                   "wire/native-capture.json", "NATIVE-FLOORS.json", "NATIVE-SOURCE-STATUS.ndjson",
                   "T71-DIAGNOSIS.json", "t61-proof/unique-witnesses.jsonl",
                   "t61-proof/short-witnesses.jsonl", "t61-proof/shapes-witnesses.jsonl",
                   "t61-proof/edits-witnesses.jsonl", "t61-proof/a4-native-seeds.jsonl"}

class IssueCounter(Counter):
    """Aggregate counter with bounded private case-level conservation ledger."""
    def __init__(self, limit=20000):
        super().__init__()
        self.case_id="FLOOR"
        self.limit=limit
        self.rows=[]

    def __setitem__(self, key, value):
        previous=self.get(key,0)
        increment=value-previous
        if increment>0:
            if len(self.rows)>=self.limit:
                raise ValueError("private issue ledger limit reached")
            self.rows.append({"case_id":self.case_id,"class":key,"count":increment})
        super().__setitem__(key,value)

    def conserved(self):
        return dict(sum((Counter({r["class"]:r["count"]}) for r in self.rows),Counter())) == {
            k:v for k,v in self.items() if v}

def canonical(data):
    return json.dumps(data, sort_keys=True, separators=(",", ":")).encode()

def bound_root(q):
    q = q.resolve()
    if stat.S_IMODE(q.stat().st_mode) != 0o700:
        raise ValueError("custody root must be 0700")
    return q

def read_json(path):
    return json.loads(path.read_bytes())

def check_public_manifest():
    path=PUBLIC/"PUBLIC-SHA256.json"
    if sha(path.read_bytes())!=PUBLIC_SHA:
        raise ValueError("T71 public instrument manifest changed")
    manifest=read_json(path)
    for name,digest in manifest.items():
        target=PUBLIC/name
        if name.endswith(".link"):
            if not (PUBLIC/name.removesuffix(".link")).is_symlink() or (
                    os.readlink(PUBLIC/name.removesuffix(".link"))!=digest):
                raise ValueError("T71 public instrument link changed")
        elif not target.is_file() or sha(target.read_bytes())!=digest:
            raise ValueError("T71 public instrument changed")

def check_final_chain(q, prior, floors, *, final_sha=FINAL_SHA,
                      manifest_sha=FINAL_MANIFEST_SHA, repaired_sha=REPAIRED_LOG_SHA):
    final_path=q/"NATIVE-FINAL.json"
    manifest_path=q/"NATIVE-FINAL-ARTIFACT-SHA256.json"
    if sha(final_path.read_bytes())!=final_sha or sha(manifest_path.read_bytes())!=manifest_sha:
        raise ValueError("wrong final native receipt or manifest")
    final=read_json(final_path)
    manifest=read_json(manifest_path)
    if len(prior)!=32 or len(manifest)!=34 or set(manifest)!=(set(prior)|{
            "NATIVE-FINAL.json","t61-proof/near_miss_floor.repaired.log"}) or any(
            manifest[k]!=v for k,v in prior.items()) or any(
            not (q/name).is_file() or sha((q/name).read_bytes())!=digest
            for name,digest in manifest.items()):
        raise ValueError("final manifest does not retain every prior artifact")
    if manifest["NATIVE-FINAL.json"]!=final_sha or manifest["t61-proof/near_miss_floor.repaired.log"]!=repaired_sha:
        raise ValueError("repaired verifier receipt differs")
    expected={"a4_reused_sha256":prior["t61-proof/a4-native-seeds.jsonl"],
              "corrected_argv":["python3.13","near_miss_floor.py","t61-proof"],
              "corrected_near_miss_verifier_sha256":repaired_sha,
              "diagnosis_sha256":prior["T71-DIAGNOSIS.json"],
              "f122_lsp_sha256":prior["wire/lsp.ndjson"],
              "f122_source_sha256":prior["frozen/sources.ndjson"],
              "formatter_calls_on_frozen_in_continuation":0,"lsp_repasses":0,
              "pooled_native_bars":dict.fromkeys(("A1","A2","A3","A4","A5"),True),
              "prior_native_artifact_manifest_sha256":sha((q/"NATIVE-ARTIFACT-SHA256.json").read_bytes()),
              "prior_native_floor_sha256":sha((q/"NATIVE-FLOORS.json").read_bytes()),
              "product_invocations":0,"public_manifest_sha256":PUBLIC_SHA,
              "source_status_sha256":prior["NATIVE-SOURCE-STATUS.ndjson"]}
    if any(final.get(k)!=v for k,v in expected.items()):
        raise ValueError("final receipt ancestry or bars differ")
    if "t71_admission" not in final or ("t71_admission" in floors and
            final["t71_admission"]!=floors["t71_admission"]):
        raise ValueError("final T71 admission is missing or changed")
    return sha(manifest_path.read_bytes()),final["t71_admission"]

def write_exclusive(path, payload):
    fd=os.open(path,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600)
    with os.fdopen(fd,"wb") as sink:
        sink.write(payload)

def check_native(q):
    check_public_manifest()
    manifest = read_json(q / "NATIVE-ARTIFACT-SHA256.json")
    if not REQUIRED_NATIVE <= set(manifest) or any(not (q/name).is_file() or sha((q/name).read_bytes()) != digest
                           for name, digest in manifest.items()):
        raise ValueError("stale native artifact")
    floors = read_json(q / "NATIVE-FLOORS.json")
    if (floors.get("t71_source_status_sha256")!=sha((q/"NATIVE-SOURCE-STATUS.ndjson").read_bytes()) or
            floors.get("t71_diagnosis_sha256")!=sha((q/"T71-DIAGNOSIS.json").read_bytes())):
        raise ValueError("T71 continuation hashes are stale")
    instrument=floors["instrument_sha256"]
    for name in ("native_preflight.py","seed/lexer.py","seed/spans.py",
                 "seed/near_miss_floor.py","seed/shape_coverage.py"):
        if instrument.get(name)!=sha((PUBLIC/name).read_bytes()):
            raise ValueError("native helper differs from frozen instrument")
    if (sha((PUBLIC/"lexer.py").read_bytes())!=instrument["seed/lexer.py"] or
            sha((PUBLIC/"spans.py").read_bytes())!=instrument["seed/spans.py"]):
        raise ValueError("native lexer/span import differs from frozen instrument")
    if floors["hold_product"] or floors["pooled"]["unpaid"] or (
            floors["pooled"]["bars_native_supply_met"]!=dict.fromkeys(("A1","A2","A3","A4","A5"),True)):
        raise ValueError("native floor holds product")
    if set(floors["stages"])!={"seed_pairs","supplement_sites","seed_short","seed_edits",
                                 "seed_shape","near_miss_floor","shape_coverage"} or (
            floors["stages"].get("near_miss_floor")!="unpaid") or any(
            state!="complete" for name,state in floors["stages"].items() if name!="near_miss_floor"):
        raise ValueError("unapproved historical native stage state")
    if (read_json(q / "wire/native-capture.json")["sources_sha256"] !=
            sha((q / "frozen/sources.ndjson").read_bytes())):
        raise ValueError("native capture is stale")
    sources=checked_sources(q/"frozen")
    statuses=list(records(q/"NATIVE-SOURCE-STATUS.ndjson"))
    source_index={r["id"]:r for r in sources}
    if len(statuses)!=852 or len(statuses)!=len(sources) or {r["id"] for r in statuses}!=set(source_index):
        raise ValueError("missing or extra native source status")
    for row in statuses:
        frozen=source_index[row["id"]]
        if not {"id","source_sha256","source_bytes","classification","result","tool_status",
                "diagnostic_class","success_provenance"}<=set(row):
            raise ValueError("incomplete native source status")
        if row["classification"] not in STATUS or row["source_sha256"]!=frozen["sha256"] or (
                row["source_bytes"]!=len(base64.b64decode(frozen["src"],validate=True))):
            raise ValueError("stale native source status")
        if row["classification"]=="incomplete" and row["diagnostic_class"]!="parse":
            raise ValueError("T71 incomplete was not a parse diagnosis")
    diagnosis=read_json(q/"T71-DIAGNOSIS.json")
    diagnosed={r["id"] for r in diagnosis["cases"]}
    if diagnosed!={r["id"] for r in statuses if r["classification"]=="incomplete"}:
        raise ValueError("T71 diagnosis and native classification differ")
    final_digest,admission=check_final_chain(q,manifest,floors)
    return {**floors,"t71_admission":admission},final_digest

def request_rows(q, natural_incomplete):
    if natural_incomplete.resolve()!=(q/"T71-DIAGNOSIS.json").resolve():
        raise ValueError("diagnosis must be the manifest-bound T71 file")
    sources = checked_sources(q / "frozen")
    if not sources:
        raise ValueError("empty frozen population")
    by_source = {r["id"]: r for r in sources}
    if len(by_source) != len(sources):
        raise ValueError("duplicate frozen source")
    siblings = defaultdict(list)
    for subject in {r["subject"] for r in sources}:
        root=q/"frozen/trees"/subject
        names=subprocess.check_output(["git","-C",str(root),"ls-files","-z"]).split(b"\0")
        siblings[subject]=[name.decode() for name in names if name]
    siblings = {s:sorted(set(v)) for s,v in siblings.items()}
    inc = read_json(natural_incomplete)
    if inc["sources_sha256"] != sha((q / "frozen/sources.ndjson").read_bytes()):
        raise ValueError("stale natural incomplete diagnosis")
    diagnosed = inc["cases"]
    if len(diagnosed) != 3 or len({x["id"] for x in diagnosed}) != 3 or any(
            x["id"] not in by_source or x["sha256"] != by_source[x["id"]]["sha256"] or
            x["diagnostic_class"] != "parse" for x in diagnosed):
        raise ValueError("T71 three parse diagnoses absent or invalid")
    requests = []
    def add(identity, path, src, sib, origin):
        raw = base64.b64decode(src, validate=True)
        requests.append({"ID":identity,"Path":path,"Src":src,"Siblings":sib,
                         "origin":origin,"sha256":sha(raw)})
    for r in sources:
        add("original:"+r["id"], r["path"], r["src"], siblings[r["subject"]], r["id"])
    for pool in ("unique", "short", "shapes"):
        for n,w in enumerate(records(q/f"t61-proof/{pool}-witnesses.jsonl")):
            source = by_source[w["source_id"]]
            if w["path"] != source["path"]:
                raise ValueError("witness logical path differs from frozen source")
            for side in ("before", "after"):
                add(f"a2:{pool}:{n}:{side}", w["path"], w[side]["src"],
                    siblings[source["subject"]], w["source_id"])
    for n,w in enumerate(records(q/"t61-proof/edits-witnesses.jsonl")):
        source = by_source[w["id"]]
        if w["path"] != source["path"]:
            raise ValueError("A3 logical path differs from frozen source")
        for side in ("before", "after"):
            add(f"a3:{n}:{side}", w["path"], w[side]["src"],
                siblings[source["subject"]], w["id"])
    seeds = list(records(q/"t61-proof/a4-native-seeds.jsonl"))
    if len(seeds) != 40 or Counter(s["cause"] for s in seeds) != dict.fromkeys(CAUSES,10):
        raise ValueError("A4 seed population changed")
    for s in seeds:
        if s["id"] in (r["ID"] for r in requests) or sha(base64.b64decode(s["src"],validate=True)) != s["sha256"]:
            raise ValueError("unbound A4 seed")
        add(s["id"], "dev"+s["id"].split(":")[-1]+"/sample.cue", s["src"], [], "synthetic")
    if len({r["ID"] for r in requests}) != len(requests):
        raise ValueError("duplicate request ID")
    return requests, {x["id"] for x in diagnosed}

def prepare(q, diagnosis, adapter_source):
    q=bound_root(q)
    floors, native_digest=check_native(q)
    requests, diagnosed=request_rows(q,diagnosis)
    if sha(adapter_source.read_bytes()) != sha((HERE/"product_adapter.go").read_bytes()):
        raise ValueError("unreviewed adapter source")
    payload=b"".join(canonical({k:r[k] for k in ("ID","Path","Src","Siblings")})+b"\n" for r in requests)
    plan={"land_commit":LAND,"native_manifest_sha256":native_digest,
          "diagnosis_sha256":sha(diagnosis.read_bytes()),
          "adapter_source_sha256":sha(adapter_source.read_bytes()),
          "grader_source_sha256":sha((HERE/"campaign.py").read_bytes()),
          "requests_sha256":sha(payload),"request_count":len(requests),
          "request_ids_sha256":sha(canonical([r["ID"] for r in requests])),
          "natural_incomplete_count":len(diagnosed)}
    if (q/"PRODUCT-REQUESTS.ndjson").exists() or (q/"PRODUCT-PLAN.json").exists():
        raise ValueError("product preparation already exists")
    write_exclusive(q/"PRODUCT-REQUESTS.ndjson",payload)
    write_exclusive(q/"PRODUCT-PLAN.json",canonical(plan)+b"\n")
    return plan

def run(q, binary, binding, diagnosis):
    q=bound_root(q)
    plan=read_json(q/"PRODUCT-PLAN.json")
    _, native_digest=check_native(q)
    build=read_json(binding)
    binary_sha=sha(binary.read_bytes())
    if build!={"land_commit":LAND,"land_tree":LAND_TREE,
              "adapter_source_sha256":plan["adapter_source_sha256"],
              "binary_sha256":binary_sha,"buildvcs":False,"gowork":"off"}:
        raise ValueError("unbound SDK build receipt")
    if plan["land_commit"]!=LAND or native_digest!=plan["native_manifest_sha256"] or (
            sha((q/"PRODUCT-REQUESTS.ndjson").read_bytes())!=plan["requests_sha256"] or
            sha((HERE/"product_adapter.go").read_bytes())!=plan["adapter_source_sha256"] or
            sha((HERE/"campaign.py").read_bytes())!=plan["grader_source_sha256"] or
            sha(diagnosis.read_bytes())!=plan["diagnosis_sha256"]):
        raise ValueError("stale plan or binary")
    rows=list(records(q/"PRODUCT-REQUESTS.ndjson"))
    if len(rows)!=plan["request_count"] or len({r["ID"] for r in rows})!=len(rows) or (
            sha(canonical([r["ID"] for r in rows]))!=plan["request_ids_sha256"]):
        raise ValueError("request set changed")
    marker=q/"PRODUCT-ONE-SHOT.json"
    fd=os.open(marker,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600)
    with os.fdopen(fd,"wb") as out:
        out.write(canonical({"plan_sha256":sha((q/"PRODUCT-PLAN.json").read_bytes()),
                             "binary_sha256":binary_sha,
                             "build_binding_sha256":sha(binding.read_bytes())})+b"\n")
    with (q/"PRODUCT-REQUESTS.ndjson").open("rb") as inp, (q/"PRODUCT-RESULTS.ndjson").open("xb") as out, (q/"PRODUCT-STDERR.log").open("xb") as err:
        status=subprocess.run([str(binary)],stdin=inp,stdout=out,stderr=err,timeout=3600).returncode
    receipt={"exit":status,"results_sha256":sha((q/"PRODUCT-RESULTS.ndjson").read_bytes()),
             "stderr_sha256":sha((q/"PRODUCT-STDERR.log").read_bytes()),
             "marker_sha256":sha(marker.read_bytes())}
    (q/"PRODUCT-RUN.json").write_bytes(canonical(receipt)+b"\n")
    if status:
        raise ValueError("product process failed; one-shot marker remains")
    return receipt

def checked_results(q):
    plan=read_json(q/"PRODUCT-PLAN.json")
    if sha((q/"PRODUCT-REQUESTS.ndjson").read_bytes())!=plan["requests_sha256"]:
        raise ValueError("original product requests changed")
    run=read_json(q/"PRODUCT-RUN.json")
    marker=read_json(q/"PRODUCT-ONE-SHOT.json")
    if marker["plan_sha256"]!=sha((q/"PRODUCT-PLAN.json").read_bytes()):
        raise ValueError("one-shot marker is from another plan")
    if run["exit"] or sha((q/"PRODUCT-RESULTS.ndjson").read_bytes())!=run["results_sha256"] or (
            sha((q/"PRODUCT-ONE-SHOT.json").read_bytes())!=run["marker_sha256"]):
        raise ValueError("unbound product result")
    wanted=[r["ID"] for r in records(q/"PRODUCT-REQUESTS.ndjson")]
    rows=list(records(q/"PRODUCT-RESULTS.ndjson"))
    if not rows or len(rows)!=plan["request_count"] or len({r["id"] for r in rows})!=len(rows) or (
            set(wanted)!={r["id"] for r in rows}):
        raise ValueError("empty, duplicate, missing or extra product event")
    out={}
    for r in rows:
        if "result" not in r or "body_token_counts" not in r:
            raise ValueError("incomplete product event")
        out[r["id"]]={**r["result"],"_body_token_counts":r["body_token_counts"]}
    return out

def fingerprint(stream):
    digest=hashlib.sha256()
    for kind,lexeme in stream:
        kind=kind.encode() if isinstance(kind,str) else kind
        lexeme=lexeme.encode() if isinstance(lexeme,str) else lexeme
        for chunk in (kind,lexeme):
            size=len(chunk)
            while size>127:
                digest.update(bytes([size & 127 | 128])); size>>=7
            digest.update(bytes([size])); digest.update(chunk)
    return "v1:sha256:"+digest.hexdigest()

def product_fact(symbol, package):
    n=symbol["node"]
    name=symbol["name"].removeprefix(package+".") if package else symbol["name"]
    return (name,symbol["kind"],n["start_byte"],n["end_byte"],
            symbol.get("signature_fingerprint"),symbol.get("body_fingerprint"))

def node_delta(expected, actual):
    return (expected-actual).total()+(actual-expected).total()

def withheld_errors(symbols, whole):
    return sum(bool(s.get("node") or s.get("fingerprint_withheld")!="no-exact-node" or
                    (set(s)&(ADDITIONS-{"fingerprint_withheld"})))
               for s in symbols if whole or s["kind"] in ("CUEPackage","CUEImport"))

def skip_issues(result, reason):
    return {"C9-wrong-reason":int(result.get("skipped")!=reason),
            "C9-leaked-evidence":int(any(result.get(k) for k in
                ("symbols","references","unresolved","facts","notes",
                 "_body_token_counts","incomplete","level","dialect")))}

def active_fact_errors(result):
    active=[s for s in result.get("symbols") or [] if s.get("node")]
    return {"CUE-wrong-dialect":int(bool(active) and result.get("dialect")!="cue"),
            "C7-context":sum(bool(s.get("context")) for s in active),
            "C6-body-token-count":sum(bool(n) for n in (result.get("_body_token_counts") or []))}

def eligible_refusal(result):
    return int(bool(result.get("incomplete") or result.get("skipped")))

def native_h3_counts(sources, status, lsp):
    pooled=Counter(); subjects=defaultdict(Counter)
    for source in sources:
        classification=status[source["id"]]["classification"]
        fields=static_count(lsp[source["id"]].get("symbols"))
        subject=subjects[source["subject"]]
        if classification=="eligible":
            pooled["admitted"]+=fields; subject["admitted"]+=fields
        elif classification=="incomplete":
            pooled["incomplete_observed"]+=fields; subject["incomplete_observed"]+=fields
            size=status[source["id"]]["source_bytes"]
            pooled["incomplete_bytes"]+=size; subject["incomplete_bytes"]+=size
        elif classification not in SKIPS:
            pooled["other_withheld"]+=fields; subject["other_withheld"]+=fields
    return pooled,subjects

def shape_a1_rollup(expected, actual, shape_for_key):
    rows=defaultdict(Counter)
    for key,native_count in expected.items():
        matched=min(native_count,actual[key])
        for shape in shape_for_key[key]:
            rows[shape]["native"]+=native_count
            rows[shape]["a1_admitted"]+=matched
            rows[shape]["a1_mismatches"]+=native_count-matched
    return rows,(actual-expected).total()

def add_a2_shape_site(native_sites, passing_sites, mismatches, shapes, site, pair_failed):
    for shape in shapes:
        native_sites[shape].add(site)
        if pair_failed:
            mismatches[shape]+=pair_failed
        else:
            passing_sites[shape].add(site)

def pair_errors(symbols, witness, side):
    wanted=witness[side]
    expected=(wanted["end"],*(fingerprint(stream) for stream in wanted["streams"]))
    matches=[s for s in symbols if (s.get("node") or {}).get("start_byte")==wanted.get("start",witness.get("anchor")) and s["kind"]==witness["kind"]]
    return int(len(matches)!=1 or (matches[0]["node"]["end_byte"],
               matches[0].get("signature_fingerprint"),matches[0].get("body_fingerprint"))!=expected)

def save_grade(q, result, issues):
    if not issues.conserved() or result["issues"]!={k:v for k,v in issues.items() if v}:
        raise ValueError("private issue totals do not conserve")
    if (q/"PRODUCT-GRADE.json").exists() or (q/"PRODUCT-ISSUES.jsonl").exists():
        raise ValueError("grade already exists")
    issue_bytes=b"".join(canonical(row)+b"\n" for row in issues.rows)
    result["custody"]["issues_sha256"]=sha(issue_bytes)
    write_exclusive(q/"PRODUCT-ISSUES.jsonl",issue_bytes)
    write_exclusive(q/"PRODUCT-GRADE.json",canonical(result)+b"\n")

def grade(q, diagnosis):
    q=bound_root(q)
    floors,native_digest=check_native(q)
    plan=read_json(q/"PRODUCT-PLAN.json")
    if (plan["native_manifest_sha256"]!=native_digest or plan["diagnosis_sha256"]!=sha(diagnosis.read_bytes()) or
            plan["grader_source_sha256"]!=sha((HERE/"campaign.py").read_bytes())):
        raise ValueError("stale grading inputs")
    results=checked_results(q)
    requests={r["ID"]:r for r in records(q/"PRODUCT-REQUESTS.ndjson")}
    sources=checked_sources(q/"frozen")
    status={r["id"]:r for r in records(q/"NATIVE-SOURCE-STATUS.ndjson")}
    lsp={r["id"]:r for r in records(q/"wire/lsp.ndjson")}
    if set(lsp)!={r["id"] for r in sources}:
        raise ValueError("native LSP population changed")
    h3,h3_subject=native_h3_counts(sources,status,lsp)
    diagnosed={x["id"] for x in read_json(diagnosis)["cases"]}
    issue_ids={r["ID"]:f"C{i:06d}" for i,r in enumerate(records(q/"PRODUCT-REQUESTS.ndjson"),1)}
    issues=IssueCounter(); counts=Counter(); per_subject=defaultdict(Counter)
    for identity,result in results.items():
        issues.case_id=issue_ids[identity]
        for kind,n in active_fact_errors(result).items():
            issues[kind]+=n
    shape_supply=Counter(); shape_sites=defaultdict(set); shape_passing_sites=defaultdict(set)
    shape_a2_mismatches=Counter(); shape_a1=defaultdict(Counter)
    shape_index={}
    for r in sources:
        issues.case_id=issue_ids["original:"+r["id"]]
        raw=base64.b64decode(r["src"],validate=True)
        result=results["original:"+r["id"]]
        symbols=result.get("symbols") or []
        subject=r["subject"]
        classification=status[r["id"]]["classification"]
        per_subject[subject]["files"]+=1
        per_subject[subject]["classification:"+classification]+=1
        if any(s["kind"] in ("CUEPackage","CUEImport") for s in symbols):
            counts["A4-package-import-files"]+=1
        if classification=="incomplete":
            per_subject[subject]["natural_incomplete"]+=1
            issues["A4-natural-incomplete"]+=withheld_errors(symbols,True)
            continue
        if classification in SKIPS:
            per_subject[subject]["skipped"]+=1
            per_subject[subject]["skip:"+classification]+=1
            for kind,n in skip_issues(result,classification).items():
                issues[kind]+=n
            continue
        native_offered=static_count(lsp[r["id"]].get("symbols"))
        if classification!="eligible":
            per_subject[subject]["withheld"]+=1
            per_subject[subject]["withhold:"+classification]+=1
            if result.get("skipped"):
                issues["A4-natural-skipped"]+=1
            issues["A4-natural-withheld"]+=withheld_errors(symbols,True)
            continue
        issues["A1-unexpected-refusal"]+=eligible_refusal(result)
        native=observe(raw,lsp[r["id"]],scan(raw))
        if native["failures"]: raise ValueError("native span defect")
        tokens=scan(raw); offsets=[t.start for t in tokens]
        expected=Counter(); actual=Counter(); coordinate_actual=Counter(); expected_shapes={}
        for f in native["fields"]:
            from bisect import bisect_left
            i=bisect_left(offsets,f["start"])
            while tokens[i].inserted: i+=1
            alias=i+1<len(tokens) and tokens[i].kind=="ident" and tokens[i+1].text==b"="
            _,_,sig,body=field(tokens,f["start"],alias,offsets)
            key=(f["name"],f["kind"],f["start"],f["end"],fingerprint(sig),fingerprint(body))
            expected[key]+=1
            expected_shapes[key]=f["shape"]+["value/"+f["value"]]
            shape_index[r["id"],f["start"]]=f["shape"]+["value/"+f["value"]]
            shape_supply.update(shape_index[r["id"],f["start"]])
        package=next((s["name"] for s in symbols if s["kind"]=="CUEPackage"),"")
        for s in symbols:
            if s.get("node"):
                actual[product_fact(s,package)]+=1
                n=s["node"]
                starts=[0]+[i+1 for i,b in enumerate(raw) if b==10]
                from bisect import bisect_right
                coordinates=[]
                for off in (n["start_byte"],n["end_byte"]):
                    line=bisect_right(starts,off)
                    coordinates.extend([line,off-starts[line-1]+1])
                if coordinates != [n["line"],n["col"],n["end_line"],n["end_col"]]:
                    issues["A1-coordinates"]+=1
                else:
                    coordinate_actual[product_fact(s,package)]+=1
            elif s.get("fingerprint_withheld")!="no-exact-node" or set(s)&(ADDITIONS-{"fingerprint_withheld"}):
                issues["A1-withheld"]+=1
        issues["A4-package-import"]+=withheld_errors(symbols,False)
        issues["A1-missing"]+=(expected-actual).total()
        issues["A1-extra"]+=(actual-expected).total()
        rolled,_=shape_a1_rollup(expected,coordinate_actual,expected_shapes)
        counts["A1-product-only-extra"]+=(actual-expected).total()
        for shape,values in rolled.items():
            shape_a1[shape].update(values)
        counts["A1-files"]+=bool(expected)
        counts["A1-symbols"]+=expected.total()
        per_subject[subject]["admitted"]+=expected.total()
        per_subject[subject]["admitted_files"]+=bool(expected)
    for pool in ("unique","short","shapes"):
        for n,w in enumerate(records(q/f"t61-proof/{pool}-witnesses.jsonl")):
            counts["A2-"+w["case"]]+=1 if pool!="shapes" else 0
            per_subject[w["source_id"].split(":",1)[0]]["A2-"+w["case"]]+=1 if pool!="shapes" else 0
            pair_failed=0
            for side in ("before","after"):
                rid=f"a2:{pool}:{n}:{side}"
                issues.case_id=issue_ids[rid]
                symbols=results[rid].get("symbols") or []
                error=pair_errors(symbols,w,side)
                pair_failed+=error
                issues["A2-"+w["case"]]+=error
            anchor=w["before"].get("start",w.get("anchor"))
            add_a2_shape_site(shape_sites,shape_passing_sites,shape_a2_mismatches,
                              shape_index.get((w["source_id"],anchor),[]),
                              (w["source_id"],tuple(w["site"])),pair_failed)
    for n,w in enumerate(records(q/"t61-proof/edits-witnesses.jsonl")):
        counts["A3-"+w["case"]]+=1
        per_subject[w["id"].split(":",1)[0]]["A3-"+w["case"]]+=1
        for side in ("before","after"):
            issues.case_id=issue_ids[f"a3:{n}:{side}"]
            symbols=results[f"a3:{n}:{side}"].get("symbols") or []
            package=next((s["name"] for s in symbols if s["kind"]=="CUEPackage"),"")
            actual=Counter(product_fact(s,package) for s in symbols if s.get("node"))
            expected=Counter((name,kind,lo,hi,*(fingerprint(stream) for stream in streams))
                             for name,kind,lo,hi,streams in w[side]["facts"])
            issues["A3-"+w["case"]]+=node_delta(expected,actual)
    for seed in records(q/"t61-proof/a4-native-seeds.jsonl"):
        issues.case_id=issue_ids[seed["id"]]
        counts["A4-seed-"+seed["cause"]]+=1
        symbols=results[seed["id"]].get("symbols") or []
        if not symbols or withheld_errors(symbols,True):
            issues["A4-seed-"+seed["cause"]]+=1
    issues.case_id="FLOOR-A5"
    for shape,n in shape_supply.items():
        if n>=30 and len(shape_sites[shape])<10: issues["A5-site-floor"]+=1
    shape_report={shape:{"native":n,"a1_admitted":shape_a1[shape]["a1_admitted"],
                         "a1_mismatches":shape_a1[shape]["a1_mismatches"],
                         "a2_sites":len(shape_sites[shape]),
                         "a2_passing_sites":len(shape_passing_sites[shape]),
                         "a2_mismatches":shape_a2_mismatches[shape],
                         "disposition":"not graded" if n<30 else (
                             "graded" if shape_a1[shape]["a1_mismatches"]==0 and
                             len(shape_sites[shape])>=10 and shape_a2_mismatches[shape]==0 else "failed")}
                  for shape,n in sorted(shape_supply.items())}
    a2=list(records(q/"t61-proof/unique-witnesses.jsonl"))+list(records(q/"t61-proof/short-witnesses.jsonl"))
    issues.case_id="FLOOR-A2"
    try: near_verify(a2)
    except ValueError: issues["A2-site-floor"]+=1
    issues.case_id="FLOOR-A1"
    if counts["A1-symbols"]<5000 or counts["A1-files"]<100: issues["A1-floor"]+=1
    issues.case_id="FLOOR-A2"
    if sum(counts["A2-"+k] for k in EQUAL)<300: issues["A2-equal-floor"]+=1
    issues.case_id="FLOOR-A3"
    if any(counts["A3-"+k]<80 for k in EDITS): issues["A3-floor"]+=1
    issues.case_id="FLOOR-A4"
    if any(counts["A4-seed-"+k]!=10 for k in CAUSES): issues["A4-floor"]+=1
    if counts["A4-package-import-files"]<30: issues["A4-package-import-floor"]+=1
    if sum(1 for r in sources if r["path"].endswith("cue.mod/module.cue"))<5: issues["A4-module-floor"]+=1
    admitted=h3["admitted"]
    withheld_native=h3["other_withheld"]
    incomplete_bound=h3["incomplete_bytes"]/3
    observed_den=admitted+withheld_native+h3["incomplete_observed"]
    observed=admitted/observed_den if observed_den else None
    lower=admitted/(admitted+withheld_native+incomplete_bound) if admitted+withheld_native+incomplete_bound else None
    native_h3=floors["t71_admission"]
    expected_observed=Fraction(admitted,observed_den)
    expected_lower=Fraction(3*admitted,3*(admitted+withheld_native)+h3["incomplete_bytes"])
    if (Fraction(native_h3["observed"]["numerator"],native_h3["observed"]["denominator"])!=expected_observed or
            Fraction(native_h3["conservative_lower"]["numerator"],native_h3["conservative_lower"]["denominator"])!=expected_lower or
            abs(native_h3["observed"]["share"]-float(expected_observed))>1e-12 or
            abs(native_h3["conservative_lower"]["share"]-float(expected_lower))>1e-12 or
            native_h3["bar_met"]!=(expected_lower>=Fraction(7,10)) or
            native_h3["identified_blob_bytes"]!=h3["incomplete_bytes"] or
            native_h3["other_withheld_native_fields"]!=withheld_native or
            native_h3["identified_observed_native_fields"]!=h3["incomplete_observed"]):
        raise ValueError("native H3 admission receipt disagrees with T71 formula")
    for subject,c in per_subject.items():
        n=h3_subject[subject]["admitted"]; w=h3_subject[subject]["other_withheld"]
        b=h3_subject[subject]["incomplete_bytes"]; observed_incomplete=h3_subject[subject]["incomplete_observed"]
        c["admission_observed"]=n/(n+w+observed_incomplete) if n+w+observed_incomplete else 0
        c["admission_lower_bound"]=n/(n+w+b/3) if n+w+b/3 else 0
        c["A5_sites"]={shape:len({site for site in sites if site[0].split(":",1)[0]==subject})
                       for shape,sites in shape_sites.items()}
    result={"issues":{k:v for k,v in sorted(issues.items()) if v},"counts":dict(sorted(counts.items())),
            "native_h3_counts":dict(h3),
            "a5_shapes":shape_report,
            "subjects":{k:dict(v) for k,v in sorted(per_subject.items())},
            "pooled_causes":{"skipped":dict(sum((Counter({k.removeprefix("skip:"):v for k,v in c.items() if k.startswith("skip:")})
                                                  for c in per_subject.values()),Counter())),
                             "withheld":dict(sum((Counter({k.removeprefix("withhold:"):v for k,v in c.items() if k.startswith("withhold:")})
                                                   for c in per_subject.values()),Counter())) |
                                         {"incomplete":sum(c["natural_incomplete"] for c in per_subject.values())}},
            "admission":{"observed":native_h3["observed"],
                         "conservative_lower":native_h3["conservative_lower"],
                         "status":"met" if native_h3["bar_met"] else "inconclusive"},
            "custody":{"plan_sha256":sha((q/"PRODUCT-PLAN.json").read_bytes()),
                       "run_sha256":sha((q/"PRODUCT-RUN.json").read_bytes()),
                       "results_sha256":sha((q/"PRODUCT-RESULTS.ndjson").read_bytes())}}
    save_grade(q,result,issues)
    return result

def main():
    p=argparse.ArgumentParser()
    sub=p.add_subparsers(dest="command",required=True)
    prep=sub.add_parser("prepare"); prep.add_argument("q",type=Path); prep.add_argument("diagnosis",type=Path); prep.add_argument("--adapter-source",type=Path,default=HERE/"product_adapter.go")
    execute=sub.add_parser("run"); execute.add_argument("q",type=Path); execute.add_argument("binary",type=Path); execute.add_argument("binding",type=Path); execute.add_argument("diagnosis",type=Path)
    gr=sub.add_parser("grade"); gr.add_argument("q",type=Path); gr.add_argument("diagnosis",type=Path)
    a=p.parse_args()
    if a.command=="prepare": value=prepare(a.q,a.diagnosis,a.adapter_source)
    elif a.command=="run": value=run(a.q,a.binary,a.binding,a.diagnosis)
    else: value=grade(a.q,a.diagnosis)
    print(json.dumps(value,sort_keys=True))

if __name__=="__main__": main()
