#!/usr/bin/env python3
"""Record BuildKit's file set for every local source a Compose build names.

Run with -I. --oracle is the built calibration/oracles/deps-docker binary and
ruby reads the Compose files. --checkouts holds one clean Git checkout per
subject in subjects.json, named for the subject, at its revision. A subject
with "record": false is counted and not written, because its license does not
let its text be copied here.
"""

import argparse
import json
from pathlib import Path
import posixpath
import re
import subprocess

COMPOSE = re.compile(r"(^|/)(docker-)?compose([.-][^/]*)?\.ya?ml$")


def output(*args):
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def builds(root, tracked):
    """Yield (compose, context, dockerfile) for each build inside the tree."""
    for name in sorted(tracked):
        if not COMPOSE.search(name):
            continue
        doc = json.loads(output("ruby", "-ryaml", "-rjson", "-e",
                                "puts JSON.generate(YAML.load(File.read(ARGV[0])))", str(root / name)))
        if not isinstance(doc, dict):
            continue
        for service in (doc.get("services") or {}).values():
            build = (service or {}).get("build")
            if isinstance(build, str):
                build = {"context": build}
            if not build or build.get("dockerfile_inline"):
                continue
            context, dockerfile = build.get("context", "."), build.get("dockerfile", "Dockerfile")
            if "$" in context + dockerfile or "://" in context:
                continue
            context = posixpath.normpath(posixpath.join(posixpath.dirname(name), context))
            dockerfile = posixpath.normpath(posixpath.join(context, dockerfile))
            if not context.startswith("..") and dockerfile in tracked:
                yield name, context, dockerfile


def blank_comments(text):
    """Blank comment lines, keeping line numbers and parser directives."""
    return "".join(
        "\n" if line.lstrip().startswith("#") and not re.match(r"#\s*(syntax|escape|check)\s*=", line) else line
        for line in text.splitlines(True))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--oracle", required=True)
    parser.add_argument("--checkouts", required=True, type=Path)
    args = parser.parse_args()
    here = Path(__file__).parent
    version = output(args.oracle, "-version").split()
    subjects = []
    for subject in json.loads((here / "subjects.json").read_bytes()):
        root = (args.checkouts / subject["subject"]).resolve()
        assert output("git", "-C", str(root), "rev-parse", "HEAD").strip() == subject["revision"]
        assert not output("git", "-C", str(root), "status", "--porcelain", "--ignored")
        modes = {}
        for entry in output("git", "-C", str(root), "ls-files", "-s", "-z").split("\0"):
            if entry:
                meta, name = entry.split("\t", 1)
                modes[name] = meta.split()[0]
        cases, seen, contexts = [], set(), set()
        for compose, context, dockerfile in builds(root, modes):
            if (context, dockerfile) in seen or modes[dockerfile] not in ("100644", "100755"):
                continue
            seen.add((context, dockerfile))
            flags = [] if context == "." else ["-context", context]
            # The root context is declared too, so its sources are recorded.
            row = json.loads(output(args.oracle, "-root", str(root), *(flags or ["-context", "."]), dockerfile))[0]
            ignore = row.get("IgnoreFile", "")
            contexts.add(context)
            cases.append({
                "compose": compose, "context": context, "dockerfile": dockerfile,
                "text": blank_comments((root / dockerfile).read_text()),
                "ignore_file": ignore,
                "ignore_text": blank_comments((root / ignore).read_text()) if ignore else "",
                "sources": [{"line": s["Line"], "source": s["Raw"], "shape": s["Shape"], "ignored": s["Ignored"],
                             "gap": s["Gap"], "files": s["Files"] or []} for s in row.get("Sources", [])],
            })
        inside = sorted(n for n in modes if any(c == "." or n.startswith(c + "/") for c in contexts))
        subjects.append({**subject, "files": [n for n in inside if modes[n] != "120000"],
                         "symlinks": [n for n in inside if modes[n] == "120000"],
                         "cases": sorted(cases, key=lambda c: (c["dockerfile"], c["context"]))})
    (here / "record.json").write_text(
        json.dumps({"oracle": " ".join(version[:2]), "subjects": [s for s in subjects if s.get("record", True)]}, separators=(",", ":"), sort_keys=True)
        .replace('},{"compose"', '},\n{"compose"') + "\n")
    sources = [(c, s) for x in subjects for c in x["cases"] for s in c["sources"]]
    native = [(c, s) for c, s in sources if not s["gap"]]
    print("cases", sum(len(x["cases"]) for x in subjects), "sources", len(sources), "native", len(native))
    print("non-root", sum(c["context"] != "." for c, _ in native),
          "dir-or-glob", sum(s["shape"] != "file" for _, s in native),
          "with-ignored", sum(s["ignored"] > 0 for _, s in native))
    gaps = [s["gap"] for _, s in sources if s["gap"]]
    print("gaps", {g: gaps.count(g) for g in sorted(set(gaps))})


if __name__ == "__main__":
    main()
