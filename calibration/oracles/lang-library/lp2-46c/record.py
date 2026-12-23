#!/usr/bin/env python3
"""Record BuildKit's file set for every consumed Compose build of LP2-46b.

Run with -I. --oracle is the built calibration/oracles/deps-docker binary and
yq reads the Compose files. --corpus holds one clean Git checkout per LP2-46b
subject, named for the subject, at its revision. The file lists are written to
native.json in the corpus folder. The record printed here holds only names,
paths, counts and digests.
"""

import argparse
import hashlib
import json
from pathlib import Path
import posixpath
import subprocess


# Consumer files the LP2-46b native Kubernetes reader could not finish, so that
# record holds no verdict for them (its tool_pairs_without_native_verdict).
UNGRADED = {"microcosmx__workspace_microservices": ["ts-deployment.yml"]}


def output(*args):
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def native(oracle, root, compose, build, tracked):
    """Return (context, dockerfile, files, reason) for one Compose build."""
    if isinstance(build, str):
        build = {"context": build}
    build = build or {}
    if build.get("dockerfile_inline"):
        return "", "", [], "inline-dockerfile"
    context, dockerfile = build.get("context") or ".", build.get("dockerfile") or "Dockerfile"
    if "$" in context + dockerfile:
        return "", "", [], "interpolation"
    if "://" in context:
        return "", "", [], "remote"
    context = posixpath.normpath(posixpath.join(posixpath.dirname(compose), context))
    dockerfile = posixpath.normpath(posixpath.join(context, dockerfile))
    if context.startswith("..") or dockerfile not in tracked:
        return context, dockerfile, [], "dockerfile-not-in-tree"
    try:
        row = json.loads(output(oracle, "-root", str(root), "-context", context, dockerfile))[0]
    except subprocess.CalledProcessError:
        return context, dockerfile, [], "oracle-failed"
    files = {dockerfile}
    if row.get("IgnoreFile"):
        files.add(row["IgnoreFile"])
    gaps = set(row.get("Gaps") or [])
    for source in row.get("Sources") or []:
        files.update(source.get("Files") or [])
        if source.get("Gap"):
            gaps.add(source["Gap"])
    return context, dockerfile, sorted(files), ",".join(sorted(gaps))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--oracle", required=True)
    parser.add_argument("--corpus", required=True, type=Path)
    args = parser.parse_args()
    here = Path(__file__).parent
    revisions = {s["subject"]: s["revision"] for s in json.loads((here.parent / "lp2-46b/subjects.json").read_bytes())}
    version = output(args.oracle, "-version").split()
    record, full = [], []
    for names in json.loads((here.parent / "lp2-46b/record.json").read_bytes()):
        subject = names["subject"]
        root = (args.corpus / subject).resolve()
        assert output("git", "-C", str(root), "rev-parse", "HEAD").strip() == revisions[subject]
        tracked = set(output("git", "-C", str(root), "ls-files", "-z").split("\0"))
        builds, rows = [], []
        for compose, service in sorted({(p["to"], p["service"]) for p in names["pairs"]}):
            doc = json.loads(output("yq", "-o=json", "explode(.)", str(root / compose)))
            context, dockerfile, files, reason = native(
                args.oracle, root, compose, doc["services"][service].get("build"), tracked)
            builds.append({"compose": compose, "service": service, "files": files, "gaps": reason})
            digest = hashlib.sha256("\n".join(files).encode()).hexdigest()
            rows.append({"compose": compose, "service": service, "context": context, "dockerfile": dockerfile,
                         "count": len(files), "sha256": digest, "gaps": reason})
        full.append({"subject": subject, "builds": builds})
        record.append({"subject": subject, "revision": revisions[subject], "builds": rows,
                       "ungraded": UNGRADED.get(subject, [])})
    (args.corpus / "native.json").write_text(json.dumps(full))
    print(json.dumps({"oracle": " ".join(version[:2]), "subjects": record}, separators=(",", ":"), sort_keys=True))


if __name__ == "__main__":
    main()
