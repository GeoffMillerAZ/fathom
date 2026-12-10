"""Public-only T71 binding and exact admission controls."""
import base64
from fractions import Fraction
import hashlib
import json
import os
import stat
import subprocess
import sys
from pathlib import Path
import tempfile
from unittest.mock import patch

import native_preflight as p
import t71_binding as b
import native_source_status as status
import native_floors as floors


def write_bound(q,diagnostic=b"-:1:2: expected PRIVATE"):
    raw=b"x: [\n"
    rows=[]
    for i in range(392):
        refused=i<3
        rows.append({"id":f"catalog:{i}","source_sha256":b.sha(raw if refused else b"x: 1\n"),
                     "source_bytes":len(raw if refused else b"x: 1\n"),
                     "applicability":"formatter","formatter_exit":1 if refused else 0,
                     "formatter_stderr_b64":base64.b64encode(diagnostic if refused else b"").decode()})
    identification=q/"identification.ndjson"
    identification.write_bytes(b"".join((json.dumps(r)+"\n").encode() for r in rows))
    identification.chmod(0o600)
    frozen=q/"frozen";frozen.mkdir()
    capture=q/"wire";capture.mkdir()
    (frozen/"sources.ndjson").write_bytes(b"synthetic frozen source")
    (capture/"lsp.ndjson").write_bytes(b"synthetic native LSP")
    (capture/"native-capture.json").write_text(json.dumps({
        "sources_sha256":b.sha((frozen/"sources.ndjson").read_bytes()),
        "lsp_sha256":b.sha((capture/"lsp.ndjson").read_bytes())}))
    original=q/"original-grade.json"
    original.write_text(json.dumps({"catalog":{"gaps":{"gap-syntax":3}},
        "dagger":{"files":460,"gaps":{},"skipped":{},"withheld":{"module":5}}}))
    original.chmod(0o600)
    manifest={"sources_sha256":b.sha((frozen/"sources.ndjson").read_bytes()),
              "lsp_sha256":b.sha((capture/"lsp.ndjson").read_bytes()),
              "identification_sha256":b.sha(identification.read_bytes()),
              "identification_path":str(identification),
              "original_grade_sha256":b.sha(original.read_bytes()),
              "original_grade_path":str(original)}
    binding=q/"binding.json";binding.write_text(json.dumps(manifest));binding.chmod(0o600)
    return binding,frozen,capture,raw


def reject(fn):
    try: fn()
    except ValueError: return
    raise AssertionError("invalid T71 binding accepted")


def main():
    # The seed workers are separate Python processes launched from seed/.
    seed=Path(__file__).resolve().parent/"seed"
    child=subprocess.run([sys.executable,"-c","import sys; sys.path.insert(0,sys.argv[1]); import seed_pairs, supplement_sites, seed_short, seed_edits, seed_shape, near_miss_floor, shape_coverage, t71_binding",str(seed)],
                         capture_output=True,text=True)
    assert child.returncode==0, child.stderr
    commands={Path(argv[1]).stem:argv for argv in floors.seed_commands(Path("/public/campaign"))}
    assert commands["near_miss_floor"][2]=="/public/campaign/t61-proof"
    assert commands["shape_coverage"][2:]==["/public/campaign","/public/campaign/t61-proof/A5-native-sites.json"]
    with tempfile.TemporaryDirectory() as tmp:
        proof=Path(tmp)
        near=("string","number","operator","optional","quoted","attribute","list-comma")
        unique=proof/"unique-witnesses.jsonl";short=proof/"short-witnesses.jsonl"
        for target,kinds in ((unique,near[:5]),(short,near[5:])):
            with target.open("w") as sink:
                for kind in kinds:
                    for i in range(50):
                        sink.write(json.dumps({"case":kind,"source_id":"public:0","site":[i,i+1],
                                               "before":{"start":i%30}})+"\n")
        verify=subprocess.run([sys.executable,str(seed/"near_miss_floor.py"),str(proof)],
                              capture_output=True,text=True)
        assert verify.returncode==0, verify.stderr
    with tempfile.TemporaryDirectory() as tmp:
        q=Path(tmp)
        binding,frozen,capture,raw=write_bound(q)
        with patch.dict(os.environ,{"T71_BINDING":str(binding)}):
            b.load.cache_clear()
            approved=b.check_inputs(frozen,capture)
            assert len(approved)==3
            row={"id":"catalog:0","subject":"catalog","sha256":b.sha(raw),"path":"public.cue"}
            with patch.object(p.subprocess,"run",side_effect=AssertionError("second fmt on approved blob")):
                assert p.classify(row,raw,{"symbols":[]},Path("/unused"))[0]=="incomplete"
            other={"id":"catalog:3","subject":"catalog","sha256":b.sha(b"x: 1\n"),"path":"public.cue"}
            with patch.object(p.subprocess,"run",side_effect=AssertionError("repeat fmt on original success")) as run:
                assert p.classify(other,b"x: 1\n",{"symbols":[]},Path("/native/cue"))[0]=="eligible"
                assert run.call_count==0
            reject(lambda:b.incomplete_slot(row,b"x: 2\n"))
            (capture/"lsp.ndjson").write_bytes(b"changed")
            reject(lambda:b.check_inputs(frozen,capture))
            (capture/"lsp.ndjson").write_bytes(b"synthetic native LSP")
            assert b.bounds(80,5,30,3)==((80,88),(240,285))
            assert Fraction(*b.bounds(80,5,30,3)[1])>=Fraction(7,10)
            bad=json.loads(binding.read_text())
            bad["identification_sha256"]="0"*64
            binding.write_text(json.dumps(bad));binding.chmod(0o600)
            b.load.cache_clear()
            reject(lambda:b.load())
        with tempfile.TemporaryDirectory() as wrong:
            # A non-parse retained refusal can never become natural incomplete.
            other=Path(wrong)
            new_binding,_,_,_=write_bound(other,b"permission denied: PRIVATE")
            with patch.dict(os.environ,{"T71_BINDING":str(new_binding)}):
                b.load.cache_clear()
                reject(lambda:b.load())
    with tempfile.TemporaryDirectory() as tmp:
        q=Path(tmp)
        binding,frozen,capture,_=write_bound(q)
        sources=[]; native=[]
        for subject,limit in (("catalog",392),("dagger",460)):
            for i in range(limit):
                if subject=="catalog" and i<3:
                    raw=b"x: [\n"
                elif subject=="dagger" and i<5:
                    raw=b'module: "example.com/public"\n'
                else:
                    raw=b"x: 1\n"
                path=(f"module{i}/cue.mod/module.cue" if subject=="dagger" and i<5 else f"fixture{i}.cue")
                tree=frozen/"trees"/subject/path
                tree.parent.mkdir(parents=True,exist_ok=True);tree.write_bytes(raw)
                sources.append({"id":f"{subject}:{i}","subject":subject,"path":path,
                                "physical":path,"sha256":b.sha(raw),"src":base64.b64encode(raw).decode()})
                native.append({"id":f"{subject}:{i}","encoding":"utf-8","symbols":[]})
        p.write_rows(frozen/"new-sources.ndjson",sources)
        (frozen/"sources.ndjson").write_bytes((frozen/"new-sources.ndjson").read_bytes())
        p.write_rows(capture/"new-lsp.ndjson",native)
        (capture/"lsp.ndjson").write_bytes((capture/"new-lsp.ndjson").read_bytes())
        source_sha=b.sha((frozen/"sources.ndjson").read_bytes())
        lsp_sha=b.sha((capture/"lsp.ndjson").read_bytes())
        (frozen/"freeze.json").write_text(json.dumps({"files":{"catalog":392,"dagger":460},
                                                        "source_sha256":source_sha}))
        (capture/"native-capture.json").write_text(json.dumps({"sources_sha256":source_sha,
                                                                  "lsp_sha256":lsp_sha}))
        receipt=json.loads(binding.read_text());receipt["sources_sha256"]=source_sha;receipt["lsp_sha256"]=lsp_sha
        binding.write_text(json.dumps(receipt));binding.chmod(0o600)
        with patch.dict(os.environ,{"T71_BINDING":str(binding)}), \
             patch.object(p.subprocess,"run",side_effect=AssertionError("fmt on frozen original")):
            b.load.cache_clear()
            status.run(q)
        result=list(p.records(q/"NATIVE-SOURCE-STATUS.ndjson"))
        assert len(result)==852
        assert sum(r["classification"]=="eligible" for r in result)==844
        assert sum(r["classification"]=="incomplete" for r in result)==3
        assert sum(r["classification"]=="module" for r in result)==5
        assert sum(r["success_provenance"]=="F122-original-aggregate-zero-gap" for r in result)==460
        assert stat.S_IMODE((q/"NATIVE-SOURCE-STATUS.ndjson").stat().st_mode)==0o600
        assert stat.S_IMODE((q/"T71-DIAGNOSIS.json").stat().st_mode)==0o600
        assert len(json.loads((q/"T71-DIAGNOSIS.json").read_text())["cases"])==3
    with tempfile.TemporaryDirectory() as tmp:
        q=Path(tmp)
        origin=q/"original-a4.jsonl"
        rows=[]
        for cause in floors.CAUSES:
            for i in range(10):
                raw=floors.a4_payload(cause,i)
                rows.append({"id":f"a4:{cause}:{i}","subject":"synthetic","cause":cause,
                             "sha256":b.sha(raw),"src":base64.b64encode(raw).decode(),
                             "native_fmt_accepted":cause!="incomplete"})
        origin.write_bytes(b"".join((json.dumps(r)+"\n").encode() for r in rows))
        origin.chmod(0o600)
        proof=q/"proof";proof.mkdir(mode=0o700)
        with patch.dict(os.environ,{"T71_A4_REUSE":str(origin),
                                 "T71_A4_REUSE_SHA256":b.sha(origin.read_bytes())}), \
             patch.object(floors.subprocess,"run",side_effect=AssertionError("A4 fmt repeated")):
            counts=floors.reuse_a4(proof)
        assert counts==dict.fromkeys(floors.CAUSES,10)
        assert (proof/"a4-native-seeds.jsonl").read_bytes()==origin.read_bytes()
        assert stat.S_IMODE((proof/"a4-native-seeds.jsonl").stat().st_mode)==0o600
    print("PASS public T71 binding: three exact parse slots, zero repeat fmt on originals, digest/custody, exact 70% math")


if __name__=="__main__":
    main()
