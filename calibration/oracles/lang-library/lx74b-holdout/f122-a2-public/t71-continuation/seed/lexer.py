"""Independent byte lexer for T54 K6 and native field spans."""

from bisect import bisect_left
from dataclasses import dataclass
import re
import unicodedata


class LexicalError(ValueError):
    pass


PREFIX = re.compile(rb"(?:_#|#)?")
DIGITS = rb"[0-9](?:_?[0-9])*"
NUMBER = re.compile(
    rb"0[xX][0-9A-Fa-f](?:_?[0-9A-Fa-f])*|"
    rb"0[bB][01](?:_?[01])*|0[oO][0-7](?:_?[0-7])*|"
    rb"(?:"
    + DIGITS
    + rb"(?:\.(?!\.)(?:"
    + DIGITS
    + rb")?)?|\."
    + DIGITS
    + rb")(?:[Ee][+-]?"
    + DIGITS
    + rb"|[kKMGTPE]i?)?"
)
QUOTE = re.compile(rb"(#*)(\"\"\"|'''|\"|')")
GAP = re.compile(rb"(?:[ \t\r\n]|//[^\n]*)*")
PUNCT = (
    b"_|_", b"...", b"<-", b"&&", b"||", b"==", b"!=", b"<=", b">=", b"=~", b"!~",
    b"+", b"-", b"*", b"/", b"&", b"|", b"<", b">", b"=", b":", b"?",
    b"!", b"(", b")", b"[", b"]", b"{", b"}", b",", b";", b".", b"~",
)
OPEN = {b"(": b")", b"[": b"]", b"{": b"}"}
CLOSE = set(OPEN.values())


@dataclass(frozen=True, slots=True)
class Token:
    kind: str
    text: bytes
    start: int
    end: int
    scope: tuple[int, ...]
    segment: str = ""
    inserted: bool = False

    def can_end_line(self):
        return (
            self.kind in {"ident", "number", "attr"}
            or self.kind == "string" and self.segment not in {"head", "middle"}
            or self.text in {b"_|_", b")", b"]", b"}", b"?", b"...", b";"}
        )


class Lexer:
    def __init__(self, data):
        self.data = data
        self.pos = 3 if data.startswith(b"\xef\xbb\xbf") else 0
        self.tokens = []

    def fail(self, message):
        raise LexicalError(f"{message} at byte {self.pos}")

    def emit(self, kind, start, scope, segment=""):
        self.tokens.append(Token(kind, self.data[start:self.pos], start, self.pos, scope, segment))

    def rune(self, at):
        if at >= len(self.data):
            return "", 0
        byte = self.data[at]
        width = 1 if byte < 128 else 2 if byte < 224 else 3 if byte < 240 else 4
        try:
            return self.data[at:at + width].decode(), width
        except UnicodeDecodeError:
            self.fail("invalid UTF-8")

    def ident(self):
        start = self.pos
        pos = PREFIX.match(self.data, start).end()
        letter, width = self.rune(pos)
        if not (letter and (letter in "_$" or unicodedata.category(letter).startswith("L"))):
            return False
        pos += width
        while pos < len(self.data):
            char, width = self.rune(pos)
            category = unicodedata.category(char)
            if char not in "_$" and not (category.startswith("L") or category == "Nd"):
                break
            pos += width
        self.pos = pos
        return True

    def attribute(self, scope):
        start = self.pos
        self.pos += 1
        if not self.ident() or self.data[self.pos:self.pos + 1] != b"(":
            self.fail("attribute missing a name or argument list")
        depth = 0
        while self.pos < len(self.data):
            quoted = QUOTE.match(self.data, self.pos)
            if quoted:
                self.string(scope, quoted, opaque=True)
                continue
            byte = self.data[self.pos:self.pos + 1]
            self.pos += 1
            if byte == b"(":
                depth += 1
            elif byte == b")":
                depth -= 1
                if depth == 0:
                    self.emit("attr", start, scope)
                    return
        self.fail("unterminated attribute")

    def string(self, scope, opener, opaque=False):
        start = self.pos
        hashes, quotes = opener.groups()
        delimiter = quotes + hashes
        escape = b"\\" + hashes
        self.pos = opener.end()
        interpolation = False
        while self.pos < len(self.data):
            if self.data.startswith(delimiter, self.pos):
                self.pos += len(delimiter)
                if not opaque:
                    self.emit("string", start, scope, "tail" if interpolation else "")
                return
            if self.data.startswith(escape, self.pos):
                at = self.pos + len(escape)
                if self.data[at:at + 1] == b"(" and not opaque:
                    self.pos = at + 1
                    self.emit("string", start, scope, "middle" if interpolation else "head")
                    self.expression(scope + (at,), interpolation=True)
                    start = self.pos
                    self.pos += 1
                    interpolation = True
                else:
                    self.pos = min(at + 1, len(self.data))
                continue
            if self.data[self.pos] == 10 and len(quotes) == 1:
                self.fail("newline in single-line string")
            self.pos += 1
        self.fail("unterminated string")

    def expression(self, scope=(), interpolation=False):
        parens = 0
        while self.pos < len(self.data):
            start = self.pos
            byte = self.data[self.pos:self.pos + 1]
            if byte in b" \t\r\n":
                self.pos += 1
                continue
            if self.data.startswith(b"//", start):
                end = self.data.find(b"\n", start)
                self.pos = len(self.data) if end < 0 else end
                continue
            if interpolation and byte == b")" and parens == 0:
                return
            quoted = QUOTE.match(self.data, start)
            number = NUMBER.match(self.data, start)
            if quoted:
                self.string(scope, quoted)
            elif byte == b"@":
                self.attribute(scope)
            elif number:
                self.pos = number.end()
                self.emit("number", start, scope)
            elif self.data.startswith(b"_|_", start):
                self.pos += 3
                self.emit("punct", start, scope)
            elif self.ident():
                self.emit("ident", start, scope)
            else:
                token = next((item for item in PUNCT if self.data.startswith(item, start)), None)
                if token is None:
                    self.fail("unrecognized token")
                self.pos += len(token)
                self.emit("punct", start, scope)
                if token == b"(":
                    parens += 1
                elif token == b")":
                    parens -= 1
        if interpolation:
            self.fail("unterminated interpolation")


def scan(data):
    lexer = Lexer(data)
    lexer.expression()
    previous = None
    out = []
    for token in lexer.tokens:
        if previous is not None and previous.can_end_line():
            gap = data[previous.end:token.start]
            # The pinned scanner closes the previous token's line before
            # consuming a comment. Its comma/colon look-ahead applies to
            # whitespace without an intervening comment.
            if b"//" in gap or b"\n" in gap and token.text not in {b",", b":"}:
                out.append(Token("punct", b",", previous.end, previous.end, previous.scope, inserted=True))
        out.append(token)
        previous = token
    if previous is not None and previous.can_end_line():
        out.append(Token("punct", b",", previous.end, previous.end, previous.scope, inserted=True))
    return out


def tiled(data, tokens):
    previous = 0
    for token in tokens:
        if token.inserted:
            continue
        if token.start < previous or data[token.start:token.end] != token.text:
            return False
        if not GAP.fullmatch(data[previous:token.start]):
            return False
        previous = token.end
    return GAP.fullmatch(data[previous:]) is not None


def respace(tokens):
    return b" ".join(b"\n" if token.inserted else token.text for token in tokens) + b"\n"


def normalized(tokens):
    return [
        (token.kind, token.text)
        for index, token in enumerate(tokens)
        if token.text != b"," or index + 1 < len(tokens) and tokens[index + 1].text not in CLOSE
    ]


def field(tokens, offset, has_alias, offsets=None):
    if offsets is None:
        offsets = [token.start for token in tokens]
    first = bisect_left(offsets, offset)
    while first < len(tokens) and offsets[first] == offset and tokens[first].inserted:
        first += 1
    if first == len(tokens) or offsets[first] != offset:
        raise LexicalError(f"symbol start {offset} is not a token start")
    start = tokens[first]
    alias = start.kind == "ident" and tokens[first + 1:first + 2] and tokens[first + 1].text == b"="
    if bool(alias) != has_alias:
        raise LexicalError(f"symbol alias disagrees at byte {offset}")
    label_at = first + 2 if has_alias else first
    if label_at >= len(tokens) or tokens[label_at].kind not in {"ident", "string"}:
        raise LexicalError(f"symbol label disagrees at byte {offset}")
    colon = label_at + 1
    if colon < len(tokens) and tokens[colon].text in {b"?", b"!"}:
        colon += 1
    if colon >= len(tokens) or tokens[colon].text != b":":
        raise LexicalError(f"symbol colon missing at byte {offset}")
    brackets = []
    end = colon + 1
    while end < len(tokens):
        token = tokens[end]
        if token.scope == start.scope:
            if not brackets and token.text in CLOSE | {b","}:
                break
            if token.text in OPEN:
                brackets.append(OPEN[token.text])
            elif token.text in CLOSE:
                if brackets.pop() != token.text:
                    raise LexicalError(f"mismatched close at byte {token.start}")
        elif token.scope[:len(start.scope)] != start.scope:
            break
        end += 1
    if end <= colon + 1 or brackets:
        raise LexicalError(f"missing or incomplete value at byte {offset}")
    owned = tokens[first:end]
    return (offset, owned[-1].end, normalized(tokens[first:colon]), normalized(tokens[colon + 1:end]))
