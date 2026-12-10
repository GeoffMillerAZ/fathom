"""Public synthetic controls; no held inputs, Go, or product reader."""
import base64
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
from unittest.mock import patch

import native_preflight as p
import native_floors as floors


def fixture(root):
    frozen = root/"frozen"
    tree = frozen/"trees"/"public"
    tree.mkdir(parents=True)
    raw = b"package demo\nvalue: 1\n"
    (tree/"demo.cue").write_bytes(raw)
    source = {"id":"public:0","subject":"public","path":"demo.cue",
              "physical":"demo.cue","blob":"synthetic","sha256":p.sha(raw),
              "src":base64.b64encode(raw).decode()}
    p.write_rows(frozen/"sources.ndjson",[source])
    (frozen/"freeze.json").write_text(json.dumps({"pins":{"public":"synthetic"},
        "files":{"public":1},"source_sha256":p.sha((frozen/"sources.ndjson").read_bytes())}))
    return frozen,source


def reject(fn):
    try:
        fn()
    except (ValueError, AssertionError):
        return
    raise AssertionError("invalid native evidence was accepted")


def main():
    with tempfile.TemporaryDirectory() as tmp:
        root=Path(tmp)
        public_repo=root/"repo"
        public_repo.mkdir()
        subprocess.run(["git","init","-q",str(public_repo)],check=True)
        examples={"a.cue":b"package demo\na: 1\n",
                  "nested/cue.mod/module.cue":b'module: "example.com/public"\n',
                  "nested/cue.mod/empty.cue":b"",
                  "nested/cue.mod/pkg/skip.cue":b"skip: 1\n",
                  "m/timoni.cue":b"package demo\n",
                  "m/values.cue":b"value: 1\n",
                  "m/cue.mod/module.cue":b'module: "example.com/m"\n',
                  "m/cue.mod/gen/skip.cue":b"skip: 2\n",
                  "timoni.cue":b"package root\n",
                  "root_sibling.cue":b"sibling: 1\n",
                  "readme.txt":b"full module context\n"}
        for name,data in examples.items():
            target=public_repo/name
            target.parent.mkdir(parents=True,exist_ok=True)
            target.write_bytes(data)
        subprocess.run(["git","-C",str(public_repo),"add","."],check=True)
        subprocess.run(["git","-C",str(public_repo),"-c","user.name=Public",
                        "-c","user.email=public@example.invalid","commit","-qm","public fixture"],check=True)
        pin=p.git(public_repo,"rev-parse","HEAD").decode().strip()
        with patch.object(p,"PINS",{"public":pin}):
            p.freeze({"public":(public_repo,pin)},root/"exact")
        frozen_rows=p.checked_sources(root/"exact")
        assert {r["path"] for r in frozen_rows}=={"nested/cue.mod/module.cue","nested/cue.mod/empty.cue","m/cue.mod/module.cue"}
        assert next(r for r in frozen_rows if r["path"].endswith("empty.cue"))["src"]==""
        assert (root/"exact/trees/public/readme.txt").read_bytes()==examples["readme.txt"]
        frozen,row=fixture(root)
        assert len(p.checked_sources(frozen))==1
        receipt=json.loads((frozen/"freeze.json").read_text())
        receipt["files"]["public"]=0
        (frozen/"freeze.json").write_text(json.dumps(receipt))
        reject(lambda:p.checked_sources(frozen))  # a zero count cannot hide a source
        receipt["files"]["public"]=1
        (frozen/"freeze.json").write_text(json.dumps(receipt))
        cue=root/"cue"
        cue.write_bytes(b"public synthetic native executable")
        cue_hash=p.sha(cue.read_bytes())
        capture=root/"capture"
        capture.mkdir()
        lsp={"id":"public:0","encoding":"utf-8","symbols":[]}
        p.write_rows(capture/"lsp.ndjson",[lsp])
        proof={"sources_sha256":p.sha((frozen/"sources.ndjson").read_bytes()),
               "lsp_sha256":p.sha((capture/"lsp.ndjson").read_bytes()),"cue_sha256":cue_hash,
               "lsp_binary_sha256":"synthetic"}
        (capture/"native-capture.json").write_text(json.dumps(proof))
        cue_pin=patch.object(p,"CUE_SHA",cue_hash)
        lsp_pin=patch.object(p,"LSP_SHA","synthetic")
        cue_pin.start(); lsp_pin.start()
        class Native:
            returncode=0
        with patch.object(p.subprocess,"run",return_value=Native()) as native:
            summary,_=p.grade(frozen,capture,cue,cue_hash)
            assert summary["public"]["files"]==1 and summary["public"]["admitted"]==0
            assert native.call_count==1
            assert native.call_args.args[0]==[str(cue),"fmt","-"]
        p.write_rows(capture/"extra.ndjson",[dict(lsp,id="extra")])
        with (capture/"lsp.ndjson").open("ab") as out:
            out.write((capture/"extra.ndjson").read_bytes())
        reject(lambda:p.grade(frozen,capture,cue,cue_hash)) # stale digest
        proof["lsp_sha256"]=p.sha((capture/"lsp.ndjson").read_bytes())
        (capture/"native-capture.json").write_text(json.dumps(proof))
        reject(lambda:p.grade(frozen,capture,cue,cue_hash)) # extra row
        (capture/"lsp.ndjson").write_bytes(b"")
        proof["lsp_sha256"]=p.sha(b"")
        (capture/"native-capture.json").write_text(json.dumps(proof))
        reject(lambda:p.grade(frozen,capture,cue,cue_hash)) # missing row
        (capture/"lsp.ndjson").write_bytes(json.dumps({**lsp,"error":"unavailable"}).encode()+b"\n")
        proof["lsp_sha256"]=p.sha((capture/"lsp.ndjson").read_bytes())
        (capture/"native-capture.json").write_text(json.dumps(proof))
        uncertain,_=p.grade(frozen,capture,cue,cue_hash)
        assert uncertain["pooled"]["native_population_unbounded"]
        assert uncertain["pooled"]["admission_upper_bound"] is None
        assert uncertain["pooled"]["hold_product"]
        assert p.classify(row,b"// Code generated by tool. DO NOT EDIT.\nvalue: 1\n",lsp,cue)[0]=="generated"
        assert p.generated_or_minified(b"// license\n// license\n// license\n// @generated\nvalue: 1\n")
        assert p.generated_or_minified(b"value: \""+b"x"*600+b"\"\n")
        assert not p.generated_or_minified(b'value: "@generated"\n')
        assert p.excluded_library("nested/cue.mod/pkg/a.cue")
        assert p.excluded_library("cue.mod/gen/a.cue")
        assert not p.excluded_library("nested/cue.mod/module.cue")
        roots={Path("module")}
        assert p.dialect("module/timoni.cue",b"package demo\n",roots)=="timoni"
        assert p.dialect("module/templates/a.cue",b"x: 1\n",roots)=="timoni"
        assert p.dialect("module/x.cue",b"bundle: {}\n",set())=="timoni"
        assert p.dialect("module/x.cue",b'runtime: {}\napiVersion: "v1alpha1"\n',set())=="timoni"
        assert p.dialect("module/cue.mod/module.cue",b"module: \"example.com\"\n",roots)=="cue"
        assert p.dialect("root_sibling.cue",b"x: 1\n",{Path(".")})=="timoni"
        assert p.dialect("nested/cue.mod/module.cue",b"module: \"example.com\"\n",{Path(".")})=="cue"
        assert p.classify(row,b"x: 1\0\n",lsp,cue)[0]=="binary"
        assert p.classify(row,b"x: 1\n"+b" "*(2*1024*1024),lsp,cue)[0]=="oversize"
        with patch.object(p.subprocess,"run",return_value=type("Accepted",(),{"returncode":0})()):
            assert p.classify(row,b"",lsp,cue)[0]=="eligible"
        with patch.object(p.subprocess,"run",return_value=type("Refused",(),{"returncode":1})()):
            assert p.classify(row,b"value: [\n",lsp,cue)[0]=="gap-syntax"
        assert p.classify(row,b"value: 1\n",{"error":"unknown"},cue)[0]=="gap-lsp"
        sites={("public:0",(1,2))}
        assert len(sites | {("public:0",(1,2))})==1 # second symbol, same physical edit
        commands=floors.seed_commands(root)
        assert [Path(c[1]).stem for c in commands]==list(floors.SEED_ORDER)
        assert all(c[0]==__import__("sys").executable and c[2]==str(root)
                   and len(c)==(4 if Path(c[1]).stem=="shape_coverage" else 3)
                   for c in commands)
        assert len({p.sha(floors.a4_payload(cause,i)) for cause in floors.CAUSES for i in range(10)})==40
        assert floors.a4_payload("bom",0).startswith(b"\xef\xbb\xbf")
        assert b"\r" in floors.a4_payload("cr",0)
        assert b"@experiment" in floors.a4_payload("experiment",0)
        (root/"t61-proof").mkdir()
        empty={"public":{"admitted":0,"admitted_files":0,"package_import_files":0,
                         "causes":{},"gaps":{},"admission_lower_bound":None,
                         "admission_upper_bound":None,"native_population_unbounded":False},
               "pooled":{"admitted":0,"admitted_files":0,"package_import_files":0,
                         "causes":{},"gaps":{},"admission_lower_bound":None,
                         "admission_upper_bound":None,"native_population_unbounded":False,
                         "hold_product":False}}
        unpaid=floors.floor_report(root,empty,[],{}, {})
        assert unpaid["pooled"]["unpaid"]==["A1","A2","A3","A4","A5"]
        assert unpaid["hold_product"]
        source_ids=("left:0","right:0")
        equal=[{"case":"whitespace","source_id":source_ids[i%2],"site":[i,i],
                "before":{"start":i}} for i in range(300)]
        near=[{"case":kind,"source_id":source_ids[i%2],"site":[j*100+i,j*100+i+1],
               "before":{"start":i%30}} for j,kind in enumerate(floors.NEAR,1) for i in range(50)]
        with (root/"t61-proof/unique-witnesses.jsonl").open("w") as sink:
            for item in equal+near:
                sink.write(json.dumps(item)+"\n")
        two={s:{"admitted":2500,"admitted_files":50,"package_import_files":0,
                "causes":{},"gaps":{},"admission_lower_bound":1.0,
                "admission_upper_bound":1.0,"native_population_unbounded":False}
             for s in ("left","right")}
        two["pooled"]={**two["left"],"admitted":5000,"admitted_files":100,"hold_product":False}
        sufficient=floors.floor_report(root,two,[],{}, {})
        assert sufficient["pooled"]["bars_native_supply_met"]["A1"]
        assert sufficient["pooled"]["bars_native_supply_met"]["A2"]
        assert sufficient["subjects"]["left"]["bars_native_supply_met"] is None
        assert sufficient["pooled"]["a2"]["equal"]["whitespace"]==300
        assert all(sufficient["pooled"]["a2"]["equal"][k]==0 for k in floors.EQUAL if k!="whitespace")
        cue_real=Path(__file__).resolve().parent.parent/"f122-a2-runtime/cue-v0.16.1"
        if cue_real.exists():
            harness=root/"harness"
            harness.mkdir()
            harness.chmod(0o700)
            calls=[]
            def native_call(argv,**kwargs):
                calls.append(argv)
                return type("Done",(),{"returncode":0,"stdout":"","stderr":""})()
            with patch.object(floors,"grade",return_value=(empty,[])), \
                 patch.object(floors,"a4_seeds",return_value=dict.fromkeys(floors.CAUSES,10)), \
                 patch.object(floors.subprocess,"run",side_effect=native_call):
                floors.run(harness,cue_real)
            assert calls==floors.seed_commands(harness.resolve())
            assert (harness/"NATIVE-FLOORS.json").exists()
            assert (harness/"NATIVE-ARTIFACT-SHA256.json").exists()
        lsp_pin.stop(); cue_pin.stop()
    print("PASS public native controls: no product, zero source, missing/extra/stale, nested scope, Timoni, generated/minified/gap, duplicate site")


if __name__=="__main__":
    main()
