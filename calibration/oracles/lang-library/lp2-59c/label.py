"""Fill the labels of the raw sheet. usage: python3 -I label.py SRC RAW SHEET HITS

pair labels follow units.tsv. written and read labels are searches of the whole tree. HITS gets the lines
behind each written and read label."""

import json
import pathlib
import re
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
TEST = re.compile(r"(_test\.go|\.test\.|(^|/)test_[^/]*\.py$|_test\.py$|(^|/)tests?/|(^|/)seed-)")
DOCS = re.compile(r"\.(md|mdx|txt|rst|ya?ml|json|env|example|sample|svg|lock|sum|csv|html)$|(^|/)(\.env[^/]*|Dockerfile[^/]*|[^/]*\.Dockerfile|Containerfile)$")


def git(root, *args):
    out = subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True, errors="replace")
    return out.stdout.splitlines()


def go_closure(root, dirs):
    modules = {}
    for name in git(root, "ls-files", "go.mod", "*/go.mod"):
        found = re.search(r"^module\s+(\S+)", (root / name).read_text(), re.M)
        modules[found.group(1)] = str(pathlib.PurePosixPath(name).parent)
    files = [f for f in git(root, "ls-files", "*.go") if not f.endswith("_test.go")]
    seen, todo = set(), [f for f in files if f.startswith(tuple(dirs))]
    while todo:
        name = todo.pop()
        if name in seen:
            continue
        seen.add(name)
        for imported in re.findall(r'^\s*(?:import\s+)?(?:[\w.]+\s+)?"([^"\s]+)"\s*$', (root / name).read_text(errors="replace"), re.M):
            for module, base in modules.items():
                if imported == module or imported.startswith(module + "/"):
                    target = str(pathlib.PurePosixPath(base) / imported[len(module):].lstrip("/"))
                    todo += [f for f in files if str(pathlib.PurePosixPath(f).parent) == target]
    return seen


def main(src, raw, sheet, hits):
    src = pathlib.Path(src).resolve()
    names = {s["repository"]: s["subject"] for s in json.loads((HERE / "subjects.json").read_text())}
    units = {}
    for line in (HERE / "units.tsv").read_text().splitlines():
        subject, writer, dirs = line.split("\t")
        units[subject, writer] = dirs.split(",")
    closures, written, out, found = {}, {}, [], []
    for line in pathlib.Path(raw).read_text().splitlines():
        *row, owner = line.split("\t")
        repository, _, kind, key, writer, _, reader, _, _ = row
        subject = names[repository]
        root = src / subject
        if kind == "pair":
            dirs = units.get((subject, owner or writer), [])
            label = "no"
            if dirs and not TEST.search(reader):
                if reader.startswith(tuple(dirs)):
                    label = "yes"
                elif reader.endswith(".go"):
                    if (subject, owner or writer) not in closures:
                        closures[subject, owner or writer] = go_closure(root, dirs)
                    label = "yes" if reader in closures[subject, owner or writer] else "no"
        else:
            match = git(root, "grep", "-nIwF", "-e", key)
            if kind == "written":
                code = [m for m in match if not DOCS.search(m.split(":", 1)[0])]
                label = "no" if code else "yes"
                found += [f"{subject}\t{key}\t{m[:220]}" for m in code]
            else:
                if subject not in written:
                    ran = subprocess.run(["ruby", str(HERE / "writers.rb"), str(root)], capture_output=True, text=True, check=True)
                    written[subject] = {r.split("\t")[2] for r in ran.stdout.splitlines()}
                # A template or an env list that the parser did not reach is still a manifest.
                pattern = rf"(name:\s*[\"']?{key}[\"']?\s*$|^\s*-?\s*{key}\s*[:=]|^\s*ENV\s+{key}\b)"
                manifest = git(root, "grep", "-nIE", "-e", pattern, "--", "*.yaml", "*.yml", "*.tpl", "*Dockerfile*", "*Containerfile*")
                label = "no" if key in written[subject] or manifest else "yes"
                found += [f"{subject}\tread:{key}\t{m[:220]}" for m in manifest]
        row[8] = label
        out.append("\t".join(row))
    pathlib.Path(sheet).write_text("repository\tcommit\tkind\tkey\twriter\tline\treader\tline\tlabel\n" + "".join(r + "\n" for r in out))
    pathlib.Path(hits).write_text("".join(f + "\n" for f in found))


if __name__ == "__main__":
    main(*sys.argv[1:])
