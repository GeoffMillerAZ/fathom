"""Compare fathom-lang's shell functions and calls with bash 5 over checkouts.

usage: python3 -I measure.py BASH FATHOM_LANG OUT_DIR CHECKOUT...

Every tracked file that ends in .sh or .bash, or starts with a bash or sh
"#!" line, is read. Nothing in a checkout is run: bash only parses. A project
already saved in OUT_DIR is not read again.
"""
import collections
import json
import pathlib
import re
import subprocess
import sys

sys.path.append(str(pathlib.Path(__file__).parent))
import judge  # noqa: E402

SHEBANG = re.compile(rb"^#!.*\b(ba)?sh\b")


def shell_files(root):
    out = subprocess.run(["git", "-C", str(root), "ls-files", "-s", "-z"],
                         capture_output=True, check=True).stdout.decode()
    for row in filter(None, out.split("\0")):
        meta, name = row.split("\t", 1)
        path = root / name
        if not meta.startswith("100") or not path.is_file():
            continue
        if path.suffix in (".sh", ".bash"):
            yield name
        elif not path.suffix:
            with path.open("rb") as f:
                if SHEBANG.match(f.readline(200)):
                    yield name


def extract(tool, root, names):
    for at in range(0, len(names), 40):
        out = subprocess.run([tool, "extract", "-root", str(root), *[str(root / n) for n in names[at:at + 40]]],
                             capture_output=True, timeout=300)
        yield from json.loads(out.stdout)["files"]


def heads(bash, src):
    """The top-level functions of a text that bash parses, else None."""
    if not judge.parses(bash, src):
        return None
    out = judge.run(bash, ["--pretty-print", "/dev/stdin"], src)
    text = out.stdout.decode("utf-8", "replace")
    return judge.HEAD.findall(text), text


def span(bash, lines, name, line, end):
    """Whether bash reads one function from line through end, and no sooner."""
    def text(to):
        return b"\n".join(lines[line - 1:to]) + b"\n"
    got = heads(bash, text(end))
    if got is None:
        return "unjudged"
    found, printed = got
    if not found or found[0] != name:
        return "unjudged"
    if end > line and judge.parses(bash, text(end - 1)):
        sooner = heads(bash, text(end - 1))
        if sooner and sooner[0][:1] == [name]:
            return "wrong-end"
    alone = found == [name] and re.match(r"(function )?" + re.escape(name) + r" \(\) \n", printed)
    return "right" if alone else "shared-line"


def project(bash, tool, root, keywords):
    n = collections.Counter()
    misses = []
    names = sorted(shell_files(root))
    n["files"] = len(names)
    for got in extract(tool, root, names):
        name = got["path"].removeprefix(str(root) + "/")
        result = got.get("result") or {}
        symbols = [s for s in result.get("symbols") or [] if s["kind"] == "BashFunction"]
        calls = [r["to"] for r in result.get("references") or [] if r["edge"] == "call"]
        n["calls"] += len(calls)
        n["reserved_calls"] += sum(c in keywords for c in calls)
        printed = judge.pretty(bash, str(root / name))
        if printed is None:
            n["rejected_by_bash"] += 1
            continue
        if result.get("skipped") or got.get("error"):
            n["not_read"] += 1
        top = collections.Counter(judge.HEAD.findall(printed))
        any_level = set(re.findall(r"([^\s;(){}]+) \(\) $", printed, re.M))
        ours = collections.Counter(s["name"].rsplit(".", 1)[-1] if s["name"] not in top else s["name"]
                                   for s in symbols)
        n["bash_top_level"] += sum(top.values())
        n["listed"] += len(symbols)
        for f, count in top.items():
            if ours[f] < count:
                n["missed"] += count - ours[f]
                misses.append([name, "missed", f])
        lines = (root / name).read_bytes().split(b"\n")
        for s in symbols:
            short = s["name"] if s["name"] in any_level else s["name"].rsplit(".", 1)[-1]
            if short not in any_level:
                n["invented"] += 1
                misses.append([name, "invented", short, s["line"]])
                continue
            if short not in top:
                n["nested_only"] += 1
                continue
            verdict = span(bash, lines, short, s["line"], s["end_line"])
            n["span_" + verdict.replace("-", "_")] += 1
            if verdict in ("wrong-end", "unjudged"):
                misses.append([name, verdict, short, s["line"], s["end_line"]])
    return {"counts": dict(sorted(n.items())), "misses": sorted(misses, key=json.dumps)}


def main(bash, tool, out, checkouts):
    keywords = set(judge.keywords(bash))
    out = pathlib.Path(out)
    for checkout in checkouts:
        root = pathlib.Path(checkout).resolve()
        saved = out / (root.name + ".json")
        if saved.exists():
            continue
        row = {"judge": judge.version(bash),
               "commit": subprocess.run(["git", "-C", str(root), "rev-parse", "HEAD"],
                                        capture_output=True, text=True, check=True).stdout.strip(),
               **project(bash, tool, root, keywords)}
        saved.write_text(json.dumps(row, indent=1) + "\n")
        print(root.name, row["counts"], flush=True)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4:])
