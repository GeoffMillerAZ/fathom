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


def declared_names(result):
    """A graph unknown does not tell us whether the reader got the name right."""
    edges = {"route-backend", "ingress-backend", "config_map_ref", "secret_ref", "service_account"}
    names = Counter((ref["from"], ref["edge"], ref["line"], ref["to"].rsplit("/", 1)[-1])
                    for ref in result["references"] if ref["edge"] in edges)
    # Named ports and unavailable sites live only in the fact projection.
    facts = result.get("facts", [])
    unreadable = {(f["entity"], f["key"].removesuffix(".unavailable"), f["line"])
                  for f in facts if f["key"].endswith(".unavailable") and f["value"] == "unreadable"}
    for fact in facts:
        owner, key, line = fact["entity"], fact["key"], fact.get("line")
        if key.startswith("k8s.reference.spec.ports.") and key.endswith(".targetPort.target.port"):
            names[owner, "target-port", line, fact["value"]] += 1
        elif key.startswith("k8s.reference.local.") and (owner, key, line) in unreadable:
            names[owner, fact["value"], line, None] += 1
    return names


def native_references(root, sites, positions):
    fields = defaultdict(set)
    for site in sites:
        fields[site["file"]].add(".".join(map(str, site["field"])))
    queries = [{"Path": str(root / path), "Fields": sorted(keys)} for path, keys in fields.items()]
    locations = json.loads(subprocess.check_output([positions], input=json.dumps(queries).encode()))
    by_path = dict(zip(fields, locations, strict=True))
    selectors, names = defaultdict(Counter), defaultdict(Counter)
    for site in sites:
        path, owner = site["file"], site["owner"]
        field = ".".join(map(str, site["field"]))
        namespace = owner.get("namespace", "")
        lines = [
            item["Fields"][field]
            for item in by_path[path]
            if (item["APIVersion"], item["Kind"], item["Namespace"], item["Name"]) ==
            (owner["apiVersion"], owner["kind"], namespace, owner["name"])
            and field in item["Fields"]
        ]
        if len(lines) != 1:
            raise RuntimeError(f"missing or ambiguous native reference position: {path} {field}")
        identity = "/".join(part for part in (owner["kind"], namespace, owner["name"]) if part)
        entity = f"{Path(path).stem}.{identity}"
        if site["edge"] == "selects":
            labels = site["target"]["matchLabels"]
            selector = ",".join(f"{key}={value}" for key, value in sorted(labels.items()))
            selectors[path][entity, lines[0], selector] += 1
        else:
            names[path][entity, site["edge"], lines[0], site["target"]["name"] or None] += 1
    return selectors, names


def audit_file(result, lines, expected_selectors, expected_names):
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
    names = declared_names(result)
    counts["native-named-sites"] = expected_names.total()
    counts["named-sites-exact"] = (names & expected_names).total()
    counts["named-sites-missing"] = (expected_names - names).total()
    counts["named-sites-extra"] = (names - expected_names).total()
    has_location_gap |= names != expected_names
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
            selectors, names = native_references(root, [row for row in legacy if row["subject"] == i], positions)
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
                counts.update(audit_file(result, lines, selectors[path], names[path]))
        pooled.update(counts)
        print(i, json.dumps(counts, sort_keys=True), flush=True)
    print("pooled", json.dumps(pooled, sort_keys=True), flush=True)


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
