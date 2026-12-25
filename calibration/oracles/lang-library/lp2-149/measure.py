"""Compare fathom-lang check, function lines and signatures with bash 5.

usage: python3 -I measure.py BASH FATHOM_LANG OUT_DIR CHECKOUT...

A shell file is a tracked file that ends in .sh or .bash, or starts with a bash
or sh "#!" line, and that the tool reads as dialect bash. Nothing in a checkout
is run: bash only parses. Each valid file seeds one invalid script with the
mutations of lp2-83. OUT_DIR gets one JSON per project with counts, positions
and names, and no file content. A saved project is not read again.
"""
import collections
import importlib.util
import json
import pathlib
import re
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


judge = load("judge", HERE.parent / "lp2-84" / "judge.py")
sys.modules["judge"] = judge
sys.path.append(str(HERE.parent / "lp2-83"))
seeding = load("seeding", HERE.parent / "lp2-83" / "measure.py")
listing = load("listing", HERE.parent / "lp2-84" / "measure.py")

# A function head bash prints, at any depth.
ANY = re.compile(r"([^\s;(){}]+) \(\) $", re.M)
FIRST = re.compile(r"^(?:function )?([^\s;(){}]+) \(\) $", re.M)
# A compound command, so a function, can only end on a line that holds one of these.
CLOSER = re.compile(rb"\}|\)|\]\]|\b(fi|done|esac)\b")


def end_of(bash, lines, line, column):
    """The first line up to which bash accepts the text from column of line.

    The text is also cut after each closer on its last line, so that what
    follows a function on that line, such as "&&" or ";;", is left out.
    """
    for end in range(line, len(lines) + 1):
        head = lines[line - 1:end - 1]
        last = lines[end - 1]
        if end == line:
            last = last[column:]
        elif head:
            head = [head[0][column:], *head[1:]]
        for closer in CLOSER.finditer(last):
            text = b"\n".join([*head, last[:closer.end()]]) + b"\n"
            if judge.parses(bash, text):
                return end, text
    return None, None


def span(bash, lines, name, line):
    """The last line bash gives the function that starts on line, else None."""
    if line < 1 or line > len(lines):
        return None
    word = re.escape(name.encode())
    head = rb"(\bfunction[ \t]+" + word + rb"(?![\w:.-])|(?<![\w:.-])" + word + rb"[ \t]*\([ \t]*\))"
    start = re.search(head, lines[line - 1])
    if not start:
        return None
    end, text = end_of(bash, lines, line, start.start())
    if end is None:
        return None
    out = judge.run(bash, ["--pretty-print", "/dev/stdin"], text)
    found = FIRST.findall(out.stdout.decode("utf-8", "replace"))
    return end if found[:1] == [name] else None


def functions(bash, tool, root, names, printed):
    n = collections.Counter()
    misses = []
    for got in listing.extract(tool, root, names):
        name = got["path"].removeprefix(str(root) + "/")
        if name not in printed:
            continue
        result = got.get("result") or {}
        symbols = [s for s in result.get("symbols") or [] if s["kind"] == "BashFunction"]
        theirs = collections.Counter(ANY.findall(printed[name]))
        if got.get("error") or result.get("skipped") or "shell-functions-unknown" in json.dumps(result.get("notes") or []):
            n["files_unknown"] += 1
            n["functions_in_unknown_files"] += sum(theirs.values())
            continue
        n["files_whole"] += 1
        n["bash_functions"] += sum(theirs.values())
        n["listed"] += len(symbols)
        ours = collections.Counter(s["name"] for s in symbols)
        for f, count in (theirs - ours).items():
            n["missed"] += count
            misses.append([name, "missed", f])
        for f, count in (ours - theirs).items():
            n["invented"] += count
            misses.append([name, "invented", f])
        lines = (root / name).read_bytes().split(b"\n")
        for s in symbols:
            if s["signature"] == s["name"] + "()":
                n["signature_ok"] += 1
            else:
                misses.append([name, "signature", s["name"], s["line"]])
            end = span(bash, lines, s["name"], s["line"])
            verdict = "unjudged" if end is None else "ok" if end == s["end_line"] else "wrong_end"
            n["range_" + verdict] += 1
            if verdict != "ok":
                misses.append([name, verdict, s["name"], s["line"], s["end_line"]])
    return n, misses


def project(bash, tool, root):
    n = collections.Counter()
    names = sorted(listing.shell_files(root))
    rows = {r["path"]: r for r in seeding.check(tool, root, names)}
    names = [p for p in names if rows[p]["dialect"] == "bash"]
    n["files"] = len(names)
    printed, misses, seeds = {}, [], []
    for p in names:
        text = judge.pretty(bash, str(root / p))
        row = rows[p]
        if text is None:
            n["bash_rejects"] += 1
            n["bash_rejects_read_clean"] += row["clean"]
            continue
        printed[p] = text
        n["valid"] += 1
        if not row["checked"]:
            n["valid_unknown"] += 1
            misses.append([p, "valid-unknown"])
        elif not row["clean"]:
            n["valid_not_clean"] += 1
            misses.append([p, "valid-not-clean", seeding.verdict(row)["line"]])
    with tempfile.TemporaryDirectory() as tmp:
        for index, p in enumerate(printed):
            text = (root / p).read_bytes().decode("utf-8", "surrogateescape")
            for k in range(len(seeding.MUTATIONS)):
                kind, mutate = seeding.MUTATIONS[(index + k) % len(seeding.MUTATIONS)]
                changed = mutate(text)
                if changed is None:
                    continue
                src = changed.encode("utf-8", "surrogateescape")
                if not seeding.accepts(bash, src):
                    # A first "#!" line or the suffix keeps the file shell.
                    file = f"{len(seeds)}.sh"
                    pathlib.Path(tmp, file).write_bytes(src)
                    seeds.append((file, p, kind))
                    break
        got = {r["path"]: r for r in seeding.check(tool, tmp, [s[0] for s in seeds])}
    for file, p, kind in seeds:
        row = got[file]
        n["seeded"] += 1
        n["seeded_not_clean"] += not row["clean"]
        n["seeded_unknown"] += not row["checked"]
        if row["clean"]:
            misses.append([p, "seed-read-clean", kind])
    found, more = functions(bash, tool, root, names, printed)
    n.update(found)
    return {"counts": dict(sorted(n.items())), "misses": sorted(misses + more, key=json.dumps)}


def main(bash, tool, out, checkouts):
    out = pathlib.Path(out)
    for checkout in checkouts:
        root = pathlib.Path(checkout).resolve()
        saved = out / (root.name + ".json")
        if saved.exists():
            continue
        commit = subprocess.run(["git", "-C", str(root), "rev-parse", "HEAD"],
                                capture_output=True, text=True, check=True).stdout.strip()
        row = {"judge": judge.version(bash), "commit": commit, **project(bash, tool, root)}
        saved.write_text(json.dumps(row, indent=1) + "\n")
        print(root.name, row["counts"], flush=True)


if __name__ == "__main__":
    main(sys.argv[1], str(pathlib.Path(sys.argv[2]).resolve()), sys.argv[3], sys.argv[4:])
