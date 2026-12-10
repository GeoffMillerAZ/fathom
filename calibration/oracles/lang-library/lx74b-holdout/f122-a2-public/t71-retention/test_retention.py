"""Public-only T71-R8 receipt control. No held source or product."""
import base64
import hashlib
import importlib.util
import json
from pathlib import Path
import stat
import tempfile
from unittest.mock import patch

import native_preflight as p


def main():
    with tempfile.TemporaryDirectory() as tmp:
        q=Path(tmp)
        frozen=q/"frozen"; tree=frozen/"trees/public"; tree.mkdir(parents=True)
        sources=[]
        for i,raw in enumerate((b"a: 1\n",b"a: [\n",b"a: 2\n",b"")):
            path=f"fixture{i}.cue"
            (tree/path).write_bytes(raw)
            sources.append({"id":f"public:{i}","subject":"public","path":path,"physical":path,
                            "sha256":p.sha(raw),"src":base64.b64encode(raw).decode()})
        p.write_rows(frozen/"sources.ndjson",sources)
        source_sha=p.sha((frozen/"sources.ndjson").read_bytes())
        (frozen/"freeze.json").write_text(json.dumps({"files":{"public":4},"source_sha256":source_sha}))
        wire=q/"wire";wire.mkdir()
        p.write_rows(wire/"lsp.ndjson",({"id":r["id"],"encoding":"utf-8","symbols":[]} for r in sources))
        cue=q/"cue";cue.write_bytes(b"synthetic native cue")
        cue_sha=p.sha(cue.read_bytes())
        (wire/"native-capture.json").write_text(json.dumps({"sources_sha256":source_sha,
            "lsp_sha256":p.sha((wire/"lsp.ndjson").read_bytes()),"cue_sha256":cue_sha,
            "lsp_binary_sha256":"synthetic-lsp"}))
        outcomes=[(0,b""),(1,b"-:2:1: expected SECRET"),
                  (1,b"permission denied: /PRIVATE/NAME"),(0,b"")]
        calls=[]
        def native(argv,**kwargs):
            calls.append(argv)
            code,stderr=outcomes.pop(0)
            return type("NativeResult",(),{"returncode":code,"stderr":stderr})()
        receipt=q/"native-file-results.ndjson"
        with patch.object(p,"CUE_SHA",cue_sha),patch.object(p,"LSP_SHA","synthetic-lsp"), \
             patch.object(p.subprocess,"run",side_effect=native):
            summary,_=p.grade(frozen,wire,cue,cue_sha,receipt)
        rows=list(p.records(receipt))
        assert stat.S_IMODE(receipt.stat().st_mode)==0o600
        assert len(rows)==4 and {r["id"] for r in rows}=={r["id"] for r in sources}
        assert [r["formatter_exit"] for r in rows]==[0,1,1,0]
        assert [r["formatter_diagnostic_class"] for r in rows]==[
            "accepted","parse-candidate","input-output","accepted"]
        assert [r["result"] for r in rows]==["admitted","gap-syntax","gap-syntax","admitted"]
        assert rows[-1]["source_bytes"]==0 and rows[-1]["source_sha256"]==p.sha(b"")
        assert all(c==[str(cue),"fmt","-"] for c in calls)
        assert summary["public"]["gaps"]=={"gap-syntax":2}
        spec=importlib.util.spec_from_file_location("baseline_native",Path(__file__).resolve().parent.parent/"native_preflight.py")
        baseline=importlib.util.module_from_spec(spec);spec.loader.exec_module(baseline)
        original=list(((0,b""),(1,b"-:2:1: expected SECRET"),
                       (1,b"permission denied: /PRIVATE/NAME"),(0,b"")))
        def old_native(argv,**kwargs):
            code,stderr=original.pop(0)
            return type("NativeResult",(),{"returncode":code,"stderr":stderr})()
        with patch.object(baseline,"CUE_SHA",cue_sha),patch.object(baseline,"LSP_SHA","synthetic-lsp"), \
             patch.object(baseline.subprocess,"run",side_effect=old_native):
            old_summary,_=baseline.grade(frozen,wire,cue,cue_sha)
        assert old_summary==summary
        text=receipt.read_text()
        assert "SECRET" not in text and "/PRIVATE/NAME" not in text and "fixture" not in text
        assert all(len(r["formatter_stderr_sha256"])==64 for r in rows)
        try:
            with patch.object(p,"CUE_SHA",cue_sha),patch.object(p,"LSP_SHA","synthetic-lsp"), \
                 patch.object(p.subprocess,"run",return_value=type("Accepted",(),{"returncode":0,"stderr":b""})()):
                p.grade(frozen,wire,cue,cue_sha,receipt)
        except FileExistsError:
            pass
        else:
            raise AssertionError("duplicate native file receipt was accepted")
        open_parent=q/"open-parent";open_parent.mkdir(mode=0o755)
        with patch.object(p,"CUE_SHA",cue_sha),patch.object(p,"LSP_SHA","synthetic-lsp"):
            try:
                p.grade(frozen,wire,cue,cue_sha,open_parent/"not-allowed.ndjson")
            except ValueError as error:
                assert "0700" in str(error)
            else:
                raise AssertionError("non-private receipt parent was accepted")
        empty=q/"empty";empty.mkdir()
        empty_frozen=empty/"frozen";empty_frozen.mkdir()
        p.write_rows(empty_frozen/"sources.ndjson",[])
        (empty_frozen/"freeze.json").write_text(json.dumps({"files":{},
            "source_sha256":p.sha(b"")}))
        empty_wire=empty/"wire";empty_wire.mkdir()
        p.write_rows(empty_wire/"lsp.ndjson",[])
        (empty_wire/"native-capture.json").write_text(json.dumps({
            "sources_sha256":p.sha(b""),"lsp_sha256":p.sha(b""),
            "cue_sha256":cue_sha,"lsp_binary_sha256":"synthetic-lsp"}))
        zero_receipt=q/"zero-selected.ndjson"
        with patch.object(p,"CUE_SHA",cue_sha),patch.object(p,"LSP_SHA","synthetic-lsp"), \
             patch.object(p.subprocess,"run",side_effect=AssertionError("native command on zero rows")):
            zero_summary,_=p.grade(empty_frozen,empty_wire,cue,cue_sha,zero_receipt)
        assert zero_summary["pooled"]["files"]==0
        assert zero_receipt.read_bytes()==b"" and stat.S_IMODE(zero_receipt.stat().st_mode)==0o600
    print("PASS: four selected rows, zero-byte preservation, bounded diagnostic classes, unchanged gap decisions")


if __name__=="__main__":
    main()
