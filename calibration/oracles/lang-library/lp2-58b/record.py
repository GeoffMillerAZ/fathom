"""Compare fathom-lang pack with aider's repository map on recorded commits.

The sample rule, written before any run. Per subject of subjects.json, walk
back from the pin over commits with one parent. Take the first 50 whose diff of
non-test source files gives at least three needed declarations. Needed is what
scip-python or the TypeScript compiler resolves, from the module-level
declarations and methods that hold a changed line, to such a declaration in the
tree and outside them. The score of a commit is the share of needed
declarations whose name line the output holds. Reruns for byte equality run
on every tenth taken commit.

    python -I record.py --checkouts DIR --out DIR --tools DIR --pack FATHOM_LANG
                        [--language NAME] [--only SUBJECT]
                        [--limit N] [--record NAME] [--subjects FILE]

--checkouts holds one full clone per subject. The program checks them out and
cleans them, so give it clones of its own. --tools holds node_modules with
@sourcegraph/scip-python 0.6.6 and typescript 5.9.3, and venv with
aider-chat 0.86.2 and scipy 1.18.1 and numpy 2.3.5. Each subject is
checkpointed in --out after every commit, and the compiler's answer for a
commit is stored there too, so a second start goes on from there. A commit
whose compiler, baseline or pack call passes its time limit is skipped and
counted. A run without --only writes --record (record.json) with each language
whose subjects all have --limit commits, and takes the first --limit of each.
A limit under 50 is a sample and grades nothing. With --write-only nothing is
measured. Python is in record.json, TypeScript in record-typescript.json and
JavaScript in record-javascript.json. --subjects takes another subject list, and
a --record path is read from this folder. To run two commits at a time, start one run per --only
subject, two at once.

The pack binary must plan the language it grades. Build it with every
language of packGradedLanguages in pkg/lang/change/pack_script.go, through
go build -overlay when the tree refuses one.
"""

import argparse
import ast
import hashlib
import json
import os
import re
import select
import subprocess
import sys
import tempfile
import time

PER_SUBJECT = 50
BUDGETS = [8 << 10, 32 << 10]
LIMIT = 120  # seconds for one compiler, baseline or pack call
HERE = os.path.dirname(os.path.abspath(__file__))
TEST = re.compile(r"(^|/)(tests?|testing|__tests__|__mocks__|docs?|examples?|benchmarks?|vendor|node_modules|dist)/"
                  r"|(^|/)(test_[^/]*|conftest)\.py$|_test\.py$|\.(test|spec|test-d|bench)\.[cm]?[jt]sx?$|\.d\.[cm]?ts$")
SOURCE = {"python": re.compile(r"\.py$"), "typescript": re.compile(r"\.([cm]?ts|tsx)$"),
          "javascript": re.compile(r"\.([cm]?js|jsx)$")}


def git(root, *args):
    env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
    return subprocess.run(["git", "-C", root, "-c", "core.autocrlf=false", *args],
                          env=env, check=True, capture_output=True).stdout


def changed(diff):
    """The new-side lines of a diff without context."""
    out, name = {}, None
    for line in diff.decode("utf-8", "replace").split("\n"):
        if line.startswith("+++ "):
            name = line[6:] if line.startswith("+++ b/") else None
        elif line.startswith("@@ ") and name:
            start, _, count = line.split()[2][1:].partition(",")
            start, count = int(start), int(count or 1)
            # A removal changes what holds both lines around it.
            out.setdefault(name, []).append([start, start + count - 1] if count else [start + 1, -start])
    return out


def units(root, name):
    """The declarations of a Python file: module-level ones and methods."""
    try:
        with open(os.path.join(root, name), "rb") as f:
            tree = ast.parse(f.read())
    except (SyntaxError, ValueError, OSError):
        return []
    out = []

    def add(line, node, parent):
        first = min([node.lineno] + [d.lineno for d in getattr(node, "decorator_list", [])])
        out.append({"line": line, "from": first, "to": node.end_lineno, "parent": parent})
        return out[-1]

    def walk(body, owner):
        for node in body:
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
                add(node.lineno, node, owner)
            elif isinstance(node, ast.ClassDef):
                walk(node.body, add(node.lineno, node, owner))
            elif isinstance(node, (ast.Assign, ast.AnnAssign)) and owner is None:
                for target in node.targets if isinstance(node, ast.Assign) else [node.target]:
                    if isinstance(target, ast.Name):
                        add(target.lineno, node, None)
            else:
                for field in ("body", "orelse", "finalbody", "handlers"):
                    walk(getattr(node, field, []), owner)

    walk(tree.body, None)
    return out


def fields(data):
    """The fields of one protobuf message."""
    at = 0

    def varint():
        nonlocal at
        value = shift = 0
        while True:
            byte = data[at]
            at += 1
            value |= (byte & 127) << shift
            shift += 7
            if byte < 128:
                return value

    while at < len(data):
        key = varint()
        if key & 7 == 0:
            yield key >> 3, varint()
        elif key & 7 == 2:
            size = varint()
            yield key >> 3, data[at:at + size]
            at += size
        else:
            at += 4 if key & 7 == 5 else 8


def occurrences(index):
    for number, document in fields(index):
        if number != 2:
            continue
        name, found = "", []
        for n, value in fields(document):
            if n == 1:
                name = value.decode()
            elif n == 2:
                line, symbol, roles = None, b"", 0
                for k, v in fields(value):
                    if k == 1:
                        line = v[0] if isinstance(v, bytes) else v
                        if isinstance(v, bytes):
                            line, shift = 0, 0
                            for byte in v:
                                line |= (byte & 127) << shift
                                shift += 7
                                if byte < 128:
                                    break
                    elif k == 2:
                        symbol = v
                    elif k == 3:
                        roles = v
                if line is not None and not symbol.startswith(b"local "):
                    found.append((line + 1, symbol, roles))
        yield name, found


def needed_python(tools, root, lines, scratch):
    cache = {}

    def of(name):
        if name not in cache:
            cache[name] = units(root, name)
        return cache[name]

    held = {}
    for name, ranges in lines.items():
        for a, b in ranges:
            hit = [u for u in of(name) if (u["from"] < a <= u["to"] if b < 0 else u["from"] <= b and u["to"] >= a)]
            for u in hit:
                members = [m for m in hit if m["parent"] is u]
                only = members and all(any(m["from"] <= at <= m["to"] for m in members)
                                       for at in range(max(a, u["from"]), min(abs(b), u["to"]) + 1))
                if not only:
                    held.setdefault(name, []).append(u)
    if not held:
        return []
    index, environment = os.path.join(scratch, "index.scip"), os.path.join(scratch, "environment.json")
    with open(environment, "w") as f:
        f.write("[]")
    if os.path.exists(index):
        os.remove(index)
    subprocess.run([os.path.join(tools, "node_modules/.bin/scip-python"), "index", "--quiet", "--project-name", "p",
                    "--project-version", "0", "--environment", environment, "--output", index],
                   cwd=root, check=True, capture_output=True, timeout=300)
    with open(index, "rb") as f:
        documents = dict(occurrences(f.read()))
    definitions = {}
    for name, found in documents.items():
        for line, symbol, roles in found:
            if roles & 1:
                definitions.setdefault(symbol, []).append((name, line))
    out = set()
    for name, here in held.items():
        for line, symbol, roles in documents.get(name, []):
            if roles & 1 or not any(u["from"] <= line <= u["to"] for u in here):
                continue
            for target, at in sorted(definitions.get(symbol, [])):
                unit = next((u for u in of(target) if u["line"] == at), None)
                if unit is None:
                    continue
                if not any(h["from"] <= unit["from"] and unit["to"] <= h["to"] for h in held.get(target, [])):
                    out.add((target, at))
                break
    return sorted(out)


class Server:
    def __init__(self, *command):
        self.command = command
        self.process = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                        stderr=subprocess.DEVNULL, text=True)

    def ask(self, request):
        self.process.stdin.write(json.dumps(request) + "\n")
        self.process.stdin.flush()
        # One answer is one line, so nothing waits in the buffer between asks.
        if not select.select([self.process.stdout], [], [], LIMIT)[0]:
            self.process.kill()
            self.process.wait()
            raise subprocess.TimeoutExpired(self.command, LIMIT)
        return json.loads(self.process.stdout.readline())


def pack(binary, root, diff, budget, rerun):
    command = [binary, "pack", "-root", root, "-diff", diff, "-budget", str(budget)]
    first = subprocess.run(command, capture_output=True, timeout=LIMIT).stdout
    again = subprocess.run(command, capture_output=True, timeout=LIMIT).stdout if rerun else first
    rows = [json.loads(line) for line in first.splitlines()]
    summary = next((r for r in rows if r["row"] == "summary"), None)
    spans = [r for r in rows if r["row"] == "span"]
    return summary, spans, first != again


def holds(spans, name, line):
    return any(s["path"] == name and s["range"]["line"] <= line <= s["range"]["end_line"] for s in spans)


def shown(text, root, name, line):
    """Whether the map shows that line under its file."""
    with open(os.path.join(root, name), encoding="utf-8", errors="replace") as f:
        source = f.read().split("\n")[line - 1].rstrip()[:100]
    current = None
    for row in text.split("\n"):
        if row and not row.startswith(("│", "⋮")):
            current = row.rstrip(":")
        elif current == name and row[1:].rstrip() == source:
            return True
    return False


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--checkouts", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--tools", required=True)
    parser.add_argument("--pack", required=True)
    parser.add_argument("--language")
    parser.add_argument("--only")
    parser.add_argument("--limit", type=int, default=PER_SUBJECT)
    parser.add_argument("--write-only", action="store_true")
    parser.add_argument("--record", default="record.json")
    parser.add_argument("--subjects", default=os.path.join(HERE, "subjects.json"))
    args = parser.parse_args()
    checkouts, tools = os.path.realpath(args.checkouts), os.path.realpath(args.tools)
    binary = os.path.realpath(args.pack)
    with open(args.subjects) as f:
        subjects = [s for s in json.load(f) if args.language in (None, s["language"])]
    aider = compiler = None
    scratch = tempfile.mkdtemp(prefix="lp258b-")
    states = []
    for s in subjects:
        saved = os.path.join(args.out, s["subject"] + ".state.json")
        state = {"last": "", "rows": [], "skipped": {}, "reruns_unequal": 0, "over_budget": 0, "seconds": 0}
        if os.path.exists(saved):
            with open(saved) as f:
                state = json.load(f)
        states.append((s, state))
        if args.write_only or args.only and s["subject"] != args.only:
            continue
        root = os.path.join(checkouts, s["subject"])
        source = SOURCE[s["language"]]
        commits = git(root, "rev-list", "--no-merges", s["revision"]).decode().split()
        if state["last"]:
            commits = commits[commits.index(state["last"]) + 1:]
        for commit in commits:
            if len(state["rows"]) >= args.limit:
                break
            start = time.monotonic()

            def finish(reason=None):
                if reason:
                    state["skipped"][reason] = state["skipped"].get(reason, 0) + 1
                state["last"] = commit
                state["seconds"] += time.monotonic() - start
                with open(saved + ".next", "w") as f:
                    json.dump(state, f)
                os.replace(saved + ".next", saved)

            if len(git(root, "rev-list", "--parents", "-n1", commit).split()) != 2:
                continue
            names = git(root, "diff", "--no-renames", "--name-only", "--diff-filter=AM", "-z", commit + "^", commit)
            names = [n for n in names.decode().split("\0") if source.search(n) and not TEST.search(n)]
            if not names:
                finish("no-source-change")
                continue
            diff_args = ["diff", "--no-renames", "--no-ext-diff", commit + "^", commit, "--", *names]
            lines = changed(git(root, "diff", "-U0", *diff_args[1:]))
            if not lines:
                finish("no-source-change")
                continue
            git(root, "checkout", "-q", "-f", commit)
            git(root, "clean", "-q", "-f", "-d", "-x", "-e", ".aider*")
            answer = os.path.join(args.out, "answers", s["subject"], commit + ".json")
            try:
                if os.path.exists(answer):
                    with open(answer) as f:
                        want = json.load(f)
                elif s["language"] == "python":
                    want = needed_python(tools, root, lines, scratch)
                else:
                    if compiler is None or compiler.process.poll() is not None:
                        compiler = Server("node", os.path.join(HERE, "needed_ts.js"),
                                          os.path.join(tools, "node_modules/typescript"))
                    want = compiler.ask({"root": root, "lines": lines})["needed"]
            except subprocess.TimeoutExpired:
                finish("native-timeout")
                continue
            except (subprocess.SubprocessError, KeyError, ValueError, BrokenPipeError):
                finish("native-failed")
                continue
            os.makedirs(os.path.dirname(answer), exist_ok=True)
            with open(answer + ".next", "w") as f:
                json.dump(want, f)
            os.replace(answer + ".next", answer)
            if len(want) < 3:
                finish("fewer-than-3-needed")
                continue
            diff = os.path.join(scratch, "change.diff")
            with open(diff, "wb") as f:
                f.write(git(root, *diff_args))
            chat, other = [], []
            for name in git(root, "ls-files", "-z").decode().rstrip("\0").split("\0"):
                path = os.path.join(root, name)
                if os.path.isfile(path) and not os.path.islink(path):
                    (chat if name in lines else other).append(name)
            try:
                if aider is None or aider.process.poll() is not None:
                    aider = Server(os.path.join(tools, "venv/bin/python"), "-I", os.path.join(HERE, "aider_map.py"))
                maps = aider.ask({"root": root, "chat": sorted(chat), "other": other, "budgets": BUDGETS})
                row = {"commit": commit, "needed": len(want), "given": sum(n in lines for n, _ in want), "budgets": []}
                refused = False
                for budget, text in zip(BUDGETS, maps):
                    rerun = len(state["rows"]) % 10 == 0
                    summary, spans, unequal = pack(binary, root, diff, budget, rerun)
                    if summary is None:
                        refused = True
                        break
                    state["reruns"] = state.get("reruns", 0) + rerun
                    state["reruns_unequal"] += unequal
                    state["over_budget"] += summary["used"] > budget
                    row["budgets"].append([sum(holds(spans, n, l) for n, l in want),
                                           sum(shown(text, root, n, l) for n, l in want),
                                           summary["used"], len(text.encode()), hashlib.sha256(text.encode()).hexdigest()])
            except subprocess.TimeoutExpired:
                finish("measure-timeout")
                continue
            if refused:
                finish("pack-failed")
                continue
            state["rows"].append(row)
            finish()
            print(s["subject"], len(state["rows"]), commit[:9], len(want),
                  [b[:2] for b in row["budgets"]], round(time.monotonic() - start, 1), file=sys.stderr, flush=True)
    if args.only:
        return
    complete = {s["language"] for s, _ in states}
    complete -= {s["language"] for s, st in states if len(st["rows"]) < args.limit}
    if complete:
        write(args.record, [(s, dict(st, rows=st["rows"][:args.limit]))
                            for s, st in states if s["language"] in complete])


def write(record, states):
    means, languages = [], sorted({s["language"] for s, _ in states})
    for language in languages:
        mine = [(s, st) for s, st in states if s["language"] == language]
        for subject in [None] + [s["subject"] for s, _ in mine]:
            rows = [r for s, st in mine if subject in (None, s["subject"]) for r in st["rows"]]
            for i, budget in enumerate(BUDGETS):
                share = lambda f: round(sum(f(r) / r["needed"] for r in rows) / len(rows), 3)
                means.append({"language": language, "subject": subject or "all", "budget": budget, "commits": len(rows),
                              "pack": share(lambda r: r["budgets"][i][0]), "aider": share(lambda r: r["budgets"][i][1]),
                              "aider_with_given_files": share(lambda r: r["budgets"][i][1] + r["given"])})
    head = {"reruns": sum(st.get("reruns", 0) for _, st in states),
            "reruns_unequal": sum(st["reruns_unequal"] for _, st in states),
            "over_budget": sum(st["over_budget"] for _, st in states),
            "skipped": {s["subject"]: dict(sorted(st["skipped"].items())) for s, st in states}}
    rows = [json.dumps([s["subject"], r["commit"], r["needed"], r["given"], *r["budgets"]], separators=(",", ":"))
            for s, st in states for r in st["rows"]]
    with open(os.path.join(HERE, record), "w") as f:
        f.write('{\n"summary": %s,\n"means": [\n%s\n],\n' % (json.dumps(head), ",\n".join(map(json.dumps, means))))
        f.write('"columns": ["subject","commit","needed","needed_in_given_files",'
                '"per budget: pack,aider,pack_bytes,map_bytes,map_sha256"],\n"rows": [\n%s\n]\n}\n' % ",\n".join(rows))


if __name__ == "__main__":
    main()
