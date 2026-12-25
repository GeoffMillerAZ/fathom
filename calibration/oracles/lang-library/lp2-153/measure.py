"""Grade fathom-lang's shell doc spans on checkouts, with bash 5 as the judge.

usage: python3 -I measure.py BASH FATHOM_LANG OUT_DIR CHECKOUT...

Every tracked file that ends in .sh or .bash, or starts with a bash or sh "#!"
line, is read. Nothing in a checkout is run: bash only parses. A file is judged
when the lines that open a definition name the same functions, the same number
of times, as "bash --pretty-print" prints for it. Each judged file is copied
twice under OUT_DIR: "seeded" puts a blank line and then a marker block of 1 to
3 lines above every function, "cut" puts the block and then a blank line. A
seeded function must report exactly the block and a cut one nothing. A project
already saved in OUT_DIR is not read again.
"""
import collections
import json
import pathlib
import re
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.append(str(HERE.parent / "lp2-84"))
import judge  # noqa: E402

SHEBANG = re.compile(rb"^#!.*\b(ba)?sh\b")
PRINTED = re.compile(r"^[ \t]*(?:[^\n]*?(?:; |\( ))?(?:function )?([^\s;()]+) \(\) $", re.M)
OPENS = re.compile(rb"^[ \t]*(?:function[ \t]+([^\s;()<>]+)|([^\s;()<>=#]+)[ \t]*\([ \t]*\))")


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


def starts(bash, root, name):
    """The lines, from 0, that open the functions bash prints, else why not."""
    text = judge.pretty(bash, str(root / name))
    if text is None:
        return "bash_rejects"
    printed = collections.Counter(PRINTED.findall(text))
    found, at = collections.Counter(), []
    for i, line in enumerate((root / name).read_bytes().split(b"\n")):
        m = OPENS.match(line)
        if m:
            fn = (m[1] or m[2]).decode("utf-8", "replace")
            if fn in printed:
                found[fn] += 1
                at.append(i)
    return at if found == printed else "starts_unmatched"


def seed(src, at, cut):
    """The seeded text and, by the line of each function, its block."""
    out, want, at = [], {}, {line: n for n, line in enumerate(at)}
    for i, line in enumerate(src.split(b"\n")):
        if i in at:
            block = [b"# marker"] * (1 + at[i] % 3)
            if not cut:
                out.append(b"")
            first = len(out) + 1
            out += block
            if cut:
                out.append(b"")
            want[len(out) + 1] = None if cut else (first, first + len(block) - 1)
        out.append(line)
    return b"\n".join(out), want


def nodes(node):
    for child in node:
        yield child
        yield from nodes(child["children"])


def outline(tool, root, names):
    for i in range(0, len(names), 40):
        out = subprocess.run([tool, "outline", "-format", "json", "-root", str(root), *names[i:i + 40]],
                             capture_output=True, timeout=600)
        yield from json.loads(out.stdout)["files"]


def project(bash, tool, root, work):
    n, misses, judged = collections.Counter(), [], {}
    for name in sorted(shell_files(root)):
        n["files"] += 1
        at = starts(bash, root, name)
        if isinstance(at, str):
            n["files_" + at] += 1
        elif at:
            judged[name] = at
    for variant in ("seeded", "cut"):
        wants = {}
        for name, at in judged.items():
            text, want = seed((root / name).read_bytes(), at, variant == "cut")
            path = work / variant / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(text)
            if judge.parses(bash, text):
                wants[name] = want
            else:
                n[variant + "_files_bash_rejects"] += 1
        for row in outline(tool, work / variant, list(wants)):
            want = wants[row["path"]]
            got = row.get("outline") or {}
            if row["error"] or got.get("skipped") or got.get("incomplete", True):
                n[variant + "_files_not_read_whole"] += 1
                continue
            n[variant + "_files_read_whole"] += 1
            functions = collections.defaultdict(list)
            for node in nodes(got["nodes"]):
                span = (node["doc_line"], node["doc_end_line"]) if node.get("doc_line") else None
                if node["canonical"] == "function" and node["line"] in want:
                    functions[node["line"]].append(span)
                elif span:
                    n[variant + "_wrong"] += 1
                    misses.append([row["path"], variant, node["line"], "bound-elsewhere"])
            for line, block in want.items():
                n[variant + "_functions"] += 1
                spans = functions.get(line, [])
                if spans and all(s == block for s in spans[:1]) and all(s in (block, None) for s in spans):
                    n[variant + "_right"] += 1
                    continue
                verdict = "wrong" if any(s and s != block for s in spans) else "missing"
                n[variant + "_" + verdict] += 1
                misses.append([row["path"], variant, line, verdict])
    return {"counts": dict(sorted(n.items())), "misses": sorted(misses)}


def main(bash, tool, out, checkouts):
    out = pathlib.Path(out).resolve()
    for checkout in checkouts:
        root = pathlib.Path(checkout).resolve()
        saved = out / (root.name + ".json")
        if saved.exists():
            continue
        row = {"project": root.name, "judge": judge.version(bash),
               "commit": subprocess.run(["git", "-C", str(root), "rev-parse", "HEAD"],
                                        capture_output=True, text=True, check=True).stdout.strip(),
               **project(bash, tool, root, out / "work" / root.name)}
        saved.write_text(json.dumps(row, indent=1) + "\n")
        print(root.name, row["counts"], flush=True)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4:])
