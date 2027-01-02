"""LX-12. Compare all local, literal logical-ID misses with cfn-lint's decoded trees.

Run with the pinned cfn-lint interpreter, a directory of the four registered
checkouts, the baseline fathom-lang and the candidate. No deployment or transforms.
"""

from collections import Counter
from importlib.metadata import version
import json
import os
from pathlib import Path
import re
import subprocess
import sys

from cfnlint.decode import decode
import yaml

from cfn_oracle import entries, find_files, is_template, line_of


def fields(node):
    # cfn-lint expands !Ref and !GetAtt to one-key maps. The strings it
    # manufactures may have no mark. Only that one-key map can stand in
    # for the missing tag mark. Never borrow the enclosing resource line.
    if isinstance(node, dict):
        for key, value in node.items():
            yield key, value, line_of(key, line_of(node) if len(node) == 1 else 0)
            yield from fields(value)
    elif isinstance(node, list):
        for item in node:
            yield from fields(item)


def missing_sites(template, counts):
    parameters, resources, conditions = [
        {str(key) for key, _ in entries(template, section)}
        for section in ("Parameters", "Resources", "Conditions")]
    local = {"ref": parameters | resources, "getatt": resources,
             "condition": conditions, "depends_on": resources}
    missing = Counter()
    for section in ("Resources", "Outputs"):
        for name, body in entries(template, section):
            def check(edge, operand, line):
                if edge == "ref" and isinstance(operand, str) and operand.startswith("AWS::"):
                    counts["pseudo"] += 1
                elif not isinstance(operand, str) or not re.fullmatch("[A-Za-z0-9]+", operand):
                    counts["nonliteral-or-invalid"] += 1
                elif operand in local[edge]:
                    counts["bound"] += 1
                else:
                    missing[str(name), edge, line] += 1
                    counts["absent-" + edge] += 1

            for key, value, at in fields(body):
                if key == "Ref":
                    check("ref", value, at)
                elif key in ("Fn::GetAtt", "Fn::If"):
                    if isinstance(value, list) and value:
                        check("getatt" if key == "Fn::GetAtt" else "condition", value[0],
                              line_of(value[0], line_of(value) if key == "Fn::GetAtt" else 0))
                    elif key == "Fn::GetAtt" and isinstance(value, str):
                        check("getatt", value.split(".", 1)[0], line_of(value))
                    else:
                        counts["nonliteral-or-invalid"] += 1

            for key, value in body.items():
                if key == "Condition":
                    check("condition", value, line_of(key))
                if key == "DependsOn" and section == "Resources":
                    if isinstance(value, list):
                        for target in value:
                            check("depends_on", target, line_of(target))
                    else:
                        check("depends_on", value, line_of(key))
    return missing


def compare(expected, result):
    names = {}
    for symbol in result["symbols"]:
        if symbol["kind"] in ("CFNResource", "CFNOutput"):
            key = symbol["key"]
            names[key] = None if key in names else symbol["name"]
    actual = Counter()
    for row in result["unresolved"]:
        if row["reason"] != "not-declared-in-source" and row["edge"] not in ("ref", "getatt", "condition", "depends_on"):
            continue
        valid = row["line"] > 0 and row["reason"] == "not-declared-in-source" and row["raw"] == ""
        actual[names.get(row["from"]) if valid else None, row["edge"], row["line"]] += 1
    return (expected & actual).total(), (expected - actual).total(), (actual - expected).total()


def extract(binary, root, paths):
    rows = []
    for start in range(0, len(paths), 200):
        process = subprocess.run([binary, "extract", "-root", root, "--", *paths[start:start + 200]],
                                 capture_output=True, timeout=180, check=True)
        rows.extend(json.loads(process.stdout)["files"])
    if Counter(row["path"] for row in rows) != Counter(paths):
        raise ValueError("extract must account for each template exactly once")
    return {row["path"]: row["result"] for row in rows}


def subjects(corpus):
    if version("cfn-lint") != "1.52.1":
        raise ValueError("need cfn-lint 1.52.1")
    registry = Path(__file__).resolve().parents[2] / "corpus.d" / "cloudformation.yaml"
    for repo in yaml.safe_load(registry.read_text())["repos"]:
        name = repo["name"].split("/")[-1]
        checkout = corpus / name
        root = checkout / repo.get("subpath", ".")
        head = subprocess.check_output(["git", "-C", checkout, "rev-parse", "HEAD"], text=True).strip()
        if head != repo["sha"] or subprocess.check_output(["git", "-C", checkout, "status", "--porcelain"]):
            raise ValueError(f"{name}: dirty or unpinned subject")
        counts, templates = Counter(), {}
        tracked = set(subprocess.check_output(["git", "-C", root, "ls-files", "-z"], text=True).split("\0"))
        for rel in find_files(root):
            if rel not in tracked or (root / rel).is_symlink():
                raise ValueError(f"{name}/{rel}: not a tracked regular source")
            counts["candidates"] += 1
            template, errors = decode(str(root / rel))
            if errors or template is None:
                counts["rejected"] += 1
            elif is_template(template):
                counts["templates"] += 1
                sites = missing_sites(template, counts)
                templates[rel] = sites
                counts["native-sites"] += sites.total()
                counts["site-files"] += bool(sites)
                if "Transform" in template:
                    counts["transformed-sites"] += sites.total()
            else:
                counts["non-templates"] += 1
        yield name, root, templates, counts


def run(corpus, before, after):
    total = Counter()
    for name, root, templates, counts in subjects(corpus):
        paths = sorted(templates)
        previous, candidate = (extract(binary, root, paths) for binary in (before, after))
        for rel, expected in templates.items():
            new = candidate[rel]
            if not new or new["dialect"] != "cloudformation" or new["skipped"]:
                counts["outside-dispatch"] += 1
                continue
            old = previous[rel]
            masked = {**new, "unresolved": [u for u in new["unresolved"]
                                             if u["reason"] != "not-declared-in-source"]}
            if masked != old:
                raise ValueError(f"{name}/{rel}: unrelated output changed")
            counts["baseline-missing"] += compare(expected, old)[1]
            matched, missing, extra = compare(expected, new)
            counts.update({"matched": matched, "missing": missing, "extra": extra})
            if not missing and not extra and not new["incomplete"]:
                counts["exact-files"] += 1
                counts["exact-site-files"] += bool(expected)
            else:
                print(name, rel, missing, extra, "incomplete", new["incomplete"], flush=True)
        print(name, json.dumps(counts, sort_keys=True), flush=True)
        total.update(counts)
    print("pooled", json.dumps(total, sort_keys=True))
    # Pin the published denominator as well as the count of misses. A
    # sparse checkout of fewer templates must not improve the reading.
    required = {"candidates": 2325, "templates": 810, "rejected": 5, "native-sites": 92,
                "site-files": 53, "matched": 92, "extra": 0, "missing": 0, "exact-files": 810,
                "baseline-missing": 92, "bound": 8807, "pseudo": 719, "nonliteral-or-invalid": 26}
    if any(total[key] != value for key, value in required.items()):
        raise ValueError("replay differs from the published LX-12 reading")


if __name__ == "__main__":
    os.environ["GIT_NO_LAZY_FETCH"] = "1"
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
