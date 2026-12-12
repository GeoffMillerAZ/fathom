import argparse
import concurrent.futures
import csv
import json
import os
from pathlib import Path
import shutil
import subprocess

ROOT = Path(__file__).resolve().parent
FLOOR = 45 * 1024**3
ENV = {**os.environ, "GIT_TERMINAL_PROMPT": "0", "GIT_CONFIG_GLOBAL": "/dev/null",
       "GIT_CONFIG_NOSYSTEM": "1", "GIT_NO_LAZY_FETCH": "1"}

def git(repository, *args, timeout=300, check=True):
    return subprocess.run(
        ["git", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-C", str(repository), *args],
        env=ENV, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout, check=check,
    )

def disk_check():
    free = shutil.disk_usage(ROOT).free
    if free < FLOOR:
        raise RuntimeError(f"F202-R6 disk floor: {free // 1024:,} KiB < 45 GiB")
    return free // 1024

def inputs():
    rows = {}
    with (ROOT / "pairs.tsv").open() as stream:
        for name, url, pin, previous, current in csv.reader(
            (line for line in stream if not line.startswith("#")), delimiter="\t"
        ):
            assert name and name.replace(".", "").replace("-", "").isalnum()
            known_url, known_pin, pairs = rows.setdefault(name, (url, pin, []))
            assert (url, pin) == (known_url, known_pin)
            pairs.append((previous, current))
    assert len(rows) == 27 and all(len(v[2]) == 40 for v in rows.values())
    return rows

def acquire(name, url, pin):
    receipt = ROOT / "fetch" / f"{name}.json"
    if receipt.exists() and "peeled_commit" in json.loads(receipt.read_text()):
        return
    free = disk_check()
    repo = ROOT / "repos" / name
    repo.mkdir(exist_ok=True)
    git(repo, "init", "--bare")
    if not git(repo, "remote", "get-url", "origin", check=False).returncode:
        assert git(repo, "remote", "get-url", "origin").stdout.decode().strip() == url
    else:
        git(repo, "remote", "add", "origin", url)
    args = ["fetch", "--no-tags", "--no-recurse-submodules", "--depth=2400",
            "--filter=blob:none", "origin", f"{pin}:refs/g7/pin"]
    local_objects = os.environ.get("LX42_FATHOM_OBJECTS") if name == "fathom" else None
    if local_objects:
        # Read the exact existing identity without changing the integration repo.
        alternates = repo / "objects/info/alternates"
        objects = Path(local_objects).resolve(strict=True)
        assert objects.is_dir()
        alternates.write_text(str(objects) + "\n")
        git(repo, "update-ref", "refs/g7/pin", pin)
        args = ["update-ref", "refs/g7/pin", pin]
        stderr = ""
    else:
        git(repo, "config", "remote.origin.promisor", "true")
        git(repo, "config", "remote.origin.partialclonefilter", "blob:none")
        result = git(repo, *args, check=False)
        if result.returncode:
            raise RuntimeError(result.stderr.decode(errors="replace"))
        stderr = result.stderr.decode(errors="replace")
        if "filtering not recognized" in stderr:
            raise RuntimeError(f"{name}: remote ignored the blob filter")
    assert git(repo, "rev-parse", "refs/g7/pin").stdout.decode().strip() == pin
    peeled = git(repo, "rev-parse", pin + "^{commit}").stdout.decode().strip()
    after = disk_check()
    data = {"repository": name, "url": url, "pin": pin, "command": args,
            "stdout": pin, "peeled_commit": peeled, "stderr": stderr, "free_before_kib": free, "free_after_kib": after}
    receipt.write_text(json.dumps(data, sort_keys=True) + "\n")
    print(f"{name}: {pin[:12]} ready, free {after:,} KiB", flush=True)

if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("subject", nargs="*")
    opt = parser.parse_args()
    for name in ("fetch", "repos"):
        (ROOT / name).mkdir(exist_ok=True)
    sources = inputs()
    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as executor:
        workloads = {executor.submit(acquire, name, url, pin): name
                     for name, (url, pin, _) in sources.items()
                     if not opt.subject or name in opt.subject}
        for future in concurrent.futures.as_completed(workloads):
            try:
                future.result()
            except Exception as problem:
                print(f"{workloads[future]}: {problem}", flush=True)
                for pending in workloads:
                    pending.cancel()
                raise
