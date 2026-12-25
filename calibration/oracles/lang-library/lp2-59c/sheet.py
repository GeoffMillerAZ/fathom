"""Make the unlabelled sheet from the sources. usage: python3 -I sheet.py SRC OUT

SRC holds one checkout per subject of subjects.json."""

import collections
import hashlib
import json
import pathlib
import re
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
CAP = 3
K = r"([A-Za-z_]\w*)"
READERS = {
    ".go": [rf'\bos\.(?:Getenv|LookupEnv)\("{K}"\)'],
    ".py": [rf'\benviron\[["\']{K}["\']\](?!\s*=[^=])', rf'\b(?:environ\.get|getenv)\(\s*["\']{K}["\']'],
    ".js": [rf"\bprocess\.env\.{K}\b(?!\s*=[^=])", rf'\bprocess\.env\[["\'`]{K}["\'`]\](?!\s*=[^=])'],
}
for ext in (".ts", ".tsx", ".jsx", ".mjs", ".cjs", ".mts", ".cts"):
    READERS[ext] = READERS[".js"]


def readers(root):
    names = subprocess.run(["git", "-C", str(root), "ls-files"], capture_output=True, text=True, check=True).stdout
    for name in sorted(names.splitlines()):
        ext = pathlib.PurePosixPath(name).suffix
        if ext not in READERS or re.search(r"(^|/)(node_modules|vendor)/", name) or not (root / name).is_file():
            continue
        for i, line in enumerate((root / name).read_text(errors="replace").splitlines(), 1):
            for pattern in READERS[ext]:
                for found in re.finditer(pattern, line):
                    yield found.group(1), name, i


def sheet(src, subject):
    root = src / subject["subject"]
    out = subprocess.run(["ruby", str(HERE / "writers.rb"), str(root)], capture_output=True, text=True, check=True)
    writes, reads = collections.defaultdict(list), collections.defaultdict(set)
    for line in out.stdout.splitlines():
        path, number, key, owner = (line.split("\t") + [""])[:4]
        writes[key].append((path, int(number), owner))
    for key, path, number in readers(root):
        reads[key].add((path, number))
    head = [subject["repository"], subject["revision"]]
    for key in sorted(set(writes) | set(reads)):
        if key not in reads:
            yield head + ["written", key, "", "", "", "", ""], ""
        elif key not in writes:
            yield head + ["read", key, "", "", "", "", ""], ""
        else:
            rows = [(head + ["pair", key, w[0], str(w[1]), r[0], str(r[1]), ""], w[2]) for w in writes[key] for r in reads[key]]
            rows.sort(key=lambda row: hashlib.sha256("\t".join(row[0][:8]).encode()).hexdigest())
            seen = []
            for row in rows:
                if row[0] not in [s[0] for s in seen]:
                    seen.append(row)
            yield from seen[:CAP]


def main(src, out):
    src = pathlib.Path(src).resolve()
    with open(out, "w") as sheet_out:
        for subject in json.loads((HERE / "subjects.json").read_text()):
            for row, owner in sheet(src, subject):
                sheet_out.write("\t".join(row + [owner]) + "\n")


if __name__ == "__main__":
    main(*sys.argv[1:])
