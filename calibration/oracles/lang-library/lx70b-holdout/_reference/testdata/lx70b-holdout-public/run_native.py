"""Run the already-built F111 race oracle serially after separate release.

No module download or product read occurs here. The private roots file maps
registered subject labels to {root, goroot}. Stop at the first failed arm;
there is no retry path.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

PLATFORMS = ("darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64", "windows-amd64")
LANES = ("LANE-god.md", "LANE-cap.md")
EVENT = re.compile(r"\b(PAUSE-GO|RESUME-GO|RELEASE-GO)\b")


def check_go_lane(ledger_dir: Path) -> None:
    for name in LANES:
        events = EVENT.findall((ledger_dir / name).read_text())
        if not events or events[-1] == "PAUSE-GO":
            raise RuntimeError("Go lane has no release after its latest pause")
    output = subprocess.check_output(("ps", "-axo", "comm="), text=True)
    active = sum(Path(line.strip()).name == "go" for line in output.splitlines())
    if active > 2:
        raise RuntimeError("Go concurrency ceiling reached")


def exclusive_json(path: Path, data) -> None:
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w") as stream:
        json.dump(data, stream, indent=2)
        stream.write("\n")


def sha(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def freeze_native(receipt_dir: Path, registration: Path, oracle_stamp: Path) -> Path:
    subjects = json.loads(registration.read_text())["subjects"]
    arms = {}
    for subject in subjects:
        for platform in PLATFORMS:
            stem = f'{subject["subject"]}-{platform}'
            receipt = receipt_dir / f"{stem}.json"
            exit_file = receipt_dir / f"{stem}.exit.json"
            if json.loads(exit_file.read_text())["exit"] != 0:
                raise ValueError(f"native arm failed: {stem}")
            arms[stem] = sha(receipt)
    if len(arms) != 10:
        raise ValueError("expected exactly ten native arms")
    manifest = receipt_dir / "native-manifest.json"
    exclusive_json(manifest, {"registration_sha256": sha(registration),
                              "oracle_build_stamp_sha256": sha(oracle_stamp),
                              "arms": arms})
    return manifest


def verify_native(receipt_dir: Path, registration: Path) -> str:
    manifest = receipt_dir / "native-manifest.json"
    data = json.loads(manifest.read_text())
    subjects = json.loads(registration.read_text())["subjects"]
    expected = {f'{subject["subject"]}-{platform}' for subject in subjects
                for platform in PLATFORMS}
    if (len(subjects) != 2 or len(expected) != 10
            or set(data) != {"registration_sha256", "oracle_build_stamp_sha256", "arms"}
            or data["registration_sha256"] != sha(registration)
            or not isinstance(data["oracle_build_stamp_sha256"], str)
            or len(data["oracle_build_stamp_sha256"]) != 64
            or set(data["arms"]) != expected):
        raise ValueError("native manifest or frozen registration differs")
    for stem, digest in data["arms"].items():
        receipt = receipt_dir / f"{stem}.json"
        exit_file = receipt_dir / f"{stem}.exit.json"
        if (not receipt.is_file() or not exit_file.is_file()
                or json.loads(exit_file.read_text())["exit"] != 0
                or sha(receipt) != digest):
            raise ValueError(f"native receipt differs from frozen manifest: {stem}")
    return sha(manifest)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("registration", type=Path)
    ap.add_argument("roots", type=Path)
    ap.add_argument("oracle_binary", type=Path)
    ap.add_argument("oracle_stamp", type=Path)
    ap.add_argument("receipt_dir", type=Path)
    ap.add_argument("--ledgers", type=Path, required=True)
    args = ap.parse_args()
    stamp = json.loads(args.oracle_stamp.read_text())
    binary_sha = hashlib.sha256(args.oracle_binary.read_bytes()).hexdigest()
    if (stamp.get("candidate") != "e809e46576f4e790125b8089b9061dfbfcf846ed"
            or stamp.get("binary_sha256") != binary_sha or stamp.get("race") is not True
            or stamp.get("f111_serial_overlay") is not True
            or stamp.get("buildvcs") is not False or stamp.get("gowork") != "off"):
        raise SystemExit("oracle build stamp does not certify exact race/serial candidate")
    registration = json.loads(args.registration.read_text())
    roots = json.loads(args.roots.read_text())
    subjects = registration["subjects"]
    if len(subjects) != 2 or set(roots) != {row["subject"] for row in subjects}:
        raise SystemExit("native roots differ from frozen registration")
    args.receipt_dir.mkdir(mode=0o700, parents=True, exist_ok=False)
    summary = {}
    for subject in subjects:
        name = subject["subject"]
        seen = set()
        for platform in PLATFORMS:
            check_go_lane(args.ledgers)
            goos, goarch = platform.split("-")
            stem = f"{name}-{platform}"
            receipt = args.receipt_dir / f"{stem}.json"
            job = {"Root": roots[name]["root"], "Provider": subject["provider"],
                   "GOOS": goos, "GOARCH": goarch, "GOROOT": roots[name]["goroot"],
                   "GoFlags": "-mod=readonly -p=2", "Cgo": "0", "Receipt": str(receipt)}
            jobfile = args.receipt_dir / f"{stem}.job.json"
            exclusive_json(jobfile, job)
            env = os.environ.copy()
            env.update(FATHOM_LX70B_HOLD_NATIVE_JOB=str(jobfile), GOPROXY="off", GOSUMDB="off",
                       GOWORK="off", GOMAXPROCS="4")
            with (args.receipt_dir / f"{stem}.log").open("xb") as log:
                run = subprocess.run((str(args.oracle_binary), "-test.run", "^TestLX70BHoldoutNativeCensus$",
                                      "-test.v", "-test.timeout", "15m"),
                                     env=env, stdout=log, stderr=subprocess.STDOUT, check=False)
            exclusive_json(args.receipt_dir / f"{stem}.exit.json", {"exit": run.returncode})
            if run.returncode != 0 or not receipt.exists():
                raise SystemExit(f"native arm failed: {name} {platform}; no retry")
            result = json.loads(receipt.read_text())
            for pair in result["Pairs"]:
                seen.add((pair["File"], pair["Import"], pair["Directory"]))
        summary[name] = len(seen)
    manifest = freeze_native(args.receipt_dir, args.registration, args.oracle_stamp)
    print(json.dumps({"native_gradeable_importing_pairs": summary,
                      "pooled": sum(summary.values()),
                      "native_manifest_sha256": sha(manifest)}, sort_keys=True))


if __name__ == "__main__":
    main()
