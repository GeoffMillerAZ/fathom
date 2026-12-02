#!/usr/bin/env python3
"""Compare every pinned YAML wire to r4, applying only T24 image withholding."""

import json
from pathlib import Path
import subprocess
import sys

from compare import image_fields, json_document


def read(binary, root, names, values):
    flags = ["-values"] if values else []
    run = subprocess.run([binary, "resources", "-root", root, *flags, *names],
                         capture_output=True, timeout=180)
    if run.returncode not in (0, 1):
        raise ValueError(f"unexpected resource exit {run.returncode}")
    return run.returncode, json.loads(run.stdout)


def withheld_slots(old_bare, old_values):
    count = 0
    for bare, values in zip(old_bare["files"], old_values["files"], strict=True):
        if bare["error"]:
            continue
        for b, v in zip(bare["result"]["resources"], values["result"]["resources"], strict=True):
            unknown = [(attr["path"].removesuffix("pin_class"), attr["span"]) for attr in v["attrs"]
                       if attr["path"].endswith(".image.pin_class") and attr.get("value") == "unknown"]
            for prefix, span in unknown:
                for out in (b, v):
                    matching = [attr for attr in out["attrs"] if attr["span"] == span and
                                attr["path"].removeprefix(prefix) in image_fields and attr["path"].startswith(prefix)]
                    if len(matching) != len(image_fields):
                        raise ValueError("r4 does not contain six matched slots")
                    for attr in matching:
                        attr["class"] = "unknown"
                        attr.pop("value", None)
                count += 1
    return count


def main():
    r4, candidate, census = map(lambda arg: Path(arg).resolve(strict=True), sys.argv[1:4])
    total = withheld = 0
    for index in range(1, 7):
        root = census / str(index)
        paths = sorted(p for p in root.rglob("*") if p.is_file())
        if any(json_document(path.read_bytes()) for path in paths):
            raise ValueError(f"JSON in pinned YAML subject {index}")
        names = [path.relative_to(root).as_posix() for path in paths]
        total += len(names)
        old_bare, old_values = [read(r4, root, names, values) for values in (False, True)]
        withheld += withheld_slots(old_bare[1], old_values[1])
        for old, values in [(old_bare, False), (old_values, True)]:
            observed = read(candidate, root, names, values)
            if old != observed:
                differences = [a["path"] for a, b in zip(old[1]["files"], observed[1]["files"], strict=True) if a != b]
                raise ValueError(f"subject {index} values={values} differs: {differences}")
    if total != 527 or not withheld:
        raise ValueError("unexpected wire comparison population")
    print(f"{total}/527 YAML files match r4 in both modes after applying six empty slots at {withheld} refused image sites")


if __name__ == "__main__":
    main()
