"""Public A3 coordinator. No held input is accessed at import time.

The original LX-70b native and grading predicates remain in the frozen public
instrument. This file binds two two-subject native populations and runs one
four-subject product process, then applies the original pure grade twice.
"""

import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import stat
import subprocess
import sys

BASE = Path(__file__).resolve().parent.parent / "lx70b-holdout-public"
sys.path.insert(0, str(BASE))
from grade import grade as original_grade, PLATFORMS  # noqa: E402
from run_native import verify_native  # noqa: E402

BASE_MANIFEST_SHA = "10b69a3f03bba5446f57437eef60b6808541f6cf8ffa2e8d6e59f95916890935"
OLD_REG_SHA = "7b2b2bf804629ad95a034e540b140b452cb9a3bee5567f9e931059353fa2233e"
OLD_MANIFEST_SHA = "1392f3463160abcf1efcbab833eb49f4f6af9002bcfaa3ec3c051a2d6fc78bbd"
OLD_REG_COMMIT = "a6b595ba8c5e375df7b60a645284530fdc9c864b"
OLD_ORACLE_BINARY_SHA = "32dd1f20c074c6ef0612bb97b1f07075e7fb74ce9bc07fa0d75419b36787e8fb"
OLD_CANDIDATE = "e809e46576f4e790125b8089b9061dfbfcf846ed"
OLD_PINS = {"gopass": "f03c0d2fb69a28746c8ccb2199e9403e3753adc9",
            "sqlc": "a95e91d70ad9e1181253c333a1cfdd75ae4b95a5"}
NEW_PINS = {"syft": "1a72047fd46c72e0a12ee77e24b23d2316753d08",
            "kwok": "156033d7df7ea0e09cea82b715fe566ea68aeeb4"}
FALLBACK = {"ko": "e388f65a1f036f19703b8aff13e1aa5521bc6988"}
TAGS = {"gopass": "v1.17.5", "sqlc": "v1.31.1", "syft": "v1.57.2",
        "kwok": "v0.8.0", "ko": "v0.19.1"}
PAIR_FLOOR = 300


def digest(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def verify_public_base():
    manifest = BASE / "PUBLIC-SOURCES.sha256"
    if digest(manifest) != BASE_MANIFEST_SHA:
        raise ValueError("original LX-70b public source manifest changed")
    for line in manifest.read_text().splitlines():
        expected, name = line.split("  ", 1)
        if digest(BASE / name) != expected:
            raise ValueError("original LX-70b public source differs")


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":")).encode() + b"\n"


def exclusive(path, value):
    fd = os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "wb") as out:
        out.write(canonical(value))


def private_root(root):
    root = Path(root).resolve()
    if stat.S_IMODE(root.stat().st_mode) != 0o700:
        raise ValueError("custody root must be 0700")
    return root


def checked_registration(path, expected, *, allow_fallback=False):
    reg = json.loads(Path(path).read_bytes())
    rows = reg["subjects"]
    names = [r["subject"] for r in rows]
    if len(rows) != 2 or len(set(names)) != 2:
        raise ValueError("registration must have two distinct subjects")
    expected_names = set(expected)
    if allow_fallback and set(names) != expected_names:
        if len(set(names) & expected_names) != 1 or set(names) - expected_names != set(FALLBACK):
            raise ValueError("unregistered fallback population")
        replaced = next(iter(expected_names - set(names)))
        fallback = reg.get("fallback")
        if (not isinstance(fallback, dict) or set(fallback) != {"replaced", "reason"}
                or fallback["replaced"] != replaced
                or fallback["reason"] not in ("pin-unresolved", "no-provider")):
            raise ValueError("fallback lacks registered failure cause")
    elif set(names) != expected_names:
        raise ValueError("registered subject population changed")
    elif allow_fallback and "fallback" in reg:
        raise ValueError("fallback claim without substitution")
    for row in rows:
        name = row["subject"]
        pin = (expected | (FALLBACK if allow_fallback else {})).get(name)
        if row.get("pin") != pin or not row.get("provider") or row.get("tag") != TAGS[name]:
            raise ValueError("registered pin or provider changed")
    return reg


def distinct_native_pairs(receipt_dir, registration):
    counts = {}
    for row in registration["subjects"]:
        seen = set()
        for platform in PLATFORMS:
            data = json.loads((Path(receipt_dir) / f'{row["subject"]}-{platform}.json').read_bytes())
            for pair in data["Pairs"]:
                seen.add((pair["File"], pair["Import"], pair["Directory"]))
        counts[row["subject"]] = len(seen)
    return counts


def native_chain(old_reg, old_dir, new_reg, new_dir):
    old = checked_registration(old_reg, OLD_PINS)
    new = checked_registration(new_reg, NEW_PINS, allow_fallback=True)
    if set(r["subject"] for r in old["subjects"]) & set(r["subject"] for r in new["subjects"]):
        raise ValueError("new and prior subjects overlap")
    if digest(old_reg) != OLD_REG_SHA or digest(Path(old_dir) / "native-manifest.json") != OLD_MANIFEST_SHA:
        raise ValueError("prior native registration or manifest digest differs")
    old_sha = verify_native(Path(old_dir), Path(old_reg))
    new_sha = verify_native(Path(new_dir), Path(new_reg))
    if (old_sha, new_sha) != (OLD_MANIFEST_SHA, digest(Path(new_dir) / "native-manifest.json")):
        raise ValueError("native manifest verification differs")
    counts = distinct_native_pairs(old_dir, old) | distinct_native_pairs(new_dir, new)
    if len(counts) != 4:
        raise ValueError("four-subject native population required")
    provenance_path = Path(new_dir) / "A3-NEW-NATIVE-PROVENANCE.json"
    provenance = json.loads(provenance_path.read_bytes())
    if (set(provenance) != {"new_registration_sha256", "new_native_manifest_sha256",
                            "cache_proof_sha256", "oracle_binary_sha256", "oracle_build_stamp_sha256",
                            "prior_native_manifest_sha256", "registration_commits_sha256"}
            or provenance["new_registration_sha256"] != digest(new_reg)
            or provenance["new_native_manifest_sha256"] != new_sha
            or provenance["prior_native_manifest_sha256"] != old_sha
            or provenance["oracle_binary_sha256"] != OLD_ORACLE_BINARY_SHA
            or provenance["oracle_build_stamp_sha256"] != json.loads(
                (Path(old_dir) / "native-manifest.json").read_bytes())["oracle_build_stamp_sha256"]
            or any(not isinstance(v, str) or len(v) != 64 for v in provenance.values())):
        raise ValueError("new native provenance does not bind cache and receipts")
    return {"old_registration_sha256": digest(old_reg), "old_native_manifest_sha256": old_sha,
            "new_registration_sha256": digest(new_reg), "new_native_manifest_sha256": new_sha,
            "new_native_provenance_sha256": digest(provenance_path),
            "new_native_cache_proof_sha256": provenance["cache_proof_sha256"],
            "new_native_registration_commits_sha256": provenance["registration_commits_sha256"],
            "native_gradeable_pairs": counts, "pooled_native_gradeable_pairs": sum(counts.values())}, old, new


def cache_paths(values, subject_roots):
    """Validate resolved go env output; no Go process is invoked here."""
    if any(not Path(p).is_absolute() for p in subject_roots):
        raise ValueError("checkout root is not absolute")
    roots = [Path(p).resolve() for p in subject_roots]
    if len(roots) != 4:
        raise ValueError("four absolute checkout roots required")
    checked = {}
    for key in ("GOMODCACHE", "GOCACHE", "GOPATH"):
        raw = values.get(key)
        if not isinstance(raw, str) or not raw or raw == "off":
            raise ValueError("cache provenance unavailable")
        components = raw.split(os.pathsep) if key == "GOPATH" else [raw]
        resolved = []
        for item in components:
            if not Path(item).is_absolute():
                raise ValueError("cache path is not absolute")
            path = Path(item).resolve()
            if any(path == root or path.is_relative_to(root) for root in roots):
                raise ValueError("Go cache lies under subject checkout")
            resolved.append(str(path))
        checked[key] = resolved
    return checked


def check_cache_proof(path, roots):
    proof = json.loads(Path(path).read_bytes())
    if set(proof) != {"subject_roots", "toolchains"}:
        raise ValueError("incomplete cache provenance receipt")
    expected = [str(Path(p).resolve()) for p in roots]
    if proof["subject_roots"] != expected or set(proof["toolchains"]) != set(expected):
        raise ValueError("cache provenance population differs from current roots")
    for checkout, row in proof["toolchains"].items():
        if set(row) != {"go_binary_sha256", "arms"} or set(row["arms"]) != set(PLATFORMS):
            raise ValueError("incomplete per-toolchain cache provenance")
        for arm in row["arms"].values():
            if set(arm) != {"go_env", "resolved"} or arm["resolved"] != cache_paths(arm["go_env"], roots):
                raise ValueError("cache provenance differs from current roots")
        if not isinstance(row["go_binary_sha256"], str) or len(row["go_binary_sha256"]) != 64:
            raise ValueError("Go binary provenance absent")
    return digest(path)


def actual_cache_proof(roots, rows):
    """Future operator action: resolve the exact Go environments before arms.

    This function is never called during public synthetic preparation unless
    its subprocess is mocked. It reads no subject source.
    """
    paths = [roots[r["subject"]]["root"] for r in rows]
    checked = {"subject_roots": [str(Path(p).resolve()) for p in paths], "toolchains": {}}
    for row in rows:
        checkout = str(Path(roots[row["subject"]]["root"]).resolve())
        go_binary = Path(roots[row["subject"]]["goroot"]) / "bin/go"
        if not go_binary.is_file():
            raise ValueError("subject Go toolchain missing")
        arms = {}
        for platform in PLATFORMS:
            arms[platform] = actual_cache_arm(roots, row, platform, paths)
        checked["toolchains"][checkout] = {"go_binary_sha256": digest(go_binary), "arms": arms}
    return checked


def actual_cache_arm(roots, row, platform, all_checkout_paths):
    name = row["subject"]
    checkout = str(Path(roots[name]["root"]).resolve())
    go_binary = Path(roots[name]["goroot"]) / "bin/go"
    goos, goarch = platform.split("-")
    env = dict(os.environ, GOROOT=roots[name]["goroot"], GOWORK="off", GOENV="off",
               GOTOOLCHAIN="local", GOFLAGS="-mod=readonly -p=2", GOOS=goos, GOARCH=goarch,
               CGO_ENABLED="0", GOPROXY="off", GOSUMDB="off", GOMAXPROCS="4")
    data = subprocess.check_output((str(go_binary), "env", "-json", "GOMODCACHE", "GOCACHE", "GOPATH"),
                                   env=env, cwd=checkout)
    values = json.loads(data)
    return {"go_env": values, "resolved": cache_paths(values, all_checkout_paths)}


def verify_registration_commits(path, old_path, new_path):
    """Both metadata records must be committed before product exposure."""
    proof = json.loads(Path(path).read_bytes())
    if set(proof) != {"old", "new"}:
        raise ValueError("registration commit proof incomplete")
    for part, registered in (("old", old_path), ("new", new_path)):
        row = proof[part]
        if set(row) != {"repo", "commit", "blob_path"} or row["blob_path"] != "registration.json":
            raise ValueError("registration commit proof malformed")
        if part == "old" and row["commit"] != OLD_REG_COMMIT:
            raise ValueError("prior registration commit changed")
        content = subprocess.check_output(("git", "-C", row["repo"], "show",
                                           f'{row["commit"]}:{row["blob_path"]}'))
        if hashlib.sha256(content).hexdigest() != digest(registered):
            raise ValueError("registration differs from committed metadata")
    return digest(path)


def combine_grades(old_reg, old_native, new_reg, new_native, product):
    """Original pure predicate twice; one pooled F113-R7 verdict."""
    rows = product["Subjects"]
    names = [r["Name"] for r in rows]
    expected = {r["subject"] for r in old_reg["subjects"] + new_reg["subjects"]}
    if len(rows) != 4 or len(set(names)) != 4 or set(names) != expected:
        raise ValueError("product must contain every subject exactly once")
    by_name = {r["Name"]: r for r in rows}
    aggregates = []
    cases = []
    for reg, native in ((old_reg, old_native), (new_reg, new_native)):
        product_part = {"Subjects": [by_name[r["subject"]] for r in reg["subjects"]]}
        agg, part_cases = original_grade(reg, native, product_part)
        aggregates.append(agg)
        cases.extend(part_cases)
    issues = Counter()
    for agg in aggregates:
        issues.update(agg["issues"])
    graded = sum(a["graded"] for a in aggregates)
    different = sum(a["different"] for a in aggregates)
    verdict = ("MISS" if issues.get("different-name-set") else "INVALID") if issues else (
        "INCONCLUSIVE" if graded < PAIR_FLOOR else "PASS")
    combined = {"verdict": verdict, "graded": graded, "different": different,
                "admitted": sum(a["admitted"] for a in aggregates),
                "raw_importing_pairs": sum(a["raw_importing_pairs"] for a in aggregates),
                "public_graded": sum(a["public_graded"] for a in aggregates),
                "native_gradeable_pairs": sum(a["subjects"][s]["native_gradeable_pairs"]
                                               for a in aggregates for s in a["subjects"]),
                "issues": dict(sorted(issues.items())),
                "subjects": {s: a["subjects"][s] for a in aggregates for s in a["subjects"]},
                "unit": aggregates[0]["unit"]}
    ledger = [{"issue": name, "count": count} for name, count in sorted(issues.items())]
    if Counter({r["issue"]: r["count"] for r in ledger}) != issues:
        raise ValueError("issue ledger does not conserve")
    return combined, cases, ledger


def load_native_by_subject(receipt_dir, registration):
    return {row["subject"]: {platform: json.loads((Path(receipt_dir) / f'{row["subject"]}-{platform}.json').read_bytes())
                             for platform in PLATFORMS} for row in registration["subjects"]}


def invoke_one_product(root, plan_path, binary, job, ledgers):
    """Write the exclusive marker before exactly one binary invocation."""
    from run_native import check_go_lane
    check_go_lane(ledgers)
    jobfile = root / "A3-PRODUCT-JOB.json"
    marker = root / "A3-ONE-SHOT.json"
    exclusive(jobfile, job)
    exclusive(marker, {"plan_sha256": digest(plan_path), "job_sha256": digest(jobfile),
                       "binary_sha256": digest(binary)})
    env = os.environ.copy()
    env.update(FATHOM_LX70B_HOLD_PRODUCT_JOB=str(jobfile),
               GOWORK="off", GOENV="off", GOTOOLCHAIN="local", GOMAXPROCS="4")
    with (root / "A3-PRODUCT.log").open("xb") as log:
        status = subprocess.run((str(binary), "-test.run", "^TestLX70BHoldoutProductCapture$",
                                 "-test.v", "-test.timeout", "30m"), env=env,
                                stdout=log, stderr=subprocess.STDOUT, check=False).returncode
    receipt = root / "A3-PRODUCT.json"
    exclusive(root / "A3-PRODUCT-EXIT.json", {"exit": status,
              "receipt_sha256": digest(receipt) if receipt.exists() else None,
              "marker_sha256": digest(marker)})
    if status or not receipt.exists():
        raise ValueError("one-shot product process failed")
    return {"exit": status, "marker_sha256": digest(marker)}


def check_product_custody(root, plan):
    plan_path = root / "A3-PLAN.json"
    exit_receipt = json.loads((root / "A3-PRODUCT-EXIT.json").read_bytes())
    marker = json.loads((root / "A3-ONE-SHOT.json").read_bytes())
    if (marker["plan_sha256"] != digest(plan_path)
            or marker["job_sha256"] != digest(root / "A3-PRODUCT-JOB.json")
            or marker["binary_sha256"] != plan["product_binary_sha256"]
            or exit_receipt["marker_sha256"] != digest(root / "A3-ONE-SHOT.json")
            or exit_receipt["exit"] != 0
            or exit_receipt["receipt_sha256"] != digest(root / "A3-PRODUCT.json")):
        raise ValueError("product receipt differs from one-shot marker")


def main():
    os.umask(0o077)
    verify_public_base()
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="command", required=True)
    for command in ("cache-prove", "preflight", "prepare", "run", "grade"):
        p = sub.add_parser(command)
        names = (("old_reg", "new_reg", "roots", "custody") if command == "cache-prove"
                 else ("old_reg", "old_dir", "new_reg", "new_dir", "roots", "custody"))
        for name in names:
            p.add_argument(name, type=Path)
        if command in ("prepare", "run"):
            p.add_argument("product_binary", type=Path)
            p.add_argument("product_stamp", type=Path)
            p.add_argument("release", type=Path)
            p.add_argument("source_archive", type=Path)
            p.add_argument("--release-sha256", required=True)
        if command == "run":
            p.add_argument("--ledgers", type=Path, required=True)
    args = ap.parse_args()
    root = private_root(args.custody)
    old = checked_registration(args.old_reg, OLD_PINS)
    new = checked_registration(args.new_reg, NEW_PINS, allow_fallback=True)
    roots = json.loads(args.roots.read_bytes())
    all_rows = old["subjects"] + new["subjects"]
    if set(roots) != {r["subject"] for r in all_rows}:
        raise ValueError("roots and four registered subjects differ")
    root_paths = [roots[r["subject"]]["root"] for r in all_rows]
    if args.command == "cache-prove":
        exclusive(root / "A3-CACHE-PROOF.json", actual_cache_proof(roots, all_rows))
        print(json.dumps({"cache_proof_sha256": digest(root / "A3-CACHE-PROOF.json")}))
        return
    chain, old, new = native_chain(args.old_reg, args.old_dir, args.new_reg, args.new_dir)
    cache_sha = check_cache_proof(root / "A3-CACHE-PROOF.json", root_paths)
    if chain["new_native_cache_proof_sha256"] != cache_sha:
        raise ValueError("new native arms used another cache proof")
    if chain["new_native_registration_commits_sha256"] != digest(root / "A3-REGISTRATION-COMMITS.json"):
        raise ValueError("new native arms used another registration commit proof")
    if args.command == "preflight":
        print(json.dumps({"counts": chain["native_gradeable_pairs"],
                          "pooled": chain["pooled_native_gradeable_pairs"],
                          "floor_met": chain["pooled_native_gradeable_pairs"] >= PAIR_FLOOR,
                          "old_manifest_sha256": chain["old_native_manifest_sha256"],
                          "new_manifest_sha256": chain["new_native_manifest_sha256"]}, sort_keys=True))
        return
    if chain["pooled_native_gradeable_pairs"] < PAIR_FLOOR:
        raise ValueError("pooled native supply below fixed F113 floor")
    if args.command in ("prepare", "run"):
        if actual_cache_proof(roots, all_rows) != json.loads((root / "A3-CACHE-PROOF.json").read_bytes()):
            raise ValueError("Go cache environment changed since native preflight")
        commit_sha = verify_registration_commits(root / "A3-REGISTRATION-COMMITS.json",
                                                  args.old_reg, args.new_reg)
        if digest(args.release) != args.release_sha256:
            raise ValueError("release differs from reviewed public digest")
        release = json.loads(args.release.read_bytes())
        stamp = json.loads(args.product_stamp.read_bytes())
        if (set(release) != {"candidate", "tree", "archive_sha256", "product_overlay_sha256",
                            "typedload_sha256"}
                or digest(Path(__file__).with_name("product_capture_a3_test.go")) != release["product_overlay_sha256"]
                or digest(args.source_archive) != release["archive_sha256"]
                or stamp.get("candidate") != release["candidate"]
                or stamp.get("tree") != release["tree"]
                or stamp.get("archive_sha256") != release["archive_sha256"]
                or stamp.get("product_overlay_sha256") != release["product_overlay_sha256"]
                or stamp.get("typedload_sha256") != release["typedload_sha256"]
                or stamp.get("hk18_on_main") is not True
                or stamp.get("f111_serial_overlay") is not False
                or stamp.get("binary_sha256") != digest(args.product_binary)
                or stamp.get("race") is not True or stamp.get("buildvcs") is not False
                or stamp.get("gowork") != "off"):
            raise ValueError("product source/build release binding differs")
    if args.command == "prepare":
        plan = {"chain": chain, "cache_proof_sha256": cache_sha,
                "registration_commits_sha256": commit_sha,
                "roots_sha256": digest(args.roots), "release_sha256": digest(args.release),
                "source_archive_sha256": digest(args.source_archive),
                "product_binary_sha256": digest(args.product_binary),
                "product_stamp_sha256": digest(args.product_stamp),
                "coordinator_sha256": digest(__file__), "original_grade_sha256": digest(BASE / "grade.py"),
                "registration_old_sha256": digest(args.old_reg), "registration_new_sha256": digest(args.new_reg)}
        exclusive(root / "A3-PLAN.json", plan)
        print(json.dumps({"pooled_native_gradeable_pairs": chain["pooled_native_gradeable_pairs"],
                          "plan_sha256": digest(root / "A3-PLAN.json")}, sort_keys=True))
        return
    plan_path = root / "A3-PLAN.json"
    plan = json.loads(plan_path.read_bytes())
    if (plan["chain"] != chain or plan["cache_proof_sha256"] != cache_sha
            or plan["registration_commits_sha256"] != digest(root / "A3-REGISTRATION-COMMITS.json")
            or plan["roots_sha256"] != digest(args.roots)
            or plan["coordinator_sha256"] != digest(__file__)
            or plan["original_grade_sha256"] != digest(BASE / "grade.py")
            or plan["registration_old_sha256"] != digest(args.old_reg)
            or plan["registration_new_sha256"] != digest(args.new_reg)):
        raise ValueError("stale four-subject plan")
    if args.command == "run":
        if (plan["release_sha256"] != digest(args.release)
                or plan["source_archive_sha256"] != digest(args.source_archive)
                or plan["product_binary_sha256"] != digest(args.product_binary)
                or plan["product_stamp_sha256"] != digest(args.product_stamp)):
            raise ValueError("product binding differs from plan")
        job = {"Subjects": [{"Name": r["subject"], "Root": roots[r["subject"]]["root"],
                              "Provider": r["provider"]} for r in all_rows],
               "Receipt": str(root / "A3-PRODUCT.json")}
        print(json.dumps(invoke_one_product(root, plan_path, args.product_binary, job, args.ledgers)))
        return
    check_product_custody(root, plan)
    old_native = load_native_by_subject(args.old_dir, old)
    new_native = load_native_by_subject(args.new_dir, new)
    product = json.loads((root / "A3-PRODUCT.json").read_bytes())
    aggregate, cases, ledger = combine_grades(old, old_native, new, new_native, product)
    if (root / "A3-GRADE.json").exists() or (root / "A3-CASES.json").exists():
        raise ValueError("grade already exists")
    exclusive(root / "A3-CASES.json", cases)
    aggregate["custody"] = {"plan_sha256": digest(plan_path), "marker_sha256": digest(root / "A3-ONE-SHOT.json"),
                            "product_sha256": digest(root / "A3-PRODUCT.json"),
                            "cases_sha256": digest(root / "A3-CASES.json")}
    aggregate["issue_ledger"] = ledger
    exclusive(root / "A3-GRADE.json", aggregate)
    print(json.dumps({"verdict": aggregate["verdict"], "graded": aggregate["graded"],
                      "different": aggregate["different"], "issues": aggregate["issues"],
                      "grade_sha256": digest(root / "A3-GRADE.json")}, sort_keys=True))


if __name__ == "__main__":
    main()
