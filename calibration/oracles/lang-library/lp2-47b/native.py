"""Write CPython's name ranges for Python files, one JSON object per line.

Run with the pinned interpreter as: python -I native.py DIR... > rows.jsonl
A git checkout gives its tracked .py files. Any other folder gives all of them.
A file that tokenize or compile refuses is not native-readable and has no
ranges. Ranges are byte offsets into the authored file.
"""

import base64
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


def files(root):
    if os.path.isdir(os.path.join(root, ".git")):
        out = subprocess.run(["git", "-C", root, "ls-files", "-s", "-z"], check=True, capture_output=True).stdout
        entries = (entry.split(b"\t", 1) for entry in out.split(b"\0") if entry)
        names = [os.fsdecode(name) for meta, name in entries if meta.startswith(b"100")]
    else:
        names = [os.path.relpath(os.path.join(base, n), root) for base, _, found in os.walk(root) for n in found]
    return sorted(n for n in names if n.endswith(".py"))


def native(source):
    compile(source, "<source>", "exec", dont_inherit=True)
    lines, starts = re.split(rb"(?<=\n)|(?<=\r)(?!\n)", source), [0]
    for line in lines:
        starts.append(starts[-1] + len(line))
    bom = 3 if source.startswith(b"\xef\xbb\xbf") else 0

    def offset(position):
        row, col = position
        skip = bom if row == 1 else 0
        return starts[row - 1] + skip + len(lines[row - 1][skip:].decode()[:col].encode())

    ranges, depth, inside = [], 0, 0
    for token in tokenize.tokenize(io.BytesIO(source).readline):
        if token.type == tokenize.FSTRING_START:
            depth += 1
        elif token.type == tokenize.FSTRING_END:
            depth -= 1
        elif token.type == tokenize.NAME and not keyword.iskeyword(token.string):
            start, end = offset(token.start), offset(token.end)
            if source[start:end] != token.string.encode():
                raise AssertionError("a native position does not read back")
            ranges.append([start, end])
            inside += depth > 0
    return ranges, inside


def main(roots):
    if sys.version_info[:3] != PINNED:
        sys.exit("run with CPython %d.%d.%d" % PINNED)
    warnings.simplefilter("ignore")
    for root in roots:
        for name in files(root):
            with open(os.path.join(root, name), "rb") as handle:
                source = handle.read()
            row = {"path": os.path.basename(os.path.normpath(root)) + "/" + name,
                   "source": base64.b64encode(source).decode()}
            try:
                row["names"], row["fstring_names"] = native(source)
                row["readable"] = True
            except (SyntaxError, ValueError, tokenize.TokenError):
                row["readable"] = False
            print(json.dumps(row, sort_keys=True))


if __name__ == "__main__":
    main(sys.argv[1:])
