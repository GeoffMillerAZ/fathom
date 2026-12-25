"""Record what the cue command line tool and fathom-lang say about CUE files.

usage: python3 -I record.py CUE FATHOM_LANG LABELS SCRATCH

SCRATCH holds c/<name>, a checkout of each repository in REPOS at its commit.
LABELS is labels.go built against the CUE version of the tool. Each corpus file
is saved to SCRATCH/done.jsonl as it finishes, so a second start goes on from
there. The output, recorded.json beside this file, holds no corpus content.
"""
import hashlib
import json
import pathlib
import random
import shutil
import subprocess
import sys
import tempfile

sys.path.insert(0, str(pathlib.Path(__file__).parent))
from cases import BROKEN, VALID

REPOS = {
    "holos-run/holos": "8cdb6911f666e51f02f1103ae04d9ac3aba3b764",
    "linktimecloud/kubernetes-data-platform": "f3a153aaad516f8b57db47ed340ee9e3a1a7b9ac",
    "buildsec/frsca": "ad834b166f43a965d79ed449e807d34173f3285b",
}
KINDS = ["brace", "colon", "string", "operator"]
TRIES = 8


def run(*args, cwd=None):
    return subprocess.run(args, capture_output=True, text=True, cwd=cwd, timeout=120)


def judge(cue, name, data):
    """True when cue fmt parses data, False on a parse error, None when the tool cannot say."""
    with tempfile.TemporaryDirectory() as tmp:
        path = pathlib.Path(tmp, name)
        path.write_bytes(data)
        try:
            done = run(cue, "fmt", str(path), cwd=tmp)
        except subprocess.TimeoutExpired:
            return None
        if done.returncode == 0:
            return True
        return False if f"{name}:" in done.stderr else None


def product(tool, verb, root, rel):
    done = run(tool, verb, "-root", str(root), rel)
    return json.loads(done.stdout)["files"][0]


def clean(tool, root, rel):
    row = product(tool, "check", root, rel)
    return row["clean"] and row["checked"], row.get("dialect", "")


def sites(kind, data):
    """Edits (offset, bytes removed, bytes inserted) of one seed kind."""
    if kind == "brace":
        return [(i, 1, b"") for i, c in enumerate(data) if c == ord("}")]
    if kind == "colon":
        return [(i, 0, b":") for i, c in enumerate(data) if c == ord(":")]
    offset, strings, ends = 0, [], []
    for line in data.split(b"\n"):
        if line.count(b'"') == 2:
            strings.append((offset + line.rindex(b'"'), 1, b""))
        if b":" in line and b"//" not in line:
            ends.append((offset + len(line), 0, b" * )"))
        offset += len(line) + 1
    return strings if kind == "string" else ends


def seed(cue, name, data, index):
    pick = random.Random(index)
    for step in range(len(KINDS)):
        kind = KINDS[(index + step) % len(KINDS)]
        found = sites(kind, data)
        for at, cut, add in pick.sample(found, min(TRIES, len(found))):
            broken = data[:at] + add + data[at + cut:]
            if judge(cue, name, broken) is False:
                return {"kind": kind, "offset": at, "removed": cut, "inserted": add.decode()}, broken
    return None, None


def signatures(tool, labels, root, rel):
    """Counts of the field symbols of one file against the tool side parser."""
    result = product(tool, "extract", root, rel)["result"]
    parsed = json.loads(run(labels, str(root / rel)).stdout).get(str(root / rel), [])
    counts = {"equal": 0, "no_signature": 0, "module_path": 0, "differ": []}
    for s in result.get("symbols") or []:
        if s["kind"] not in ("CUEField", "CUEDefinition"):
            continue
        sig, name, at = s.get("signature", ""), s["name"], [p for p in parsed if p["line"] == s["line"]]
        base = sig.rstrip("?!")
        if sig and any(p["ident"] and p["label"] == sig for p in at) and (name == base or name.endswith("." + base)):
            counts["equal"] += 1
        elif not sig and any(not p["ident"] and name.endswith(p["label"].rstrip("?!")) for p in at):
            counts["no_signature"] += 1
        elif not sig and name == "module" and rel.endswith("cue.mod/module.cue"):
            counts["module_path"] += 1  # blank by design: the path is a value
        else:
            counts["differ"].append(s["line"])
    return counts


def measure(cue, tool, labels, scratch):
    log = scratch / "done.jsonl"
    rows = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
    done = {(r["repo"], r["path"]) for r in rows}
    index = 0
    for repo, commit in REPOS.items():
        root = scratch / "c" / repo.split("/")[1]
        head = run("git", "-C", str(root), "rev-parse", "HEAD").stdout.strip()
        if head != commit:
            sys.exit(f"{repo} is at {head}")
        mirror = scratch / "m" / root.name
        if not mirror.exists():
            shutil.copytree(root, mirror, symlinks=True)
        for path in sorted(root.rglob("*.cue")):
            if path.is_symlink() or not path.is_file():
                continue
            rel, index = path.relative_to(root).as_posix(), index + 1
            if (repo, rel) in done:
                continue
            data = path.read_bytes()
            row = {"repo": repo, "path": rel, "valid": judge(cue, path.name, data)}
            row["clean"], row["dialect"] = clean(tool, root, rel)
            if not row["dialect"]:
                row["skipped"] = product(tool, "extract", root, rel)["result"]["skipped"]
            if row["valid"] and row["dialect"] == "cue":
                row["signatures"] = signatures(tool, labels, root, rel)
                edit, broken = seed(cue, path.name, data, index)
                if edit:
                    (mirror / rel).write_bytes(broken)
                    edit["clean"] = clean(tool, mirror, rel)[0]
                    (mirror / rel).write_bytes(data)
                    row["seed"] = edit
            rows.append(row)
            with log.open("a") as f:
                f.write(json.dumps(row) + "\n")
    return sorted(rows, key=lambda r: (r["repo"], r["path"]))


def tally(rows):
    """One total per repository. A file that misses the bar is named by its path."""
    out = {}
    for r in rows:
        t = out.setdefault(r["repo"], {
            "files": 0, "skipped": 0, "unjudged": 0, "invalid": 0, "invalid_clean": [],
            "valid": 0, "valid_not_clean": [], "seeds": dict.fromkeys(KINDS, 0), "seeds_clean": [],
            "equal": 0, "no_signature": 0, "module_path": 0, "differ": []})
        t["files"] += 1
        t["skipped"] += bool(r.get("skipped"))
        if r["valid"] is None:
            t["unjudged"] += 1
        elif not r["valid"]:
            t["invalid"] += 1
            t["invalid_clean"] += [r["path"]] if r["clean"] else []
        elif not r.get("skipped"):
            t["valid"] += 1
            t["valid_not_clean"] += [] if r["clean"] else [r["path"]]
        if seed := r.get("seed"):
            t["seeds"][seed["kind"]] += 1
            t["seeds_clean"] += [r["path"]] if seed["clean"] else []
        if found := r.get("signatures"):
            for key in ("equal", "no_signature", "module_path"):
                t[key] += found[key]
            t["differ"] += [f'{r["path"]}:{line}' for line in found["differ"]]
    return out


def snippets(cue, labels):
    cases = [("valid", s) for s in VALID] + [(k, s) for k in KINDS for s in BROKEN[k]]
    out = []
    for kind, src in cases:
        row = {"kind": kind, "src": src, "clean": judge(cue, "case.cue", src.encode())}
        if row["clean"] is None or row["clean"] != (kind == "valid"):
            sys.exit(f"cue disagrees with the case {src!r}")
        if row["clean"]:
            with tempfile.TemporaryDirectory() as tmp:
                path = pathlib.Path(tmp, "case.cue")
                path.write_text(src)
                row["labels"] = [p for p in json.loads(run(labels, str(path)).stdout)[str(path)] if p["ident"]]
        out.append(row)
    return out


def main(cue, tool, labels, scratch):
    version = run(cue, "version").stdout.splitlines()[0]
    out = {"judge": version, "repos": REPOS, "cases": snippets(cue, labels),
           "corpus": tally(measure(cue, tool, labels, pathlib.Path(scratch)))}
    text = json.dumps(out, separators=(",", ":"))
    text = text.replace('},{"', '},\n{"')
    pathlib.Path(__file__).with_name("recorded.json").write_text(text + "\n")


if __name__ == "__main__":
    main(*sys.argv[1:])
