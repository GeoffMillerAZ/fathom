"""LP2-26: seed one fault per changed file on recorded history and check that
every failing test lies in the superset `fathom-lang affected` prints.

    python3 run.py SCRATCH SUBJECT...   run the subjects in turn, resumable
    python3 run.py SCRATCH -report      print the tables of the reading

SCRATCH holds clones/<name>, fathom-lang, mutate (built from mutate.go) and
venv (Python with pytest, pytest-timeout and the subject's test imports).
Results are SCRATCH/<name>.jsonl, one line per case.
"""
import ast, hashlib, json, os, re, signal, subprocess, sys, time

HERE = os.path.dirname(os.path.abspath(__file__))
TRIES = 8  # candidates tried until one compiles


def subjects():
    rows = [l.split("\t") for l in open(os.path.join(HERE, "subjects.tsv")) if not l.startswith("#")]
    return {r[0]: {"repo": r[1], "commit": r[2], "lang": r[4], "want": int(r[5]),
                   "source": r[6].strip()} for r in rows}


def run(args, cwd, env=None, timeout=300):
    p = subprocess.Popen(args, cwd=cwd, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                         start_new_session=True)
    try:
        out, _ = p.communicate(timeout=timeout)
        return p.returncode, out.decode(errors="replace")
    except subprocess.TimeoutExpired:
        os.killpg(p.pid, signal.SIGKILL)
        out, _ = p.communicate()
        return -9, out.decode(errors="replace")


def git(tree, *args):
    return run(["git", *args], tree)[1]


def files_under(tree):
    return git(tree, "ls-files").splitlines()


class Go:
    def __init__(self, scratch, tree):
        self.tree = tree
        self.mutator = os.path.join(scratch, "mutate")
        self.env = dict(os.environ, GOMAXPROCS="3", GOCACHE=os.path.join(scratch, "gocache"), GOWORK="off")

    def nested(self):
        return tuple(f[:-len("go.mod")] for f in files_under(self.tree) if f.endswith("/go.mod"))

    def source(self, p):
        if not p.endswith(".go") or p.endswith("_test.go") or "testdata/" in p or p.startswith(self.nested() or "\0"):
            return False
        return not re.search(rb"(?m)^// Code generated .* DO NOT EDIT\.$", open(os.path.join(self.tree, p), "rb").read())

    def test_files(self):
        return [f for f in files_under(self.tree) if f.endswith("_test.go") and not f.startswith(self.nested() or "\0")]

    def count(self, p):
        code, out = run([self.mutator, p], self.tree)
        return int(out) if code == 0 else 0

    def seed(self, p, i):
        code, out = run([self.mutator, p, str(i)], self.tree)
        if code != 0:
            return None
        if run(["nice", "go", "test", "-vet=off", "-p", "3", "-run", "^$", "./..."], self.tree, self.env)[0] != 0:
            return None
        return out.strip()

    def suite(self):
        """Failing tests as (id, test files). None when nothing ran."""
        module = re.search(r"(?m)^module\s+(\S+)", open(os.path.join(self.tree, "go.mod")).read())[1]
        code, out = run(["nice", "go", "test", "-json", "-vet=off", "-p", "3", "-timeout", "40s", "./..."],
                        self.tree, self.env, 400)
        events = [json.loads(l) for l in out.splitlines() if l.startswith("{")]
        if not events:
            return None
        tests, broken = set(), set()
        for e in events:
            if e.get("Action") == "fail" and "Package" in e:
                if "Test" in e:
                    tests.add((e["Package"], e["Test"].split("/")[0]))
                else:
                    broken.add(e["Package"])
        found = {}
        all_tests = self.test_files()
        def folder(package):
            d = package[len(module):].strip("/")
            return d, [f for f in all_tests if os.path.dirname(f) == d]
        for package, name in tests:
            d, inside = folder(package)
            at = [f for f in inside if re.search(rf"(?m)^func {re.escape(name)}\b", open(os.path.join(self.tree, f)).read())]
            found[f"{d or '.'}:{name}"] = at or inside
        for package in broken - {p for p, _ in tests}:
            d, inside = folder(package)
            found[f"{d or '.'}:(package)"] = inside
        return found

    def golist(self, path):
        """Test folders whose test binary depends on the folder of path."""
        code, out = run(["go", "list", "-test", "-json=ImportPath,Deps,Dir,ForTest", "./..."], self.tree, self.env)
        if code != 0:
            return None
        decoder, at, packages = json.JSONDecoder(), 0, []
        while (out := out.rstrip()) and at < len(out):
            value, at = decoder.raw_decode(out, at)
            packages.append(value)
            while at < len(out) and out[at].isspace():
                at += 1
        root = os.path.realpath(self.tree)
        folder = lambda p: os.path.relpath(os.path.realpath(p["Dir"]), root)
        changed = os.path.dirname(path) or "."
        targets = {p["ImportPath"].split(" ")[0] for p in packages
                   if folder(p) == changed and not p["ImportPath"].endswith(".test")}
        want = set()
        for p in packages:
            if p["ImportPath"].endswith(".test"):
                if targets & {d.split(" ")[0] for d in p.get("Deps", [])}:
                    want.add(folder(p))
        return sorted(want)


class Python:
    def __init__(self, scratch, tree, source):
        self.tree, self.sources = tree, source + "/"
        self.python = os.path.join(scratch, "venv/bin/python")
        root = os.path.join(tree, os.path.dirname(source))
        self.env = dict(os.environ, PYTHONPATH=root, PYTHONDONTWRITEBYTECODE="1")

    def source(self, p):
        return p.endswith(".py") and p.startswith(self.sources)

    def test_files(self):
        return [f for f in files_under(self.tree) if re.fullmatch(r"tests/(.*/)?(test_[^/]*|[^/]*_test)\.py", f)]

    def candidates(self, p):
        """(start, end, replacement, rule, line) in byte offsets, in source order."""
        src = open(os.path.join(self.tree, p), "rb").read()
        starts = [0]
        for line in src.splitlines(True):
            starts.append(starts[-1] + len(line))
        span = lambda n: (starts[n.lineno - 1] + n.col_offset, starts[n.end_lineno - 1] + n.end_col_offset)
        swaps = {ast.Eq: "!=", ast.NotEq: "==", ast.Lt: "<=", ast.LtE: "<", ast.Gt: ">=", ast.GtE: ">",
                 ast.Is: "is not", ast.IsNot: "is", ast.In: "not in", ast.NotIn: "in"}
        found, skip = [], set()
        tree = ast.parse(src)
        for n in ast.walk(tree):
            # Annotations, docstrings and type-checking blocks never run.
            dead = [getattr(n, "annotation", None), getattr(n, "returns", None)]
            if isinstance(n, ast.Expr) and isinstance(n.value, ast.Constant):
                dead.append(n)
            if isinstance(n, ast.If) and "TYPE_CHECKING" in ast.dump(n.test):
                dead.append(n.test)
                dead.extend(n.body)
            if isinstance(n, ast.JoinedStr):
                dead.extend(n.values)
            for d in dead:
                if d is not None:
                    skip.update(map(id, ast.walk(d)))
        for n in ast.walk(tree):
            if id(n) in skip:
                continue
            if isinstance(n, (ast.If, ast.While, ast.IfExp)):
                a, b = span(n.test)
                found.append((a, b, b"not (" + src[a:b] + b")", "negate-condition", n.lineno))
            elif isinstance(n, ast.Compare) and len(n.ops) == 1:
                a, b = span(n.left)[1], span(n.comparators[0])[0]
                found.append((a, b, f" {swaps[type(n.ops[0])]} ".encode(), "swap-operator", n.lineno))
            elif isinstance(n, ast.Constant):
                v = n.value
                if isinstance(v, bool):
                    new, rule = repr(not v), "flip-bool"
                elif isinstance(v, int):
                    new, rule = repr(v + 1), "change-int"
                elif isinstance(v, str):
                    new, rule = repr(v + "_"), "change-string"
                else:
                    continue
                found.append((*span(n), new.encode(), rule, n.lineno))
        return sorted(found)

    def count(self, p):
        try:
            return len(self.candidates(p))
        except SyntaxError:
            return 0

    def seed(self, p, i):
        a, b, new, rule, line = self.candidates(p)[i]
        path = os.path.join(self.tree, p)
        src = open(path, "rb").read()
        out = src[:a] + new + src[b:]
        try:
            compile(out, p, "exec")
        except SyntaxError:
            return None
        open(path, "wb").write(out)
        return f"{rule} {line}"

    def suite(self):
        code, out = run(["nice", self.python, "-m", "pytest", "-q", "-rfE", "--tb=no", "-p", "no:cacheprovider",
                         "--timeout=10", "-o", "console_output_style=classic", "tests"], self.tree, self.env, 200)
        found = {}
        for m in re.finditer(r"(?m)^(?:FAILED|ERROR) (tests/[^\s:\[]+\.py)(::[^\s\[]+)?", out):
            found[m[1] + (m[2] or "")] = [m[1]]
        if code != 0 and not found:
            # conftest or the package did not import, or the run hung: every file fails.
            return {f"{f}::(file)": [f] for f in self.test_files()}
        return found


def affected(scratch, tree, path):
    code, out = run([os.path.join(scratch, "fathom-lang"), "affected", path], tree)
    answer = json.loads(out)
    paths = lambda key: {f["path"] for f in answer[key]}
    unread = {s["path"] for s in answer["skipped"]}
    return code, paths("core"), paths("core") | paths("widened"), unread


def language(scratch, tree, subject):
    if subject["lang"] == "go":
        return Go(scratch, tree)
    return Python(scratch, tree, subject["source"])


def measure(scratch, name):
    subject = subjects()[name]
    tree = os.path.join(scratch, "clones", name)
    lang = language(scratch, tree, subject)
    log = os.path.join(scratch, name + ".jsonl")
    done = {}
    if os.path.exists(log):
        for line in open(log):
            case = json.loads(line)
            done[case["commit"], case["path"]] = case
    noticed = sum(c["state"] == "noticed" for c in done.values())
    history = git(tree, "log", "--no-merges", "--format=%H", subject["commit"]).split()
    for commit in history:
        if noticed >= subject["want"]:
            break
        changed = git(tree, "diff-tree", "-r", "--root", "--no-commit-id", "--name-only", "--no-renames",
                      "--diff-filter=AM", commit).split()
        if not any(p.endswith((".go", ".py")) for p in changed):
            continue
        git(tree, "checkout", "-q", "-f", commit)
        git(tree, "clean", "-qfdx")
        paths = sorted(p for p in changed if lang.source(p) and (commit, p) not in done and lang.count(p))
        if not paths:
            continue
        baseline = lang.suite()
        for path in paths:
            if noticed >= subject["want"]:
                break
            began = time.time()
            case = {"commit": commit, "path": path, "state": "no-baseline"}
            # A suite that does not run at all cannot show a new failure.
            ran = baseline is not None and not any(t.endswith("::(file)") for t in baseline)
            if ran and len(baseline) < 40:
                code, core, superset, unread = affected(scratch, tree, path)
                golist = lang.golist(path) if subject["lang"] == "go" else None
                all_tests = lang.test_files()
                n = lang.count(path)
                first = int(hashlib.sha256(f"{commit}:{path}".encode()).hexdigest(), 16) % n
                case["state"] = "no-compile"
                for k in range(min(n, TRIES)):
                    fault = lang.seed(path, (first + k) % n)
                    if fault is None:
                        git(tree, "checkout", "-q", "--", path)
                        continue
                    failing = lang.suite()
                    git(tree, "checkout", "-q", "--", path)
                    git(tree, "clean", "-qfdx")
                    if failing is None:
                        case["state"] = "no-run"
                        break
                    new = {t: f for t, f in failing.items() if t not in baseline}
                    out = {t: f for t, f in new.items() if not f or not set(f) <= superset}
                    unknown = sorted(t for t, f in out.items() if f and set(f) - superset <= unread)
                    case.update(
                        state="noticed" if new else "unnoticed", fault=fault, exit=code,
                        baseline_failing=sorted(baseline), failing=len(new),
                        misses=sorted(set(out) - set(unknown)), unknown=unknown,
                        failing_in_core=sum(bool(f) and set(f) <= core for f in new.values()),
                        tests=len(all_tests), superset=len(superset & set(all_tests)),
                        core=len(core & set(all_tests)))
                    if golist is not None:
                        folders = {os.path.dirname(f) or "." for f in core if f.endswith("_test.go")}
                        case.update(golist=len(golist), golist_in_core=len(set(golist) & folders),
                                    golist_not_in_core=sorted(set(golist) - folders))
                    break
            noticed += case["state"] == "noticed"
            done[commit, path] = case
            with open(log, "a") as f:
                f.write(json.dumps(case, sort_keys=True) + "\n")
            print(name, noticed, case["state"], commit[:10], path, len(case.get("misses", [])),
                  f"{time.time() - began:.0f}s", flush=True)
    git(tree, "checkout", "-q", "-f", subject["commit"])


def quantile(values, q):
    values = sorted(values)
    return values[max(0, -int(-q * len(values) // 1) - 1)]


def report(scratch):
    total = []
    print("| Subject | Noticed | Unnoticed | Other | Commits | Files | Failing tests | Misses | Unknown "
          "| Superset median | Superset 0.90 | Core median | Core 0.90 | Failing in core |")
    print("|" + "---|" * 14)
    lists = []
    for name in subjects():
        cases = [json.loads(l) for l in open(os.path.join(scratch, name + ".jsonl"))]
        hit = [c for c in cases if c["state"] == "noticed"]
        total += hit
        lists.append((name, cases, hit))
    for name, cases, hit in lists + [("all", [c for _, cs, _ in lists for c in cs], total)]:
        share = lambda key, q: f"{quantile([c[key] / c['tests'] for c in hit], q):.2f}"
        failing = sum(c["failing"] for c in hit)
        print("|", " | ".join(map(str, [
            name, len(hit), sum(c["state"] == "unnoticed" for c in cases),
            sum(c["state"] not in ("noticed", "unnoticed") for c in cases),
            len({c["commit"] for c in hit}), len({c["path"] for c in hit}), failing,
            sum(len(c["misses"]) for c in hit), sum(len(c["unknown"]) for c in hit),
            share("superset", .5), share("superset", .9), share("core", .5), share("core", .9),
            f"{sum(c['failing_in_core'] for c in hit)}/{failing}"])), "|")
    print()
    for name, cases, hit in lists:
        listed = [c for c in cases if "golist" in c]
        if listed:
            print(f"{name}: core holds {sum(c['golist_in_core'] for c in listed)} of "
                  f"{sum(c['golist'] for c in listed)} test folders go list names, over {len(listed)} faults.")
    print()
    print("| Subject | Noticed | Superset smaller than all tests | Whole suite | Share whole suite |")
    print("|" + "---|" * 5)
    for name, cases, hit in lists + [("all", [], total)]:
        whole = sum(c["superset"] >= c["tests"] for c in hit)
        print(f"| {name} | {len(hit)} | {len(hit) - whole} | {whole} | {whole / len(hit):.2f} |")
    print()
    for name, cases, _ in lists:
        for c in cases:
            for t in c.get("misses", []):
                print("miss", name, c["commit"][:10], c["path"], c["fault"], t)


if __name__ == "__main__":
    if sys.argv[2:] == ["-report"]:
        report(sys.argv[1])
    else:
        for name in sys.argv[2:]:
            measure(sys.argv[1], name)
