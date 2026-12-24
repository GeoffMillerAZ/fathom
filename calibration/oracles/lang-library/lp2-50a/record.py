"""Record what pytest and CPython's ast say a change did to a project's tests.

Usage:
  python -I record.py corpus CORPUS_DIR     clone each pin, record truth.tsv
  python -I record.py fixture DIR PYTHON    record DIR/truth.json from DIR/old and DIR/new

A commit is sampled when its diff of the test files removes a line with
`def test` or `assert`, or adds one with `skip` or `xfail`. Each project is
read newest first, up to its pinned number of such commits. A commit whose
record is already in CORPUS_DIR/records.jsonl is not read again.

truth.tsv has one line per commit pytest could read: the project, the parent,
the commit, a digest of the forward and of the reverse lists, and the test
files that failed to collect.
"""
import ast
import hashlib
import io
import json
import os
import re
import subprocess
import sys
import tempfile
import tokenize
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
SKIPS = {"pytest.mark.skip", "pytest.mark.skipif", "pytest.mark.xfail", "pytest.skip", "pytest.xfail",
         "unittest.skip", "unittest.skipIf", "unittest.skipUnless", "self.skipTest"}
TESTS = ["test_*.py", "*/test_*.py", "*_test.py", "*/*_test.py"]


def is_test(path):
    base = os.path.basename(path)
    return base.endswith(".py") and (base.startswith("test_") or base.endswith("_test.py"))


class Module:
    def __init__(self, source):
        self.source = source
        self.tree = ast.parse(source)
        self.imports, self.marks, self.functions, self.classes, self.mark = {}, set(), {}, {}, []
        for node in ast.walk(self.tree):
            if isinstance(node, ast.Import):
                for a in node.names:
                    if a.asname:
                        self.imports[a.asname] = a.name
            elif isinstance(node, ast.ImportFrom) and node.module:
                for a in node.names:
                    self.imports[a.asname or a.name] = node.module + "." + a.name
        for node in self.tree.body:
            if isinstance(node, ast.Assign) and isinstance(node.targets[0], ast.Name):
                name = node.targets[0].id
                if name == "pytestmark":
                    self.mark.append(node.value)
                elif self.skips([node.value]):
                    self.marks.add(name)
        self.walk(self.tree, "")

    def walk(self, node, prefix):
        for child in ast.iter_child_nodes(node):
            if isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef)):
                self.functions[child.lineno] = child
                for d in child.decorator_list:
                    self.functions[d.lineno] = child
            elif isinstance(child, ast.ClassDef):
                self.classes[prefix + child.name] = child
                self.walk(child, prefix + child.name + ".")
            else:
                self.walk(child, prefix)

    def dotted(self, node):
        if isinstance(node, ast.Name):
            return self.imports.get(node.id, node.id)
        if isinstance(node, ast.Attribute):
            head = self.dotted(node.value)
            return head and head + "." + node.attr
        return ""

    def skips(self, nodes):
        count, queue = 0, list(nodes)
        while queue:
            node = queue.pop()
            if isinstance(node, (ast.Name, ast.Attribute)):
                name = self.dotted(node)
                if name in SKIPS or name in self.marks:
                    count += 1
                    continue
            queue.extend(ast.iter_child_nodes(node))
        return count

    def assertions(self, function):
        count = 0
        for statement in function.body:
            for node in ast.walk(statement):
                if isinstance(node, ast.Assert):
                    count += 1
                elif isinstance(node, ast.Call):
                    name = self.dotted(node.func)
                    if name == "pytest.raises" or re.fullmatch(r"self\.assert\w*", name):
                        count += 1
        return count

    def body(self, function):
        """The body's tokens without comments and blank lines."""
        lines = self.source.splitlines(keepends=True)
        text = "".join(lines[function.lineno - 1:function.end_lineno])
        out, depth, named, inside = [], 0, False, False
        for t in tokenize.generate_tokens(io.StringIO("if 1:\n" + text if text[:1] in " \t" else text).readline):
            if t.type == tokenize.OP and t.string in "([{":
                depth += 1
            elif t.type == tokenize.OP and t.string in ")]}":
                depth -= 1
            if inside and t.type not in (tokenize.COMMENT, tokenize.NL, tokenize.ENDMARKER):
                out.append(t.string if t.type not in (tokenize.INDENT, tokenize.DEDENT, tokenize.NEWLINE)
                           else tokenize.tok_name[t.type])
            named = named or t.string == "def"
            if named and depth == 0 and t.string == ":" and not inside:
                inside = True
        while out and out[0] in ("NEWLINE", "INDENT"):
            out.pop(0)
        while out and out[-1] in ("NEWLINE", "DEDENT"):
            out.pop()
        return "\x1f".join(out)


def read(tree, path, cache):
    if path not in cache:
        try:
            with open(os.path.join(tree, path), encoding="utf-8") as f:
                cache[path] = Module(f.read())
        except (OSError, SyntaxError, ValueError):
            cache[path] = None
    return cache[path]


def collect(python, tree, files):
    """The collected tests of files, one per id, the files that failed, and
    whether pytest stopped before collecting, at a conftest or its config."""
    if not files:
        return {}, set(), False
    out = subprocess.run([python, "-I", os.path.join(HERE, "collect.py"), tree, *files],
                         capture_output=True, text=True, timeout=120)
    got = json.loads(out.stdout) if not out.returncode else {"code": 3}
    if got["code"] in (3, 4):
        return {}, set(), True
    cache, tests = {}, {}
    for item in got["items"]:
        key = (item["path"], item["name"])
        module = read(tree, item["file"], cache)
        function = module and module.functions.get(item["line"])
        if key in tests or not function:
            continue
        skips = module.skips(function.decorator_list) + module.skips(function.body)
        own = read(tree, item["path"], cache)
        if own:
            skips += own.skips(own.mark)
        seen = set()
        for file, qualname in item["classes"]:
            holder = read(tree, file, cache) if file and (file, qualname) not in seen else None
            seen.add((file, qualname))
            cls = holder and holder.classes.get(qualname)
            if cls:
                skips += holder.skips(cls.decorator_list)
                skips += holder.skips([s.value for s in cls.body if isinstance(s, ast.Assign)
                                       and getattr(s.targets[0], "id", "") == "pytestmark"])
        tests[key] = {"skips": skips, "assertions": module.assertions(function), "body": module.body(function)}
    return tests, set(got["failed"]), False


def unchanged_bodies(tree, changed):
    """The bodies of the test functions of the test files the change left alone."""
    out = set()
    for root, dirs, files in os.walk(tree):
        dirs[:] = [d for d in dirs if not d.startswith(".")]
        for name in files:
            path = os.path.relpath(os.path.join(root, name), tree)
            if not is_test(path) or path in changed:
                continue
            module = read(tree, path, {})
            for function in (module.functions.values() if module else ()):
                if function.name.startswith("test"):
                    out.add(module.body(function))
    return out


def truth(old, new, homes, failed):
    bodies = {t["body"] for t in new.values()} | homes
    out = {"removed": [], "moved": [], "skipped": [], "weakened": []}
    for key, was in old.items():
        if key[0] in failed:
            continue
        now = new.get(key)
        if now is None:
            out["moved" if was["body"] in bodies else "removed"].append(list(key))
            continue
        if now["skips"] > was["skips"]:
            out["skipped"].append(list(key))
        if now["assertions"] < was["assertions"]:
            out["weakened"].append(list(key))
    return {k: sorted(v) for k, v in out.items()}


def compare(python, old_tree, new_tree, changed):
    """The forward and reverse truth of the changed test files."""
    sides = []
    for tree in (old_tree, new_tree):
        sides.append(collect(python, tree, [p for p in changed if os.path.isfile(os.path.join(tree, p))]))
    (old, old_failed, old_crashed), (new, new_failed, new_crashed) = sides
    if old_crashed or new_crashed:
        empty = {"removed": [], "moved": [], "skipped": [], "weakened": []}
        return {"crashed": True, "failed": [], "forward": empty, "reverse": empty}
    failed = old_failed | new_failed
    return {"failed": sorted(failed),
            "forward": truth(old, new, unchanged_bodies(new_tree, changed), failed),
            "reverse": truth(new, old, unchanged_bodies(old_tree, changed), failed)}


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True, errors="replace",
                          check=True).stdout


def sample(repo, head, limit):
    log = git(repo, "log", "--no-merges", "--format=\x01%H %P", "-p", "--unified=0", "--no-renames", head,
              "--", *TESTS)
    out = []
    for commit in log.split("\x01")[1:]:
        ids = commit.split("\n", 1)[0].split()
        if len(ids) == 2 and re.search(r"(?m)^-[^-].*(def test|assert)|^-\s*(def test|assert)|^\+.*(skip|xfail)", commit):
            out.append(ids)
        if len(out) == limit:
            break
    return out


def extract(repo, commit, to):
    archive = subprocess.Popen(["git", "-C", repo, "archive", commit], stdout=subprocess.PIPE)
    subprocess.run(["tar", "-x", "-C", to], stdin=archive.stdout, check=True)
    if archive.wait():
        raise RuntimeError("git archive failed")


def one(python, repo, project, commit, parent):
    changed = [p for p in git(repo, "diff", "--name-only", "--no-renames", parent, commit).split("\n") if is_test(p)]
    with tempfile.TemporaryDirectory() as tmp:
        for side, at in (("old", parent), ("new", commit)):
            os.mkdir(os.path.join(tmp, side))
            extract(repo, at, os.path.join(tmp, side))
        got = compare(python, os.path.join(tmp, "old"), os.path.join(tmp, "new"), changed)
    return {"project": project, "old": parent, "new": commit, **got}


def digest(truth):
    """One digest of the four lists, "-" when they are all empty."""
    lines = sorted("%s\t%s\t%s\n" % (kind, path, name) for kind, keys in truth.items() for path, name in keys)
    return hashlib.sha256("".join(lines).encode()).hexdigest()[:16] if lines else "-"


def write_truth(records):
    with open(records) as f:
        rows = sorted("\t".join([r["project"], r["old"][:12], r["new"][:12], digest(r["forward"]),
                                 digest(r["reverse"]), ",".join(r["failed"])]) + "\n"
                      for r in map(json.loads, f) if not r.get("crashed"))
    with open(os.path.join(HERE, "truth.tsv"), "w") as f:
        f.writelines(rows)


def corpus(root):
    with open(os.path.join(HERE, "pins.json")) as f:
        pins = json.load(f)
    path = os.path.join(root, "records.jsonl")
    done = set()
    if os.path.exists(path):
        with open(path) as f:
            done = {(r["project"], r["new"]) for r in map(json.loads, f)}
    jobs = []
    for pin in pins:
        name = pin["name"].split("/")[1]
        repo, venv = os.path.join(root, name), os.path.join(root, "venv-" + name)
        if not os.path.isdir(repo):
            subprocess.run(["git", "clone", "-q", "https://github.com/" + pin["name"], repo], check=True)
        if not os.path.isdir(venv):
            subprocess.run(["uv", "venv", "-q", "--python", "3.13", venv], check=True)
            subprocess.run(["uv", "pip", "install", "-q", "--python", venv + "/bin/python", *pin["deps"]], check=True)
        for commit, parent in sample(repo, pin["commit"], pin["commits"]):
            if (name, commit) not in done:
                jobs.append((venv + "/bin/python", repo, name, commit, parent))
    with open(path, "a") as f, ThreadPoolExecutor(3) as pool:
        for record in pool.map(lambda job: one(*job), jobs):
            f.write(json.dumps(record, sort_keys=True) + "\n")
            f.flush()
    write_truth(path)


if __name__ == "__main__":
    if sys.argv[1] == "corpus":
        corpus(os.path.abspath(sys.argv[2]))
    else:
        directory = os.path.abspath(sys.argv[2])
        old, new = os.path.join(directory, "old"), os.path.join(directory, "new")
        changed = []
        for tree in (old, new):
            for root, _, files in os.walk(tree):
                changed += [os.path.relpath(os.path.join(root, f), tree) for f in files if is_test(f)]

        def differs(p):
            a, b = os.path.join(old, p), os.path.join(new, p)
            return not (os.path.isfile(a) and os.path.isfile(b) and open(a, "rb").read() == open(b, "rb").read())

        with open(os.path.join(directory, "truth.json"), "w") as f:
            json.dump(compare(sys.argv[3], old, new, sorted({p for p in changed if differs(p)})), f,
                      indent=1, sort_keys=True)
            f.write("\n")
