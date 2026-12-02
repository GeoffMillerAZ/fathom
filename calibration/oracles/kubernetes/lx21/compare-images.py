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
        native_expected, projected = Counter(), Counter()
        counts = Counter()
        for obj in native_subject:
            file, owner = obj["file"], obj["owner"]
            if any(marker in value for value in owner.values() for marker in ("$(", "${", "{{")):
                counts["native-image-sites-with-templated-owner"] += len(obj["images"])
                continue
            name = row_identity(owner)
            candidates = [row for row in locations[file] if (
                row["Kind"], row["Namespace"], row["Name"], row["APIVersion"]
            ) == (owner["kind"], owner.get("namespace", ""), owner["name"], owner["apiVersion"])]
            if len(candidates) != 1:
                counts["native-identity-position-ungraded"] += len(obj["images"])
                continue
            for image in obj["images"]:
                number = candidates[0]["Fields"].get(image["field"])
                if not number:
                    counts["native-image-position-ungraded"] += 1
                    continue
                counts["native-image-sites"] += 1
                for key, value in parts[image["image"]].items():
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
        pooled.update(counts)
        print(i, json.dumps(counts, sort_keys=True), flush=True)
    (base / "native-image-residue.json").write_text(json.dumps(residue, indent=2) + "\n")
    print("pooled", json.dumps(pooled, sort_keys=True), flush=True)


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))
