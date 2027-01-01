#!/usr/bin/env python3
"""Record what packageurl-python prints back for every URL the reader emits.

Run with packageurl-python 0.17.6. --checkouts holds one Git checkout per
subject in subjects.json, named for the subject, at its revision.
Pass --fixtures-only to refresh just the separate URL encoding cases.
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


def record_fixtures(here):
    # TestReadPackageURL checks that this set matches the reader's fixture output.
    urls = [
        "pkg:npm/jsonstream@1.3.5",
        "pkg:npm/%40Scope/name@1.0.0",
        "pkg:npm/%40scope/name@1.0.0-rc.1%2Bbuild#lib/x.js",
        "pkg:npm/lodash@4.17.21#fp/map%21",
        "pkg:golang/github.com/a/b/v2@v2.1.0",
        "pkg:golang/github.com/a/b@v2.0.0%2Bincompatible#pkg/sub",
        "pkg:golang/github.com/BurntSushi/toml@v1.0.0",
    ]
    printed = {url: PackageURL.from_string(url).to_string() for url in sorted(urls)}
    record = {"parser": "packageurl-python 0.17.6", "urls": printed}
    (here / "fixtures.json").write_text(json.dumps(record, indent=2) + "\n")
    print("fixtures", len(printed), "changed", sum(k != v for k, v in printed.items()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures-only", action="store_true")
    parser.add_argument("--fathom-lang")
    parser.add_argument("--checkouts", type=Path)
    args = parser.parse_args()
    if importlib.metadata.version("packageurl-python") != "0.17.6":
        parser.error("packageurl-python 0.17.6 is required")
    if not args.fixtures_only and not (args.fathom_lang and args.checkouts):
        parser.error("supply --fathom-lang and --checkouts, or use --fixtures-only")
    here = Path(__file__).parent
    record_fixtures(here)
    if args.fixtures_only:
        return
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
