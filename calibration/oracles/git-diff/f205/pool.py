import argparse
from collections import Counter
import csv
from hashlib import sha256
import json
from pathlib import Path

REGISTERED_SHA = "232f67b8256433006abb3f401ee722529c078cb59d91bcf0c52b980887c95573"
EVIDENCE_SHA = "03a4dbeca319eb283d966b09ea1759ab2356b958456fcb6df80a894cba3282dd"
COVERAGE = {"django", "express", "axios", "nest", "zod"}
LIMIT = 20
HEADER = ("repository", "url", "pin", "old", "new", "selection", "C3", "C4",
          "submodule_or_vcs", "other_hidden", "coverage_registered")

def digest(path):
    return sha256(path.read_bytes()).hexdigest()

def classify(source):
    manifest = source / "pairs.tsv"
    evidence = source / "evidence.sha256"
    assert digest(manifest) == REGISTERED_SHA
    assert digest(evidence) == EVIDENCE_SHA
    hashes = {name: value for value, name in (line.split("  ", 1) for line in evidence.read_text().splitlines())}
    pins, baseline = {}, {}
    for row in csv.reader((line for line in manifest.read_text().splitlines() if not line.startswith("#")), delimiter="\t"):
        name, url, pin, old, new = row
        assert pins.setdefault(name, (url, pin)) == (url, pin)
        baseline.setdefault(name, []).append((old, new))
    assert len(pins) == 27 and COVERAGE <= pins.keys()

    selected, full, per_repo = [], Counter(), {}
    for name, (url, pin) in pins.items():
        record = source / f"counts/{name}.json"
        assert digest(record) == hashes[f"counts/{name}.json"]
        report = json.loads(record.read_bytes())
        assert (report["repo"], report["pin"]) == (name, pin)
        population = report["population"]
        assert len(population) <= 2000 and [(row["old"], row["new"]) for row in population[:40]] == baseline[name]
        full["walked"] += len(population)
        tallies = Counter()
        for row in population:
            if not row["proxy"]:
                continue
            full["proxy"] += 1
            full["proxy_C3"] += row["renames"]
            full["proxy_C4"] += row["groups"]
            flagged = row["submodule_or_vcs"] or row["other_hidden"]
            group = "flagged" if flagged else "clear"
            if not flagged:
                full["clear"] += 1
                full["clear_C3"] += row["renames"]
                full["clear_C4"] += row["groups"]
            if row["renames"] or row["groups"]:
                selection = group + "-positive"
            else:
                selection = group + "-control"
                if tallies[selection] >= LIMIT:
                    continue
            tallies[selection] += 1
            selected.append(dict(zip(HEADER, (
                name, url, pin, row["old"], row["new"], selection, row["renames"], row["groups"],
                int(row["submodule_or_vcs"]), int(row["other_hidden"]), int(name in COVERAGE),
            ))))
        per_repo[name] = dict(tallies)
    assert full == dict(walked=44594, proxy=39478, proxy_C3=4126, proxy_C4=71,
                        clear=38656, clear_C3=4108, clear_C4=66)
    assert len({(row["repository"], row["old"], row["new"]) for row in selected}) == len(selected)
    return selected, per_repo

def capped(rows, metric, pair_cap, repo_cap):
    sums = Counter()
    for row in rows:
        if row["selection"].startswith("flagged"):
            continue
        sums[row["repository"]] += min(pair_cap, row[metric])
    released = {repo: min(supply, repo_cap) for repo, supply in sums.items()}
    return sum(released.values()), {repo: total for repo, total in released.items() if total}

def summarize(rows, per_repo):
    buckets = {}
    for label, population in (
        ("all", rows), ("without_five", [row for row in rows if not row["coverage_registered"]])
    ):
        cap_table = {}
        for name, pair, repo in (
            ("B4_fixed", 2, 5), ("B4_repo_cap_4", 2, 4), ("B4_repo_cap_3", 2, 3),
            ("B4_pair_cap_1", 1, 5),
        ):
            cap_table[name] = capped(population, "C4", pair, repo)
        buckets[label] = {
            "pair_counts": dict(Counter(row["selection"] for row in population)),
            "B3_clear": capped(population, "C3", 5, 12),
            **cap_table,
        }
    return {"per_repo": per_repo, **buckets}

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("source", type=Path)
    parser.add_argument("pairs", type=Path)
    parser.add_argument("summary", type=Path)
    opts = parser.parse_args()
    rows, per_repo = classify(opts.source)
    with opts.pairs.open("w", newline="") as dest:
        dest.write("# LX-42 F205 R4 pool from F202 G7 receipts. All IDs are Git metadata.\n")
        dest.write("# Registered oracle pairs.tsv is unchanged. Order is repository, then first-parent.\n")
        writer = csv.DictWriter(dest, fieldnames=HEADER, delimiter="\t", lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    summary = summarize(rows, per_repo)
    summary["pairs_sha256"] = digest(opts.pairs)
    opts.summary.write_text(json.dumps(summary, indent=2, sort_keys=True) + "\n")
    print(summary["pairs_sha256"], len(rows))

if __name__ == "__main__":
    main()
