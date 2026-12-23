"""Seeds one fault at a time into pinned projects, reads each failure with `fathom-lang pack -trace`
and records what it reported beside what the runtime reported. Run:

    python3 -I record.py CHECKOUTS FATHOM_LANG VENV

CHECKOUTS holds one clone per entry of subjects.json at its revision, with the Python projects
installed editable in VENV beside pytest and the Node projects' packages installed.
It writes pkg/lang/change/testdata/trace-anchors.json.gz: frame lines, positions and names only.
"""
import ast
import gzip
import json
import os
import pathlib
import random
import re
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
OUT = HERE.parents[3] / "pkg/lang/change/testdata/trace-anchors.json.gz"
# A subject ends at this many failures, or sooner once it has its share of the bar's 300 frames and 100 in the tree.
FAILURES_PER_SUBJECT = 25
FRAMES_PER_SUBJECT = 120
INSIDE_PER_SUBJECT = 40


def sh(args, **kw):
    return subprocess.run(args, capture_output=True, text=True, errors="replace", **kw)


def sources(root, suffix, skip):
    names = sh(["git", "-C", root, "ls-files", "*" + suffix]).stdout.splitlines()
    return [n for n in names if not skip.search(n)]


def go_sites(root):
    out = []
    for name in sources(root, ".go", re.compile(r"(_test|\.pb|\.gen|\.y)\.go$|(^|/)(testdata|vendor|documentation)/|zz_")):
        folder = (root / name).parent
        if not any(folder.glob("*_test.go")):
            continue
        lines = (root / name).read_text().split("\n")
        if any(line.startswith(("//go:build", "// Code generated")) for line in lines[:5]):
            continue
        out += [(name, i) for i, line in enumerate(lines) if re.match(r"func .*\) .*\{$|func .*\(\) \{$", line)]
    return out


def python_sites(root):
    out = []
    for name in sources(root, ".py", re.compile(r"(^|/)(tests?|docs|examples|scripts)/")):
        for node in ast.walk(ast.parse((root / name).read_text())):
            if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
                continue
            body = node.body
            if isinstance(body[0], ast.Expr) and isinstance(body[0].value, ast.Constant):
                body = body[1:]
            if body and isinstance(body[0], (ast.Assign, ast.Expr, ast.Return, ast.Raise)) and body[0].lineno > node.lineno:
                out.append((name, body[0].lineno - 1, body[0].col_offset))
    return out


def node_sites(root):
    out = []
    shape = re.compile(r"(?!\s*(if|for|while|switch|catch|else)\b)(.*\bfunction\b.*\)\s*\{|\s+(async )?(static )?[\w$]+ ?\([^()]*\) \{)$")
    for name in sources(root, ".js", re.compile(r"(^|/)(tests?|__tests__|examples|benchmarks?|bench|docs|dist)/|config")):
        lines = (root / name).read_text().split("\n")
        out += [(name, i) for i, line in enumerate(lines) if shape.match(line)]
    return out


def seeded(language, root, site, env, subject, out):
    """Runs the tests with one fault at site and returns (trace, native frames), or None."""
    path = root / site[0]
    before = path.read_text()
    lines = before.split("\n")
    helper = None
    try:
        if language == "go":
            lines[site[1]] += " panic(lp2Seed());"
            package = re.search(r"^package (\w+)", before, re.M).group(1)
            helper = path.parent / "zz_lp2_seed.go"
            helper.write_text((HERE / "lp2seed.go.txt").read_text().replace("PACKAGE", package))
            args = ["go", "test", "-vet=off", "-count=1", "-timeout=60s", "./" + os.path.dirname(site[0])]
        elif language == "python":
            line, col = lines[site[1]], site[2]
            lines[site[1]] = line[:col] + "__import__('lp2seed').seed(); " + line[col:]
            args = [env["LP2_PYTEST"], "-x", "-q", "-p", "lp2seed", "-p", "no:cacheprovider", "tests"]
        else:
            lines[site[1]] += " globalThis.lp2seed();"
            args = subject["test"]
        path.write_text("\n".join(lines))
        try:
            run = sh(args, cwd=root, env=env, timeout=180)
        except subprocess.TimeoutExpired:
            return None
    finally:
        path.write_text(before)
        if helper:
            helper.unlink()
    if not out.exists():
        return None
    record = out.read_text()
    out.unlink()
    if language != "go":
        record = json.loads(record)
        return record["trace"], record["native"]
    text = run.stdout + run.stderr
    if "\ngoroutine " not in text:
        return None
    native = [[f, int(n)] for f, n in (line.split("\t") for line in record.splitlines())]
    return text[text.index("\ngoroutine ") + 1:].split("\n\n")[0], native


def keep(language, trace):
    """The lines of a trace that write frames, with no message, value or source text."""
    out, last = [], ""
    for line in trace.split("\n"):
        if language == "go":
            if re.match(r"\t.*\.(go|s):\d+", line):
                out += [re.sub(r"\(.*\)$", "(...)", last) if not last.startswith("created by ") else last, line]
            elif line.startswith("goroutine "):
                out.append(line)
        elif language == "python":
            if line.startswith(("Traceback ", "The above exception", "During handling")) or re.match(r'\s*File ".*", line \d+', line):
                out.append(line)
        elif re.match(r"\s*at ", line):
            out.append(line)
        last = line
    return "\n".join(out) + "\n"


def main():
    checkouts, binary, venv = (pathlib.Path(a).resolve() for a in sys.argv[1:4])
    scratch = pathlib.Path(tempfile.mkdtemp())
    goenv = json.loads(sh(["go", "env", "-json", "GOROOT", "GOMODCACHE"]).stdout)
    pybase = sh([str(venv / "bin/python"), "-I", "-c", "import sys;print(sys.base_prefix)"]).stdout.strip()
    subjects = json.loads((HERE / "subjects.json").read_text())
    record, unchecked = [], []
    # A finished subject is kept here, so a run that was stopped goes on from the next one.
    parts = os.environ.get("LP2_RECORD_PARTS") and pathlib.Path(os.environ["LP2_RECORD_PARTS"])
    if parts:
        parts.mkdir(parents=True, exist_ok=True)
    for subject in subjects:
        language, name = subject["language"], subject["subject"]
        part = parts and parts / (name + ".json")
        if part and part.exists():
            done = json.loads(part.read_text())
            record.append(done["record"])
            unchecked += done["unchecked"]
            continue
        before = len(unchecked)
        root = checkouts / name
        out = scratch / "record"
        env = dict(os.environ, LP2_OUT=str(out), LP2_PYTEST=str(venv / "bin/pytest"), PYTHONPATH=str(HERE),
                   PYTHONDONTWRITEBYTECODE="1", NODE_OPTIONS="--require " + str(HERE / "lp2seed.js"))
        sites = {"go": go_sites, "python": python_sites, "node": node_sites}[language](root)
        random.Random(58).shuffle(sites)
        hidden = [(str(root), "/w/" + name), (str(venv), "/venv"), (goenv["GOMODCACHE"], "/gomod"),
                  (goenv["GOROOT"], "/goroot"), (pybase, "/python"), (str(HERE), "/hook")]

        def hide(text):
            for real, shown in hidden:
                text = text.replace(real, shown)
            return text

        failures, used, frames, inside = [], {}, 0, 0
        for site in sites:
            if len(failures) >= FAILURES_PER_SUBJECT or (frames >= FRAMES_PER_SUBJECT and inside >= INSIDE_PER_SUBJECT):
                break
            got = seeded(language, root, site, env, subject, out)
            if got is None:
                continue
            trace = keep(language, hide(got[0]))
            native = [[hide(f.removeprefix("file://")), n] for f, n in got[1]]
            (scratch / "trace").write_text(hide(got[0]))
            # The CLI reads the whole printed trace, the record only its frame lines.
            for _ in range(3):
                run = sh([str(binary), "pack", "-root", str(root), "-trace", str(scratch / "trace"), "-budget", "1"])
                if "deadline exceeded" not in run.stderr:
                    break
            # npm links under node_modules are unread to pack, which says so with exit 1.
            if "deadline exceeded" in run.stderr:
                unchecked.append(name)
            elif run.returncode != 0 and "tree read incomplete" not in run.stderr:
                sys.exit(f"{name} {site[:2]}: pack exit {run.returncode}: {run.stderr}")
            for row in map(json.loads, run.stdout.splitlines()):
                if row["row"] == "frame" and [f"/w/{name}/{row['path']}", row["line"]] not in native:
                    sys.exit(f"{name} {site[:2]}: pack reports {row['path']}:{row['line']}, the runtime does not")
            for f, _ in native:
                if f.startswith(f"/w/{name}/"):
                    used.setdefault(f.rsplit("/", 1)[1], None)
            for f in re.findall(r'([^\s"(/\\]+\.(?:go|py|js|mjs|cjs|ts|s))(?=:\d|", line)', trace):
                used.setdefault(f, None)
            failures.append({"file": site[0], "line": site[1] + 1, "trace": trace, "native": native})
            frames += len(native)
            inside += sum(f.startswith(f"/w/{name}/") and "/node_modules/" not in f for f, _ in native)
            print(name, len(failures), frames, inside, file=sys.stderr)
        # The tree as far as the reader looks: the files sharing a name with a frame, and their lengths.
        files = {}
        for path in sh(["git", "-C", str(root), "ls-files"]).stdout.splitlines():
            if path.rsplit("/", 1)[-1] in used:
                files[path] = len((root / path).read_bytes().splitlines())
        modules = [line.split()[1] for p in sh(["git", "-C", str(root), "ls-files", "go.mod", "*/go.mod"]).stdout.splitlines()
                   for line in (root / p).read_text().splitlines() if line.startswith("module ")]
        record.append({"subject": name, "language": language, "revision": subject["revision"],
                       "modules": modules, "files": files, "failures": failures})
        if part:
            part.write_text(json.dumps({"record": record[-1], "unchecked": unchecked[before:]}))
    print(f"traces the CLI did not answer within its deadline: {len(unchecked)}", file=sys.stderr)
    OUT.write_bytes(gzip.compress((json.dumps(record, sort_keys=True, separators=(",", ":")) + "\n").encode(), 9, mtime=0))


main()
