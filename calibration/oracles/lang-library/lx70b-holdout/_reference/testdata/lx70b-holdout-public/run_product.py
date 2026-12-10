"""One-shot product capture after frozen native preflight and separate release."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess

from grade import PLATFORMS
from run_native import check_go_lane, exclusive_json, verify_native


def sha(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("registration", type=Path)
    ap.add_argument("registration_repo", type=Path)
    ap.add_argument("registration_commit")
    ap.add_argument("roots", type=Path)
    ap.add_argument("native_dir", type=Path)
    ap.add_argument("product_binary", type=Path)
    ap.add_argument("product_stamp", type=Path)
    ap.add_argument("output_dir", type=Path)
    ap.add_argument("--ledgers", type=Path, required=True)
    ap.add_argument("--candidate", required=True)
    args = ap.parse_args()
    if args.candidate != "e809e46576f4e790125b8089b9061dfbfcf846ed":
        raise SystemExit("candidate differs from staged F113 candidate")
    stamp = json.loads(args.product_stamp.read_text())
    if (stamp.get("candidate") != args.candidate
            or stamp.get("binary_sha256") != sha(args.product_binary)
            or stamp.get("race") is not True or stamp.get("buildvcs") is not False
            or stamp.get("gowork") != "off"):
        raise SystemExit("product build stamp does not certify exact candidate")
    saved = subprocess.check_output(("git", "-C", str(args.registration_repo),
                                     "show", f"{args.registration_commit}:registration.json"))
    if hashlib.sha256(saved).hexdigest() != sha(args.registration):
        raise SystemExit("registration differs from its pre-product commit")
    reg = json.loads(saved)
    roots = json.loads(args.roots.read_text())
    if len(reg["subjects"]) != 2 or set(roots) != {s["subject"] for s in reg["subjects"]}:
        raise SystemExit("roots differ from frozen subjects")
    try:
        native_manifest_sha = verify_native(args.native_dir, args.registration)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        raise SystemExit(f"native receipt freeze invalid: {exc}") from exc
    gradeable = 0
    for subject in reg["subjects"]:
        seen = set()
        for platform in PLATFORMS:
            stem = f'{subject["subject"]}-{platform}'
            receipt = args.native_dir / f"{stem}.json"
            exit_file = args.native_dir / f"{stem}.exit.json"
            if json.loads(exit_file.read_text())["exit"] != 0:
                raise SystemExit("native arm was not successful")
            for pair in json.loads(receipt.read_text())["Pairs"]:
                seen.add((pair["File"], pair["Import"], pair["Directory"]))
        gradeable += len(seen)
    if gradeable < 300:
        raise SystemExit("native-only preflight below F113 floor; product remains unopened")
    check_go_lane(args.ledgers)
    args.output_dir.mkdir(mode=0o700, parents=True, exist_ok=False)
    receipt = args.output_dir / "product.json"
    job = {"Subjects": [{"Name": s["subject"], "Root": roots[s["subject"]]["root"],
                         "Provider": s["provider"]} for s in reg["subjects"]],
           "Receipt": str(receipt)}
    exclusive_json(args.output_dir / "product.job.json", job)
    exclusive_json(args.output_dir / "product-once.json", {"candidate": args.candidate,
        "registration_commit": args.registration_commit, "registration_sha256": sha(args.registration),
        "binary_sha256": sha(args.product_binary), "native_gradeable_pairs": gradeable,
        "native_manifest_sha256": native_manifest_sha})
    env = os.environ.copy()
    env.update(FATHOM_LX70B_HOLD_PRODUCT_JOB=str(args.output_dir / "product.job.json"),
               GOWORK="off", GOMAXPROCS="4")
    with (args.output_dir / "product.log").open("xb") as log:
        run = subprocess.run((str(args.product_binary), "-test.run", "^TestLX70BHoldoutProductCapture$",
                              "-test.v", "-test.timeout", "15m"), env=env,
                             stdout=log, stderr=subprocess.STDOUT, check=False)
    exclusive_json(args.output_dir / "product.exit.json", {"exit": run.returncode,
                   "receipt_sha256": sha(receipt) if receipt.exists() else None})
    print(json.dumps({"product_exit": run.returncode, "receipt_present": receipt.exists()}))
    if run.returncode != 0 or not receipt.exists():
        raise SystemExit("product failed; no retry")


if __name__ == "__main__":
    main()
