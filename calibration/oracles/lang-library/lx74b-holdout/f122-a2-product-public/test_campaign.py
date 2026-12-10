import ast
from collections import Counter, defaultdict
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import campaign


class CampaignControls(unittest.TestCase):
    def test_no_alternate_product_process(self):
        tree=ast.parse((Path(__file__).parent/"campaign.py").read_text())
        invocations=[node for node in ast.walk(tree) if isinstance(node,ast.Call) and
                     isinstance(node.func,ast.Attribute) and node.func.attr in {"run","Popen","system"} and
                     isinstance(node.func.value,ast.Name) and node.func.value.id=="subprocess"]
        self.assertEqual(len(invocations),1)
        self.assertEqual([n.name for n in ast.walk(tree) if isinstance(n,(ast.FunctionDef,ast.AsyncFunctionDef)) and
                          any(call in ast.walk(n) for call in invocations)], ["run"])
        source=(Path(__file__).parent/"product_adapter.go").read_text()
        self.assertNotIn('"os/exec"',source)
        self.assertIn('lang.New(cue.Option())',source)
        self.assertIn('reader.Extract(',source)

    def test_empty_missing_and_duplicate_event_refused(self):
        with tempfile.TemporaryDirectory() as temp:
            q=Path(temp)
            (q/"PRODUCT-REQUESTS.ndjson").write_text('{"ID":"original:one"}\n{"ID":"a4:bom:0"}\n')
            (q/"PRODUCT-PLAN.json").write_text(json.dumps({"request_count":2,
                "requests_sha256":campaign.sha((q/"PRODUCT-REQUESTS.ndjson").read_bytes())})+"\n")
            (q/"PRODUCT-ONE-SHOT.json").write_text(json.dumps({
                "plan_sha256":campaign.sha((q/"PRODUCT-PLAN.json").read_bytes())})+"\n")
            for payload in ("",'{"id":"original:one","result":{}}\n',
                            '{"id":"original:one","result":{}}\n'*2,
                            '{"id":"original:one","result":{}}\n{"id":"extra","result":{}}\n'):
                (q/"PRODUCT-RESULTS.ndjson").write_text(payload)
                (q/"PRODUCT-RUN.json").write_text(json.dumps({"exit":0,
                    "results_sha256":campaign.sha(payload.encode()),
                    "marker_sha256":campaign.sha((q/"PRODUCT-ONE-SHOT.json").read_bytes())})+"\n")
                with self.assertRaises(ValueError): campaign.checked_results(q)

    def test_wrong_a4_and_span_refused(self):
        symbol={"kind":"CUEField","fingerprint_withheld":"no-exact-node"}
        self.assertEqual(campaign.withheld_errors([symbol],True),0)
        self.assertEqual(campaign.withheld_errors([{**symbol,"node":{"start_byte":0}}],True),1)
        self.assertEqual(campaign.withheld_errors([{**symbol,"context":"leak"}],True),1)
        self.assertEqual(campaign.node_delta(Counter({("f",0,4):1}),Counter({("f",0,5):1})),2)
        witness={"kind":"CUEField","before":{"start":0,"end":4,"streams":[[],[]]}}
        sig=campaign.fingerprint([])
        self.assertEqual(campaign.pair_errors([{"kind":"CUEField","node":{"start_byte":0,"end_byte":5},
                  "signature_fingerprint":sig,"body_fingerprint":sig}],witness,"before"),1)

    def test_exact_skip_and_empty_evidence(self):
        clean={"skipped":"generated","symbols":[],"references":[],"unresolved":[],
               "facts":[],"notes":[],"_body_token_counts":None,"incomplete":False,"level":"","dialect":""}
        self.assertEqual(campaign.skip_issues(clean,"generated"),
                         {"C9-wrong-reason":0,"C9-leaked-evidence":0})
        self.assertEqual(campaign.skip_issues({**clean,"skipped":"binary"},"generated")["C9-wrong-reason"],1)
        self.assertEqual(campaign.skip_issues({**clean,"facts":[{"kind":"leak"}]},"generated")["C9-leaked-evidence"],1)

    def test_extra_active_facts_and_case_conservation(self):
        leaked={"dialect":"other","symbols":[{"node":{"start_byte":0},"context":"leak"}],
                "_body_token_counts":[3]}
        self.assertEqual(campaign.active_fact_errors(leaked),{
            "CUE-wrong-dialect":1,"C7-context":1,"C6-body-token-count":1})
        issues=campaign.IssueCounter()
        issues.case_id="C000003"
        issues["C7-context"]+=1
        issues.case_id="C000004"
        issues["C6-body-token-count"]+=2
        self.assertEqual(issues.rows,[{"case_id":"C000003","class":"C7-context","count":1},
                                      {"case_id":"C000004","class":"C6-body-token-count","count":2}])
        self.assertTrue(issues.conserved())
        self.assertEqual(sum(issues.values()),sum(r["count"] for r in issues.rows))

    def test_eligible_product_refusal_preserves_native_count_and_case(self):
        sources=[{"id":"public:0","subject":"public"}]
        status={"public:0":{"classification":"eligible","source_bytes":8}}
        lsp={"public:0":{"symbols":[{"name":"x"}]}}
        h3,_=campaign.native_h3_counts(sources,status,lsp)
        self.assertEqual(h3["admitted"],1)
        issues=campaign.IssueCounter(); issues.case_id="C000001"
        issues["A1-unexpected-refusal"]+=campaign.eligible_refusal({"skipped":"busy","incomplete":False})
        issues["A1-missing"]+=campaign.node_delta(Counter({("x",0,1):1}),Counter())
        self.assertEqual(h3["admitted"],1)
        self.assertEqual({r["class"]:r["count"] for r in issues.rows},
                         {"A1-unexpected-refusal":1,"A1-missing":1})

    def test_shape_rollup_keeps_product_only_extra_unattributed(self):
        expected=Counter({("one",0,4):1,("two",5,9):1})
        actual=Counter({("one",0,4):1,("extra",10,12):1})
        rows,extra=campaign.shape_a1_rollup(expected,actual,{
            ("one",0,4):["list","value/scalar"],("two",5,9):["list"]})
        self.assertEqual(rows["list"],Counter({"native":2,"a1_admitted":1,"a1_mismatches":1}))
        self.assertEqual(rows["value/scalar"],Counter({"native":1,"a1_admitted":1,"a1_mismatches":0}))
        self.assertEqual(extra,1)

    def test_shape_coordinate_mismatch_and_native_site_supply(self):
        key=("one",0,4)
        rolled,_=campaign.shape_a1_rollup(Counter({key:1}),Counter(),{key:["chain"]})
        self.assertEqual(rolled["chain"]["a1_mismatches"],1)
        self.assertEqual(rolled["chain"]["a1_admitted"],0)
        native=defaultdict(set); passing=defaultdict(set); mismatches=Counter()
        for i in range(10):
            campaign.add_a2_shape_site(native,passing,mismatches,["chain"],("public:0",(i,i+1)),
                                       int(i==9))
        self.assertEqual(len(native["chain"]),10)
        self.assertEqual(len(passing["chain"]),9)
        self.assertEqual(mismatches["chain"],1)

    def test_completed_grade_guard_and_private_mode(self):
        with tempfile.TemporaryDirectory() as temp:
            q=Path(temp); q.chmod(0o700)
            issues=campaign.IssueCounter(); issues.case_id="C000001"; issues["A4-leak"]+=1
            result={"issues":{"A4-leak":1},"custody":{}}
            campaign.save_grade(q,result,issues)
            self.assertEqual((q/"PRODUCT-ISSUES.jsonl").stat().st_mode & 0o777,0o600)
            self.assertEqual((q/"PRODUCT-GRADE.json").stat().st_mode & 0o777,0o600)
            with self.assertRaises(ValueError): campaign.save_grade(q,result,issues)

    def test_missing_native_manifest_artifact(self):
        with tempfile.TemporaryDirectory() as temp:
            q=Path(temp); q.chmod(0o700)
            (q/"NATIVE-ARTIFACT-SHA256.json").write_text(json.dumps({"frozen/sources.ndjson":"deadbeef"}))
            with self.assertRaisesRegex(ValueError,"stale native artifact"):
                campaign.check_native(q)

    def test_final_chain_accepts_only_retained_ancestry(self):
        with tempfile.TemporaryDirectory() as temp:
            q=Path(temp); q.chmod(0o700)
            names=["NATIVE-FLOORS.json","T71-DIAGNOSIS.json","NATIVE-SOURCE-STATUS.ndjson",
                   "frozen/sources.ndjson","wire/lsp.ndjson","t61-proof/a4-native-seeds.jsonl"]
            names += [f"receipt/{i}.txt" for i in range(26)]
            prior={}
            for name in names:
                path=q/name; path.parent.mkdir(parents=True,exist_ok=True)
                path.write_text("receipt:"+name)
                prior[name]=campaign.sha(path.read_bytes())
            (q/"NATIVE-ARTIFACT-SHA256.json").write_text(json.dumps(prior))
            floor={"t71_admission":{"observed":{"numerator":1,"denominator":2,"share":0.5}}}
            repaired=q/"t61-proof/near_miss_floor.repaired.log"; repaired.write_text("corrected")
            repaired_sha=campaign.sha(repaired.read_bytes())
            final={"a4_reused_sha256":prior["t61-proof/a4-native-seeds.jsonl"],
                   "corrected_argv":["python3.13","near_miss_floor.py","t61-proof"],
                   "corrected_near_miss_verifier_sha256":repaired_sha,
                   "diagnosis_sha256":prior["T71-DIAGNOSIS.json"],
                   "f122_lsp_sha256":prior["wire/lsp.ndjson"],
                   "f122_source_sha256":prior["frozen/sources.ndjson"],
                   "formatter_calls_on_frozen_in_continuation":0,"lsp_repasses":0,
                   "pooled_native_bars":dict.fromkeys(("A1","A2","A3","A4","A5"),True),
                   "prior_native_artifact_manifest_sha256":campaign.sha((q/"NATIVE-ARTIFACT-SHA256.json").read_bytes()),
                   "prior_native_floor_sha256":prior["NATIVE-FLOORS.json"],
                   "product_invocations":0,"public_manifest_sha256":campaign.PUBLIC_SHA,
                   "source_status_sha256":prior["NATIVE-SOURCE-STATUS.ndjson"],
                   "t71_admission":floor["t71_admission"]}
            final_path=q/"NATIVE-FINAL.json"; final_path.write_text(json.dumps(final))
            final_sha=campaign.sha(final_path.read_bytes())
            manifest={**prior,"NATIVE-FINAL.json":final_sha,
                      "t61-proof/near_miss_floor.repaired.log":repaired_sha}
            manifest_path=q/"NATIVE-FINAL-ARTIFACT-SHA256.json"
            manifest_path.write_text(json.dumps(manifest))
            manifest_sha=campaign.sha(manifest_path.read_bytes())
            self.assertEqual(campaign.check_final_chain(q,prior,floor,final_sha=final_sha,
                manifest_sha=manifest_sha,repaired_sha=repaired_sha)[0],manifest_sha)
            repaired.write_text("tampered")
            with self.assertRaises(ValueError): campaign.check_final_chain(q,prior,floor,
                final_sha=final_sha,manifest_sha=manifest_sha,repaired_sha=repaired_sha)
            repaired.write_text("corrected")
            final["prior_native_floor_sha256"]="ancestral mismatch"
            final_path.write_text(json.dumps(final))
            with self.assertRaises(ValueError): campaign.check_final_chain(q,prior,floor,
                final_sha=campaign.sha(final_path.read_bytes()),manifest_sha=manifest_sha,repaired_sha=repaired_sha)
            final["prior_native_floor_sha256"]=prior["NATIVE-FLOORS.json"]
            final_path.write_text(json.dumps(final))
            manifest.pop("wire/lsp.ndjson")
            manifest_path.write_text(json.dumps(manifest))
            with self.assertRaises(ValueError): campaign.check_final_chain(q,prior,floor,
                final_sha=campaign.sha(final_path.read_bytes()),
                manifest_sha=campaign.sha(manifest_path.read_bytes()),repaired_sha=repaired_sha)

    def test_one_shot_marker_blocks_second_dispatch(self):
        with tempfile.TemporaryDirectory() as temp:
            q=Path(temp)
            q.chmod(0o700)
            binary=q/"binary"; binary.write_bytes(b"fake")
            diagnosis=q/"diagnosis"; diagnosis.write_bytes(b"diagnosis")
            requests=b'{"ID":"one"}\n'
            (q/"PRODUCT-REQUESTS.ndjson").write_bytes(requests)
            source_sha=campaign.sha((Path(__file__).parent/"product_adapter.go").read_bytes())
            (q/"PRODUCT-PLAN.json").write_text(json.dumps({"land_commit":campaign.LAND,
               "native_manifest_sha256":"native","requests_sha256":campaign.sha(requests),
               "request_count":1,"request_ids_sha256":campaign.sha(campaign.canonical(["one"])),
               "diagnosis_sha256":campaign.sha(diagnosis.read_bytes()),"adapter_source_sha256":source_sha,
               "grader_source_sha256":campaign.sha((Path(__file__).parent/"campaign.py").read_bytes())}))
            binding=q/"binding"; binding.write_text(json.dumps({"land_commit":campaign.LAND,
                "land_tree":campaign.LAND_TREE,"adapter_source_sha256":source_sha,
                "binary_sha256":campaign.sha(binary.read_bytes()),"buildvcs":False,"gowork":"off"}))
            (q/"PRODUCT-ONE-SHOT.json").write_text("already spent")
            with patch.object(campaign,"check_native",return_value=({},"native")), patch.object(campaign.subprocess,"run") as proc:
                with self.assertRaises(FileExistsError): campaign.run(q,binary,binding,diagnosis)
                proc.assert_not_called()


if __name__=="__main__": unittest.main()
