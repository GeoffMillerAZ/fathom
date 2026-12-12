from acquire import ROOT, disk_check, inputs
from concurrent.futures import ThreadPoolExecutor, as_completed
import json
import subprocess
import sys

names = list(inputs())
disk_check()
def run(name):
    return subprocess.run(["python3", "count.py", *sys.argv[1:], name], check=False).returncode
with ThreadPoolExecutor(max_workers=2) as pool:
    pending = {pool.submit(run, name): name for name in names}
    for result in as_completed(pending):
        if result.result():
            for future in pending:
                future.cancel()
            raise SystemExit(f"Count failed on {pending[result]}")
if "--control" in sys.argv:
    controls = [json.loads((ROOT / "controls" / f"{name}.json").read_text()) for name in names]
    assert sum(c["strata"]["all"]["pairs"] for c in controls) == 1080
    assert sum(c["strata"]["all"]["renames"] for c in controls) == 10
    assert sum(c["strata"]["proxy"]["pairs"] for c in controls) == 960
    assert sum(c["strata"]["proxy"]["renames"] for c in controls) == 1
    assert sum(c["strata"]["proxy"]["groups"] for c in controls) == 0
    print("Registered baseline control: 1080, 10, 960, C3=1, C4=0", flush=True)
