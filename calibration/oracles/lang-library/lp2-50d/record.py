"""Record which suppression markers a commit adds, moves and widens.

Usage: python3.13 -I record.py WORK_DIR

WORK_DIR holds tool/node_modules/typescript (5.9.3). The clones and the cache
of the markers of every commit go under it, so a second run goes on from there. Writes
records.jsonl beside this file, trimmed as trim says.

Comments are listed by go/scanner (list.go), CPython tokenize and the
TypeScript scanner (list.mjs). Moved lines are those git diff --color-moved
marks. For each language, each project's commits whose diff touches a marker
word are read newest first, up to SCAN of them. Projects take turns. Forward
readings fill the record first. Reversed readings (commit to parent) fill what
is short and never pass the forward count.

A marker is added when its (file, tool, rule, symbol) count grew and it is on a
line the diff adds, unless it cancels against a removed one of the same tool
and rule: both on moved lines of equal text, or both in one named symbol of two files. A bare
marker that lost its list in a symbol covers the listed ones added there on one
line. An added bare marker where a listed one was removed is widened.
"""
import ast
import collections
import io
import json
import os
import re
import subprocess
import sys
import tempfile
import tokenize

HERE = os.path.dirname(os.path.abspath(__file__))
SCAN = 600
CAPS = {"added": 110, "moved": 60, "widened": 25}
# language: (marker words for git log -G, suffixes, projects)
LANGUAGES = {
    "go": ("nolint", (".go",), ["prometheus/prometheus", "traefik/traefik", "grafana/k6", "argoproj/argo-cd"]),
    "python": (r"noqa|type:[ ]*ignore", (".py", ".pyi"), ["python/mypy", "pydantic/pydantic", "pypa/pip", "celery/celery"]),
    "typescript": ("eslint-disable|@ts-ignore|@ts-expect-error", (".ts", ".tsx", ".mts", ".cts"),
                   ["TanStack/query", "trpc/trpc", "vuejs/core", "colinhacks/zod"]),
}

NOQA = re.compile(r"#\s*(?:(?:flake8|ruff)\s*:\s*)?(?i:noqa)\b(?:\s*:\s*([A-Z]+[0-9]+(?:[,\s]+[A-Z]+[0-9]+\b)*))?")
IGNORE = re.compile(r"#\s*type:\s*ignore\b(?:\s*\[([^\]]*)\])?")


def python_markers(source):
    """flake8 and ruff noqa, mypy type: ignore."""
    try:
        tree = ast.parse(source)
        tokens = list(tokenize.tokenize(io.BytesIO(source).readline))
    except (SyntaxError, ValueError, tokenize.TokenError):
        return None
    decls = []

    def walk(node, prefix):
        for child in ast.iter_child_nodes(node):
            name = prefix
            if isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                name = prefix + child.name + "."
                first = min([child.lineno] + [d.lineno for d in child.decorator_list])
                decls.append((name, first, child.end_lineno))
            elif isinstance(child, (ast.Assign, ast.AnnAssign)) and isinstance(node, (ast.Module, ast.ClassDef)):
                target = child.targets[0] if isinstance(child, ast.Assign) else child.target
                if isinstance(target, ast.Name):
                    decls.append((prefix + target.id + ".", child.lineno, child.end_lineno))
            walk(child, name)

    walk(tree, "")
    lines = source.split(b"\n")

    def holding(at):
        found = [d for d in decls if d[1] <= at <= d[2]]
        return min(found, key=lambda d: d[2] - d[1]) if found else None

    out = []
    for token in tokens:
        if token.type != tokenize.COMMENT:
            continue
        line = token.start[0]
        under = line
        if lines[line - 1].lstrip().startswith(b"#"):
            while under < len(lines) and lines[under - 1].lstrip().startswith((b"#", b"@")):
                under += 1
        decl = holding(under)
        if decl is None or decl[1] <= line:
            decl = holding(line)
        symbol = decl[0] if decl else ""
        for tool, shape, split in (("noqa", NOQA, r"[,\s]+"), ("type-ignore", IGNORE, r",")):
            for m in shape.finditer(token.string):
                whole = tool == "noqa" and re.match(r"#\s*(flake8|ruff)", m[0]) is not None
                for rule in [r.strip() for r in re.split(split, m[1] or "") if r.strip()] or [""]:
                    out.append({"line": line, "tool": tool, "rule": rule, "symbol": "" if whole else symbol})
    return out


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], check=True, capture_output=True).stdout


def clone(work, project):
    path = os.path.join(work, "repos", project.replace("/", "_"))
    if not os.path.exists(os.path.join(path, "HEAD")):
        subprocess.run(["git", "clone", "--quiet", "--bare", "https://github.com/" + project + ".git", path], check=True)
    return path


def blobs(repo, ids):
    done = subprocess.run(["git", "-C", repo, "cat-file", "--batch"], input="".join(i + "\n" for i in ids).encode(),
                          check=True, capture_output=True).stdout
    out, at = {}, 0
    for blob in ids:
        end = done.index(b"\n", at)
        size = int(done[at:end].split()[2])
        out[blob] = done[end + 1:end + 1 + size]
        at = end + 2 + size
    return out


def natively(work, language, sources):
    """sources is {blob id: bytes}; the answer is {blob id: markers or None}."""
    if language == "python":
        return {blob: python_markers(src) for blob, src in sources.items()}
    with tempfile.TemporaryDirectory() as temp:
        names = []
        for blob, src in sources.items():
            suffix = ".go" if language == "go" else sources_suffix.get(blob, ".ts")
            name = os.path.join(temp, blob + suffix)
            with open(name, "wb") as f:
                f.write(src)
            names.append(name)
        command = (["go", "run", os.path.join(HERE, "list.go")] if language == "go"
                   else ["node", os.path.join(HERE, "list.mjs")])
        done = subprocess.run(command, input="".join(n + "\n" for n in names).encode(), check=True, capture_output=True,
                              env={**os.environ, "TOOL_DIR": os.path.join(work, "tool")}).stdout
    out = {}
    for line in done.splitlines():
        row = json.loads(line)
        out[os.path.basename(row["file"]).split(".")[0]] = row["markers"] if row["ok"] else None
    return out


sources_suffix = {}


def changed(repo, language, project):
    """The commits of one project with the markers of both sides of every changed file that has one."""
    words, suffixes, _ = LANGUAGES[language]
    commits = git(repo, "log", "--no-merges", "-n", str(SCAN), "--format=%H", "-G" + words, "--extended-regexp",
                  "--", *["*" + s for s in suffixes]).decode().split()
    word = re.compile(words.encode(), re.I)
    per_commit, wanted = [], {}
    for commit in commits:
        rows = git(repo, "diff-tree", "-r", "--no-renames", "--root", "--no-commit-id", commit).decode().splitlines()
        files = []
        for row in rows:
            meta, path = row.split("\t", 1)
            _, mode, old, new, _ = meta.lstrip(":").split()
            if path.endswith(suffixes) and len(rows) <= 300:
                files.append((path, old if old.strip("0") else "", new if new.strip("0") else ""))
        per_commit.append((commit, files))
        for path, old, new in files:
            for blob in (old, new):
                if blob:
                    wanted[blob] = path
    sources = blobs(repo, list(wanted))
    sources = {b: s for b, s in sources.items() if word.search(s) and len(s) < 500_000}
    for blob in sources:
        sources_suffix[blob] = os.path.splitext(wanted[blob])[1]
    markers = natively(os.path.dirname(os.path.dirname(repo)), language, sources)
    out = []
    for commit, files in per_commit:
        rows = []
        for path, old, new in files:
            sides = [markers.get(b, []) if b else [] for b in (old, new)]
            if None in sides:
                rows = []
                break
            if sides[0] or sides[1]:
                rows.append({"path": path, "old": old, "new": new, "markers": sides})
        if rows:
            out.append({"project": project, "commit": commit, "files": rows})
    return out


COLORS = {"old": "31", "new": "32", "oldMoved": "35", "newMoved": "36", "oldMovedAlternative": "33",
          "newMovedAlternative": "34"}


def diff_lines(repo, a, b):
    """{(path, side, line): moved} for every line the diff removes (side 0) or adds (side 1)."""
    config = []
    for slot, code in COLORS.items():
        config += ["-c", f"color.diff.{slot}={int(code) - 30}"]
    for slot in ("context", "meta", "frag", "func", "whitespace"):
        config += ["-c", f"color.diff.{slot}=normal"]
    text = git(repo, *config, "diff", "--color=always", "--color-moved=zebra", "--no-renames", "--no-ext-diff",
               "--ws-error-highlight=none", "-U0", a, b).decode("utf-8", "replace")
    code = re.compile(r"\x1b\[([0-9;]*)m")
    out, path, old, new, header = {}, "", 0, 0, True
    for raw in text.split("\n"):
        line = code.sub("", raw)
        if line.startswith("diff --git "):
            header, path = True, line.split(" b/", 1)[1]
            continue
        if line.startswith("@@"):
            m = re.match(r"@@ -(\d+)(?:,\d+)? \+(\d+)", line)
            old, new, header = int(m[1]), int(m[2]), False
            continue
        if header or line[:1] not in ("+", "-"):
            continue
        first = code.search(raw)
        moved = first is not None and first[1] in ("33", "34", "35", "36")
        moved = moved, line[1:].strip()
        if line[0] == "-":
            out[path, 0, old] = moved
            old += 1
        else:
            out[path, 1, new] = moved
            new += 1
    return out


def verdict(repo, row, lines, reverse):
    added, removed = [], []
    ids = [f["new" if reverse else "old"] for f in row["files"]]
    before = blobs(repo, [i for i in ids if i])
    for f, blob in zip(row["files"], ids):
        sides = f["markers"][::-1] if reverse else f["markers"]
        source = before.get(blob, b"").decode("utf-8", "replace").split("\n")
        groups = collections.defaultdict(lambda: ([], []))
        for side in (0, 1):
            for m in sides[side]:
                mark, text = lines.get((f["path"], side, m["line"]), (None, ""))
                groups[m["tool"], m["rule"], m["symbol"]][side].append(dict(m, path=f["path"], mark=mark, text=text))
        for old, new in groups.values():
            if len(new) > len(old):
                # On an added line first, there one that did not move, and there
                # one whose text no old marker of the group had.
                had = {source[m["line"] - 1].strip() for m in old}
                new.sort(key=lambda m: (m["mark"] is None, m["text"] in had, m["mark"] is True))
                added += [m for m in new[:len(new) - len(old)] if m["mark"] is not None]
            elif len(old) > len(new):
                old.sort(key=lambda m: (m["mark"] is None, m["mark"] is False))
                removed += old[:len(old) - len(new)]
    for key in (lambda m: (m["tool"], m["rule"], m["text"]) if m["mark"] else None,
                lambda m: (m["tool"], m["rule"], m["symbol"]) if m["symbol"] else None):
        left = []
        for m in added:
            k = key(m)
            # Among equal removed ones, the file of the same name.
            equal = [r for r in removed if k is not None and key(r) == k]
            other = min(equal, key=lambda r: os.path.basename(r["path"]) != os.path.basename(m["path"]), default=None)
            if other is None:
                left.append(m)
            else:
                removed.remove(other)
        added = left
    bare = collections.Counter((r["path"], r["tool"], r["symbol"]) for r in removed if not r["rule"])
    listed = {(r["path"], r["tool"], r["symbol"]) for r in removed if r["rule"]}
    narrowed, truth = {}, []
    for m in sorted(added, key=lambda m: (m["path"], m["line"])):
        k = (m["path"], m["tool"], m["symbol"])
        if m["rule"]:
            if k not in narrowed and bare[k]:
                bare[k] -= 1
                narrowed[k] = m["line"]
            if narrowed.get(k) == m["line"]:
                continue
        truth.append([m["path"], m["line"], m["tool"], m["rule"], bool(not m["rule"] and k in listed)])
    counted = {tuple(t[:4]) for t in truth}
    moved = []
    for f in row["files"]:
        for m in (f["markers"][::-1] if reverse else f["markers"])[1]:
            at = (f["path"], m["line"], m["tool"], m["rule"])
            if lines.get((f["path"], 1, m["line"]), (False,))[0] and at not in counted:
                moved.append(list(at))
    return truth, moved


def counts(truth, moved):
    return {"added": len(truth), "moved": len(moved), "widened": sum(t[4] for t in truth)}


# The committed record is a small part of what was read: every commit with a
# widened marker, then per language the commits with the fewest files, projects
# taking turns, each taken while a count it adds to is under KEEP.
KEEP = {"added": 45, "moved": 22}


def size(record):
    return {"added": len(record["added"]), "moved": len(record["moved"])}


def trim(records):
    out = []
    for language in LANGUAGES:
        mine = sorted((r for r in records if r["language"] == language),
                      key=lambda r: (len(r["files"]), r["project"], r["commit"], r["reverse"]))
        kept = [r for r in mine if any(t[4] for t in r["added"])]
        have = collections.Counter()
        for r in kept:
            have.update(size(r))
        queues = collections.defaultdict(list)
        for r in mine:
            if r not in kept and not r["reverse"]:
                queues[r["project"]].append(r)
        for turn in range(max(map(len, queues.values()))):
            for project in sorted(queues):
                if turn < len(queues[project]):
                    r = queues[project][turn]
                    if any(n and have[k] < KEEP[k] for k, n in size(r).items()):
                        kept.append(r)
                        have.update(size(r))
        out += kept
    return out


def write(records):
    """One commit a line. A marker names its file by its place in files."""
    records.sort(key=lambda r: (r["language"], r["project"], r["commit"], r["reverse"]))
    with open(os.path.join(HERE, "records.jsonl"), "w") as f:
        for r in records:
            at = {file["path"]: i for i, file in enumerate(r["files"])}
            row = dict(r, files=[[file["path"], file["old"], file["new"]] for file in r["files"]])
            for k in ("added", "moved"):
                row[k] = [[at[m[0]], *m[1:]] for m in r[k]]
            row = {k: v for k, v in row.items() if v}
            f.write(json.dumps(row, sort_keys=True, separators=(",", ":")) + "\n")


def main():
    work = os.path.abspath(sys.argv[1])
    os.makedirs(os.path.join(work, "cache"), exist_ok=True)
    records, have, forward = [], {}, {}
    for language, (_, _, projects) in LANGUAGES.items():
        queues = []
        for project in projects:
            cache = os.path.join(work, "cache", project.replace("/", "_") + ".json")
            repo = clone(work, project)
            if not os.path.exists(cache):
                rows = changed(repo, language, project)
                with open(cache + ".part", "w") as f:
                    json.dump(rows, f)
                os.replace(cache + ".part", cache)
            with open(cache) as f:
                rows = json.load(f)
            for row in rows:
                row["read"] = []
                for reverse in (False, True):
                    ends = [row["commit"] + "^", row["commit"]]
                    try:
                        lines = diff_lines(repo, *(ends[::-1] if reverse else ends))
                    except subprocess.CalledProcessError:
                        row["read"] = None
                        break
                    row["read"].append(verdict(repo, row, lines, reverse))
            queues.append([r for r in rows if r["read"]])
            print(project, len(queues[-1]), file=sys.stderr, flush=True)
        order = [q[turn] for turn in range(max(map(len, queues))) for q in queues if turn < len(q)]
        have, forward, taken = collections.Counter(), collections.Counter(), set()
        for reverse in (False, True):
            for i, row in enumerate(order):
                truth, moved = row["read"][reverse]
                n = counts(truth, moved)
                if i in taken or not any(n[k] and have[k] < CAPS[k] for k in n):
                    continue
                if reverse and any(have[k] - forward[k] + n[k] > forward[k] for k in n):
                    continue
                taken.add(i)
                have.update(n)
                if not reverse:
                    forward.update(n)
                records.append({"language": language, "project": row["project"], "commit": row["commit"][:12],
                                "reverse": reverse, "added": truth, "moved": moved,
                                "files": [{k: f[k] for k in ("path", "old", "new")} for f in row["files"]]})
        print(language, "have", dict(have), "forward", dict(forward), file=sys.stderr, flush=True)
    write(trim(records))


main()
