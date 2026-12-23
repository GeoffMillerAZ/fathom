#!/usr/bin/env python3
"""Grade the terraform links against the module manifest tofu get writes.

Run with -I. --checkouts holds one clean Git checkout per subject in
subjects.json, named for the subject, at its revision. --tofu is the OpenTofu
binary, --reader the built fathom-lang and --work a scratch folder. A root is
a directory with a .tf file that starts a line with a module block. tofu get
runs on each root in a scratch copy with the network refused. Each finished
root is saved under --work, so a second start goes on from there.
"""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import posixpath
import re
import shutil
import subprocess

MODULE = re.compile(rb"(?m)^module ")


def git(root, *args):
    return subprocess.run(["git", "-C", str(root), *args], check=True, capture_output=True, text=True).stdout


def local(source):
    return source.startswith(("./", "../"))


def native(tofu, copy, work, case, root):
    """Return the local calls of one root, or None when tofu get fails."""
    saved = work / "cases" / (case + ".json")
    if saved.exists():
        return json.loads(saved.read_bytes())
    scratch = work / "scratch" / case
    shutil.rmtree(scratch, ignore_errors=True)
    shutil.copytree(copy, scratch / "tree", symlinks=True)
    (scratch / "home").mkdir()
    (scratch / "rc").write_text("")
    refused = "http://127.0.0.1:9"
    env = {"PATH": os.environ["PATH"], "HOME": str(scratch / "home"), "TF_CLI_CONFIG_FILE": str(scratch / "rc"),
           "HTTP_PROXY": refused, "HTTPS_PROXY": refused, "ALL_PROXY": refused, "GIT_SSH_COMMAND": "false",
           "TF_REGISTRY_DISCOVERY_RETRY": "0", "CHECKPOINT_DISABLE": "1"}
    cwd = scratch / "tree" / root
    calls = None
    try:
        run = subprocess.run([tofu, "get", "-no-color"], cwd=cwd, env=env, capture_output=True, timeout=60)
        if run.returncode == 0:
            modules = json.loads((cwd / ".terraform" / "modules" / "modules.json").read_bytes())["Modules"]
            dirs = {m["Key"]: posixpath.normpath(posixpath.join(root, m["Dir"])) for m in modules}
            calls = []
            for m in modules:
                parent, _, name = m["Key"].rpartition(".")
                if m["Key"] and local(m["Source"]) and ".terraform" not in dirs[parent]:
                    calls.append({"dir": dirs[parent], "name": name, "source": m["Source"], "target": dirs[m["Key"]]})
    except subprocess.TimeoutExpired:
        pass
    shutil.rmtree(scratch)
    saved.write_text(json.dumps(calls))
    return calls


def written(checkout, call):
    """Return the file, line and written source of one call, read from the checkout alone.

    The manifest cleans a source, so the two are compared as paths.
    """
    head = re.compile(r'(?m)^[ \t]*module[ \t]+"?%s"?[ \t]*\{' % re.escape(call["name"]))
    # An override file comes last, so it is named only when no other file writes the source.
    for path in sorted((checkout / call["dir"]).glob("*.tf"), key=lambda p: (p.stem.endswith("override"), p.name)):
        text = path.read_text(errors="replace")
        for block in head.finditer(text):
            body = re.compile(r"(?m)^\}").split(text[block.end():], maxsplit=1)[0]
            source = re.search(r'(?m)^[ \t]*source[ \t]*=[ \t]*"([^"]*)"', body)
            if source and posixpath.normpath(source[1]) == posixpath.normpath(call["source"]):
                line = text.count("\n", 0, block.end() + source.start()) + 1
                return path.relative_to(checkout).as_posix(), line, source[1]
    raise SystemExit("no written source for %s in %s" % (call["name"], call["dir"]))


def form(source):
    """Name the written shape of a local source, with NAME for the path after the dots."""
    parts = source.split("/")
    shape = "../" * parts.count("..") or "./"
    if any(p not in ("", ".", "..") for p in parts):
        shape += "NAME/" if source.endswith("/") else "NAME"
    elif not source.endswith("/"):
        shape = shape[:-1]
    return shape + (" with //" if "//" in source else "")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("--checkouts", "--tofu", "--reader", "--work"):
        parser.add_argument(flag, required=True, type=Path)
    args = parser.parse_args()
    here = Path(__file__).parent
    work = args.work.resolve()
    (work / "cases").mkdir(parents=True, exist_ok=True)
    record, total, forms = [], Counter(), Counter()
    for subject in json.loads((here / "subjects.json").read_bytes()):
        name = subject["subject"]
        checkout = (args.checkouts / name).resolve()
        assert git(checkout, "rev-parse", "HEAD").strip() == subject["revision"]
        assert not git(checkout, "status", "--porcelain", "--ignored")
        roots = sorted({posixpath.dirname(f) or "." for f in git(checkout, "ls-files", "-z", "*.tf").split("\0")
                        if f and not (checkout / f).is_symlink() and MODULE.search((checkout / f).read_bytes())})
        copy = work / "copy" / name
        if not copy.exists():
            shutil.copytree(checkout, copy, symlinks=True, ignore=shutil.ignore_patterns(".git"))
        with ThreadPoolExecutor(3) as pool:
            results = list(pool.map(lambda p: native(str(args.tofu.resolve()), copy, work,
                                                     "%s-%d" % (name, p[0]), p[1]), enumerate(roots)))
        truth = {}
        for calls in results:
            for c in calls or []:
                truth[c["dir"], c["name"]] = c
        report = json.loads(subprocess.run([str(args.reader), "links", "-family", "terraform", "-root", str(checkout)],
                                           capture_output=True).stdout)
        links = {(posixpath.dirname(l["from"]["path"]) or ".", l["from"]["key"].rsplit(".", 1)[1]): l
                 for l in report["links"]}
        row = Counter(roots=len(roots), failed=sum(c is None for c in results), native=len(truth))
        calls = []
        for key, c in sorted(truth.items()):
            row["leaving"] += not (c["target"] + "/").startswith("" if c["dir"] == "." else c["dir"] + "/")
            link = links.get(key)
            if link and link["status"] == "linked":
                row["linked"] += 1
                row["equal"] += link["to"]["path"] == c["target"]
            else:
                row["unknown " + (link["reason"] if link else "no link")] += 1
            file, line, source = written(checkout, c)
            forms[form(source)] += 1
            calls.append({"file": file, "line": line, "name": c["name"], "source": source, "target": c["target"]})
        row["skipped_paths"] = len(report["skipped"])
        row["ungraded_linked"] = sum(l["status"] == "linked" and k not in truth for k, l in links.items())
        print(name, dict(sorted(row.items())))
        total += row
        record.append({"subject": name, "repository": subject["repository"], "revision": subject["revision"],
                       "calls": calls})
    print("total", dict(sorted(total.items())))
    print("forms", dict(sorted(forms.items())))
    # One call per line keeps a change readable.
    text = ",\n".join(
        json.dumps({k: v for k, v in s.items() if k != "calls"})[:-1] + ', "calls": [\n'
        + ",\n".join(json.dumps(c, sort_keys=True) for c in s["calls"]) + "\n]}" for s in record)
    (here / "record.json").write_text("[\n" + text + "\n]\n")


if __name__ == "__main__":
    main()
