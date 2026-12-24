"""Compare fathom-lang check with bash -n over pinned public projects.

usage: python3 -I measure.py BASH CORPUS OUT NAME=FATHOM_LANG ...

CORPUS holds one checkout per project in PROJECTS, as OWNER__NAME. A shell
file is a tracked file that the last FATHOM_LANG reads as dialect bash. Every
file bash accepts is valid. Each valid file, in sorted order, seeds one
invalid script: the mutation at its index, or the next one bash rejects.
OUT gets counts, the paths of the valid files read not clean, and a digest of
every row (project, path, mutation, verdicts). It gets no file content.
"""
import collections
import hashlib
import json
import pathlib
import re
import subprocess
import sys
import tempfile

PROJECTS = {
    "nvm-sh/nvm": "f31a1667db309181d917379ddd29ef496903fabb",
    "acmesh-official/acme.sh": "f5e0d74f8472e1088ee9c9b116da1e1ef609fe75",
    "pyenv/pyenv": "5d0b59c65816bf2b7b533ad984634a943c78bbb5",
    "bats-core/bats-core": "76427d91811320feb57b36edb6107ef6791af692",
    "astral-sh/ruff": "c43b2afd786a3169a2dae50238f41932bfa81474",
    "cli/cli": "0c8853fe5d5b5ec65e967daaf026b1f8ea130771",
    "prometheus/prometheus": "3633f9285bfd15eb22404b45e8875e5a92dae9fa",
    "docker/build-push-action": "37a9a50a6e0ab3f85e96699f7746522ae80dce0c",
    "rust-lang/rustup": "8a5817139a439da992c1e28a65fb3fd94352dae0",
}


def drop(word):
    """Delete the first line that is only this word."""
    def mutate(text):
        out, n = re.subn(rf"(?m)^[ \t]*{re.escape(word)}[ \t]*\n", "", text, count=1)
        return out if n else None
    return mutate


def append(line):
    return lambda text: text + "\n" + line + "\n"


def empty_then(text):
    out, n = re.subn(r"(?ms)^([ \t]*if [^\n]*; then\n).*?^([ \t]*fi\n)", r"\1\2", text, count=1)
    return out if n else None


MUTATIONS = [
    ("drop-fi", drop("fi")), ("drop-done", drop("done")), ("drop-esac", drop("esac")), ("drop-brace", drop("}")),
    ("empty-then", empty_then), ("lone-then", append("then")), ("lone-fi", append("fi")),
    ("lone-brace", append("}")), ("lone-done", append("done")), ("empty-function", append("f() { }")),
    ("empty-loop", append("for x in a; do\ndone")), ("double-done", append("while :; do :; done; done")),
    ("empty-test", append("[[ -n ]]")), ("open-quote", append("echo '")), ("open-substitution", append("x=$(")),
]


def accepts(bash, src):
    return subprocess.run([bash, "-n"], input=src, capture_output=True, timeout=30).returncode == 0


def check(tool, root, paths):
    rows = []
    for i in range(0, len(paths), 200):
        run = subprocess.run([tool, "check", "-root", str(root), *paths[i:i + 200]], capture_output=True, timeout=600)
        rows += json.loads(run.stdout)["files"]
    return rows


def verdict(row):
    first = row["syntax_errors"][:1]
    return {"clean": row["clean"], "checked": row["checked"],
            "line": next((e.get("line", e.get("Line")) for e in first), None)}


def shell_like(path):
    if path.suffix in (".sh", ".bash", ".bats"):
        return True
    with path.open("rb") as f:
        head = f.readline(200)
    return head.startswith(b"#!") and b"sh" in head


def main(bash, corpus, out, *tools):
    tools = dict(t.split("=", 1) for t in tools)
    last = list(tools.values())[-1]
    report = {"judge": subprocess.run([bash, "--version"], capture_output=True, text=True).stdout.splitlines()[0],
              "projects": PROJECTS, "valid": [], "bash_rejects": [], "seeded": []}
    for name in sorted(PROJECTS):
        root = pathlib.Path(corpus, name.replace("/", "__"))
        tracked = subprocess.run(["git", "-C", str(root), "ls-files", "-z"], capture_output=True, check=True).stdout
        paths = sorted(p for p in tracked.decode().split("\0") if p)
        paths = [p for p in paths if (root / p).is_file() and not (root / p).is_symlink() and shell_like(root / p)]
        rows = {t: {r["path"]: r for r in check(tool, root, paths)} for t, tool in tools.items()}
        paths = [p for p in paths if rows[list(tools)[-1]][p]["dialect"] == "bash"]
        valid = []
        for p in paths:
            clean = accepts(bash, (root / p).read_bytes())
            entry = {"project": name, "path": p, **{t: verdict(rows[t][p]) for t in tools}}
            report["valid" if clean else "bash_rejects"].append(entry)
            if clean:
                valid.append(p)
        with tempfile.TemporaryDirectory() as tmp:
            seeds = []
            for p in valid:
                text = (root / p).read_bytes().decode("utf-8", "surrogateescape")
                index = len(report["seeded"]) + len(seeds)
                for k in range(len(MUTATIONS)):
                    kind, mutate = MUTATIONS[(index + k) % len(MUTATIONS)]
                    changed = mutate(text)
                    if changed is None:
                        continue
                    src = changed.encode("utf-8", "surrogateescape")
                    if not accepts(bash, src):
                        # The first line keeps the file a shell script to the tool.
                        file = f"{len(seeds)}.sh"
                        pathlib.Path(tmp, file).write_bytes(src)
                        seeds.append((file, p, kind))
                        break
            got = {t: {r["path"]: r for r in check(tool, tmp, [s[0] for s in seeds])} for t, tool in tools.items()} if seeds else {}
            for file, p, kind in seeds:
                report["seeded"].append({"project": name, "path": p, "mutation": kind,
                                         **{t: verdict(got[t][file]) for t in tools}})
        print(name, len(paths), "files", len(valid), "valid", flush=True)
    summary = {}
    for t in tools:
        summary[t] = {"valid": len(report["valid"]), "valid_not_clean": sum(not r[t]["clean"] for r in report["valid"]),
                      "seeded": len(report["seeded"]), "seeded_not_clean": sum(not r[t]["clean"] for r in report["seeded"]),
                      "bash_rejects": len(report["bash_rejects"]),
                      "bash_rejects_read_clean": sum(r[t]["clean"] for r in report["bash_rejects"])}
    keys = ("valid", "bash_rejects", "seeded")
    rows = json.dumps({k: report[k] for k in keys}, sort_keys=True).encode()
    report["rows_sha256"] = hashlib.sha256(rows).hexdigest()
    report["files_by_project"] = collections.Counter(r["project"] for r in report["valid"] + report["bash_rejects"])
    report["seeded_by_mutation"] = collections.Counter(r["mutation"] for r in report["seeded"])
    report["valid_not_clean"] = [r for r in report["valid"] if not all(r[t]["clean"] for t in tools)]
    for k in keys:
        del report[k]
    report["summary"] = summary
    pathlib.Path(out).write_text(json.dumps(report, indent=1, sort_keys=True) + "\n")
    print(json.dumps(summary))


if __name__ == "__main__":
    main(*sys.argv[1:])
