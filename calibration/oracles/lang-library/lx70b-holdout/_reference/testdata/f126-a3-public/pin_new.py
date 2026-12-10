"""Public selector for only the two F118 added subjects.

Uses the exact prior LX-67 round4 tree-metadata provider predicate. A tag
peeling mismatch raises and cannot trigger the sole fallback.
"""

import argparse
import json
import os
from pathlib import Path

from campaign_a3 import NEW_PINS, FALLBACK, verify_public_base
from pin_provider import choose

PRIMARY = (("syft", "v1.57.2", NEW_PINS["syft"]),
           ("kwok", "v0.8.0", NEW_PINS["kwok"]))
FALLBACK_PIN = ("ko", "v0.19.1", FALLBACK["ko"])


def select(repos):
    verify_public_base()
    chosen = []
    fallback = None
    for name, tag, pin in PRIMARY:
        row, reason = choose(repos[name], name, tag, pin)
        if row is None:
            if reason not in ("pin-unresolved", "no-provider") or fallback is not None or repos.get("ko") is None:
                raise ValueError("sole fallback unavailable for registered failure")
            row, fallback_error = choose(repos["ko"], *FALLBACK_PIN)
            if row is None or fallback_error:
                raise ValueError("registered fallback has no provider or unresolved pin")
            fallback = {"replaced": name, "reason": reason}
        chosen.append(row)
    if len({row["subject"] for row in chosen}) != 2:
        raise ValueError("new subject population is not distinct")
    result = {"rule": "F118-R3/R4 + LX-67 round4", "subjects": chosen}
    if fallback is not None:
        result["fallback"] = fallback
    return result


def main():
    os.umask(0o077)
    p = argparse.ArgumentParser()
    p.add_argument("--syft", type=Path, required=True)
    p.add_argument("--kwok", type=Path, required=True)
    p.add_argument("--ko", type=Path)
    p.add_argument("--out", type=Path, required=True)
    a = p.parse_args()
    result = select({"syft": a.syft, "kwok": a.kwok, "ko": a.ko})
    a.out.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    fd = os.open(a.out, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "w") as stream:
        json.dump(result, stream, sort_keys=True, indent=2)
        stream.write("\n")


if __name__ == "__main__":
    main()
