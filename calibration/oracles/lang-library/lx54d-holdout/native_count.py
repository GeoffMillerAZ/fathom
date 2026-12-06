"""Independent T43a Python spans, regional streams and Git blob selection."""
import ast
import bisect
from collections import Counter
from dataclasses import dataclass
import io
import re
import subprocess
import token
import tokenize
import warnings

DEFS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)
SHAPES = ("function", "method", "class", "assignment")
TRIVIA = {token.ENCODING, token.ENDMARKER, token.NL, token.COMMENT}
STRUCTURE = {token.INDENT, token.DEDENT, token.NEWLINE}


@dataclass(frozen=True)
class Lexeme:
    kind: int
    start: int
    end: int
    raw: bytes


@dataclass(frozen=True)
class Candidate:
    key: tuple
    shape: str
    start: int
    end: int
    signature: tuple
    body: tuple
    context: tuple
    decorated: bool

    @property
    def regions(self):
        return {"signature": self.signature, "body": self.body, "context": self.context}


class Source:
    def __init__(self, src):
        self.src = src
        breaks = tuple(re.finditer(br"\r\n|\r|\n", src))
        self.lines = re.split(br"\r\n|\r|\n", src)
        self.offsets = [0] + [m.end() for m in breaks] + [len(src)]
        self.normalized_lines = b"\n".join(self.lines)
        self.tree = ast.parse(src)
        with warnings.catch_warnings():
            warnings.simplefilter("ignore", SyntaxWarning)
            compile(self.tree, "<native>", "exec", dont_inherit=True)
        if tokenize.detect_encoding(io.BytesIO(self.normalized_lines).readline)[0] != "utf-8":
            raise ValueError("non-plain-UTF-8 source")
        self.tokens = list(self.scan())
        self.starts = [t.start for t in self.tokens]
        assert self.starts == sorted(self.starts)
        futures = [(self.start(n), self.end(n)) for n in ast.walk(self.tree)
                   if isinstance(n, ast.ImportFrom) and n.module == "__future__" and n.level == 0]
        self.futures = tuple(self.stream(a, b) for a, b in sorted(futures))

    def offset(self, point):
        line, col = point
        if line < 1:
            return 0
        if line > len(self.lines):
            return len(self.src)
        text = self.lines[line - 1].decode("utf-8")
        return min(len(self.src), self.offsets[line - 1] + len(text[:col].encode("utf-8")))

    def scan(self):
        stream = iter(tokenize.tokenize(io.BytesIO(self.normalized_lines).readline))
        for t in stream:
            start, end = self.offset(t.start), self.offset(t.end)
            kind = t.type
            if kind == token.FSTRING_START:
                depth = 1
                while depth:
                    part = next(stream)
                    if part.type == token.FSTRING_START:
                        depth += 1
                    elif part.type == token.FSTRING_END:
                        depth -= 1
                kind, end = token.STRING, self.offset(part.end)
            yield_item = Lexeme(kind, start, end, self.src[start:end])
            # Explicit backslash continuations appear as gaps, which are trivia.
            if kind != token.ENCODING:
                yield yield_item

    def start(self, node):
        return self.offsets[node.lineno - 1] + node.col_offset

    def end(self, node):
        return self.offsets[node.end_lineno - 1] + node.end_col_offset

    def slice(self, start, end):
        i, j = bisect.bisect_left(self.starts, start), bisect.bisect_left(self.starts, end)
        return self.tokens[i:j]

    def stream(self, start, end):
        result = []
        for t in self.slice(start, end):
            if t.kind in TRIVIA or (t.start == start and t.kind in (token.INDENT, token.DEDENT)):
                continue
            if t.end > end:
                raise ValueError(f"token cuts a region at {start}..{end}: {t.kind} ({t.start}..{t.end})")
            result.append((t.kind, b"" if t.kind in STRUCTURE else t.raw))
        return tuple(result)

    def spellings(self, start, end, spelling):
        return [t for t in self.slice(start, end) if t.kind == token.OP and t.raw == spelling]

    def first_statement(self, node):
        if getattr(node, "decorator_list", []):
            decorator = node.decorator_list[0]
            mark = self.spellings(self.offsets[decorator.lineno - 1], self.start(decorator), b"@")
            if mark:
                return mark[0].start
            # Parenthesized decorator expressions can start on a later line.
            i = bisect.bisect_left(self.starts, self.start(decorator))
            return next(t.start for t in reversed(self.tokens[:i]) if t.kind == token.OP and t.raw == b"@")
        return self.start(node)

    def candidates(self):
        nodes = list(ast.walk(self.tree))
        parents = {child: (node, child_index) for node in nodes
                   for child_index, child in enumerate(ast.iter_child_nodes(node))}
        # Declaration order is raw physical source order, independent of walker shape.
        order = lambda n: (n.lineno, n.col_offset)
        declared = [n for n in nodes if isinstance(n, DEFS)]
        assigned = [n for n in self.tree.body
                    if (isinstance(n, ast.Assign) and len(n.targets) == 1 and isinstance(n.targets[0], ast.Name))
                    or (isinstance(n, ast.AnnAssign) and n.value is not None and isinstance(n.target, ast.Name))]
        seen = Counter()
        identities = {}
        for n in sorted(declared + assigned, key=order):
            owner = parents.get(n, (None, 0))[0]
            while owner is not None and not isinstance(owner, DEFS):
                owner = parents.get(owner, (None, 0))[0]
            if isinstance(n, ast.ClassDef):
                name, shape = n.name, "class"
            elif isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)):
                name, shape = n.name, "method" if isinstance(owner, ast.ClassDef) else "function"
            else:
                assigned_name = n.targets[0] if isinstance(n, ast.Assign) else n.target
                name, shape = assigned_name.id, "assignment"
            identity = identities.get(owner, ()) + ((shape, name),)
            seen[identity] += 1
            key = identities.get(owner, ()) + ((shape, name, seen[identity]),)
            identities[n] = key
            start, end = self.start(n), self.end(n)
            if shape == "assignment":
                region = self.spellings(start, self.start(n.value), b"=")
                sig_end, body_start = region[-1].start, region[-1].end
            else:
                body_start = self.first_statement(n.body[0])
                sig_end = self.spellings(start, body_start, b":")[-1].end
            decorators = getattr(n, "decorator_list", ())
            enclosing = owner
            while enclosing is not None and not isinstance(enclosing, ast.ClassDef):
                enclosing = parents.get(enclosing, (None, 0))[0]
            class_name = None
            if enclosing is not None:
                class_tokens = (t for t in self.slice(self.start(enclosing), self.end(enclosing)) if t.kind == token.NAME)
                next(class_tokens)  # the class keyword
                class_name = next(class_tokens).raw
            ctx = (self.futures, class_name, tuple(self.stream(self.start(dec), self.end(dec)) for dec in decorators))
            yield Candidate(key, shape, start, end, self.stream(start, sig_end), self.stream(body_start, end), ctx, bool(decorators))


# Freeze whole-token interpretation before creating any variations.
def expanded(source):
    edits = []
    for t in source.tokens:
        if t.kind in STRUCTURE or t.kind in TRIVIA - {token.COMMENT}:
            continue
        if t.start == 0 or source.src[t.start-1] not in b" \t":
            continue
        line_start = source.offsets[bisect.bisect_right(source.offsets, t.start) - 1]
        if source.src[line_start:t.start].strip(b" \t"):
            edits.append(t.start)
    output = bytearray(source.src)
    # Apply edits backwards to keep every scanner byte offset valid.
    for pos in reversed(edits):
        output[pos:pos] = b" "
    return bytes(output)


def blob_paths(root, pin):
    if subprocess.check_output(["git", "-C", root, "rev-parse", "HEAD"]).decode().strip() != pin:
        raise ValueError(f"wrong source checkout at {root.name}")
    paths = {}
    records = subprocess.check_output(["git", "-C", root, "ls-tree", "-rz", pin]).split(b"\0")
    for rec in filter(None, records):
        prefix, path = rec.split(b"\t", 1)
        mode, kind, oid = prefix.split()
        if kind == b"blob" and mode in (b"100644", b"100755") and path.endswith(b".py"):
            paths[path] = oid
    return paths
