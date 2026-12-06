"""Native, seeded regional and trivia variations for T43."""
from bisect import bisect_right
import keyword
import token


SEED = 54
MINIMA_BY_SHAPE = {"B1-re-read": 125, "B3": 80, "B5": 55, "B6": 80}


def varied(bar, src, decl, rng):
    if bar == "B1-re-read":
        return src.src
    if bar == "B5":
        return b"\n# position-only control\n\n" + src.src
    tokens = list(src.slice(decl.start, decl.end))
    rng.shuffle(tokens)
    for t in tokens:
        if bar == "B6":
            if t.kind != token.OP or t.raw not in (b"(", b"[", b"{"):
                continue
            line = src.lines[bisect_right(src.offsets, t.start) - 1]
            indent = line[:len(line) - len(line.lstrip(b" \t"))] + b"    "
            return src.src[:t.end] + b" # ordinary control comment\n" + indent + src.src[t.end:]
        if t.kind == token.NUMBER:
            replacement = b"314159"
        elif t.kind == token.NAME and t.raw.isascii() and not keyword.iskeyword(t.raw.decode()) and t.raw != decl.key[-1][1].encode():
            replacement = b"lx54_operand"
        elif t.kind == token.STRING:
            replacement = b"'changed spell'"
        else:
            continue
        if t.raw != replacement:
            return src.src[:t.start] + replacement + src.src[t.end:]
    return None
