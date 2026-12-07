"""B5 controls assembled without any product invocation."""
import base64
from copy import deepcopy
import unittest

from t63_grade import grade

def comparison():
    identity={"dialect":"markdown","kind":"DocChunk","name":"A","owner":"sample","occurrence":1}
    node={"start_byte":0,"end_byte":5}
    symbol={"name":"A","kind":"DocChunk","signature":"h1","line":1,"end_line":2,
            "signature_fingerprint":"v1:sha256:"+"1"*64,"node":node}
    side={"signature":"h1","line":1,"end_line":2}
    native_side={"skip":None,"withholds":[],"sections":[{"name":"A","level":1,"line":1,"end_line":2,"empty":False}]}
    outside={"record":"<document>","reason":"outside-exact-scope","before":1,"after":1}
    expected={"path":"sample.md","partial":False,"entries":[{"kind":"changed","identity":identity,"before":side,"after":side}],
              "residuals":[outside]}
    witness={"source":[base64.b64encode(x).decode() for x in (b"# A\nx\n",b"# A\ny\n")],
             "sides":[deepcopy(native_side),deepcopy(native_side)],"document":expected,"regions":{"A":["body"]}}
    a,b=[symbol | {"body_fingerprint":"v1:sha256:"+x*64} for x in "23"]
    outcome={"before":{"dialect":"markdown","symbols":[deepcopy(a)]},"after":{"dialect":"markdown","symbols":[deepcopy(b)]},
             "document":{"path":"sample.md","partial":False,"entries":[{"kind":"changed","identity":deepcopy(identity),"before":a,"after":b}],
                         "residuals":[deepcopy(outside)]}}
    return witness,outcome

def mutate(case,name):
    doc=case["document"]
    entry=doc["entries"][0]
    if name=="omitted":
        doc["entries"].clear()
    elif name=="wrong identity":
        entry["identity"]["name"]="Other"
    elif name=="wrong kind":
        entry["kind"]="removed"
    elif name=="wrong region":
        entry["after"]["signature_fingerprint"]="v1:sha256:"+"f"*64
    elif name=="duplicate":
        doc["entries"].append(deepcopy(entry))
    elif name=="changed implies equality":
        entry["after"]["body_fingerprint"]=entry["before"]["body_fingerprint"]
    elif name=="nonblank absent body":
        case["before"]["symbols"][0].pop("body_fingerprint")

class GradeModel(unittest.TestCase):
    def test_matching_witness(self):
        expected,actual=comparison()
        self.assertEqual(grade(expected,actual),{})

    def test_reject_corrupted_readings(self):
        for name in ("omitted","wrong identity","wrong kind","wrong region","duplicate",
                     "changed implies equality","nonblank absent body"):
            with self.subTest(name=name):
                expected,actual=comparison()
                mutate(actual,name)
                self.assertTrue(grade(expected,actual))

    def test_repeat_and_unusable_prior_do_not_allow_entry(self):
        for reason in ("unknown-occurrence","no-fingerprint"):
            with self.subTest(reason=reason):
                expected,actual=comparison()
                expected["document"]["entries"].clear()
                expected["regions"]={}
                expected["document"]["residuals"].append({"record":"symbol","reason":reason,"before":1,"after":1})
                self.assertIn("entries-disagree",grade(expected,actual))

    def test_skipped_side_cannot_read_as_eligible(self):
        expected,actual=comparison()
        expected["sides"][0]["skip"]="generated"
        expected.pop("document")
        self.assertIn("predicted-skip-mismatch",grade(expected,actual))
        self.assertIn("skipped-document-has-entries",grade(expected,actual))

if __name__=="__main__":
    unittest.main()
