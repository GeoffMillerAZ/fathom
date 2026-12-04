"""Grade GOD-5 newly complete bindings with the pinned Go workspace oracle.

The product arms run in a separate Go test process. Only aggregate results
leave the private campaign directory.
"""

from collections import Counter
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys

HERE = Path(__file__).resolve()
sys.path.insert(0, str(HERE.parents[5] / "calibration/oracles/dep-coverage"))
import cov_go


def default_workspace_environment(cgo):
    env = pinned_environment(cgo)
    env.pop("GOWORK")
    env["GOMAXPROCS"] = "4"
    env["GOFLAGS"] = "-p=2"
    return env


pinned_environment = cov_go.environment
cov_go.environment = default_workspace_environment


def workspace_for(root, cwd):
    command = ["go", "env", "GOWORK"]
    got = subprocess.check_output(command, cwd=cwd, env=cov_go.environment("0")).decode().strip()
    if not got:
        return None
    found = cov_go.relative(root, got)
    if not found:
        raise ValueError("native workspace discovery escaped the frozen source tree")
    return found


def workspace_context_control(root):
    root.mkdir()
    fixture = {
        "go.work": "go 1.26\nuse (\n ./app\n ./lib\n)\n",
        "app/go.mod": "module example.org/app\ngo 1.26\n",
        "app/app.go": 'package app\nimport _ "example.org/lib/pkg"\n',
        "lib/go.mod": "module example.org/lib\ngo 1.26\n",
        "lib/pkg/value.go": "package pkg\n",
    }
    for name, content in fixture.items():
        file = root / name
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(content)
    assert workspace_for(root, root / "app") == "go.work"
    for cgo in ("0", "1"):
        oracle = cov_go.capture(root, ["app/app.go"], cgo, fixture, import_identity=True)
        assert not oracle["gaps"], oracle["gaps"]
        got = bindings(oracle["truth"][0]["Edges"])
        assert got == {"example.org/lib/pkg": {("directory", "lib/pkg")}}, got


def owner(file, modules):
    for parent in Path(file).parents:
        mod = (parent / "go.mod").as_posix()
        if mod in modules:
            return mod
    return None


def bindings(edges):
    out = {}
    for edge in edges:
        kind = edge.get("Kind", edge.get("kind"))
        if kind != "import":
            continue
        operand = edge.get("Raw", edge.get("raw"))
        resolution = edge.get("Resolution", edge.get("resolution"))
        target = edge.get("To", edge.get("to"))
        out.setdefault(operand, set()).add((resolution, target))
    return out


def grade(predictions, truth, gaps):
    actual_by_file = {row["Path"]: bindings(row["Edges"]) for row in truth}
    assert len(actual_by_file) == len(truth)
    assert not (actual_by_file.keys() & gaps.keys())
    assert predictions.keys() == (actual_by_file.keys() | gaps.keys())

    missing = wrong = 0
    for file, actual in actual_by_file.items():
        predicted = bindings(predictions[file])
        missing += len(actual.keys() - predicted.keys())
        wrong += len(predicted.keys() - actual.keys())
        wrong += sum(predicted[k] != actual[k] for k in actual.keys() & predicted.keys())
    return {
        "Compared": len(actual_by_file),
        "WithoutTruth": dict(sorted(Counter(gaps.values()).items())),
        "Missing": missing,
        "Wrong": wrong,
    }


def grade_subject(pin, row, root, previous, modes):
    name = pin["subject"]
    subject = root / name
    primary = subject / "primary"
    tracked, selected, before = cov_go.freeze(primary, pin)
    predictions = {file["path"]: file["edges"] for file in row.pop("NewlyComplete")}
    assert len(selected) == row["Selected"]
    assert all(file in selected for file in predictions)
    row["NewlyComplete"] = len(predictions)
    modules = {name for name in tracked if Path(name).name == "go.mod"}
    active = {mod for mod in modules if workspace_for(primary, primary / Path(mod).parent)}
    row["NativeWorkspaceModules"] = len(active)
    needed = {owner(file, modules) for file in predictions}
    # Select which module listings to run without changing the files or the
    # environment of a listing. Every modeled complete file gets a verdict.
    capture_paths = sorted(set(tracked) - (modules - needed))
    previous_cache = previous / name / "modules"
    cache = subject / "native-cache"
    if predictions:
        subprocess.run(["/bin/cp", "-cR", str(previous_cache), str(cache)], check=True)

    native = {}
    for cgo in modes:
        if not predictions:
            captured = {"truth": [], "gaps": {}, "raw": []}
        else:
            try:
                captured = cov_go.capture(primary, sorted(predictions), cgo, capture_paths,
                                          import_identity=True, cache=cache)
            except cov_go.NativeFailure as exc:
                captured = {"truth": [], "gaps": {f: "native-command-failed" for f in predictions},
                            "raw": exc.raw}
        raw = captured.pop("raw")
        (subject / f"native-cgo{cgo}.json").write_bytes(cov_go.encoded(raw))
        (subject / f"truth-cgo{cgo}.json").write_bytes(cov_go.encoded(captured))
        native[cgo] = grade(predictions, captured["truth"], captured["gaps"])
        native[cgo]["TruthSHA256"] = cov_go.digest(captured)
    assert cov_go.freeze(primary, pin)[2] == before
    row["Native"] = native
    row["Commit"] = pin["commit"]
    row["ManifestSHA256"] = before["manifest_sha256"]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("campaign", type=Path)
    parser.add_argument("development_cache", type=Path)
    parser.add_argument("former_holdout_cache", type=Path)
    args = parser.parse_args()
    native_pin = json.loads((Path(cov_go.__file__).parent / "cov_go_pins.json").read_text())
    spent_pins = json.loads((Path(cov_go.__file__).parent / "god_holdout_pins.json").read_text())
    binary = Path(shutil.which("go"))
    assert hashlib.sha256(binary.read_bytes()).hexdigest() == native_pin["go_sha256"]
    assert subprocess.check_output(["go", "version"], env=cov_go.environment("0")).decode().split()[2] == native_pin["go_version"]
    modes = [ctx["CGO_ENABLED"] for ctx in native_pin["contexts"]]
    root = args.campaign.resolve()
    workspace_context_control(root / "native-workspace-control")
    rows = json.loads((root / "observations.json").read_text())
    pins = native_pin["subjects"] + spent_pins["subjects"]
    former_holdout = {pin["subject"] for pin in spent_pins["subjects"]}
    assert [row["Subject"] for row in rows] == [pin["subject"] for pin in pins]
    for pin, row in zip(pins, rows):
        previous = (args.former_holdout_cache if row["Subject"] in former_holdout
                    else args.development_cache).resolve()
        grade_subject(pin, row, root, previous, modes)
    gated = [row for row in rows if row["Subject"] in former_holdout]
    newly_complete = sum(row["NewlyComplete"] for row in gated)
    all_comparable_and_correct = all(
        context["Compared"] == row["NewlyComplete"] and context["Missing"] == context["Wrong"] == 0
        for row in gated for context in row["Native"].values()
    )
    verdict = "PASS" if newly_complete >= 100 and all_comparable_and_correct else "CEILING"
    result = {
        "Verdict": verdict,
        "FormerHoldoutNewlyComplete": newly_complete,
        "GateFloor": 100,
        "DefaultWorkspaceMode": "GOWORK unset, GOENV off",
        "NativeVersion": native_pin["go_version"],
        "NativeSHA256": native_pin["go_sha256"],
        "NativeControl": "same-tree cross-module import matched in both cgo modes",
        "Subjects": rows,
    }
    (root / "aggregate.json").write_bytes(cov_go.encoded(result))
    print(f"GOD-5 {verdict}. Public aggregate SHA-256 {cov_go.digest(result)}.")


if __name__ == "__main__":
    main()
