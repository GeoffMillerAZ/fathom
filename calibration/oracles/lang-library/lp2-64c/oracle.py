"""LP2-64c: compare merged Python files with the committed ones, as ast and tokenize read them.

    python3.13 -I oracle.py LIST

LIST is a JSON list of file path lists. One JSON list is printed, one verdict per entry.

[base, ours, theirs, merged] asks what is lost, doubled or foreign: "" when the merged file holds each unit as the
side that changed it does, or else as the base does. A unit is a function, a class header, a method, one imported
name, one assigned name, any other statement, or a comment outside the functions. Each name carries its class.
Layout and order do not count here. A verdict names units and holds no content.

[merged, committed] asks what differs: "" when they are equal. A file is its units: each function and class, and each run of other statements
and comments between two of them. A class is its header and the units of its body. A unit is the ast dump of its
statements with the comments tokenize lists, so layout does not count. Functions and classes are sorted, so their
order does not count. The runs keep their order, each with the number of functions and classes before it, so a
statement that moves across one of them differs. The merged file must also compile. Neither file is imported or run.
"""
import ast, collections, io, json, sys, tokenize, warnings

DEFS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)


def units(src):
    text = src.decode(tokenize.detect_encoding(io.BytesIO(src).readline)[0]).replace("\r\n", "\n")
    lines = text.split("\n")
    comments = {t.start[0]: t.string for t in tokenize.generate_tokens(io.StringIO(text).readline)
                if t.type == tokenize.COMMENT}
    return body(ast.parse(text).body, lines, comments, 1, len(lines), 0)


def body(nodes, lines, comments, first, last, indent):
    """The units of the statements nodes, which stand on the lines first to last."""
    spans = []
    for node in nodes:
        if not isinstance(node, DEFS):
            continue
        start = min([node.lineno, *(d.lineno for d in node.decorator_list)])
        while start - 1 >= first and lines[start - 2].strip().startswith("#") and \
                len(lines[start - 2]) - len(lines[start - 2].lstrip()) == node.col_offset:
            start -= 1
        end = node.end_lineno
        at = end + 1
        while at <= last and (not lines[at - 1].strip() or lines[at - 1].strip().startswith("#")
                              and len(lines[at - 1]) - len(lines[at - 1].lstrip()) > node.col_offset):
            if lines[at - 1].strip():
                end = at
            at += 1
        spans.append((start, end, node))
    gaps, defs, previous = [], [], first - 1
    for before, (start, end, node) in enumerate([*spans, (last + 1, last + 1, None)]):
        gap = [ast.dump(n) for n in nodes if not isinstance(n, DEFS) and previous < n.lineno < start]
        notes = [comments[i] for i in range(previous + 1, start) if i in comments]
        if gap or notes:
            gaps.append(json.dumps(["gap", before, gap, notes]))
        if node is None:
            break
        previous = end
        if isinstance(node, ast.ClassDef) and node.body[0].lineno > node.lineno:
            head = node.body[0].lineno - 1
            if isinstance(node.body[0], DEFS):
                head = min([node.body[0].lineno, *(d.lineno for d in node.body[0].decorator_list)]) - 1
            while head > node.lineno and (not lines[head - 1].strip() or lines[head - 1].strip().startswith("#")):
                head -= 1
            header = [ast.dump(x) for x in [*node.bases, *node.keywords, *node.decorator_list, *node.type_params]]
            notes = [comments[i] for i in range(start, head + 1) if i in comments]
            defs.append(json.dumps(["class", node.name, header, notes,
                                   body(node.body, lines, comments, head + 1, end, node.body[0].col_offset)]))
        else:
            notes = [comments[i] for i in range(start, end + 1) if i in comments]
            defs.append(json.dumps(["def", ast.dump(node), notes]))
    return gaps + sorted(defs)


def verdict(merged, committed):
    with open(merged, "rb") as f:
        have = f.read()
    with open(committed, "rb") as f:
        want = f.read()
    try:
        compile(have, "merged", "exec", dont_inherit=True)
    except (SyntaxError, ValueError):
        return "the merged file does not compile"
    try:
        expected = units(want)
    except (SyntaxError, ValueError, tokenize.TokenError):
        return "the committed file does not parse"
    found = units(have)
    if found == expected:
        return ""
    extra = [u for u in found if u not in expected]
    missing = [u for u in expected if u not in found]
    return "differs: %d units only merged, %d only committed" % (len(extra), len(missing))


def keyed(path):
    """The units of one file by name, each with its sorted texts."""
    with open(path, "rb") as f:
        src = f.read()
    text = src.decode(tokenize.detect_encoding(io.BytesIO(src).readline)[0]).replace("\r\n", "\n")
    lines = text.split("\n")
    comments = {t.start[0]: t.string for t in tokenize.generate_tokens(io.StringIO(text).readline)
                if t.type == tokenize.COMMENT}
    out, taken = collections.defaultdict(list), set()

    def take(first, last):
        taken.update(range(first, last + 1))
        return [comments[i] for i in range(first, last + 1) if i in comments]

    def scope(nodes, owner):
        for node in nodes:
            if isinstance(node, DEFS):
                start = min([node.lineno, *(d.lineno for d in node.decorator_list)])
                if isinstance(node, ast.ClassDef) and node.body[0].lineno > node.lineno:
                    first = node.body[0]
                    head = min([first.lineno, *(d.lineno for d in getattr(first, "decorator_list", []))]) - 1
                    while head > node.lineno and lines[head - 1].strip()[:1] in ("", "#"):
                        head -= 1
                    header = [ast.dump(x) for x in [*node.bases, *node.keywords, *node.decorator_list,
                                                    *node.type_params]]
                    out[("class", owner + node.name)].append(json.dumps([header, take(start, head)]))
                    scope(node.body, owner + node.name + ".")
                    continue
                end, at = node.end_lineno, node.end_lineno + 1
                while at <= len(lines):
                    line = lines[at - 1].strip()
                    if line and not (line.startswith("#") and
                                     len(lines[at - 1]) - len(lines[at - 1].lstrip()) > node.col_offset):
                        break
                    end, at = at if line else end, at + 1
                out[("def", owner + node.name)].append(json.dumps([ast.dump(node), take(start, end)]))
            elif isinstance(node, (ast.Import, ast.ImportFrom)):
                for alias in node.names:
                    bound = alias.asname or alias.name
                    if bound == "*":
                        bound = "* from " + str(node.module)
                    out[("import", owner + bound)].append(json.dumps(
                        [getattr(node, "module", None), getattr(node, "level", 0), alias.name, alias.asname]))
            else:
                targets = node.targets if isinstance(node, ast.Assign) else \
                    [node.target] if isinstance(node, ast.AnnAssign) else []
                dump = ast.dump(node)
                if len(targets) == 1 and isinstance(targets[0], ast.Name):
                    out[("name", owner + targets[0].id)].append(dump)
                else:
                    out[("statement", owner, dump)].append(dump)

    scope(ast.parse(text).body, "")
    for line, comment in comments.items():
        if line not in taken:
            out[("comment", comment)].append(comment)
    return {key: sorted(texts) for key, texts in out.items()}


def shown(key):
    if key[0] == "comment":
        return "a comment"
    if key[0] == "statement":
        return "a statement in " + key[1] if key[1] else "a statement of the module"
    return key[0] + " " + key[1]


def faults(base, ours, theirs, merged):
    try:
        held = [keyed(path) for path in (base, ours, theirs, merged)]
    except (SyntaxError, ValueError, tokenize.TokenError):
        return "a file does not parse"
    found = []
    for key in set().union(*held):
        b, o, t, have = (units.get(key, []) for units in held)
        if o == b:
            want = t
        elif t == b or o == t:
            want = o
        else:
            found.append("changed by both sides: " + shown(key))
            continue
        if have == want:
            continue
        if any(x not in b and x not in o and x not in t for x in have):
            fault = "held by neither side"
        elif len(have) > len(want):
            fault = "doubled"
        elif len(have) == len(want):
            fault = "a change lost"
        else:
            fault = "lost"
        found.append(fault + ": " + shown(key))
    return "; ".join(sorted(found))


warnings.simplefilter("ignore")
with open(sys.argv[1]) as f:
    print(json.dumps([(verdict if len(e) == 2 else faults)(*e) for e in json.load(f)]))
