"""Offline F113 comparison of sealed native truth and one product capture.

The CLI emits aggregate JSON only. Every divergent file/package unit is
written exclusively to a private mode-0600 case file.
"""

import argparse
from collections import Counter, defaultdict
from hashlib import sha256
import json
import os
from pathlib import Path
from run_native import verify_native

PLATFORMS = ("darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64", "windows-amd64")
ADMITTED = frozenset(("qualified", "side-effect"))


def pair_key(row):
    return row["File"], row["Import"], row["Directory"]


def wire(row, canonical, go_name):
    if canonical in row:
        return row[canonical]
    return row[go_name]


def grade(registration, native_by_subject, product):
    registered = {row["subject"]: row for row in registration["subjects"]}
    observed = {row["Name"]: row for row in product["Subjects"]}
    issues = Counter()
    cases = []
    if len(registered) != 2 or set(registered) != set(observed):
        raise ValueError("product subjects differ from frozen registration")
    subjects = {}
    for name in sorted(registered):
        row = observed[name]
        if row["Provider"] != registered[name]["provider"]:
            raise ValueError("provider differs from frozen registration")
        if row.get("Error"):
            issues["product-capture-error"] += 1
        withheld = row.get("Withheld", "")
        if withheld and row.get("Published"):
            issues["withheld-published-names"] += 1
        if not withheld and row.get("Published") != row.get("Observed"):
            issues["published-observer-differs"] += 1
            cases.append({"subject": name, "issue": "published-observer-differs",
                          "published": row.get("Published"), "observed": row.get("Observed")})
        pairs = {}
        classes = Counter()
        for pair in row["Pairs"]:
            key = pair_key(pair)
            if key in pairs:
                raise ValueError("duplicate product file/package pair")
            pairs[key] = pair
            classes[pair["Class"]] += 1
        admitted = {key: value for key, value in pairs.items() if value["Class"] in ADMITTED}
        # One native result per file/package/variant/arm. An unloaded pair is
        # ungraded, never an agreement. Names are frozen before product runs.
        native = defaultdict(list)
        missing_arms = []
        for platform in PLATFORMS:
            receipt = native_by_subject[name].get(platform)
            if receipt is None:
                missing_arms.append(platform)
                continue
            for pair in receipt["Pairs"]:
                key = pair_key(pair)
                for variant in pair["Variants"]:
                    native[key].append((platform, variant["Package"], tuple(variant["Names"])))
        if missing_arms:
            issues["missing-native-arm"] += len(missing_arms)
        equal = wrong = no_grade = 0
        for key, pair in admitted.items():
            truth = native.get(key, ())
            if not truth:
                no_grade += 1
                continue
            actual = tuple(sorted(pair.get("Names") or ()))
            mismatches = [(arm, variant, names) for arm, variant, names in truth if tuple(sorted(names)) != actual]
            if mismatches:
                wrong += 1
                issues["different-name-set"] += 1
                cases.append({"subject": name, "file": key[0], "import": key[1], "directory": key[2],
                              "product": actual, "native": mismatches})
            else:
                equal += 1
        # Product's package totals must be exactly the observed admitted
        # file/name counts. Keep test-only rows separate from public output.
        by_package = defaultdict(Counter)
        unknown = Counter()
        blanks = Counter()
        for pair in pairs.values():
            if not pair.get("Observed", True):
                continue
            directory = pair["Directory"]
            blanks[directory] += pair.get("Blank", int(pair["Class"] == "side-effect"))
            if pair["Class"] == "qualified":
                for written in set(pair.get("Names") or ()):
                    by_package[directory][written] += 1
            elif pair["Class"] != "side-effect":
                unknown[directory] += 1
        rows = {wire(r, "directory", "Directory"): r for r in row.get("Observed") or ()}
        if len(rows) != len(row.get("Observed") or ()):
            raise ValueError("duplicate package exposure row")
        for directory in set(by_package) | set(unknown) | set(blanks):
            package = rows.get(directory)
            if package is None:
                issues["missing-package-row"] += 1
                continue
            names = {wire(r, "name", "Name"): wire(r, "consumer_files", "ConsumerFiles")
                     for r in wire(package, "written_names", "WrittenNames")}
            if (names != dict(by_package[directory])
                    or wire(package, "unknown_files", "UnknownFiles") != unknown[directory]
                    or wire(package, "side_effect_imports", "SideEffectImports") != blanks[directory]):
                issues["package-aggregate-differs"] += 1
        if set(rows) != set(by_package) | set(unknown) | set(blanks):
            issues["extra-package-row"] += len(set(rows) - (set(by_package) | set(unknown) | set(blanks)))
        subjects[name] = {"raw_importing_pairs": len(pairs), "admitted": len(admitted),
                          "admission_percent": 100 * len(admitted) / len(pairs) if pairs else 0,
                          "graded": equal + wrong, "equal": equal, "different": wrong,
                          "no_native_grade": no_grade, "native_gradeable_pairs": len(native),
                          "refused": dict(sorted((k, v) for k, v in classes.items() if k not in ADMITTED)),
                          "withheld": withheld, "public_graded": 0 if withheld else equal + wrong}
    graded = sum(s["graded"] for s in subjects.values())
    different = sum(s["different"] for s in subjects.values())
    if issues:
        verdict = "MISS" if issues["different-name-set"] else "INVALID"
    elif graded < 300:
        verdict = "INCONCLUSIVE"
    else:
        verdict = "PASS"
    aggregate = {"verdict": verdict, "graded": graded, "different": different,
                 "admitted": sum(s["admitted"] for s in subjects.values()),
                 "raw_importing_pairs": sum(s["raw_importing_pairs"] for s in subjects.values()),
                 "public_graded": sum(s["public_graded"] for s in subjects.values()),
                 "issues": dict(sorted(issues.items())), "subjects": subjects,
                 "unit": "raw product import-decision file/provider-package pairs, including bounded-failure supplements"}
    return aggregate, cases


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("registration", type=Path)
    parser.add_argument("native_dir", type=Path)
    parser.add_argument("product", type=Path)
    parser.add_argument("private_cases", type=Path)
    args = parser.parse_args()
    product_exit = json.loads((args.product.parent / "product.exit.json").read_text())
    product_marker = json.loads((args.product.parent / "product-once.json").read_text())
    if (product_exit["exit"] != 0 or product_exit["receipt_sha256"] != sha256(args.product.read_bytes()).hexdigest()
            or product_marker["registration_sha256"] != sha256(args.registration.read_bytes()).hexdigest()):
        raise SystemExit("product exit or frozen registration receipt differs")
    try:
        if product_marker["native_manifest_sha256"] != verify_native(args.native_dir, args.registration):
            raise ValueError("native manifest differs from product marker")
    except (OSError, ValueError, KeyError, TypeError) as exc:
        raise SystemExit(f"native receipt freeze invalid: {exc}") from exc
    reg = json.loads(args.registration.read_text())
    native = {row["subject"]: {} for row in reg["subjects"]}
    for name in native:
        for platform in PLATFORMS:
            receipt = args.native_dir / f"{name}-{platform}.json"
            if receipt.exists():
                arm_exit = args.native_dir / f"{name}-{platform}.exit.json"
                if json.loads(arm_exit.read_text())["exit"] != 0:
                    raise SystemExit("native arm did not exit zero")
                native[name][platform] = json.loads(receipt.read_text())
    product = json.loads(args.product.read_text())
    aggregate, cases = grade(reg, native, product)
    fd = os.open(args.private_cases, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w") as stream:
        json.dump(cases, stream, indent=2)
        stream.write("\n")
    print(json.dumps(aggregate, indent=2, sort_keys=True))
    raise SystemExit(0 if aggregate["verdict"] == "PASS" else 1)


if __name__ == "__main__":
    main()
