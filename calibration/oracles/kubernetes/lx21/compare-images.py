"""Grade Kubernetes image facts with the pinned Dockerfile reference oracle."""

from collections import Counter, defaultdict
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile


IMAGE_KEYS = ("registry", "repository", "tag", "digest", "pin_class", "value_class")


def row_identity(obj):
    return "/".join(obj[name] for name in ("kind", "namespace", "name") if obj.get(name))


def oracle_parts(images, binary):
    images = sorted(images)
    result = json.loads(subprocess.check_output([binary], input=json.dumps(images).encode()))
    if any(set(parts) != set(IMAGE_KEYS) for parts in result):
        raise RuntimeError("pinned reference projection is incomplete")
    return dict(zip(images, result, strict=True))


def grade_inventory(files, product, report, expected, refused, ungraded):
    """Grade public image occurrences only with complete path and owner evidence."""
    selected = set(files)
    skipped = {skip["path"] for skip in report["skipped"]}
    if (report["schema"] != "inventory" or report["schema_version"] != 1 or
            len(selected) != len(files) or Counter(files) != Counter(row["path"] for row in product) or
            not (skipped | refused | ungraded | set(expected)) <= selected or
            not len(files) - len(skipped) <= report["files_read"] <= len(files)):
        raise ValueError("inventory and extract must account for the entire selected tree")
    observed = defaultdict(Counter)
    for entry in report["inputs"]:
        site = entry["source"]
        if site["path"] not in selected:
            raise ValueError("inventory input outside selected tree")
        if entry["kind"] == "image":
            observed[site["path"]][site["entity"], site["fact"], site["line"], entry["reference"],
                                   entry.get("registry", ""), entry.get("repository", ""),
                                   entry["pin_class"], entry["value_class"]] += 1
    counts = Counter({"inputs-selected": len(files)})
    residue = []
    for row in product:
        file, result = row["path"], row["result"]
        want, got = expected.get(file, Counter()), observed[file]
        if file in refused:
            counts["inputs-native-rejected"] += 1
            counts["inputs-rejected-occurrences"] += got.total()
            continue
        if result and result["dialect"] != "kubernetes":
            counts["inputs-outside-dispatch"] += 1
            continue
        if not result or result["skipped"] or file in skipped or file in ungraded:
            counts["inputs-incomplete"] += 1
            continue
        counts["inputs-image-files"] += int(bool(want))
        counts["inputs-matched-files"] += int(want == got)
        counts["inputs-matched-image-files"] += int(bool(want) and want == got)
        counts["inputs-expected"] += want.total()
        counts["inputs-matched"] += (want & got).total()
        for key, n in want.items():
            counts["inputs-pin-" + key[-2]] += n
        if want != got:
            missing, extra = want - got, got - want
            counts["inputs-missing"] += missing.total()
            counts["inputs-extra"] += extra.total()
            residue.append({"file": file, "missing": list(missing.items()), "extra": list(extra.items())})
    return counts, residue


def run(base, cli, positions, docker):
    spec = importlib.util.spec_from_file_location("native_g3", Path(__file__).with_name("native-g3.py"))
    native = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(native)
    all_objects = json.loads((base / "native-tree-objects.json").read_bytes())
    refused = {(entry["subject"], entry["file"]) for entry in json.loads((base / "native-refusals.json").read_bytes())}
    parts = oracle_parts({img["image"] for obj in all_objects for img in obj["images"]}, docker)
    pooled = Counter()
    residue = []
    for i, pin in enumerate(json.loads((base / "pins-with-scopes.json").read_text()), 1):
        native_subject = [obj for obj in all_objects if obj["subject"] == i and obj["images"]]
        field_paths = defaultdict(set)
        for obj in native_subject:
            field_paths[obj["file"]].update(img["field"] for img in obj["images"])
        with tempfile.TemporaryDirectory(prefix="lx21-images-") as scratch:
            root = Path(scratch)
            repo = base / "corpus" / str(i)
            scopes = [Path(scope) for scope in pin.get("scopes", [pin.get("subpath", ".")])]
            files = []
            for file, raw in native.pinned_files(repo, pin["sha"], scopes):
                output = root / file
                output.parent.mkdir(exist_ok=True, parents=True)
                output.write_bytes(raw)
                files.append(file.as_posix())
            queries = [{"Path": str(root / file), "Fields": sorted(fields)} for file, fields in field_paths.items()]
            locations = dict(zip(field_paths, json.loads(subprocess.check_output(
                [positions], input=json.dumps(queries).encode())), strict=True))
            result = subprocess.run([cli, "extract", "-in-process", "-root", root, *files],
                                    stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=120)
            product = json.loads(result.stdout)
            inventory = subprocess.run([cli, "inventory", "-root", root], capture_output=True, timeout=120)
            report = json.loads(inventory.stdout)
            if inventory.returncode and not (
                    inventory.returncode == 1 and report["skipped"] and
                    b"inventory tree read incomplete; see skipped paths" in inventory.stderr):
                inventory.check_returncode()
            (base / f"inventory-{i}.json").write_bytes(inventory.stdout)
        ungraded, inputs = set(), defaultdict(Counter)
        native_expected, projected = Counter(), Counter()
        counts = Counter()
        for obj in native_subject:
            file, owner = obj["file"], obj["owner"]
            if any(marker in value for value in owner.values() for marker in ("$(", "${", "{{")):
                ungraded.add(file)
                counts["native-image-sites-with-templated-owner"] += len(obj["images"])
                continue
            name = row_identity(owner)
            candidates = [row for row in locations[file] if (
                row["Kind"], row["Namespace"], row["Name"], row["APIVersion"]
            ) == (owner["kind"], owner.get("namespace", ""), owner["name"], owner["apiVersion"])]
            if len(candidates) != 1:
                ungraded.add(file)
                counts["native-identity-position-ungraded"] += len(obj["images"])
                continue
            for image in obj["images"]:
                number = candidates[0]["Fields"].get(image["field"])
                if not number:
                    ungraded.add(file)
                    counts["native-image-position-ungraded"] += 1
                    continue
                counts["native-image-sites"] += 1
                fields = parts[image["image"]]
                entity = f"{Path(file).stem}.{name}"
                inputs[file][entity, "image.pin_class", number, image["image"], fields["registry"],
                             fields["repository"], fields["pin_class"], fields["value_class"]] += 1
                for key, value in fields.items():
                    native_expected[file, name, key, value, number] += 1
        for row in product["files"]:
            result = row["result"]
            if not result or result["dialect"] != "kubernetes" or result["skipped"]:
                continue
            owner_of = {sym["key"]: sym["name"] for sym in result["symbols"] if sym["kind"] == "K8sWorkload"}
            for fact in result["facts"]:
                if fact["key"].startswith("image."):
                    if (i, row["path"]) in refused:
                        counts["product-parts-from-native-refusal"] += 1
                        continue
                    projected[row["path"], owner_of.get(fact["entity"], fact["entity"]),
                              fact["key"].removeprefix("image."), fact["value"], fact["line"]] += 1
        counts["matched-parts"] = (native_expected & projected).total()
        miss, extra = native_expected - projected, projected - native_expected
        counts.update({"missing-parts": miss.total(), "extra-parts": extra.total()})
        residue.append({"subject": i, "missing": list(miss.items()), "extra": list(extra.items())})
        file_counts, differences = grade_inventory(files, product["files"], report, inputs,
                                                   {file for subject, file in refused if subject == i}, ungraded)
        counts.update(file_counts)
        (base / f"inventory-residue-{i}.json").write_text(json.dumps(differences, indent=2) + "\n")
        pooled.update(counts)
        print(i, json.dumps(counts, sort_keys=True), flush=True)
    (base / "native-image-residue.json").write_text(json.dumps(residue, indent=2) + "\n")
    print("pooled", json.dumps(pooled, sort_keys=True), flush=True)


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
