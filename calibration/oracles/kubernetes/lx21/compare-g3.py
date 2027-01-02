"""Compare LX-21 public source declarations against the pinned kubectl projection."""

from collections import Counter, defaultdict
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile


def projection(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"))


def declaration_key(file, owner, path, target):
    return file, projection(owner), ".".join(map(str, path)), projection(target)


def expected_by_subject(path):
    expected = defaultdict(Counter)
    for line in path.read_text().splitlines():
        row = json.loads(line)
        key = declaration_key(row["file"], row["owner"], row["field"], row["target"])
        expected[row["subject"]][key] += 1
    return expected


def observed_result(path, result):
    identities = defaultdict(dict)
    for fact in result["facts"]:
        field = fact["key"].removeprefix("k8s.object.")
        if field in {"group", "version", "kind", "namespace", "name"}:
            identities[fact["entity"]][field] = fact["value"]
    declarations = Counter()
    positions = defaultdict(list)
    sites = defaultdict(dict)
    for fact in result["facts"]:
        if not fact["key"].startswith("k8s.reference.") or fact["key"].startswith("k8s.reference.incumbent."):
            continue
        field = fact["key"].removeprefix("k8s.reference.")
        for marker in (".target.", ".matchLabels.", ".matchExpressions."):
            prefix, separator, suffix = field.partition(marker)
            if separator:
                sites[fact["entity"], prefix][marker + suffix] = fact["value"]
                break
        else:
            sites[fact["entity"], field]["line"] = fact["line"]
    for (entity, field), site in sites.items():
        owner = dict(identities[entity])
        group = owner.pop("group", "")
        version = owner.pop("version", "")
        if version:
            owner["apiVersion"] = f"{group}/{version}" if group else version
        target = {key.removeprefix(".target."): value for key, value in site.items() if key.startswith(".target.")}
        labels = {key.removeprefix(".matchLabels."): value for key, value in site.items() if key.startswith(".matchLabels.")}
        if labels:
            target["matchLabels"] = labels
        expressions = defaultdict(dict)
        for key, value in site.items():
            if key.startswith(".matchExpressions."):
                index, property = key.removeprefix(".matchExpressions.").split(".", 1)
                expressions[int(index)][property] = value
        if expressions:
            target["matchExpressions"] = []
            for _, fields in sorted(expressions.items()):
                expression = {key: value for key, value in fields.items() if not key.startswith("values.")}
                values = {int(key.removeprefix("values.")): value for key, value in fields.items() if key.startswith("values.")}
                if values:
                    expression["values"] = [value for _, value in sorted(values.items())]
                target["matchExpressions"].append(expression)
        key = declaration_key(path, owner, field.split("."), target)
        declarations[key] += 1
        positions[key].append(site["line"])
    return declarations, positions


def node_owner(node):
    fields = {**{"kind": node["Kind"], "name": node["Name"], "apiVersion": node["APIVersion"]}}
    if node["Namespace"]:
        fields["namespace"] = node["Namespace"]
    return fields


def symbol_name(owner):
    return "/".join(owner[key] for key in ("kind", "namespace", "name") if key in owner)


def check_paths(paths, rows):
    if Counter(paths) != Counter(row["path"] for row in rows):
        raise RuntimeError("file inventory differs from the pinned paths")


def range_counts(symbols, native):
    """Grade each observed span once, independently of the identity and start-line check."""
    counts = Counter()
    for kind, groups in (("K8sWorkload", ("documents", "items")), ("K8sContainer", ("containers",))):
        observed = Counter((s["line"], s.get("end_line", 0)) for s in symbols if s["kind"] == kind)
        if "error" in native:
            counts[kind + "-range-ungraded"] += observed.total()
            continue
        available = Counter(tuple(pair) for group in groups for pair in native[group])
        counts[kind + "-range-exact"] += (observed & available).total()
        counts[kind + "-range-disagreed"] += (observed - available).total()
    return counts


IDENTITY_FIELDS = {"group": "apiVersion", "version": "apiVersion", "kind": "kind",
                   "name": "metadata.name", "namespace": "metadata.namespace"}


def identity_counts(path, result, owners, nodes, refused):
    """Require one workload and its own identity facts, including each YAML line."""
    counts = Counter({"identity-native": len(owners)})
    if not result or result["dialect"] != "kubernetes" or result.get("skipped"):
        counts["identity-outside-dispatch"] = len(owners)
        return counts
    symbols = [s for s in result["symbols"] if s["kind"] == "K8sWorkload"]
    if refused:
        counts["identity-native-refused"] = len(symbols)
        return counts
    by_owner = defaultdict(list)
    for node in nodes:
        by_owner[projection(node_owner(node))].append(node)
    facts = defaultdict(list)
    for fact in result["facts"]:
        field = fact["key"].removeprefix("k8s.object.")
        if fact["key"].startswith("k8s.object.") and field in IDENTITY_FIELDS:
            facts[fact["entity"]].append((field, fact["value"], fact["line"]))
    actual = Counter((s["key"], s["name"], s["line"], tuple(sorted(facts.pop(s["key"], [])))) for s in symbols)
    counts["identity-orphan-fields"] = sum(map(len, facts.values()))
    expected = Counter()
    notes = Counter(result.get("notes") or [])
    for owner in owners:
        candidates = by_owner[projection(owner)]
        if not candidates:
            counts["identity-missing"] += 1
            continue
        node = candidates.pop(0)
        line = node["Line"]
        disclosure = f"incomplete: templated document at line {line}"
        if "{{" in owner["name"] and result.get("incomplete") and notes[disclosure]:
            notes[disclosure] -= 1
            counts["identity-disclosed"] += 1
            continue
        group, _, version = owner["apiVersion"].rpartition("/")
        values = {"group": group, "version": version, "kind": owner["kind"], "name": owner["name"]}
        if "namespace" in owner:
            values["namespace"] = owner["namespace"]
        fields = tuple(sorted((key, value, node["Fields"][IDENTITY_FIELDS[key]]) for key, value in values.items()))
        name = symbol_name(owner)
        expected[f"{Path(path).stem}.{name}", name, line, fields] += 1
    counts["identity-exact"] = (expected & actual).total()
    counts["identity-missing"] += (expected - actual).total()
    counts["identity-extra"] = (actual - expected).total()
    return counts


def check_identities(counts, size):
    accounted = sum(counts["identity-" + key] for key in ("exact", "disclosed", "outside-dispatch", "missing"))
    if counts["identity-native"] != size or accounted != size:
        raise RuntimeError("native workload inventory is incomplete or counted more than once")


def run(base, cli, positions_bin, ranges_oracle=None):
    spec = importlib.util.spec_from_file_location("native_g3", Path(__file__).with_name("native-g3.py"))
    native = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(native)
    expected = expected_by_subject(base / "native-g3-records.jsonl")
    identities = defaultdict(list)
    graph = base / "native-tree-objects.json"
    if graph.exists():
        for row in json.loads(graph.read_bytes()):
            identities[row["subject"], row["file"]].append(row["owner"])
        refusals = {(r["subject"], r["file"]) for r in json.loads((base / "native-refusals.json").read_bytes())}
    pooled = Counter()
    residue = []
    pins = json.loads((base / "pins-with-scopes.json").read_text())
    for index, pin in enumerate(pins, 1):
        repo = base / "corpus" / str(index)
        scopes = [Path(scope) for scope in pin.get("scopes", [pin.get("subpath", ".")])]
        with tempfile.TemporaryDirectory(prefix="lx21-public-") as scratch:
            root = Path(scratch)
            paths = []
            for file, raw in native.pinned_files(repo, pin["sha"], scopes):
                snapshot = root / file
                snapshot.parent.mkdir(exist_ok=True, parents=True)
                snapshot.write_bytes(raw)
                paths.append(file.as_posix())
            run = subprocess.run([cli, "extract", "-in-process", "-root", root, *paths],
                                 stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=120)
            product = json.loads(run.stdout)
            check_paths(paths, product["files"])
            if ranges_oracle:
                # LP2-164 uses libyaml marks, independent of the yaml.v3 position tool.
                data = subprocess.check_output(["ruby", ranges_oracle], cwd=root,
                                               input="".join(p + "\n" for p in paths), text=True)
                ranges = [json.loads(line) for line in data.splitlines()]
                check_paths(paths, ranges)
                by_path = {row["path"]: row for row in ranges}
            fields = defaultdict(set)
            for file, owner, field, target in expected[index]:
                fields[file].add(field)
            if identities:
                for file in paths:
                    fields[file].update(IDENTITY_FIELDS.values())
            queries = [{"Path": str(root / file), "Fields": sorted(fields[file])} for file in paths]
            positions = json.loads(subprocess.check_output([positions_bin], input=json.dumps(queries).encode()))
        node_positions = dict(zip(paths, positions, strict=True))
        observed = Counter()
        observed_lines = {}
        counts = Counter(selected=len(paths))
        for file in product["files"]:
            result = file["result"]
            if identities:
                key = index, file["path"]
                counts.update(identity_counts(file["path"], result, identities.get(key, []),
                                              node_positions[file["path"]], key in refusals))
            if not result or result.get("dialect") != "kubernetes" or result.get("skipped"):
                counts["outside-kubernetes-dispatch"] += 1
                continue
            counts["kubernetes-files"] += 1
            file_path = file["path"]
            declarations, lines = observed_result(file_path, result)
            observed.update(declarations)
            observed_lines.update(lines)
            if ranges_oracle:
                counts.update(range_counts(result["symbols"], by_path[file_path]))
            native_nodes = node_positions[file_path]
            declared = {symbol_name(node_owner(node)): node["Line"] for node in native_nodes}
            for symbol in result["symbols"]:
                if symbol["kind"] != "K8sWorkload":
                    continue
                counts["workload-symbols"] += 1
                if symbol["name"] not in declared:
                    counts["workload-native-node-missing"] += 1
                    continue
                counts["workload-native-node-matched"] += 1
                counts["workload-start-exact"] += symbol["line"] == declared[symbol["name"]]
                counts["workload-end-unreported"] += symbol["end_line"] == 0
        target = expected[index]
        for key, count in (observed & target).items():
            file, owner, field, value = key
            node_lines = [node["Fields"][field] for node in node_positions[file]
                          if projection(node_owner(node)) == owner and field in node["Fields"]]
            counts["reference-lines-comparable"] += len(node_lines)
            counts["reference-lines-exact"] += (Counter(observed_lines[key]) & Counter(node_lines)).total()
        counts["native-records"] = target.total()
        counts["product-records"] = observed.total()
        counts["matched"] = (observed & target).total()
        miss, extras = target - observed, observed - target
        counts["missing"], counts["extra"] = miss.total(), extras.total()
        residue.append({"subject": index, "missing": list(miss.items()), "extra": list(extras.items())})
        pooled.update(counts)
        print(index, json.dumps(counts, sort_keys=True), flush=True)
    if identities:
        check_identities(pooled, sum(map(len, identities.values())))
    (base / "native-g3-public-residue.json").write_text(json.dumps(residue, indent=2) + "\n")
    print("pooled", json.dumps(pooled, sort_keys=True), flush=True)


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
