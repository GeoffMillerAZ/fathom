"""Count T63 history, seeded floors and usable native section coverage."""

import argparse
from collections import Counter, defaultdict
import gzip
import hashlib
import json
from pathlib import Path


def inspect(witnesses, seeds, mode):
    subjects = defaultdict(Counter)
    strata = Counter()
    causes = Counter()
    with gzip.open(witnesses, "rt") as source:
        for line in source:
            row = json.loads(line)
            identity = row["identity"]
            strata[identity["class"]] += 1
            if identity["class"] != "history":
                continue
            total = subjects[identity["subject"]]
            total["files"] += 1
            for side in row["sides"]:
                count = len(side["sections"])
                total["native_sections"] += count
                if side["usable"]:
                    total["usable_sections"] += count
                if side["skip"]:
                    causes[f"skip/{side['skip']}"] += 1
                for reason in side["withholds"]:
                    causes[f"withhold/{reason}"] += 1
            for entry in row.get("document", {}).get("entries", []):
                total[entry["kind"]] += 1
    pooled = sum(subjects.values(), Counter())
    fraction = pooled["usable_sections"] / pooled["native_sections"] if pooled["native_sections"] else 0.0
    minima = {"added":60,"changed":300,"removed":30} if mode=="holdout" else {"added":300,"changed":2000,"removed":200}
    checked = {name:pooled[name]>=minimum for name,minimum in minima.items()}
    checked["admission"] = fraction >= (0.70 if mode=="holdout" else 0.50)
    natural = seeds["natural"]
    counts = {key:len(val) for key,val in natural.items()}
    counts["level-only"] = sum(row["attested"] for row in natural.get("level-only", []))
    for kind in ("level-only","empty-body"):
        checked[kind] = counts.get(kind,0) + strata[kind] >= 30
    if mode=="development":
        for kind,minimum in (("crlf",15),("crlf-body",15),("empty-heading",10),("bom",10),
                             ("level-closing-hash",10),("level-userinfo",10)):
            checked[kind] = strata[kind] >= minimum
    with witnesses.open("rb") as file:
        digest = hashlib.file_digest(file,"sha256").hexdigest()
    return {"mode":mode,"witness_sha256":digest,"subjects":subjects,"pooled":pooled,
            "admission":fraction,"causes":causes,"natural":counts,"strata":strata,
            "floors":checked,"ready":all(checked.values())}


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("witnesses", type=Path)
    p.add_argument("seeds", type=Path)
    p.add_argument("--mode", choices=("holdout","development"), required=True)
    a = p.parse_args()
    print(json.dumps(inspect(a.witnesses,json.loads(a.seeds.read_bytes()),a.mode),
                     indent=2,sort_keys=True))
