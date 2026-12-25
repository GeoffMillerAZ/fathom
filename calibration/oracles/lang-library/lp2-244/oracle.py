"""The ranges of configuration symbols against parsers fathom does not own.

python3 -I oracle.py SCRATCH FATHOM_LANG PROTOC MAKE LABEL

Needs PyYAML built on libyaml and the crossplane package. SCRATCH/clones holds
the pins (fetch.sh). The reader output of each project is saved under
SCRATCH/LABEL and read again from there. Fathom only says which files have a
graded dialect and which ranges it claims. Every true range comes from libyaml,
protoc, the crossplane lexer or make.
"""

import collections
import json
import os
import re
import subprocess
import sys

import crossplane.lexer
import yaml
from google.protobuf import descriptor_pb2

HERE = os.path.dirname(os.path.abspath(__file__))
KINDS = json.load(open(HERE + "/kinds.json"))
NAMES = re.compile(r"(\.(ya?ml|json|proto|conf|nginx|toml|mk|template)|(^|/)(GNUmakefile|[Mm]akefile[^/]*))$|nginx", re.I)
# Where the pinned imports lie, as (import prefix, directory under SCRATCH/deps).
PINNED = [(m, a) for m, a in json.load(open(HERE + "/pins.json"))["import_roots"]]
FORMATS = sorted(list(KINDS) + ["protobuf", "nginx", "makefile"])


# --- the reader under test -------------------------------------------------

def extract(tree, fathom, saved):
    if os.path.exists(saved):
        return
    listed = subprocess.run(["git", "-C", tree, "ls-files", "-z"], capture_output=True, check=True).stdout.decode("utf-8", "surrogateescape")
    files = sorted(f for f in listed.split("\0") if f and NAMES.search(f) and os.path.isfile(os.path.join(tree, f)) and not os.path.islink(os.path.join(tree, f)))
    with open(saved + ".part", "w") as out:
        for i in range(0, len(files), 100):
            run = subprocess.run([fathom, "extract", "--"] + files[i:i + 100], cwd=tree, capture_output=True)
            try:
                got = json.loads(run.stdout)["files"]
            except (ValueError, KeyError):
                raise SystemExit("extract failed in %s: %s" % (tree, run.stderr[-500:]))
            for f in got:
                r = f.get("result") or {}
                if r.get("dialect") in FORMATS:
                    out.write(json.dumps({"path": f["path"], "dialect": r["dialect"], "symbols": [
                        [s["kind"], s["name"], s["line"], s.get("end_line", 0)] for s in r.get("symbols") or []]}) + "\n")
    os.rename(saved + ".part", saved)


# --- libyaml ----------------------------------------------------------------

class Node:
    def __init__(self, kind, line, end=None):
        self.kind, self.line, self.end = kind, line, end
        self.pairs, self.items, self.target, self.value = [], [], None, None

    def real(self):
        return self.target.real() if self.kind == "alias" else self


def documents(text):
    """Every document as a tree with the lines of libyaml's marks."""
    events = yaml.parse(text, Loader=yaml.CSafeLoader)
    anchors = {}

    def build(e):
        line = e.start_mark.line + 1
        if isinstance(e, yaml.AliasEvent):
            n = Node("alias", line, line)
            n.target = anchors[e.anchor]
            return n
        if isinstance(e, yaml.ScalarEvent):
            n = Node("scalar", line)
            n.value = e.value
            if e.style in ("|", ">"):
                # The end mark of a block scalar lies at the next token.
                n.end = text[:e.end_mark.index].rstrip().count("\n") + 1
            elif e.value or e.style:
                n.end = e.end_mark.line + 1
        elif isinstance(e, yaml.MappingStartEvent):
            n = Node("map", line)
        else:
            n = Node("seq", line)
        if e.anchor:
            anchors[e.anchor] = n
        if n.kind == "scalar":
            return n
        last = []
        while True:
            child = next(events)
            if isinstance(child, (yaml.MappingEndEvent, yaml.SequenceEndEvent)):
                # A block collection ends at the next token, so its last child decides.
                n.end = child.end_mark.line + 1 if e.flow_style else max(last, default=None)
                return n
            item = build(child)
            if n.kind == "map":
                value = build(next(events))
                n.pairs.append((item.real().value, item.line, value))
                last += [item.end or item.line, value.end or item.line]
            else:
                n.items.append(item)
                last.append(item.end or item.line)

    for e in events:
        if isinstance(e, yaml.DocumentStartEvent):
            anchors.clear()
            yield build(next(events))


def pairs(n, seen=()):
    """The entries of a mapping, with those a merge key brings in."""
    n = n.real()
    if n.kind != "map" or n in seen:
        return
    for key, line, value in n.pairs:
        if key == "<<":
            v = value.real()
            for m in v.items if v.kind == "seq" else [v]:
                yield from pairs(m, seen + (n,))
        else:
            yield key, line, value


def children(n):
    r = n.real()
    if r.kind == "map":
        return [(k, l, v) for k, l, v in pairs(r)]
    return [(None, None, v) for v in r.items]


def descendants(at, seen):
    yield at
    r = at[2].real()
    if id(r) not in seen:
        seen.add(id(r))
        for c in children(r):
            yield from descendants(c, seen)


def select(root, path):
    """The (key, key line, value) entries a path of the table names."""
    at = [(None, None, root)]
    for dots, name, star in re.findall(r"(\.\.?)([A-Za-z_@]+|\*)|\[(\*)\]", path[1:]):
        if star:
            at = [c for a in at if a[2].real().kind == "seq" for c in children(a[2])]
            continue
        if dots == "..":
            seen = set()
            at = [d for a in at for d in descendants(a, seen)]
        at = [c for a in at for c in children(a[2]) if name == "*" or c[0] == name]
    return at


def yaml_places(text, table):
    places = collections.defaultdict(list)
    for root in documents(text):
        for kind, paths in table.items():
            for path in paths:
                for key, keyline, value in select(root, path):
                    start = keyline or value.line
                    names = {key} | {v.real().value for k, _, v in pairs(value) if k in ("name", "listen")}
                    places[kind].append((start, max(start, value.end or start), names, path))
    return places


# --- protoc, nginx, make ----------------------------------------------------

def import_root(name, listed, deps):
    """The -I argument under which protoc finds an import: in the project first, then in the pinned imports."""
    for f in listed:
        if f == name or f.endswith("/" + name):
            return f[:-len(name) - 1] or "."
    for mount, at in PINNED:
        if name.startswith(mount) and os.path.exists(deps + at + "/" + name[len(mount):]):
            return (mount.rstrip("/") + "=" if mount else "") + deps + at
    parts = name.split("/")
    for i in range(1, len(parts) - 1):
        tail = "/".join(parts[i:])
        for f in listed:
            if f == tail or f.endswith("/" + tail):
                return "/".join(parts[:i]) + "=" + (f[:-len(tail) - 1] or ".")
    return None


def compiles(tree, rel, protoc, out, start, listed, deps):
    found = []
    for _ in range(16):
        for order in (start + found, found[::-1] + start[::-1]):
            args = [protoc, "--include_source_info", "-o", out] + ["-I" + r for r in order] + [rel]
            run = subprocess.run(args, cwd=tree, capture_output=True, text=True, timeout=60)
            if run.returncode == 0:
                return True
        # protoc 29 says "x: File not found", later ones name the import that failed.
        missing = re.findall(r"^(\S+): File not found\.", run.stderr, re.M) + re.findall(r'Import "([^"]+)" was not found', run.stderr)
        more = [r for r in dict.fromkeys(import_root(m, listed, deps) for m in missing) if r and r not in start + found]
        if not more:
            return False
        found += more
    return False


def proto_places(tree, rel, protoc, scratch):
    out = scratch + "/descriptor.bin"
    above = []
    d = os.path.dirname(rel)
    while d:
        above.append(d)
        d = os.path.dirname(d)
    deps = os.path.dirname(scratch) + "/deps/"
    listed = subprocess.run(["git", "-C", tree, "ls-files", "*.proto"], capture_output=True, text=True).stdout.split("\n")
    # First with every directory above the file as a root, then with only the roots its imports ask for.
    if not any(compiles(tree, rel, protoc, out, start, listed, deps) for start in (["."] + above, ["."])):
        raise ValueError("protoc")
    spans = descriptor_pb2.FileDescriptorSet.FromString(open(out, "rb").read()).file[0]
    at = {}
    for loc in spans.source_code_info.location:
        s = loc.span
        at.setdefault(tuple(loc.path), (s[0] + 1, (s[2] if len(s) == 4 else s[0]) + 1))
    places = collections.defaultdict(list)

    def add(kind, item, path):
        if path in at:
            places[kind].append((at[path][0], at[path][1], {item.name}, ""))

    # An extend block has the path of its extension field, once per block.
    for loc in spans.source_code_info.location:
        path, s = tuple(loc.path), loc.span
        if path == (7,) or len(path) >= 3 and path[0] == 4 and path[-1] == 6 and len(path) % 2 == 1:
            places["ProtoMessage"].append((s[0] + 1, (s[2] if len(s) == 4 else s[0]) + 1, set(), "extend"))

    def message(m, path):
        add("ProtoMessage", m, path)
        for i, x in enumerate(m.nested_type):
            message(x, path + (3, i))
        for i, x in enumerate(m.enum_type):
            add("ProtoEnum", x, path + (4, i))

    for i, m in enumerate(spans.message_type):
        message(m, (4, i))
    for i, x in enumerate(spans.enum_type):
        add("ProtoEnum", x, (5, i))
    for i, s in enumerate(spans.service):
        add("ProtoService", s, (6, i))
        for j, x in enumerate(s.method):
            add("ProtoRPC", x, (6, i, 2, j))
    return places


def nginx_places(path):
    """Each directive from its line to its closing brace or semicolon, as crossplane's lexer reads them."""
    places = collections.defaultdict(list)
    kinds = {"server": "NginxServer", "location": "NginxLocation", "upstream": "NginxUpstream"}
    stack, words, last = [], [], 1
    for token in crossplane.lexer.lex(path):
        word, line, quoted = token[0], token[1], token[2]
        last = line
        if not quoted and word in ("{", ";"):
            if words:
                stack_entry = (words, stack[-1][0][0][0] if stack else None)
                if word == "{":
                    stack.append(stack_entry)
                elif stack_entry[1] == "upstream" and words[0][0] == "server":
                    places["NginxUpstreamServer"].append((words[0][1], line, {w for w, _ in words}, ""))
            elif word == "{":
                stack.append(([("", line)], None))
            words = []
        elif not quoted and word == "}":
            if stack:
                opened, parent = stack.pop()
                kind = "NginxUpstreamServer" if parent == "upstream" and opened[0][0] == "server" else kinds.get(opened[0][0])
                if kind:
                    places[kind].append((opened[0][1], line, {w for w, _ in opened}, ""))
            words = []
        elif not quoted and word.startswith("#"):
            continue
        else:
            words.append((word, line))
    code = [t[1] for t in crossplane.lexer.lex(path) if t[2] or not t[0].startswith("#")]
    places["NginxConfig"].append((1, max(code, default=1), set(), ""))
    return places


def logical_start(lines, i):
    while i > 0 and lines[i - 1].rstrip("\r").endswith("\\"):
        i -= 1
    return i


def make_places(tree, rel, make):
    """The variable lines and the rule of each recipe line of make's own database. No end lines."""
    where, base = os.path.join(tree, os.path.dirname(rel)), os.path.basename(rel)
    profile = '(version 1)(allow default)(deny network*)(deny file-write*)(allow file-write* (literal "/dev/null"))(deny file-read* (subpath "%s"))' % os.path.expanduser("~")
    run = subprocess.run(["sandbox-exec", "-p", profile, make, "-pnRr", "-f", base], cwd=where, capture_output=True,
                         env={"PATH": "/usr/bin:/bin", "LC_ALL": "C"}, timeout=30)
    db = run.stdout.decode("utf-8", "replace").split("\n")
    lines = open(os.path.join(tree, rel), encoding="utf-8", errors="replace").read().split("\n")
    places = collections.defaultdict(list)
    target = None
    for i, l in enumerate(db):
        m = re.match(r"# (?:makefile|'override' directive) \(from '(.*)', line (\d+)\)", l)
        if m and m.group(1) == base and i + 1 < len(db):
            d = re.match(r"define (\S+)", db[i + 1])
            v = d or re.match(r"(\S+) *(?::|::|\?|\+|!)?=", db[i + 1])
            if v:
                places["MakeDefine" if d else "MakeVariable"].append((int(m.group(2)), None, {v.group(1)}, ""))
            continue
        t = re.match(r"([^#\s][^=]*?)::?(?:$| )", l)
        if t and "=" not in l:
            target = t.group(1)
        m = re.match(r"#  recipe to execute \(from '(.*)', line (\d+)\)", l)
        if m and m.group(1) == base and target:
            at = int(m.group(2)) - 1
            if at >= len(lines):
                continue
            # The rule is the recipe line itself after ";", else the first line above that is not blank, comment or recipe.
            if lines[at].startswith("\t"):
                at -= 1
                while at >= 0:
                    s = logical_start(lines, at)
                    if lines[s].startswith("\t") or not lines[at].strip() or lines[s].lstrip().startswith("#") or re.match(r"\s*(ifn?(eq|def)|else|endif)\b", lines[s]):
                        at = s - 1
                        continue
                    break
            at = logical_start(lines, at)
            kind = "MakePatternRule" if "%" in target else "MakeTarget"
            places[kind].append((at + 1, None, set(target.split()), ""))
    if run.returncode and not places:
        raise ValueError("make")
    return places


def make_cause(lines, f, row):
    """Why make names no place, or another one. The file's own line decides, never the reader."""
    kind, line = row[0], row[1]
    names = [s[1] for s in f["symbols"] if s[0] == kind and s[2] == line]
    text = lines[line - 1] if 0 < line <= len(lines) else ""
    head = re.split(r"[:=]", text, maxsplit=1)[0]
    there = any(n in text if kind in ("MakeVariable", "MakeDefine") else n in head.split() for n in names)
    if not there:
        return row[5] + ":name-not-on-line"
    if row[5] == "start":
        return "start:another-definition-of-the-name"
    if kind in ("MakeTarget", "MakePatternRule"):
        return "no-place:make-names-no-recipe-for-this-line"
    return "no-place:make-keeps-no-definition-from-this-line"


# --- the comparison ---------------------------------------------------------

def grade(places, symbols):
    """One row per symbol that does not agree, and the counts."""
    used = set()
    rows = []
    counts = collections.Counter()
    for kind, name, line, end in symbols:
        counts["symbols"] += 1
        here = places.get(kind, [])
        same = [p for p in here if p[0] == line]
        if not same:
            named = [p for p in here if name in p[2]]
            if named:
                p = min(named, key=lambda p: abs(p[0] - line))
                counts["start_wrong"] += 1
                rows.append((kind, line, end, p[0], p[1], "start"))
            else:
                counts["unknown_place"] += 1
                rows.append((kind, line, end, 0, 0, "no-place"))
            continue
        same.sort(key=lambda p: name not in p[2])
        p = same[0]
        counts["start_equal"] += 1
        if p[1] is None:
            continue
        counts["ends"] += 1
        if p[1] == end:
            counts["end_equal"] += 1
        else:
            rows.append((kind, line, end, p[0], p[1], "end"))
    return counts, rows


def compact(rows):
    """One line per file, kind and cause. Each disagreement is one entry of the
    last column: its start line, then >true start where a parser names another."""
    grouped = collections.defaultdict(list)
    for d, project, rel, kind, line, end, true_line, true_end, cause in sorted(rows):
        at = str(line)
        if cause == "end":
            at += "-%s>%s" % (end, true_end)
        elif true_line:
            at += ">%s" % true_line
        grouped[(d, project, rel, kind, cause)].append(at)
    return "format\tproject\tfile\tkind\tcause\tlines\n" + "".join(
        "\t".join(key) + "\t" + " ".join(at) + "\n" for key, at in sorted(grouped.items()))


def main():
    scratch, fathom, protoc, make, label = [os.path.abspath(a) for a in sys.argv[1:5]] + [sys.argv[5]]
    out = scratch + "/" + label
    os.makedirs(out, exist_ok=True)
    counts = {f: collections.Counter() for f in FORMATS}
    projects = {f: collections.Counter() for f in FORMATS}
    rows = []
    for s in json.load(open(HERE + "/pins.json"))["subjects"]:
        name = s["name"]
        tree = scratch + "/clones/" + name.replace("/", "__")
        if not os.path.exists(tree + "/.done"):
            raise SystemExit("not fetched: " + name)
        saved = out + "/" + name.replace("/", "__") + ".jsonl"
        extract(tree, fathom, saved)
        for l in open(saved):
            f = json.loads(l)
            d, rel = f["dialect"], f["path"]
            if not f["symbols"]:
                continue
            try:
                path = os.path.join(tree, rel)
                if d == "protobuf":
                    places = proto_places(tree, rel, protoc, out)
                elif d == "nginx":
                    places = nginx_places(path)
                elif d == "makefile":
                    places = make_places(tree, rel, make)
                else:
                    text = open(path, encoding="utf-8-sig", newline="").read()
                    places = yaml_places(text, KINDS[d])
                failed = None
            except Exception as e:  # the parser does not know this file
                places, failed = {}, "parser-rejects:" + type(e).__name__
            c, bad = grade(places, f["symbols"])
            if d == "makefile" and not failed:
                lines = open(path, encoding="utf-8", errors="replace").read().split("\n")
                bad = [b[:5] + (make_cause(lines, f, b),) for b in bad]
            counts[d] += c
            projects[d][name] += c["symbols"]
            rows += [(d, name, rel, kind, line, end, tl, te or 0, failed or cause) for kind, line, end, tl, te, cause in bad]
        print(name, flush=True)
    with open(out + "/counts.tsv", "w") as f:
        f.write("format\tprojects\tsymbols\tstart_equal\tstart_wrong\tunknown_place\tends_graded\tend_equal\n")
        for d in FORMATS:
            c = counts[d]
            f.write("\t".join([d, str(len(projects[d]))] + [str(c[k]) for k in ("symbols", "start_equal", "start_wrong", "unknown_place", "ends", "end_equal")]) + "\n")
    with open(out + "/disagreements.tsv", "w") as f:
        f.write(compact(rows))


if __name__ == "__main__":
    main()
