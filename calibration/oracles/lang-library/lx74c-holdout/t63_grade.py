"""Independent Markdown delta grade over frozen native expectations and reader outcomes."""
from collections import Counter
import base64
import re

DIGEST=re.compile(r"^v1:sha256:[a-f0-9]{64}$")

def sections_by_line(rows):
    return Counter((x["name"],x["signature"],x["line"],x["end_line"]) for x in rows)

def expected_sections(rows):
    return Counter((x["name"],f"h{x['level']}",x["line"],x["end_line"]) for x in rows)

def byte_span(raw,begin,end):
    cursor=0
    offsets=[]
    for line in raw.splitlines(keepends=True):
        offsets.append((cursor,cursor+len(line)-(1 if line.endswith(b"\n") else 0)))
        cursor+=len(line)
    if not (1<=begin<=end<=len(offsets)):
        return None
    return offsets[begin-1][0],offsets[end-1][1]

def grade_side(native,actual,raw):
    failures=[]
    if native["skip"]:
        if actual.get("skipped")!=native["skip"]:
            failures.append("predicted-skip-mismatch")
        if any(actual.get(p) for p in ("symbols","facts","references","unresolved","notes","incomplete","dialect","level")):
            failures.append("skipped-side-publishes-evidence")
        return failures
    if actual.get("skipped") or actual.get("incomplete"):
        return ["unexpected-incomplete-or-skip"]
    if raw and actual.get("dialect")!="markdown":
        failures.append("unexpected-dialect")
    symbols=actual.get("symbols") or []
    if any(s["kind"]!="DocChunk" for s in symbols):
        failures.append("unexpected-symbol-kind")
    observed=sections_by_line(symbols)
    if observed!=expected_sections(native["sections"]):
        failures.append("native-section-partition")
    indexes={(s["name"],s["signature"],s["line"],s["end_line"]):s for s in symbols}
    for n in native["sections"]:
        key=n["name"],f"h{n['level']}",n["line"],n["end_line"]
        if key not in indexes:
            continue
        s=indexes[key]
        span=s.get("node")
        body=s.get("body_fingerprint") or ""
        sig=s.get("signature_fingerprint") or ""
        context=s.get("context") or ""
        if native["withholds"]:
            if s.get("fingerprint_withheld")!="no-exact-node" or span or body or sig or context:
                failures.append("withheld-side-publishes-value")
            continue
        if s.get("fingerprint_withheld") or not span or not DIGEST.fullmatch(sig) or context:
            failures.append("missing-exact-heading-fact")
            continue
        if (span["start_byte"],span["end_byte"])!=byte_span(raw,n["line"],n["end_line"]):
            failures.append("native-byte-span")
        if n["empty"]:
            if body:
                failures.append("empty-body-has-value")
        elif not DIGEST.fullmatch(body):
            failures.append("nonblank-body-has-no-value")
    return failures

def projected_entry(row):
    out={k:row[k] for k in ("kind","identity")}
    for side in ("before","after"):
        if row.get(side):
            out[side]={k:row[side][k] for k in ("signature","line","end_line")}
    return out

def entry_regions(entry):
    a,b=entry.get("before"),entry.get("after")
    if not (a and b):
        return []
    return [k for k,key in (("signature","signature_fingerprint"),("body","body_fingerprint"))
            if (a.get(key) or "")!=(b.get(key) or "")]

def grade_document(native,actual,regions):
    failures=[]
    if (actual.get("path"),actual.get("partial"))!=(native["path"],native["partial"]):
        failures.append("document-status")
    seen=[projected_entry(e) for e in actual.get("entries",[])]
    if seen!=native["entries"]:
        failures.append("entries-disagree")
    actual_residuals=[r for r in actual.get("residuals",[]) if r.get("record") in ("<document>","symbol")]
    if actual_residuals!=native["residuals"]:
        failures.append("residual-partition")
    changed={e["identity"]["name"]:entry_regions(e) for e in actual.get("entries",[]) if e["kind"]=="changed"}
    if changed!=regions:
        failures.append("changed-regions")
    return failures

def grade(witness, actual):
    problems=Counter()
    for i,key in enumerate(("before","after")):
        raw=base64.b64decode(witness["source"][i])
        problems.update(grade_side(witness["sides"][i],actual[key],raw))
    if "document" in witness:
        problems.update(grade_document(witness["document"],actual["document"],witness["regions"]))
    elif actual["document"].get("entries"):
        problems["skipped-document-has-entries"]+=1
    return problems
