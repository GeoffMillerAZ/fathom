"""Write CPython's identifiers, and the words of its comments and strings, by line.

Run with the pinned interpreter as: python -I native.py DIR > rows.jsonl
A git checkout gives its tracked .py and .pyi files. Any other folder gives all
of them. A file that tokenize or compile refuses is not native-readable.
"""

import io
import json
import keyword
import os
import re
import subprocess
import sys
import tokenize
import warnings

PINNED = (3, 13, 17)
TEXT = {tokenize.COMMENT, tokenize.STRING, tokenize.FSTRING_MIDDLE}


def files(root):
    if os.path.isdir(os.path.join(root, ".git")):
        out = subprocess.run(["git", "-C", root, "ls-files", "-s", "-z"], check=True, capture_output=True).stdout
        entries = (entry.split(b"\t", 1) for entry in out.split(b"\0") if entry)
        names = [os.fsdecode(name) for meta, name in entries if meta.startswith(b"100")]
    else:
        names = [os.path.relpath(os.path.join(base, n), root) for base, _, found in os.walk(root) for n in found]
    return sorted(n for n in names if n.endswith((".py", ".pyi")))


def native(source):
    compile(source, "<source>", "exec", dont_inherit=True)
    names, other = set(), set()
    for token in tokenize.tokenize(io.BytesIO(source).readline):
        if token.type == tokenize.NAME and not keyword.iskeyword(token.string):
            names.add((token.start[0], token.string))
        elif token.type in TEXT:
            for i, line in enumerate(token.string.split("\n")):
                other.update((token.start[0] + i, word) for word in re.findall(r"\w+", line))
    lines = source.count(b"\n") + (source[-1:] not in (b"", b"\n"))
    return {"lines": lines, "names": sorted(names), "other": sorted(other)}


def main(root):
    if sys.version_info[:3] != PINNED:
        sys.exit("run with CPython %d.%d.%d" % PINNED)
    warnings.simplefilter("ignore")
    for name in files(root):
        with open(os.path.join(root, name), "rb") as handle:
            source = handle.read()
        row = {"path": name, "readable": True}
        try:
            row.update(native(source))
        except (SyntaxError, ValueError, tokenize.TokenError):
            row["readable"] = False
        print(json.dumps(row, sort_keys=True))


if __name__ == "__main__":
    main(sys.argv[1])
