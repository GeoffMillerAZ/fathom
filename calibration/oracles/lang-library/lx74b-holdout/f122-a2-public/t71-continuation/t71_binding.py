"""T71-R2/R3(a) binding to a privately retained, native-only T73 pass."""
import base64
from functools import lru_cache
import hashlib
import json
import os
from pathlib import Path
import stat


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def diagnostic_class(stderr):
    low=stderr.lower()
    if any(x in low for x in (b"permission denied",b"no such file",b"input/output error",
                              b"out of memory",b"resource temporarily unavailable")):
        return "non-parse"
    if b"expected " in low:
        return "parse/expected-token"
    return "unclassified"


@lru_cache(maxsize=1)
def load():
    name=os.environ.get("T71_BINDING")
    if not name:
        raise ValueError("T71 native identification binding missing")
    path=Path(name).resolve()
    if stat.S_IMODE(path.parent.stat().st_mode)!=0o700 or stat.S_IMODE(path.stat().st_mode)!=0o600:
        raise ValueError("T71 binding custody must be 0700/0600")
    binding=json.loads(path.read_bytes())
    expected={"sources_sha256","lsp_sha256","identification_sha256","identification_path",
              "original_grade_sha256","original_grade_path"}
    if set(binding)!=expected:
        raise ValueError("T71 binding schema mismatch")
    identification=Path(binding["identification_path"]).resolve()
    if stat.S_IMODE(identification.parent.stat().st_mode)!=0o700 or stat.S_IMODE(identification.stat().st_mode)!=0o600:
        raise ValueError("T71 identification custody must be 0700/0600")
    raw=identification.read_bytes()
    if sha(raw)!=binding["identification_sha256"]:
        raise ValueError("T71 identification digest mismatch")
    grade_path=Path(binding["original_grade_path"]).resolve()
    if stat.S_IMODE(grade_path.parent.stat().st_mode)!=0o700 or sha(grade_path.read_bytes())!=binding["original_grade_sha256"]:
        raise ValueError("T71 original native grade digest/custody mismatch")
    original=json.loads(grade_path.read_bytes())
    dagger=original["dagger"]
    if (dagger["files"]!=460 or dagger["gaps"] or dagger["skipped"] or
        dagger["withheld"]!={"module":5} or original["catalog"]["gaps"]!={"gap-syntax":3}):
        raise ValueError("T71 original native grade does not support dagger success provenance")
    rows=[json.loads(line) for line in raw.splitlines()]
    if len(rows)!=392 or len({r["id"] for r in rows})!=392:
        raise ValueError("T73 catalog slots incomplete or duplicated")
    refused=[r for r in rows if r.get("formatter_exit") not in (None,0) or r.get("formatter_status")]
    if len(refused)!=3:
        raise ValueError("T73 refusal count changed")
    catalog={r["id"]:r for r in rows}
    if any(not slot.startswith("catalog:") for slot in catalog):
        raise ValueError("T73 catalog slot population changed")
    approved={}
    for row in refused:
        if not row["id"].startswith("catalog:") or row.get("applicability")!="formatter" or row.get("formatter_exit")!=1:
            raise ValueError("T73 refused slot is not a catalog formatter parse")
        diagnostic=base64.b64decode(row["formatter_stderr_b64"],validate=True)
        if diagnostic_class(diagnostic)!="parse/expected-token":
            raise ValueError("T73 refused slot is not parse-classified")
        if row["id"] in approved:
            raise ValueError("duplicate T73 refused slot")
        approved[row["id"]]=(row["source_sha256"],row["source_bytes"])
    return binding,catalog,approved


def check_inputs(frozen, capture):
    binding,_,approved=load()
    if sha((Path(frozen)/"sources.ndjson").read_bytes())!=binding["sources_sha256"]:
        raise ValueError("T71 frozen source changed")
    if sha((Path(capture)/"lsp.ndjson").read_bytes())!=binding["lsp_sha256"]:
        raise ValueError("T71 frozen LSP changed")
    proof=json.loads((Path(capture)/"native-capture.json").read_bytes())
    if proof["sources_sha256"]!=binding["sources_sha256"] or proof["lsp_sha256"]!=binding["lsp_sha256"]:
        raise ValueError("T71 native capture binding changed")
    return approved


def incomplete_slot(row, raw):
    _,_,approved=load()
    item=approved.get(row["id"])
    if item is None:
        return False
    if item!=(sha(raw),len(raw)) or row["sha256"]!=item[0]:
        raise ValueError("T71 approved incomplete slot bytes changed")
    return True


def apply_status(row,raw,proposed):
    """Reuse T73 catalog status or original zero-gap dagger provenance, no fmt."""
    _,catalog,_=load()
    subject=row["subject"]
    if row["sha256"]!=sha(raw):
        raise ValueError("T71 source bytes changed")
    if subject=="catalog":
        recorded=catalog.get(row["id"])
        if (recorded is None or recorded["source_sha256"]!=row["sha256"] or
            recorded["source_bytes"]!=len(raw) or recorded["applicability"]!=proposed):
            raise ValueError("T71 catalog applicability/status changed")
        exit_code=recorded.get("formatter_exit")
        if proposed=="formatter":
            if exit_code==0 and not recorded.get("formatter_status"):
                return "eligible",{"tool_status":0,"diagnostic_class":"accepted",
                                   "success_provenance":"T73-source-bound"}
            if exit_code==1 and row["id"] in approved_ids():
                return "incomplete",{"tool_status":1,"diagnostic_class":"parse",
                                     "success_provenance":"T73-source-bound"}
            raise ValueError("T71 catalog formatter status is not classified")
        if exit_code is not None or recorded.get("formatter_status"):
            raise ValueError("T71 catalog non-formatter gate has tool status")
        return proposed,{"tool_status":None,"diagnostic_class":"not-invoked",
                         "success_provenance":"T73-source-bound"}
    if subject=="dagger":
        return ("eligible" if proposed=="formatter" else proposed),{
            "tool_status":0 if proposed=="formatter" else None,
            "diagnostic_class":"accepted-inferred" if proposed=="formatter" else "not-invoked",
            "success_provenance":"F122-original-aggregate-zero-gap"}
    raise ValueError("T71 unexpected subject")


def approved_ids():
    return set(load()[2])


def bounds(admitted,other_withheld,identified_bytes,observed_incomplete):
    """Exact (numerator, denominator) fractions for T71-R6."""
    if min(admitted,other_withheld,identified_bytes,observed_incomplete)<0:
        raise ValueError("negative native admission count")
    return ((admitted,admitted+other_withheld+observed_incomplete),
            (3*admitted,3*(admitted+other_withheld)+identified_bytes))
