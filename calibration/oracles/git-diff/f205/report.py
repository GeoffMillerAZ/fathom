from collections import Counter
from hashlib import sha256
import json
from pathlib import Path
import subprocess
import sys

from acquire import ROOT, inputs
from count import ENTRY_LIMIT, FILE_LIMIT

METRICS = ("pairs", "rename_pairs", "renames", "rename_max",
           "group_pairs", "groups", "group_max")
HEAD = "| Repository | Pairs | Pairs with C3 | C3 renames | C3 max per pair | Pairs with C4 | C4 groups | C4 max per pair |"
RULE = "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |"

def digest(path):
    return sha256(path.read_bytes()).hexdigest()

def pooled(rows, tag):
    return {
        key: (max if key.endswith("_max") else sum)(row["strata"][tag][key] for row in rows)
        for key in METRICS
    }

def metric_row(name, values):
    return "| " + " | ".join([name] + [f"{values[key]:,}" for key in METRICS]) + " |"

def table(title, rows, tag):
    return [f"## {title}", "", HEAD, RULE] + [
        metric_row(row["repo"], row["strata"][tag]) for row in rows
    ] + [metric_row("**Pooled**", pooled(rows, tag)), ""]

def verify(rows):
    for row in rows:
        population = row["population"]
        assert 40 <= len(population) <= 2000
        assert len({item["new"] for item in population}) == len(population)
        assert [(item["old"], item["new"]) for item in population[:40]] == inputs()[row["repo"]][2]
        for tag, allowed in (
            ("all", lambda p: True),
            ("proxy", lambda p: p["proxy"]),
            ("submodule_or_vcs", lambda p: p["submodule_or_vcs"]),
            ("proxy_submodule_or_vcs", lambda p: p["proxy"] and p["submodule_or_vcs"]),
            ("other_hidden", lambda p: p["other_hidden"] and not p["submodule_or_vcs"]),
            ("proxy_other_hidden", lambda p: p["proxy"] and p["other_hidden"] and not p["submodule_or_vcs"]),
            ("proxy_clear", lambda p: p["proxy"] and not p["submodule_or_vcs"] and not p["other_hidden"]),
        ):
            subset = [item for item in population if allowed(item)]
            fields = row["strata"][tag]
            assert fields["pairs"] == len(subset)
            for stem, key in (("rename", "renames"), ("group", "groups")):
                positive = [item[key] for item in subset if item[key]]
                assert fields[stem + "_pairs"] == len(positive)
                assert fields[key] == sum(positive)
                assert fields[stem + "_max"] == max(positive, default=0)
        assert all(item["proxy"] == (
            max(item["old_entries"], item["new_entries"]) <= ENTRY_LIMIT
            and max(item["old_files"], item["new_files"]) <= FILE_LIMIT
        ) for item in population)

def main(destination):
    rows = [json.loads((ROOT / "counts" / f"{name}.json").read_text()) for name in inputs()]
    verify(rows)
    all_pairs = pooled(rows, "all")
    proxy = pooled(rows, "proxy")
    blocked = pooled(rows, "submodule_or_vcs")
    proxy_blocked = pooled(rows, "proxy_submodule_or_vcs")
    proxy_other = pooled(rows, "proxy_other_hidden")
    proxy_clear = pooled(rows, "proxy_clear")
    if proxy["renames"] >= 50 and proxy["groups"] >= 20:
        verdict = "Both supply floors met. The architect fixes pair and repository caps before grading."
    else:
        verdict = "The following bars remain unmeasured for want of supply: " + ", ".join(
            bar for bar, value, floor in (("B3", proxy["renames"], 50), ("B4", proxy["groups"], 20))
            if value < floor
        ) + "."
    output = [
        "# F202 G7 LX-42 Git-only rename and group supply", "",
        f"**{proxy['renames']:,} C3 renames against 50 and {proxy['groups']:,} C4 groups against 20** across "
        f"{proxy['pairs']:,} count-budget-proxy pairs. {verdict} "
        f"Walked {all_pairs['pairs']:,} pairs across 27 repository pins. Supply only.", "",
        "## Population and identity", "",
        "Source manifest is `calibration/oracles/git-diff/pairs.tsv` as read from public "
        "`86c999e871ab522e07cb46f8b8d54ce35071251e`. "
        "For each pin, peel an annotated tag to its commit and take nonempty one-parent pairs "
        "on the first-parent chain newest first. Stop at 2,000, or the history root. All 27 first-40 "
        "lists equal the manifest pair for pair. Each accepted pair has a nonempty raw Git delta.", "",
        "C3 uses oracle B exact renames (`git diff -M100% --name-status -z OLD NEW`). "
        "The identity has one added and one removed path, matching blob ID and Git mode, and no "
        "unchanged holder at the same path in both roots. C4 groups modes and blob IDs among added "
        "and removed paths with at least one member on each side and more than one on either side. "
        "Invalid path names and VCS metadata are outside ordinary candidates. Regular blobs above "
        "2 MiB have unknown product identity and do not contribute to either floor.", "",
        "The count-budget proxy passes when each root is within 16,384 visited entries and "
        "4,096 file or symlink entries. The Git tree walk applies the file-level inventory rules "
        "for excluded names and gitlinks. The proxy ignores aggregate bytes and time, so it is an "
        "upper bound on budget-admitted supply. No product verb, dependency truth or grading ran.", "",
    ]
    output += table("All Git pairs", rows, "all")
    output += table("Pairs passing the count-budget proxy", rows, "proxy")
    output += [
        "## Withholding and oversize", "",
        f"The submodule or VCS-directory stratum has {blocked['pairs']:,} pairs "
        f"({blocked['renames']:,} C3 renames and {blocked['groups']:,} C4 groups) overall, "
        f"and {proxy_blocked['pairs']:,} pairs ({proxy_blocked['renames']:,} C3 renames and "
        f"{proxy_blocked['groups']:,} C4 groups) inside the proxy. A submodule or VCS-directory "
        "withholding condition prevents the product from asserting moves. C3 here still records "
        "the Git oracle supply for those pairs.", "",
        f"Inside the proxy, {proxy_other['pairs']:,} additional pairs have another hidden inventory "
        f"entry with {proxy_other['renames']:,} C3 renames. "
        f"The proxy stratum clear of these inventory conditions has {proxy_clear['pairs']:,} pairs, "
        f"{proxy_clear['renames']:,} C3 renames and {proxy_clear['groups']:,} C4 groups.", "",
        "| Repository | Flagged pairs | Flagged C3 | Flagged C4 | Proxy flagged pairs | Proxy flagged C3 | Proxy flagged C4 |",
        "| --- | ---: | ---: | ---: | ---: | ---: | ---: |",
    ]
    for row in rows:
        flagged = row["strata"]["submodule_or_vcs"]
        flagged_proxy = row["strata"]["proxy_submodule_or_vcs"]
        if flagged["pairs"]:
            output += ["| " + " | ".join([row["repo"]] + [
                f"{s[key]:,}" for s in (flagged, flagged_proxy) for key in ("pairs", "renames", "groups")
            ]) + " |"]
    if blocked["pairs"] == 0:
        output += ["| None | 0 | 0 | 0 | 0 | 0 | 0 |"]
    oversize = Counter(item["kind"] for row in rows for item in row["oversize"])
    over_proxy = Counter(item["kind"] for row in rows for item in row["oversize"] if item["proxy"])
    output += [
        "",
        f"Blobs over 2 MiB leave {oversize['C3']:,} C3 and "
        f"{oversize['C4']:,} C4 candidate identities unknown overall. The proxy includes "
        f"{over_proxy['C3']:,} C3 and {over_proxy['C4']:,} C4 unknown identities. "
        "Size was checked on every candidate identity. Unrelated blobs have no size claim in this census.",
        "",
    ]
    for row in rows:
        for item in row["oversize"]:
            names = json.dumps({"removed": item["removed"], "added": item["added"]}, ensure_ascii=True)
            output += [
                f"- {row['repo']} {item['new'][:12]} {item['kind']}, {item['size']:,} bytes, "
                f"proxy {'pass' if item['proxy'] else 'over budget'}. `{names}`"
            ]
    if oversize:
        output += [""]
    output += [
        "## Commands and verification", "",
        f"Git `{subprocess.check_output(['git', '--version'], text=True).strip()}`. Scratch folder "
        "`repo/workspace/tmp/f202-g7/`. Acquired exact pins with `python3 acquire.py` via shallow "
        "blob-free fetches (`git fetch --no-tags --no-recurse-submodules --depth=2400 --filter=blob:none "
        "origin PIN:refs/g7/pin`). Fathom reused local Git objects. Clap needed a blob-free depth of "
        "8,000 to reach the first-parent root. The other pins reached the cap or a genuine root at the initial depth. "
        "Used candidate-object fetches with no negotiation only where an exact candidate's size required it.", "",
        "Ran `python3 run_all.py --control`, `python3 fixture_control.py` and `python3 run_all.py`. "
        "Git operations were first-parent log, no-renames raw diff, exact rename diff, tree-object batch "
        "listing and candidate blob-size lookup. The archived 1,080-pair control reproduced 10 exact "
        "renames overall, 960 proxy-passing pairs, one C3 rename and zero C4 groups inside the proxy. "
        "The synthetic control passed unchanged-holder and executable-bit exclusions, 1-to-2 groups, "
        "the oversize unknown and gitlink/VCS withholding. Report totals were rederived from every pair row. "
        "The independent inventory check used `python3 check_proxy.py`. "
        + (ROOT / "check-proxy.log").read_text().strip(), "",
        "Three recoveries preceded the complete pass. The pin ref was moved outside `refs/heads/` "
        "so annotated tags could be preserved and peeled. Candidate-only fetches used explicit wants "
        "with no negotiation after a shallow-filter fetch failed. The tree reader canonicalized raw "
        "octal modes when a historical directory used a leading zero. Original baselines were rerun.", "",
        "| Bound input or evidence | SHA-256 |", "| --- | --- |",
    ]
    manifest = []
    for folder, pattern in (("fetch", "*.json"), ("controls", "*.json"), ("counts", "*.json")):
        for item in sorted((ROOT / folder).glob(pattern)):
            manifest.append(f"{digest(item)}  {item.relative_to(ROOT)}")
    (ROOT / "evidence.sha256").write_text("\n".join(manifest) + "\n")
    for name in ("pairs.tsv", "acquire.py", "count.py", "run_all.py", "fixture_control.py",
                 "controls-r2.log", "count-r2.log", "check_proxy.py", "check-proxy.log", "report.py", "evidence.sha256"):
        output += [f"| `{name}` | `{digest(ROOT / name)}` |"]
    destination.write_text("\n".join(output) + "\n")

if __name__ == "__main__":
    main(Path(sys.argv[1]))
