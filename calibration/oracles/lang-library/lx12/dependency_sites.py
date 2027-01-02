"""Check written dependency positions in two LP2-87 groups with PyYAML 6.0.3.

Run dependency_sites.py SUBJECTS BASELINE CANDIDATE at the repository root.
Use CBaseLoader only for syntax and source marks. Run no fixture code.
"""
from collections import Counter
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

import yaml

from roots import extract, select


EDGES = {"docker-compose": ("services", "depends_on"), "github-actions": ("jobs", "needs")}


class Outside(ValueError):
    """A file outside this source comparison."""


def mapping(node):
    if not isinstance(node, yaml.MappingNode):
        raise Outside("shape")
    result = {}
    for key, value in node.value:
        if not isinstance(key, yaml.ScalarNode) or key.value in result:
            raise Outside("shape")
        if key.value == "<<":
            raise Outside("merge")
        result[key.value] = value
    return result


def native(src, dialect):
    if any(isinstance(tok, yaml.AliasToken) for tok in yaml.scan(src, Loader=yaml.CBaseLoader)):
        raise Outside("alias")
    parent, edge = EDGES[dialect]
    top = mapping(yaml.compose(src, Loader=yaml.CBaseLoader))
    sites = Counter()
    if parent not in top:
        return sites
    for owner, spec in mapping(top[parent]).items():
        target = mapping(spec).get(edge)
        if target is None:
            continue
        if isinstance(target, yaml.SequenceNode):
            items = target.value
        elif dialect == "github-actions" and isinstance(target, yaml.ScalarNode):
            items = [target]
        elif dialect == "docker-compose" and isinstance(target, yaml.MappingNode):
            mapping(target)
            items = [key for key, _ in target.value]
        else:
            raise Outside("shape")
        for item in items:
            if not isinstance(item, yaml.ScalarNode):
                raise Outside("shape")
            if not re.fullmatch("[A-Za-z0-9._-]+", item.value):
                raise Outside("dynamic-or-nonliteral")
            sites[owner, item.value, item.start_mark.line + 1] += 1
    return sites


def observed(result, edge):
    owners = {s["key"]: s["name"] for s in result["symbols"]}
    return Counter((owners.get(r["from"]), r["to"], r["line"])
                   for r in result["references"] if r["edge"] == edge)


def compare(before, after, edge):
    """Only additional occurrences of an already recorded target may differ."""
    if before == after:
        return
    old = before["references"]
    new = after["references"]
    if {**after, "references": old} != before:
        raise ValueError("fields outside references changed")
    def shape(r):
        return json.dumps({k: v for k, v in r.items() if k != "line"}, sort_keys=True)
    allowed = {shape(r) for r in old if r["edge"] == edge}
    i = 0
    for ref in new:
        if i < len(old) and ref == old[i]:
            i += 1
        elif shape(ref) not in allowed:
            raise ValueError("invented a target or changed another edge")
    if i != len(old):
        raise ValueError("lost or reordered evidence")


def check_file(dialect, src, before, after):
    if before["error"] or not before["result"] or before["result"]["skipped"] or before["result"]["dialect"] != dialect:
        if before != after:
            raise ValueError("other dispatch changed")
        return Counter(outside=1)
    a, b = before["result"], after["result"]
    edge = EDGES[dialect][1]
    compare(a, b, edge)
    if {**before, "result": b} != after:
        raise ValueError("file status changed")
    score = Counter(changed=a != b, incomplete=a["incomplete"])
    if a["incomplete"]:
        return score
    try:
        want = native(src, dialect)
    except Outside as err:
        score[str(err)] += 1
        return score
    except yaml.YAMLError:
        score["syntax"] += 1
        return score
    old, new = observed(a, edge), observed(b, edge)
    score.update(measured=1, with_sites=bool(want), sites=want.total(),
                 before=(want & old).total(), after=(want & new).total(),
                 extra=(new - want).total(), exact=want == new)
    return score


def controls(baseline, candidate):
    for dialect, (parent, edge) in EDGES.items():
        name = "compose.yaml" if parent == "services" else ".github/workflows/test.yml"
        prefix = "" if parent == "services" else "name: test\non: push\n"
        src = (prefix + f"{parent}:\n  one:\n    {edge}: [missing, missing,\n      missing, two]\n"
               + ("    runs-on: ubuntu-latest\n  two:\n    runs-on: ubuntu-latest\n"
                  if parent == "jobs" else "  two: {}\n"))
        with tempfile.TemporaryDirectory(prefix="dependency-site-") as tmp:
            root = Path(tmp)
            (root / name).parent.mkdir(parents=True, exist_ok=True)
            (root / name).write_text(src)
            a, b = [extract(binary, root, [name])[1][name] for binary in (baseline, candidate)]
            score = check_file(dialect, src, a, b)
            if score["exact"] != 1 or score["sites"] != 4 or score["before"] != 2:
                raise ValueError(f"repeat control {dialect}: {score}")
            old, new = [subprocess.check_output([binary, "links", "-root", root], timeout=120)
                        for binary in (baseline, candidate)]
            outcomes = Counter(link["status"] for link in json.loads(new)["links"] if link["edge"] == edge)
            if old != new or outcomes != Counter(linked=1, missing=3):
                raise ValueError(f"dependency outcomes changed: {dialect}, {outcomes}")
            print("control", dialect, dict(score), dict(outcomes), flush=True)


def run(subjects, baseline, candidate):
    if yaml.__version__ != "6.0.3":
        raise ValueError("use PyYAML 6.0.3 with libyaml")
    controls(baseline, candidate)
    frozen = list(select(subjects))
    for dialect, paths, _, digest in frozen:
        if dialect not in EDGES:
            continue
        counts = Counter()
        for name, files in paths.items():
            root = (subjects / name).resolve()
            a, b = [extract(binary, root, files)[1] for binary in (baseline, candidate)]
            for file in files:
                counts["selected"] += 1
                counts.update(check_file(dialect, (root / file).read_bytes(), a[file], b[file]))
        print(dialect, digest, json.dumps(counts, sort_keys=True), flush=True)
        if not counts["sites"] or counts["exact"] != counts["measured"]:
            raise ValueError(f"{dialect} differs from YAML positions")
    if frozen != list(select(subjects)):
        raise ValueError("selection changed")


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
