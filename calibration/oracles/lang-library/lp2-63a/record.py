"""Records the file histories and the native answers that TestFindFlipsAgreesWithNativeHistory replays.

    python3 -I record.py --repos DIR --node-path DIR/node_modules --out ../../../../pkg/lang/change/testdata/flips

DIR holds one bare clone per project of subjects.json, named <project>.git. Each step of a history is a
first-parent commit, up to the pinned one, that touched the file. A step is recorded as [text, reading], two
indexes, and [-1, -1] where the commit removed the file. A text holds only what names an action or an image.
"""
import argparse
import gzip
import json
import os
import pathlib
import subprocess

HERE = pathlib.Path(__file__).resolve().parent


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], capture_output=True, check=True).stdout


def steps(repo, pin, path):
    log = git(repo, "log", "--first-parent", "--diff-merges=first-parent", "--reverse", "--raw",
              "--no-abbrev", "--no-renames", "--format=C %H", pin, "--", path).decode()
    commit, out = None, []
    for line in log.splitlines():
        if line.startswith("C "):
            commit = line[2:]
        elif line.startswith(":"):
            fields = line.split("\t")[0].split()
            out.append((commit, None if fields[4] == "D" else fields[3]))
    return out


def main():
    args = argparse.ArgumentParser()
    for name in ("--repos", "--node-path", "--out"):
        args.add_argument(name, required=True)
    args = args.parse_args()
    subjects = json.loads((HERE / "subjects.json").read_text())
    blobs, histories = {}, []
    for project in subjects["projects"]:
        repo = os.path.join(args.repos, project["name"] + ".git")
        for path in project["paths"]:
            recorded = steps(repo, project["commit"], path)
            for _, blob in recorded:
                if blob and blob not in blobs:
                    blobs[blob] = (path, git(repo, "cat-file", "blob", blob).decode())
            histories.append({"project": project["name"], "path": path, "steps": [b for _, b in recorded]})
    files = [{"id": b, "path": p, "text": t} for b, (p, t) in sorted(blobs.items())]
    workflows = [f for f in files if f["path"].startswith(".github/workflows/")]
    images = [f for f in files if f not in workflows]
    node = {"NODE_PATH": os.path.abspath(args.node_path)}
    # The parsers read the original files. Only the replayed text is reduced.
    native = run("native.cjs", workflows, node)
    native.update(run(None, images, {"GOWORK": "off"}))
    reduced = run("reduce.cjs", workflows, node)
    reduced.update({f["id"]: instructions(f["text"]) for f in images})
    for answer in native.values():
        for site in answer.get("sites") or []:
            del site["line"]
    answers = {b: json.dumps(a, sort_keys=True) for b, a in native.items()}
    # Texts stay in the order the histories meet them, so that versions of one file lie together and compress.
    texts = list(dict.fromkeys(reduced[b] for h in histories for b in h["steps"] if b))
    readings = sorted(set(answers.values()))
    for history in histories:
        history["steps"] = [[texts.index(reduced[b]), readings.index(answers[b])] if b else [-1, -1]
                            for b in history["steps"]]
    out = pathlib.Path(args.out)
    write(out / "histories.json.gz", {"histories": histories, "texts": texts})
    write(out / "native.json.gz", [json.loads(r) for r in readings])


def run(script, files, env):
    command = ["node", str(HERE / script)] if script else ["go", "run", "-mod=mod", "."]
    done = subprocess.run(command, cwd=HERE, input=json.dumps(files).encode(), capture_output=True,
                          check=True, env={**os.environ, **env})
    return json.loads(done.stdout)


def instructions(text):
    """A Dockerfile's parser directives and its FROM and ARG lines, with their continuations."""
    out, keep = [], False
    for line in text.splitlines():
        word = line.split()[:1]
        keep = keep or bool(word and word[0].upper() in ("FROM", "ARG")) or line.startswith(("# syntax=", "# escape="))
        if keep:
            out.append(line)
            keep = line.rstrip().endswith(("\\", "`"))
    return "".join(line + "\n" for line in out)


def write(path, value):
    path.write_bytes(gzip.compress(json.dumps(value, sort_keys=True, separators=(",", ":")).encode(),
                                   compresslevel=9, mtime=0))


if __name__ == "__main__":
    main()
