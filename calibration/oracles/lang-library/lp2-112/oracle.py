#!/usr/bin/env python3
"""Records which (sources list, changed path) pairs go-task counts as sources.

Each pair gets a scratch directory with one task. `task t` stores the checksum,
the path is appended to or deleted, and `task --status t` exits 1 when the path
is one of the sources. Run: python3 -I oracle.py OUTPUT.json
"""
import json
import os
import subprocess
import sys
import tempfile


def x(pattern):
    return {"exclude": pattern}


# One pattern list against several paths, all relative to the task's folder.
GROUPS = [
    (["src/*.go"], "src/a.go src/.hidden.go src/.go src/a.go.bak src/sub/a.go a.go src/a.py"),
    (["src/**/*.go"], "src/a.go src/.hidden.go src/x/a.go src/x/y/a.go src/.d/a.go src/.d/.a.go a.go src/a.py"),
    (["**/*.go"], "a.go .a.go x/a.go .h/a.go x/y/z/a.go a.py node_modules/a.go .git/a.go"),
    (["src/**"], "src/a src/.a src/x/a src/x/y/a src/.h/a src/h/.a a"),
    (["src/**/*"], "src/a src/.a src/x/a src/.h/a src/.h/.a a"),
    (["**"], "a x/a .a .h/a x/.a"),
    (["src"], "src/a src/x/a"),
    (["src/"], "src/a"),
    (["src/*"], "src/a src/.a src/x/a src/a.b other/a"),
    (["src/.*"], "src/.a src/a src/.a/b"),
    (["src/?a"], "src/.a src/ba src/a src/bba"),
    (["src/*a"], "src/a src/.a src/ba src/.ba"),
    (["src/?*"], "src/.a src/a"),
    (["*/a.go"], "x/a.go .h/a.go a.go x/y/a.go"),
    (["*/**/*.go"], "x/a.go x/y/a.go .h/a.go h/.a.go a.go"),
    (["**/x/*"], "x/a x/.a b/x/a .b/x/a x/y/a"),
    (["**/x/*.go"], "x/a.go x/.a.go b/x/a.go b/x/a.py"),
    (["src/**/x/*"], "src/x/a src/x/.a src/y/x/a src/.y/x/a"),
    (["**/.env"], ".env x/.env .h/.env x/env"),
    (["**/a*"], "a ab .ab x/ab x/.ab .h/ab ba"),
    (["src/**/a/**"], "src/a/b src/a/b/c src/a/.c src/x/a/b src/.x/a/b src/a"),
    (["a/**/b"], "a/b a/x/b a/.x/b a/x/c"),
    (["src/**/**/*.go"], "src/a.go src/.a.go src/x/a.go src/.x/a.go"),
    (["src/**/**"], "src/a src/.a src/.x/a"),
    (["src/**.go"], "src/a.go src/x/a.go src/.a.go"),
    (["./src/*"], "src/a x/src/a"),
    (["src//a"], "src/a"),
    (["src/x/../*.go"], "src/a.go src/x/a.go"),
    (["src/a.go"], "src/a.go src/b.go x/src/a.go"),
    (["a"], "a x/a b"),
    (["src/.a"], "src/.a src/a"),
    (["src/[ab].go"], "src/a.go src/b.go src/c.go"),
    (["src/[a-c]*"], "src/b1 src/d1 src/.b"),
    (["src/a b/*"], ["src/a b/c"]),
    (["src/(a)/*"], "src/(a)/c src/a/c"),
    (["src/a&b"], "src/a&b"),
    (["src/é*"], "src/é1 src/e1"),
    (["src/?"], "src/é src/ab"),
    (["{src,lib}/**/*.go"], "src/a.go lib/x/a.go lib/.x/a.go bin/a.go"),
    (["src/**/*.{go,md}"], "src/a.go src/x/a.md src/.x/a.go src/a.py"),
    (["src/*.{go,md}"], "src/a.go src/a.md src/.a.md src/a.py"),
    (["{a,b}/*"], "a/x b/x c/x"),
    (["src/*", x("src/a")], "src/a src/b"),
    (["src/*", x("src/*.md")], "src/a.md src/a.go"),
    ([x("src/a"), "src/*"], "src/a src/b"),
    (["src/*", x("src/*"), "src/a"], "src/a src/b"),
    (["src/**/*", x("src/**")], "src/a src/.a src/x/a"),
    (["src/**/*", x("src/*")], "src/a src/.a src/x/a"),
    (["src/**/*", x("src/**/*.md")], "src/a.md src/.x/a.md src/a.go"),
    (["**/*.go", x("**/*_test.go"), x("vendor/**")], "a_test.go a.go vendor/a.go vendor/.a.go x/a_test.go"),
]

# Pairs where the matcher is built to answer unknown.
UNKNOWN = [
    (["src/{{.X}}*.go"], "src/a.go"),
    (["src/$X*.go"], "src/a.go"),
    (["src/{a,b}.go"], "src/a.go"),
    (["a{,b}.go"], "a.go"),
    (["src/*.{go}"], "src/a.go"),
    (["{a,{b,c}}/*"], "c/x"),
    (["src/[!b].go"], "src/a.go"),
    (["src/[.]a"], "src/.a"),
    (["src/a\\*"], "src/a*"),
    (["src/*", x("src/{{.X}}a")], "src/a"),
]

# A later or earlier literal pattern decides these, so they are definite.
DECIDED = [
    (["src/{{.X}}*", "src/a"], "src/a"),
    ([x("src/{{.X}}a"), "src/*"], "src/a"),
    (["src/a", x("src/{{.X}}*"), "src/*"], "src/a"),
    (["src/*", x("src/{{.X}}*"), x("src/a")], "src/a"),
    (["src/*", x("src/{{.X}}*")], "lib/a"),
]

# The task's folder, the sources and a path from the tree root.
FOLDERS = [
    ("sub", ["*.go"], "sub/a.go"), ("sub", ["*.go"], "a.go"), ("sub", ["*.go"], "sub/x/a.go"),
    ("sub", ["**/*.go"], "sub/.x/a.go"), ("sub", ["**/*.go"], "other/a.go"),
    ("sub", ["../x/*"], "x/a"), ("sub", ["../x/*"], "sub/x/a"),
    ("sub", ["../*.go"], "a.go"), ("sub/deep", ["../../x/**/*"], "x/.y/a"),
    ("sub", ["**"], "sub/a/b"), ("sub", ["**"], "a"),
]


def run(folder, sources, path, deleted):
    with tempfile.TemporaryDirectory() as root:
        target = os.path.join(root, path)
        os.makedirs(os.path.dirname(target), exist_ok=True)
        with open(target, "w") as f:
            f.write("1")
        if folder:
            os.makedirs(os.path.join(root, folder), exist_ok=True)
        task = {"sources": sources, "cmds": ["echo"]}
        if folder:
            task["dir"] = folder
        with open(os.path.join(root, "Taskfile.yml"), "w") as f:
            json.dump({"version": "3", "tasks": {"t": task}}, f)

        def go(*args):
            return subprocess.run(["task", *args], cwd=root, capture_output=True, timeout=60).returncode

        # A pattern that reaches the checksum folder is never up to date.
        if go("t") != 0 or go("--status", "t") != 0:
            raise SystemExit(f"no stable baseline: {sources} {path}")
        if deleted:
            os.remove(target)
        else:
            with open(target, "a") as f:
                f.write("2")
        return go("--status", "t") != 0


def main():
    cases = []
    for groups, unknown in ((GROUPS, False), (UNKNOWN, True), (DECIDED, False)):
        for sources, paths in groups:
            for path in paths.split() if isinstance(paths, str) else paths:
                cases.append(("", sources, path, unknown))
    cases += [(folder, sources, path, False) for folder, sources, path in FOLDERS]
    out = []
    for i, (folder, sources, path, unknown) in enumerate(cases):
        # Every fourth pair is a deletion.
        deleted = i % 4 == 3
        case = {"sources": sources, "path": path, "affected": run(folder, sources, path, deleted)}
        for key, value in (("dir", folder), ("deleted", deleted), ("unknown", unknown)):
            if value:
                case[key] = value
        out.append(case)
    version = subprocess.run(["task", "--version"], capture_output=True, text=True).stdout.strip()
    with open(sys.argv[1], "w") as f:
        f.write('{"task": %s, "cases": [\n' % json.dumps(version))
        f.write(",\n".join(json.dumps(c, sort_keys=True) for c in out))
        f.write("\n]}\n")
    print(len(out))


if __name__ == "__main__":
    main()
