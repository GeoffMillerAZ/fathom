#!/usr/bin/env python3
"""Record what packageurl-python prints back for every URL the reader emits.

Run with packageurl-python 0.17.6. --checkouts holds one Git checkout per
subject in subjects.json, named for the subject, at its revision.
"""

import argparse
from collections import Counter
import importlib.metadata
import json
from pathlib import Path
import subprocess

from packageurl import PackageURL

SOURCES = (".go", ".rs", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts")


def output(*args):
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def edges(binary, root):
    paths = [p for p in output("git", "-C", str(root), "ls-files", "-z").split("\0") if p.endswith(SOURCES)]
    for start in range(0, len(paths), 50):
        proc = subprocess.run([binary, "deps", "-root", str(root), *paths[start:start + 50]], capture_output=True)
        if proc.returncode not in (0, 1) or not proc.stdout:
            raise RuntimeError(f"deps exit {proc.returncode}: {proc.stderr.decode()}")
        for file in json.loads(proc.stdout)["files"]:
            yield from file["edges"]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fathom-lang", required=True)
    parser.add_argument("--checkouts", required=True, type=Path)
    args = parser.parse_args()
    assert importlib.metadata.version("packageurl-python") == "0.17.6"
    here = Path(__file__).parent
    urls, withheld = {}, Counter()
    for subject in json.loads((here / "subjects.json").read_bytes()):
        root = args.checkouts / subject["subject"]
        assert output("git", "-C", str(root), "rev-parse", "HEAD").strip() == subject["revision"]
        for edge in edges(args.fathom_lang, root):
            url = edge.get("package_url")
            if edge["resolution"] == "external" and not url:
                withheld[edge["package_withheld"]] += 1
            if url:
                assert edge["version"], edge
                urls.setdefault(url, {"subject": subject["subject"], "to": edge["to"], "version": edge["version"],
                                      "url": url, "printed": PackageURL.from_string(url).to_string()})
    rows = [urls[url] for url in sorted(urls)]
    body = ",\n".join("    " + json.dumps(row) for row in rows)
    (here / "record.json").write_text(
        f'{{\n  "parser": "packageurl-python 0.17.6",\n  "urls": [\n{body}\n  ]\n}}\n')
    print("distinct", len(rows), dict(sorted(Counter(r["to"].split(":")[0] for r in rows).items())))
    print("changed", sum(r["url"] != r["printed"] for r in rows))
    print("withheld edges", dict(sorted(withheld.items())))


if __name__ == "__main__":
    main()
