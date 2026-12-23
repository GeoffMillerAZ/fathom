"""Records the file histories and the native answers that TestExportedFlipsAgreeWithNativeHistory replays, and
runs bisect on the original files of every history.

    python3 -I record.py --repos DIR --bisect fathom-lang --work EMPTY_DIR --python python3.13 --out ../../../../pkg/lang/change/testdata/exported

DIR holds one bare clone per project of subjects.json, named <project>.git. The files of a project are the
files_per_project files of its language, not tests, not docs, not examples, that exist at the pinned commit and
that the most first-parent commits touched, ties by path. Each step of a history is such a commit, and a step is
recorded as [text, reading], two indexes, and [-1, -1] where the commit removed the file. A recorded text is the
skeleton of declared names, so no code of a project is kept.
"""
import argparse
import collections
import gzip
import json
import os
import pathlib
import subprocess

HERE = pathlib.Path(__file__).resolve().parent
SUFFIX = {"go": ".go", "python": ".py"}


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], capture_output=True, check=True).stdout


def wanted(path, language):
    parts = path.split("/")
    name = parts[-1]
    skipped = {"test", "tests", "testdata", "docs", "examples", "_examples", "vendor"}
    return (name.endswith(SUFFIX[language]) and not skipped & set(parts[:-1])
            and not name.endswith("_test.go") and not name.startswith("test_") and name != "conftest.py")


def chosen(repo, pin, language, count):
    present = set(git(repo, "ls-tree", "-r", "--name-only", pin).decode().splitlines())
    touched = collections.Counter(line for line in git(
        repo, "log", "--first-parent", "--diff-merges=first-parent", "--name-only", "--no-renames", "--format=", pin
    ).decode().splitlines() if line in present and wanted(line, language))
    return sorted(sorted(touched, key=lambda p: (-touched[p], p))[:count])


def steps(repo, pin, path):
    log = git(repo, "log", "--first-parent", "--diff-merges=first-parent", "--reverse", "--raw",
              "--no-abbrev", "--no-renames", "--format=C %H", pin, "--", path).decode()
    return [None if line.split("\t")[0].split()[4] == "D" else line.split()[3]
            for line in log.splitlines() if line.startswith(":")]


def native_flips(history, readings):
    """(name, to, after, at) of each flip by the native readings. A step it did not read is passed over."""
    public = [None if i >= 0 and readings[i].get("unread") else set(readings[i]["public"] if i >= 0 else [])
              for i in history]
    out = set()
    for name in set().union(*(p for p in public if p is not None)):
        last, known = None, 0
        for i, at in enumerate(public):
            if at is None:
                continue
            answer = name in at
            if last is not None and last != answer:
                out.add((name, "yes" if answer else "no", known, i))
            last, known = answer, i
    return out


def tool_flips(args, path, blobs, texts, index):
    """The flips and unknown steps of bisect over the original files."""
    root = pathlib.Path(args.work) / str(index)
    dirs = []
    for i, blob in enumerate(blobs):
        directory = root / str(i)
        directory.mkdir(parents=True)
        if blob:
            (directory / path).parent.mkdir(parents=True, exist_ok=True)
            (directory / path).write_bytes(texts[blob])
        dirs.append(str(i))
    done = subprocess.run([os.path.abspath(args.bisect), "bisect", "-predicate", "exported", *dirs], cwd=root,
                          capture_output=True, check=True)
    flips, unknown = set(), set()
    for row in map(json.loads, done.stdout.splitlines()):
        if row["row"] == "site":
            flips |= {(row["name"], f["to"], f["after"], f["at"]) for f in row["flips"]}
        elif row["row"] == "gap":
            unknown.add(row["step"])
    return flips, unknown


def grade(native, tool, refused, unknown):
    """Counts of one history. A tool flip that spans a step the native parser refused as syntax is ungraded."""
    counts = collections.Counter(flips=len(native))
    left = set(tool)
    for flip in native:
        name, to, after, at = flip
        counts["to_" + to] += 1
        found = [t for t in left if t[:2] == (name, to) and t[2] <= after and at <= t[3]]
        explained = found and all(i in unknown for i in range(found[0][2] + 1, found[0][3]))
        if not explained:
            counts["missed"] += 1
            continue
        left.remove(found[0])
        counts["windows"] += found[0][3] - found[0][2] > 1
    for flip in left:
        counts["ungraded" if refused & set(range(flip[2], flip[3] + 1)) else "extra"] += 1
    return counts


def main():
    parser = argparse.ArgumentParser()
    for name in ("--repos", "--bisect", "--work", "--python", "--out"):
        parser.add_argument(name, required=True)
    args = parser.parse_args()
    subjects = json.loads((HERE / "subjects.json").read_text())
    histories, readings, texts, totals = [], {}, {}, collections.defaultdict(collections.Counter)
    for project in subjects["projects"]:
        language, repo = project["language"], os.path.join(args.repos, project["name"] + ".git")
        paths = chosen(repo, project["commit"], language, subjects["files_per_project"])
        for path in paths:
            blobs = steps(repo, project["commit"], path)
            content = {b: git(repo, "cat-file", "blob", b) for b in set(blobs) if b}
            files = [{"id": b, "path": path, "text": t.decode("utf-8", "replace")} for b, t in sorted(content.items())]
            command = ["go", "run", "."] if language == "go" else [args.python, "-I", str(HERE / "native.py")]
            native = json.loads(subprocess.run(command, cwd=HERE, input=json.dumps(files).encode(),
                                               capture_output=True, check=True,
                                               env={**os.environ, "GOWORK": "off"}).stdout)
            recorded, plain = [], []
            for blob in blobs:
                if not blob:
                    recorded.append([-1, -1])
                    plain.append(-1)
                    continue
                reading = dict(native[blob])
                text = reading.pop("skeleton")
                key = json.dumps(reading, sort_keys=True)
                recorded.append([texts.setdefault(text, len(texts)), readings.setdefault(key, len(readings))])
                plain.append(recorded[-1][1])
            histories.append({"project": project["name"], "language": language, "path": path, "steps": recorded})
            values = [json.loads(k) for k in readings]
            tool, unknown = tool_flips(args, path, blobs, content, len(histories))
            refused = {i for i, r in enumerate(plain) if r >= 0 and values[r].get("unread") == "syntax-error"}
            counts = grade(native_flips(plain, values), tool, refused, unknown)
            counts.update(histories=1, steps=len(blobs))
            totals[language] += counts
            print(project["name"], path, dict(counts), flush=True)
    out = pathlib.Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    write(out / "histories.json.gz", {"histories": histories, "texts": list(texts)})
    write(out / "native.json.gz", [json.loads(r) for r in readings])
    for language, counts in sorted(totals.items()):
        print("total", language, dict(sorted(counts.items())))


def write(path, value):
    data = json.dumps(value, sort_keys=True, separators=(",", ":")).encode()
    path.write_bytes(gzip.compress(data, 9, mtime=0))


if __name__ == "__main__":
    main()
