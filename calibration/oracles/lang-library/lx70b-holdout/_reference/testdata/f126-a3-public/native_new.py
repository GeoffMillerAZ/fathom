"""Future native-only five-arm runner for each of the two F118 added subjects.

Importing this module or running its public tests never invokes Go. The CLI is
reserved for separate H1 release after HK-18 lands and source binding review.
"""

import argparse
import json
import os
from pathlib import Path
import stat
import subprocess

from campaign_a3 import (BASE, NEW_PINS, OLD_PINS, OLD_CANDIDATE, OLD_MANIFEST_SHA,
                         OLD_ORACLE_BINARY_SHA, OLD_REG_SHA, PLATFORMS, actual_cache_arm,
                         actual_cache_proof, check_cache_proof, checked_registration,
                         digest, exclusive, verify_public_base, verify_registration_commits)
from run_native import check_go_lane, freeze_native, verify_native


def checked_head(root, pin):
    head = subprocess.check_output(("git", "-C", str(root), "rev-parse", "HEAD"), text=True).strip()
    dirty = subprocess.check_output(("git", "-C", str(root), "status", "--porcelain",
                                     "--untracked-files=no"), text=True)
    if head != pin or dirty:
        raise ValueError("subject checkout drifted from registered clean pin")


def arm_job(name, platform, subject, roots, receipt):
    goos, goarch = platform.split("-")
    return {"Root": roots[name]["root"], "Provider": subject["provider"],
            "GOOS": goos, "GOARCH": goarch, "GOROOT": roots[name]["goroot"],
            "GoFlags": "-mod=readonly -p=2", "Cgo": "0", "Receipt": str(receipt)}


def check_oracle_build(stamp_path, binary, old_manifest):
    stamp = json.loads(Path(stamp_path).read_bytes())
    if (digest(binary) != OLD_ORACLE_BINARY_SHA
            or digest(stamp_path) != old_manifest["oracle_build_stamp_sha256"]
            or stamp.get("candidate") != OLD_CANDIDATE
            or stamp.get("binary_sha256") != OLD_ORACLE_BINARY_SHA
            or stamp.get("race") is not True
            or stamp.get("f111_serial_overlay") is not True
            or stamp.get("buildvcs") is not False
            or stamp.get("gowork") != "off"):
        raise ValueError("native oracle differs from sealed historical F111 race build")


def run_added(old_reg_path, old_native_dir, new_reg_path, registration_commits,
              roots_path, cache_path,
              binary, stamp_path, receipt_dir, ledgers):
    verify_public_base()
    if digest(old_reg_path) != OLD_REG_SHA:
        raise ValueError("prior native registration changed")
    old_manifest_path = Path(old_native_dir) / "native-manifest.json"
    if digest(old_manifest_path) != OLD_MANIFEST_SHA:
        raise ValueError("prior native manifest changed")
    verify_native(Path(old_native_dir), Path(old_reg_path))
    old_manifest = json.loads(old_manifest_path.read_bytes())
    old = checked_registration(old_reg_path, OLD_PINS)
    new = checked_registration(new_reg_path, NEW_PINS, allow_fallback=True)
    verify_registration_commits(registration_commits, old_reg_path, new_reg_path)
    rows = old["subjects"] + new["subjects"]
    roots = json.loads(Path(roots_path).read_bytes())
    if set(roots) != {r["subject"] for r in rows}:
        raise ValueError("native roots differ from four registrations")
    checkout_paths = [roots[r["subject"]]["root"] for r in rows]
    check_cache_proof(cache_path, checkout_paths)
    if actual_cache_proof(roots, rows) != json.loads(Path(cache_path).read_bytes()):
        raise ValueError("Go cache environment changed before native preflight")
    check_oracle_build(stamp_path, binary, old_manifest)
    for subject in rows:
        checked_head(roots[subject["subject"]]["root"], subject["pin"])
    receipt_dir = Path(receipt_dir)
    if stat.S_IMODE(receipt_dir.parent.stat().st_mode) != 0o700:
        raise ValueError("native receipt parent must be 0700")
    if receipt_dir.exists():
        if stat.S_IMODE(receipt_dir.stat().st_mode) != 0o700:
            raise ValueError("native receipt root must be 0700")
    else:
        receipt_dir.mkdir(mode=0o700)
    counts = {}
    for subject in new["subjects"]:
        name = subject["subject"]
        seen = set()
        for platform in PLATFORMS:
            stem = f"{name}-{platform}"
            receipt = receipt_dir / f"{stem}.json"
            jobfile = receipt_dir / f"{stem}.job.json"
            exitfile = receipt_dir / f"{stem}.exit.json"
            job = arm_job(name, platform, subject, roots, receipt)
            if exitfile.exists():
                if (not receipt.is_file() or not jobfile.is_file()
                        or json.loads(exitfile.read_bytes()) != {"exit": 0}
                        or json.loads(jobfile.read_bytes()) != job):
                    raise ValueError("completed native arm differs; no rerun")
            else:
                if receipt.exists() or jobfile.exists() or (receipt_dir / f"{stem}.log").exists():
                    raise ValueError("partial native arm has no safe replay")
                check_go_lane(ledgers)
                original_cache = json.loads(Path(cache_path).read_bytes())
                current_arm = actual_cache_arm(roots, subject, platform, checkout_paths)
                checkout = str(Path(roots[name]["root"]).resolve())
                if current_arm != original_cache["toolchains"][checkout]["arms"][platform]:
                    raise ValueError("Go cache environment changed between native arms")
                checked_head(roots[name]["root"], subject["pin"])
                exclusive(jobfile, job)
                env = dict(os.environ, FATHOM_LX70B_HOLD_NATIVE_JOB=str(jobfile),
                           GOPROXY="off", GOSUMDB="off", GOWORK="off", GOENV="off",
                           GOTOOLCHAIN="local", GOMAXPROCS="4")
                with (receipt_dir / f"{stem}.log").open("xb") as log:
                    code = subprocess.run((str(binary), "-test.run", "^TestLX70BHoldoutNativeCensus$",
                                           "-test.v", "-test.timeout", "15m"), env=env,
                                          stdout=log, stderr=subprocess.STDOUT, check=False).returncode
                exclusive(exitfile, {"exit": code})
                if code or not receipt.is_file():
                    raise ValueError("native arm failed; no same-arm retry")
            for pair in json.loads(receipt.read_bytes())["Pairs"]:
                seen.add((pair["File"], pair["Import"], pair["Directory"]))
        counts[name] = len(seen)
    manifest = receipt_dir / "native-manifest.json"
    if manifest.exists():
        verify_native(receipt_dir, new_reg_path)
    else:
        freeze_native(receipt_dir, new_reg_path, stamp_path)
    provenance = {"new_registration_sha256": digest(new_reg_path),
                  "new_native_manifest_sha256": digest(manifest),
                  "cache_proof_sha256": digest(cache_path),
                  "oracle_binary_sha256": digest(binary),
                  "oracle_build_stamp_sha256": digest(stamp_path),
                  "prior_native_manifest_sha256": digest(old_manifest_path),
                  "registration_commits_sha256": digest(registration_commits)}
    provenance_path = receipt_dir / "A3-NEW-NATIVE-PROVENANCE.json"
    if provenance_path.exists():
        if json.loads(provenance_path.read_bytes()) != provenance:
            raise ValueError("new native provenance changed")
    else:
        exclusive(provenance_path, provenance)
    return {"gradeable_pairs": counts, "new_native_manifest_sha256": digest(manifest),
            "cache_proof_sha256": digest(cache_path),
            "new_native_provenance_sha256": digest(provenance_path)}


def main():
    os.umask(0o077)
    p = argparse.ArgumentParser()
    for name in ("old_registration", "old_native_dir", "new_registration", "registration_commits",
                 "roots", "cache_proof", "binary", "build_stamp", "receipt_dir", "ledgers"):
        p.add_argument(name, type=Path)
    args = p.parse_args()
    value = run_added(args.old_registration, args.old_native_dir, args.new_registration,
                      args.registration_commits, args.roots,
                      args.cache_proof, args.binary, args.build_stamp, args.receipt_dir, args.ledgers)
    print(json.dumps(value, sort_keys=True))


if __name__ == "__main__":
    main()
