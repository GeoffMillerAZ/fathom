"""Native span and field shape receipts from LSP names and independent tokens."""

from bisect import bisect_left
from dataclasses import dataclass, field as member
import json
import re

from lexer import CLOSE, OPEN, LexicalError, field, scan

ALIAS = re.compile(r"^([#_$\w]+)=")


class Positions:
    def __init__(self, data, encoding):
        self.data = data
        self.encoding = encoding
        self.utf16 = {}
        self.starts = [0, *(m.end() for m in re.finditer(b"\n", data))]
        if encoding not in {"utf-8", "utf-16"}:
            raise ValueError(f"unsupported LSP encoding {encoding}")

    def offset(self, position):
        line, col = position["line"], position["character"]
        if line < 0 or line >= len(self.starts) or col < 0:
            raise LexicalError("LSP position is outside the source")
        start = self.starts[line]
        end = self.starts[line + 1] - 1 if line + 1 < len(self.starts) else len(self.data)
        if self.encoding == "utf-8":
            if start + col > end:
                raise LexicalError("LSP byte column is outside its line")
            self.data[start:start + col].decode()
            return start + col
        if line not in self.utf16:
            offsets = [start]
            offset = start
            for char in self.data[start:end].decode():
                if ord(char) >= 65536:
                    offsets.append(None)
                offset += len(char.encode())
                offsets.append(offset)
            self.utf16[line] = offsets
        offsets = self.utf16[line]
        if col >= len(offsets):
            raise LexicalError("LSP UTF-16 column is outside its line")
        if offsets[col] is None:
            raise LexicalError("LSP column cuts a UTF-16 surrogate pair")
        return offsets[col]


@dataclass(slots=True)
class Scope:
    opener: bytes | None = None
    roles: frozenset[str] = frozenset()
    preceding: list[bytes] = member(default_factory=list)


def contextual_roles(tokens):
    # The prefix of the current bracket item decides which authored
    # construct introduces its next bracket. Maintain a stack per
    # interpolation scope, inheriting the surrounding roles.
    out = {}
    frames = {(): [Scope()]}
    old_scope = ()
    old_roles = frozenset()
    for token in tokens:
        if token.scope not in frames:
            inherited = old_roles if token.scope[:len(old_scope)] == old_scope else frozenset()
            frames[token.scope] = [Scope(roles=inherited)]
        stack = frames[token.scope]
        current = stack[-1]
        text = token.text
        out[token.start] = current.roles
        if text in OPEN:
            prefix = current.preceding
            kind = set(current.roles)
            starts_clause = prefix and prefix[0] in {b"for", b"if", b"when"} and (
                len(prefix) == 1 or prefix[1] not in {b":", b"?", b"!"}
            )
            if starts_clause:
                kind.add("comprehension")
            if len(prefix) > 2 and prefix[0] == b"let" and prefix[2] == b"=":
                kind.add("let-value")
            if text == b"[" and (
                not prefix or prefix[-1] in {b":", b"=", b"in", b"&", b"|", b"for", b"if"}
            ):
                kind.add("list")
            if text == b"{" and current.opener in {None, b"{"} and not starts_clause and not (
                b":" in prefix or "let-value" in kind or current.opener == b"[" or "list" in kind
            ):
                kind.add("embed")
            stack.append(Scope(OPEN[text], frozenset(kind)))
        elif text in CLOSE:
            if len(stack) > 1 and stack[-1].opener == text:
                stack.pop()
                stack[-1].preceding.append(text)
        elif text == b",":
            current.preceding.clear()
        else:
            current.preceding.append(text)
        old_scope, old_roles = token.scope, stack[-1].roles
    return out


def value_kind(tokens):
    content = [(kind, text) for kind, text in tokens if kind != "attr"]
    if len(content) > 2 and content[0][0] == "ident" and content[1][1] == b"=":
        content = content[2:]
    if not content:
        raise LexicalError("field body has no value token")
    if len(content) == 1:
        return "scalar"
    if content[0][1] == b"{":
        return "struct"
    if content[0][1] == b"[":
        return "list"
    if content[0][0] == "string":
        return "scalar" if content[-1][0] == "string" else "other-expression"
    return "other-expression"


def shape_flags(tokens, offsets, start, end, signature, body, context, labels):
    first, last = bisect_left(offsets, start), bisect_left(offsets, end)
    owned = [token for token in tokens[first:last] if not token.inserted]
    shapes = set(context)
    signature_text = [text for _, text in signature]
    body_text = [text for _, text in body]
    label_token = signature[2] if len(signature) > 2 and signature_text[1] == b"=" else signature[0]
    if signature_text[-1] in {b"?", b"!"}:
        shapes.add("optional" if signature_text[-1] == b"?" else "required")
    if label_token[0] == "string":
        shapes.add("quoted")
    if len(signature_text) > 2 and signature_text[1] == b"=":
        shapes.add("alias")
    if len(body) > 1 and body[0][0] == "ident" and body_text[1] == b"=":
        shapes.add("postfix-alias")
    if len(body_text) > 1 and body[0][0] in {"ident", "string"} and (
        body_text[1] == b":" or len(body_text) > 2 and body_text[1] in {b"?", b"!"} and body_text[2] == b":"
        or len(body_text) > 3 and body_text[1] == b"=" and body_text[3] == b":"
    ):
        shapes.add("chain")
    if any(token.kind == "attr" for token in owned):
        shapes.add("attribute")
    if any(token.segment for token in owned):
        shapes.add("interpolation")
    for token in owned:
        if token.kind == "string" and token.segment not in {"middle", "tail"}:
            opener = token.text.lstrip(b"#")
            if opener.startswith((b'"""', b"'''")):
                shapes.add("multiline-string")
            if opener != token.text:
                shapes.add("raw-string")
    if body_text[-1] == b"_|_":
        shapes.add("bottom-end")
    for label in labels:
        raw = ALIAS.sub("", label)
        pattern = raw.startswith("[")
        dynamic = raw.startswith("(") or "\\(" in raw
        if pattern:
            shapes.add("under-pattern")
        if dynamic:
            shapes.add("under-dynamic")
        if (pattern or dynamic) and (raw != label or re.match(r"^[\[(][#_$\w]+=", raw)):
            shapes.add("under-aliased-label")
    return sorted(shapes)


def displayed(name):
    if name.startswith('"'):
        try:
            return json.loads(name)
        except json.JSONDecodeError:
            return name
    return name


def static_label(name):
    label = ALIAS.sub("", name)
    return not label.startswith(("[", "(")) and "\\(" not in label


def static_count(rows):
    return sum(static_label(row["name"]) + static_count(row.get("children")) for row in rows or ())


def observe(data, receipt, tokens=None):
    if tokens is None:
        tokens = scan(data)
    starts = [token.start for token in tokens]
    anchored = {token.start for token in tokens if not token.inserted}
    context = contextual_roles(tokens)
    positions = Positions(data, receipt["encoding"])
    fields, failures, range_differences = [], [], []
    anchor_counts = {"attempted": 0, "matched": 0}

    def visit(rows, parents):
        for row in rows or ():
            name = row["name"]
            split = ALIAS.match(name)
            label = ALIAS.sub("", name)
            static = static_label(name)
            anchor_counts["attempted"] += 1
            try:
                start = positions.offset(row["selectionRange"]["start"])
                if start not in anchored:
                    raise LexicalError("selectionRange start is not a token start")
                anchor_counts["matched"] += 1
                if static:
                    lo, hi, signature, body = field(tokens, start, bool(split), starts)
                    full = ".".join(displayed(ALIAS.sub("", n)) for n in (*parents, name))
                    shapes = shape_flags(tokens, starts, lo, hi, signature, body, context[start], parents)
                    entry = {"name": full, "kind": "CUEDefinition" if label.startswith(("#", "_#")) else "CUEField",
                             "start": lo, "end": hi, "shape": shapes,
                             "depth": len(parents), "value": value_kind(body)}
                    fields.append(entry)
                    try:
                        last = positions.offset(row["range"]["end"])
                    except (LexicalError, UnicodeDecodeError) as range_error:
                        range_differences.append({"name": full, "native_end": hi,
                                                  "lsp_end": None, "reason": str(range_error)})
                    else:
                        if hi != last:
                            reason = "bottom-end" if "bottom-end" in shapes else "cr-file" if b"\r" in data else "other"
                            range_differences.append({"name": full, "native_end": hi, "lsp_end": last, "reason": reason})
            except (LexicalError, UnicodeDecodeError) as error:
                failures.append({"name": name, "reason": str(error)})
            visit(row.get("children"), (*parents, name))

    visit(receipt["symbols"], ())
    return {"fields": fields, "anchors": anchor_counts, "failures": failures, "ranges": range_differences}
