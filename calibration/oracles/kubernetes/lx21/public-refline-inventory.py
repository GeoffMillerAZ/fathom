from collections import Counter, defaultdict
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile


def written_token(text, value):
    atom = "[A-Za-z0-9_.:/@+-]"
    return value and re.search(f"(?<!{atom}){re.escape(value)}(?!{atom})", text)


def native_selectors(root, sites, positions):
    paths = sorted({site["file"] for site in sites})
    queries = [{"Path": str(root / path), "Fields": ["spec.selector"]} for path in paths]
    locations = json.loads(subprocess.check_output([positions], input=json.dumps(queries).encode()))
    by_path = dict(zip(paths, locations, strict=True))
    expected = defaultdict(Counter)
    for site in sites:
        path, owner = site["file"], site["owner"]
        namespace = owner.get("namespace", "")
        lines = [
            item["Fields"]["spec.selector"]
            for item in by_path[path]
            if (item["APIVersion"], item["Kind"], item["Namespace"], item["Name"]) ==
            (owner["apiVersion"], owner["kind"], namespace, owner["name"])
            and "spec.selector" in item["Fields"]
        ]
        if len(lines) != 1:
            raise RuntimeError("missing or ambiguous native Service selector position")
        entity = "/".join(part for part in (owner["kind"], namespace, owner["name"]) if part)
        labels = site["target"]["matchLabels"]
        selector = ",".join(f"{key}={value}" for key, value in sorted(labels.items()))
        expected[path][(f"{Path(path).stem}.{entity}", lines[0], selector)] += 1
    return expected


def audit_file(result, lines, expected_selectors):
    counts = Counter()
    selectors = Counter()
    has_location_gap = False
    for ref in result["references"]:
        edge, line = ref["edge"], ref["line"]
        counts["edges:" + edge] += 1
        if edge == "selects":
            selectors[ref["from"], line, ref["to"]] += 1
        if line < 1 or line > len(lines):
            counts["missing-line:" + edge] += 1
            has_location_gap = True
            continue
        text = lines[line-1]
        written = True
        if edge == "uses_variable":
            name = re.escape(ref["to"].rsplit("/", 1)[-1])
            written = re.search(r"(?:\$\{|\$|\[\[)" + name + r"(?![A-Za-z0-9_])", text)
        elif edge == "receiver":
            name = re.escape(ref["to"].rsplit("/", 1)[-1])
            written = re.search(r"""^\s*(?:-\s*)?["']?receiver["']?\s*:\s*["']?""" + name + r"""["']?\s*$""", text)
        elif edge == "runs" or ref["strategy"] == "entity-name":
            token = ref["to"] if edge == "runs" else ref["to"].rsplit("/", 1)[-1]
            written = written_token(text, token)
        if not written:
            counts["missing-token:" + edge] += 1
            has_location_gap = True
    missing, extra = expected_selectors - selectors, selectors - expected_selectors
    counts["native-service-selectors"] = expected_selectors.total()
    counts["service-selectors-exact"] = (expected_selectors & selectors).total()
    counts["service-selectors-missing"] = missing.total()
    counts["service-selectors-extra"] = extra.total()
    if has_location_gap or missing or extra:
        counts["files-with-reference-gaps"] += 1
    if result["incomplete"]:
        counts["product-incomplete-files"] += 1
    elif not has_location_gap and not missing and not extra:
        counts["complete-files-with-located-references"] += 1
    return counts


def run(base, cli, positions):
    spec = importlib.util.spec_from_file_location("native_g3", Path(__file__).with_name("native-g3.py"))
    native = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(native)
    pooled = Counter()
    refusals = {(r["subject"], r["file"]) for r in json.loads((base / "native-refusals.json").read_bytes())}
    legacy = json.loads((base / "native-legacy-sites.json").read_bytes())
    for i, pin in enumerate(json.loads((base / "pins-with-scopes.json").read_text()), 1):
        repo = base / "corpus" / str(i)
        scopes = [Path(scope) for scope in pin.get("scopes", [pin.get("subpath", ".")])]
        with tempfile.TemporaryDirectory(prefix="lx21-refline-") as scratch:
            root = Path(scratch)
            files = []
            for file, raw in native.pinned_files(repo, pin["sha"], scopes):
                target = root / file
                target.parent.mkdir(exist_ok=True, parents=True)
                target.write_bytes(raw)
                files.append(file.as_posix())
            expected = native_selectors(root, [row for row in legacy if row["edge"] == "selects" and row["subject"] == i],
                                        positions)
            proc = subprocess.run([cli, "extract", "-in-process", "-root", root, *files],
                                  capture_output=True, check=True, timeout=120)
            rows = json.loads(proc.stdout)["files"]
            if Counter(f["path"] for f in rows) != Counter(files):
                raise RuntimeError("canonical extract response omitted or duplicated a file")
            counts = Counter(selected=len(files))
            for f in rows:
                result, path = f["result"], f["path"]
                if (i, path) in refusals:
                    counts["native-refused-files"] += 1
                    continue
                if not result or result["dialect"] != "kubernetes" or result["skipped"]:
                    counts["outside-dispatch"] += 1
                    continue
                lines = (root / path).read_text(errors="replace").splitlines()
                counts.update(audit_file(result, lines, expected[path]))
        pooled.update(counts)
        print(i, json.dumps(counts, sort_keys=True), flush=True)
    print("pooled", json.dumps(pooled, sort_keys=True), flush=True)


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
