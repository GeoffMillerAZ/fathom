"""LX-74h native enclosing-chain rule over the LX-74b independent lexer.

The rule reads tokens only. Every bracket opener and every interpolation
opens a frame. A frame's kind comes from the bracket that encloses it and
from the tokens written before it in the same item: the `for`, `if` or
`let` clause before a `{` (also inside a list), a label and its colon, a
leading `...`, or nothing. A frame's operators are the `|` and `&` tokens written at the
frame's own bracket depth in the item that holds it, before or after it.
A field's chain is the tuple of frames around its label, outermost first,
each with the number of field labels written before it on the path. A
`{` after a label with no operator is direct struct membership and is
dropped from the chain. `test_chain.py` holds the fixtures.
"""
from dataclasses import dataclass, field as member
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / "lx74b-holdout" / "f122-a2-public"))

from lexer import CLOSE, OPEN, scan  # noqa: E402

CLAUSES = {b"for", b"if"}
KEYWORDS = {b"for", b"if", b"in", b"let"}
OPS = {b"|", b"&"}
CLAUSE_KINDS = {"for", "if"}


@dataclass(slots=True)
class Frame:
    labels: int
    kind: str
    item: tuple
    ops: str = ""
    spread: bool = False


@dataclass(slots=True)
class Level:
    opener: bytes | None
    labels: int
    chain: tuple
    item: tuple
    prefix: list = member(default_factory=list)
    count: int = 0
    body: int = -1
    closed: bool = False


class Analysis:
    def __init__(self, data, tokens=None):
        self.data = data
        self.tokens = scan(data) if tokens is None else tokens
        self.closer = {}
        self.tail = {}
        self._match()
        self.raw = {}
        self.level = {}
        self.prefix = {}
        self._label = set()
        self._walk()

    def _match(self):
        stacks = {}
        heads = {}
        for i, token in enumerate(self.tokens):
            stack = stacks.setdefault(token.scope, [])
            if token.text in OPEN and token.kind == "punct":
                stack.append(i)
            elif token.text in CLOSE and token.kind == "punct" and stack:
                if OPEN[self.tokens[stack[-1]].text] == token.text:
                    self.closer[stack.pop()] = i
            if token.kind == "string" and token.segment == "head":
                heads.setdefault(token.scope, []).append(i)
            elif token.kind == "string" and token.segment == "tail":
                for head in heads.pop(token.scope, []):
                    self.tail[head] = i

    def _after_label(self, j):
        """Whether the tokens after index j close a label: `:`, `?:` or `!:`."""
        tokens = self.tokens
        if j + 1 < len(tokens) and tokens[j + 1].text == b":":
            return True
        return (j + 2 < len(tokens) and tokens[j + 1].text in {b"?", b"!"}
                and tokens[j + 2].text == b":")

    def _label_start(self, prefix):
        """Whether an item with this prefix may begin a label next."""
        texts = [self.tokens[k].text for k in prefix]
        if not texts:
            return True
        if len(texts) == 2 and self.tokens[prefix[0]].kind == "ident" and texts[1] == b"=":
            return True
        return texts[-1] == b":"

    def _kind(self, i, parent, prefix):
        token = self.tokens[i]
        texts = [self.tokens[k].text for k in prefix]
        struct_scope = parent.opener in (None, b"{")
        if token.text in (b"[", b"(") and struct_scope and self._label_start(prefix):
            close = self.closer.get(i)
            if close is not None and self._after_label(close):
                return "label"
        if token.text == b"{":
            clause = texts and texts[0] in CLAUSES and (len(texts) == 1 or texts[1] not in {b":", b"?", b"!"})
            if parent.opener == b"[":
                return texts[0].decode() if clause else "element"
            if parent.opener in (b"(", b"interp"):
                return "operand"
            if clause:
                return texts[0].decode()
            if len(texts) > 2 and texts[0] == b"let" and texts[2] == b"=":
                return "let"
            if texts and texts[0] == b"...":
                return "ellipsis"
            if b":" in texts:
                return "struct"
            return "embed"
        last = self.tokens[prefix[-1]] if prefix else None
        operand = last is not None and (
            last.kind in {"ident", "string", "number"} and last.text not in KEYWORDS
            or last.text in {b")", b"]", b"}"})
        if token.text == b"[":
            return "index" if operand else "list"
        return "call" if operand else "paren"

    def _labels_in(self, prefix):
        return sum(self.tokens[k].text == b":" for k in prefix)

    def _walk(self):
        stacks = {(): [Level(None, 0, (), ((), 0))]}
        items = {}
        frames = []
        for i, token in enumerate(self.tokens):
            if token.scope not in stacks:
                outer = stacks[token.scope[:-1]][-1]
                host = None
                for k in reversed(outer.prefix):
                    if self.tokens[k].kind == "string" and self.tokens[k].segment == "head":
                        host = k
                        break
                    if not (self.tokens[k].kind == "string" and self.tokens[k].segment == "middle"):
                        break
                kind = "interp"
                if host is not None and outer.opener in (None, b"{"):
                    head_prefix = outer.prefix[:outer.prefix.index(host)]
                    tail = self.tail.get(host)
                    if tail is not None and self._label_start(head_prefix) and self._after_label(tail):
                        kind = "label"
                frame = Frame(outer.labels + self._labels_in(outer.prefix[:-1]), kind, outer.item,
                              spread=self._spread(outer))
                frames.append(frame)
                stacks[token.scope] = [Level(b"interp", frame.labels, outer.chain + (frame,), (token.scope, i, 0))]
            stack = stacks[token.scope]
            current = stack[-1]
            self.level[i] = current
            self.prefix[i] = tuple(current.prefix)
            self.raw[i] = current.chain
            if token.kind == "punct" and token.text in OPS:
                items.setdefault(current.item, set()).add(token.text.decode())
            if (current.opener in (None, b"{") and token.kind in {"ident", "string"}
                    and token.segment in {"", "head"} and self._label_start(current.prefix)):
                end = self.tail.get(i, i) if token.segment == "head" else i
                if self._after_label(end) and not (token.kind == "ident" and token.text in KEYWORDS
                                                   and not current.prefix and self._clause(i)):
                    self._label.add(i)
            if token.kind == "punct" and token.text in OPEN and i in self.closer:
                kind = self._kind(i, current, current.prefix)
                frame = Frame(current.labels + self._labels_in(current.prefix), kind, current.item,
                              spread=self._spread(current))
                frames.append(frame)
                if kind in CLAUSE_KINDS:
                    current.body = i
                stack.append(Level(token.text, frame.labels, current.chain + (frame,), (token.scope, i, 0)))
                continue
            if token.kind == "punct" and token.text in CLOSE and len(stack) > 1 and self.closer.get(self._opener(stack)) == i:
                popped = stack.pop()
                if stack[-1].body == popped.item[1]:
                    stack[-1].closed = True
                stack[-1].prefix.append(i)
                continue
            if token.kind == "punct" and token.text == b"," and not self._inside_clause(current):
                current.prefix.clear()
                current.body, current.closed = -1, False
                current.count += 1
                current.item = current.item[:2] + (current.count,)
                continue
            current.prefix.append(i)
        for frame in frames:
            frame.ops = "".join(sorted(items.get(frame.item, ()), key="&|".index))

    def _spread(self, level):
        """Whether the item being written at a struct level begins with `...`."""
        return (level.opener in (None, b"{") and bool(level.prefix)
                and self.tokens[level.prefix[0]].text == b"...")

    def _opener(self, stack):
        return stack[-1].item[1]

    def _clause(self, i):
        tokens = self.tokens
        return i + 1 < len(tokens) and tokens[i + 1].text not in {b":", b"?", b"!"}

    def _inside_clause(self, level):
        """A comma inside `for k, v in` or between comprehension clauses."""
        if level.closed:
            return False
        texts = [self.tokens[k].text for k in level.prefix]
        return bool(texts) and texts[0] in CLAUSES and (len(texts) == 1 or texts[1] not in {b":", b"?", b"!"})

    def _index(self, offset):
        if not hasattr(self, "_at"):
            self._at = {t.start: i for i, t in enumerate(self.tokens) if not t.inserted}
        if offset not in self._at:
            raise ValueError(f"no token starts at byte {offset}")
        return self._at[offset]

    def frames(self, offset):
        """The raw frame objects around the token at offset, outermost first."""
        return self.raw[self._index(offset)]

    def raw_chain(self, offset):
        return tuple((f.labels, f.kind, f.ops) for f in self.raw[self._index(offset)])

    def chain(self, offset):
        return tuple(item for item in self.raw_chain(offset) if not (item[1] == "struct" and not item[2]))

    def labels(self):
        """Byte offsets of every field label token the lexer finds, in order."""
        return [self.tokens[i].start for i in sorted(self._label)]

    def k14(self):
        """Labels written inside a struct-level `...T` or a label expression.
        A struct-level `...T` is any bracket opened in a struct item that
        begins with `...`, so `...{}`, `...close({})` and `...[{}]` all count."""
        return [self.tokens[i].start for i in sorted(self._label)
                if any(f.kind in ("ellipsis", "label") or f.spread for f in self.raw[i])]

    def top_level(self):
        """Constructs at the file level besides fields, package and imports."""
        out = set()
        start = True
        prefix = []
        for i, token in enumerate(self.tokens):
            if token.scope != () or self.level[i].opener is not None:
                continue
            if token.kind == "punct" and token.text == b"," and not self._inside_clause(self.level[i]):
                start = True
                prefix = []
                continue
            if not start:
                continue
            start = False
            prefix.append(i)
            text = token.text
            if i in self._label or token.kind == "punct" and token.text in (b"[", b"(") and self._kind_at(i) == "label":
                continue
            if token.kind == "ident" and text in (b"package", b"import") and self._clause(i):
                continue
            if token.kind == "ident" and text in CLAUSES and self._clause(i):
                out.add("comprehension")
            elif token.kind == "ident" and text == b"let" and self._clause(i):
                out.add("let")
            elif token.kind == "attr":
                out.add("attribute")
            elif token.kind == "ident" and i + 1 < len(self.tokens) and self.tokens[i + 1].text == b"=" \
                    and i + 2 < len(self.tokens) and (i + 2) in self._label:
                continue
            else:
                out.add("embedding")
        return out

    def _kind_at(self, i):
        level = self.level[i]
        return self._kind(i, level, list(self.prefix[i]))


def analyze(data, tokens=None):
    return Analysis(data, tokens)
