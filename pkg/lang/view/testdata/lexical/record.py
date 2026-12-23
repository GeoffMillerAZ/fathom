# Records what Python tokenize reads in each .py file: python3 record.py > python.json
import glob, io, json, tokenize

out = {}
for name in sorted(glob.glob("*.py")):
    src = open(name, "rb").read()
    lines = src.splitlines(keepends=True)
    bom = 3 if src.startswith(b"\xef\xbb\xbf") else 0

    def at(p):
        if p[0] > len(lines):
            return len(src)
        skip = bom if p[0] == 1 else 0  # tokenize counts no column for the BOM
        return sum(map(len, lines[: p[0] - 1])) + skip + len(lines[p[0] - 1][skip:].decode()[: p[1]].encode())

    cls = ["code"] * len(src)
    for t in tokenize.tokenize(io.BytesIO(src).readline):
        kind = tokenize.tok_name[t.type]
        if kind == "COMMENT":
            want = "comment"
        elif kind == "STRING" or kind.startswith(("FSTRING_", "TSTRING_")):
            want = "string"
        else:
            continue
        a, b = at(t.start), at(t.end)
        cls[a:b] = [want] * (b - a)
        # tokenize leaves the second brace of "{{" and "}}" out of the middle token.
        if a < b and kind.endswith("MIDDLE") and src[b - 1 : b] in (b"{", b"}") and src[b : b + 1] == src[b - 1 : b]:
            cls[b] = want
    spans = []
    for i, c in enumerate(cls):
        if spans and spans[-1][0] == c:
            spans[-1][2] = i + 1
        else:
            spans.append([c, i, i + 1])
    out[name] = spans
print(json.dumps(out, separators=(",", ":")))
