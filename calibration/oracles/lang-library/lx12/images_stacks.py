"""LX-12. Replay image and stack file keys using the two frozen selections.

Run images_stacks.py DOCKER_SUBJECTS CFN_CORPUS BASELINE CANDIDATE with
cfn-lint 1.52.1. No builds, expansion, downloads or template execution.
"""

from collections import Counter
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from tempfile import TemporaryDirectory

from tools import assess, predict, read

ORACLES = Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ORACLES / "deps-docker/lx20"), str(ORACLES / "cfn-lint")]
from compare_exact import selection, snapshot
from unbound import compare, subjects


def grade(dialect, root, files, baseline, candidate, *, templates=None):
    score = Counter(selected=len(files))
    with TemporaryDirectory() as directory:
        # Keep native dispatch and the same paths, including vendor inputs.
        # The links pass sees only these selected files, not whole projects.
        tree = Path(directory) / "subject"
        snapshot(tree, files)
        paths = sorted(files)
        for start in range(0, len(paths), 100):
            batch = paths[start:start + 100]
            old, header, rows, size = read(baseline, tree, batch, walk=False)
            new, second, updated, current = read(candidate, tree, batch, walk=False)
            if header != second:
                raise ValueError("header changed")
            score.update(bytes_before=size, bytes_after=current)
            for path in batch:
                a, b = old[path], new[path]
                before, after = a["result"], b["result"]
                if a["error"] or not before or before["skipped"] or before["dialect"] != dialect:
                    if a != b or rows[path] != updated[path]:
                        raise ValueError(f"{path}: other dispatch changed")
                    score["outside"] += 1
                    continue
                if {**a, "result": after} != b:
                    raise ValueError(f"{path}: envelope changed")
                try:
                    score.update(assess(before, after, rows[path], updated[path]))
                except ValueError as exc:
                    raise ValueError(f"{path}: {exc}") from exc
                score["incomplete" if before["incomplete"] else "complete"] += 1
                score["with_refs"] += bool(before["references"])
                score["unresolved"] += len(before["unresolved"])
                if templates is not None:
                    for ref in before["references"]:
                        if predict(before["symbols"], ref)[0] == "ambiguous-file-match":
                            kinds = sorted(sym["kind"] for sym in before["symbols"]
                                           if ref["to"] in (sym["key"], sym["name"]))
                            score["resource_output"] += kinds == ["CFNOutput", "CFNResource"]
                    matched, missing, extra = compare(templates[path], after)
                    if missing or extra:
                        raise ValueError(f"{path}: changed CloudFormation missing logical IDs")
                    score["matched"] += matched
        a, b = (subprocess.check_output([binary, "links", "-root", tree, "-include-ignored"],
                                        timeout=300) for binary in (baseline, candidate))
        if a != b:
            raise ValueError(f"{root.name}: links changed")
        score["links"] += len(json.loads(a)["links"])
        if any((root / path).read_bytes() != data for path, data in files.items()):
            raise ValueError("input bytes changed")
    print(root.name, json.dumps(score, sort_keys=True), flush=True)
    return score


def run(docker, cfn, baseline, candidate):
    pins = json.loads((ORACLES / "deps-docker/pins.json").read_bytes())
    images, stacks = Counter(), Counter()
    for pin in pins["subjects"]:
        root = docker / pin["name"]
        files = selection(root, pin, re.compile(pins["selection"]))
        images.update(grade("dockerfile", root, files, baseline, candidate))
    for _, root, templates, counts in subjects(cfn):
        files = {path: (root / path).read_bytes() for path in templates}
        stacks.update(counts)
        stacks.update(grade("cloudformation", root, files, baseline, candidate, templates=templates))
    for dialect, score, required in [
        ("dockerfile", images, dict(selected=86, outside=10, complete=76, references=320, unresolved=90,
                                   unique=125, **{"external-image": 93, "no-file-match": 102})),
        ("cloudformation", stacks, dict(candidates=2325, selected=810, rejected=5, complete=810,
                                       matched=92, references=8446, unresolved=110, unique=7625,
                                       **{"strategy-target": 58, "ambiguous-file-match": 763})),
    ]:
        print(dialect, json.dumps(score, sort_keys=True), flush=True)
        if score["unlocated"] or any(score[key] != value for key, value in required.items()):
            raise ValueError(f"{dialect}: incomplete replay")


if __name__ == "__main__":
    os.environ["GIT_NO_LAZY_FETCH"] = "1"
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
