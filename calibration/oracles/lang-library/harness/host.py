"""Read local headroom before leasing additional native workers.

The gate lease is advisory here. Heavy commands still take the full lease.
A missing platform reader or kernel signal never authorizes another job.
"""

import fcntl
import os
import re
import shutil
import subprocess
import sys
import time
from decimal import Decimal
from pathlib import Path

from pressure import Capacity, Sample, admit


def darwin(stats, swap):
    size = re.search(rb"\(page size of (\d+) bytes\)", stats)
    pages = re.search(rb"^Pages free:\s+(\d+)\.$", stats, re.M)
    values = re.fullmatch(
        rb"total\s*=\s*\d+\.\d+M\s+used\s*=\s*(\d+\.\d+)M\s+free\s*=\s*\d+\.\d+M(?:\s+\(encrypted\))?\s*\n1\n",
        swap,
    )
    if not (size and pages and values):
        raise ValueError("missing readings or non-normal memory pressure")
    return int(size[1]) * int(pages[1]) // (1 << 20), int(Decimal(values[1].decode()) * (1 << 20))


def memory():
    if sys.platform != "darwin":
        raise ValueError("no verified memory reader for this host")

    def command(*args):
        return subprocess.check_output(args, timeout=2, env={"LC_ALL": "C"}, stderr=subprocess.PIPE)

    return darwin(
        command("/usr/bin/vm_stat"),
        command("/usr/sbin/sysctl", "-n", "vm.swapusage", "kern.memorystatus_vm_pressure_level"),
    )


def busy(path):
    # A holder-file can outlive the holder. Probe the actual gate once without waiting.
    with path.open("rb") as stream:
        try:
            fcntl.flock(stream, fcntl.LOCK_SH | fcntl.LOCK_NB)
        except BlockingIOError:
            return True
    return False


def free(path):
    return shutil.disk_usage(path).free // (1 << 20)


def resource_limit(work, lane, series=(), *, scope=None, sleep=time.sleep, record=None):
    try:
        start = int(time.time())
        before, swap = memory()
        sleep(1)
        after, current = memory()
        system = Path("/")
        scratch = free(work)
        root = free(system)
        if system.stat().st_dev == work.stat().st_dev:
            # The two budgets draw on the same volume.
            scratch -= lane.reserve_system + lane.maximum * lane.system_per_job
        path = Path(os.environ.get("FATHOM_GATE_LOCK", Path.home() / ".fathom/locks/gate.lock"))
        s = Sample(
            start,
            os.cpu_count(),
            os.getloadavg()[0],
            min(before, after),
            (max(0, current - swap) + (1 << 20) - 1) // (1 << 20),
            scratch,
            root,
            busy(path),
        )
        if record is not None:
            record(s)
        return admit(s, lane, int(time.time()), series, scope=scope)
    except (OSError, subprocess.SubprocessError, ValueError) as exc:
        return Capacity(0, "unavailable measurements: " + str(exc))
