"""LX-74h native expectation of rules Q1 to Q10 over one file revision.

Names and starts come from the pinned CUE language server, ends and token
streams from the LX-74b independent lexer, and constructs from the LX-74h
enclosing-chain rule (`chain.py`). No product reader is imported. Product
names are modelled from the written labels: the dotted path of static
labels, unquoted, then the URL userinfo rule applied as its text states
(`pkg/lang/redact.go`). That rule is ported here, never read from output.
"""
from bisect import bisect_left
from collections import Counter
import json
from pathlib import Path, PurePosixPath
import re
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "lx74b-holdout" / "f122-a2-public"))

from lexer import CLOSE, LexicalError, field as lex_field  # noqa: E402
from spans import ALIAS, Positions, displayed, observe, static_label  # noqa: E402

from chain import analyze  # noqa: E402

# --- URL userinfo rule, ported from its text (pkg/lang/redact.go) ---------
USERINFO = re.compile(r"([A-Za-z][A-Za-z0-9+.\-]*):(//?)([^/\\?#\s\"'<>]*)@")
SLASHES = re.compile(r"(^|[^A-Za-z0-9+\-:/])(//)([^/\\?#\s\"'<>]*)@")
BARE = re.compile(r"(^|[\s\"'=,(\[{>|;])([A-Za-z0-9._~%+\-]+:[^\s/\\?#\"'<>@]*)@([A-Za-z0-9\[])")
DIGEST = re.compile(r"^(?:sha256|sha384|sha512):[0-9A-Fa-f]+")
BARE_SCHEMES = {"mailto", "sip", "sips", "xmpp", "im", "acct", "tel", "callto", "skype"}


def _keep(scheme, userinfo, rest):
    low = scheme.lower()
    if len(scheme) == 1:
        return True
    if low == "ssh" or low.endswith("+ssh") or low == "git":
        return userinfo == "git"
    if low in ("docker", "oci"):
        return DIGEST.match(rest) is not None
    return False


def userinfo(s):
    if "@" not in s:
        return s
    out, last = [], 0
    for m in USERINFO.finditer(s):
        if _keep(m.group(1), m.group(3), s[m.end():]):
            continue
        out.append(s[last:m.start()])
        out.append(m.group(1) + ":" + m.group(2))
        last = m.end()
    if last > 0:
        out.append(s[last:])
        s = "".join(out)
    if "@" not in s:
        return s
    s = SLASHES.sub(lambda m: m.group(1) + m.group(2), s)
    out, last = [], 0
    for m in BARE.finditer(s):
        info = m.group(2)
        scheme = info[:info.index(":")]
        if scheme.lower() in BARE_SCHEMES or DIGEST.match(s[m.end(2) + 1:]):
            continue
        out.append(s[last:m.start(2)])
        last = m.end(2) + 1
    if last == 0:
        return s
    out.append(s[last:])
    return "".join(out)


# --- Q10 plain file level -------------------------------------------------
IDENT = rb"(?:_#|#)?[A-Za-z_$][A-Za-z0-9_$]*"
SPEC = rb"(?:" + IDENT + rb"[ \t]+)?\"[^\"\\\n]*\""
IMPORT = (rb"import(?:[ \t]*" + SPEC + rb"|[ \t]*\([\s,]*(?:" + SPEC +
          rb"(?:[\s,]+" + SPEC + rb")*)?[\s,]*\))")
PLAIN = re.compile(rb"[\s,]*(?:package[ \t]+(" + IDENT + rb")[\s,]*)?(?:" + IMPORT + rb"[\s,]*)*")
COMMENT = re.compile(rb"//[^\n]*")


def plain_level(raw, spans):
    out = bytearray(raw)
    for lo, hi in spans:
        out[lo:hi] = b" " * (hi - lo)
    rest = COMMENT.sub(b"", bytes(out))
    m = PLAIN.fullmatch(rest)
    return m is not None and m.group(1) != b"_"


# --- Q4(b) written label --------------------------------------------------
ALIAS_PREFIX = re.compile(r"^(?:_#|#)?[^\W\d][\w$]*[ \t]*=(?!=)[ \t]*|^\$[\w$]*[ \t]*=(?!=)[ \t]*")
FOLLOW = set(b":?!~ \t")


def label_attested(span, segment):
    text = span.decode("utf-8", "replace")
    m = ALIAS_PREFIX.match(text)
    if m:
        span = span[len(text[:m.end()].encode()):]
    s = segment.encode()
    if span.startswith(s) and len(span) > len(s) and span[len(s)] in FOLLOW:
        return True
    if segment[:1] not in ("#", "_"):
        q = b'"' + s + b'"'
        if span.startswith(q) and len(span) > len(q) and span[len(q)] in FOLLOW:
            return True
    return False


# --- native side ----------------------------------------------------------
FATHOM = (("fathom-concerns", re.compile(r"(^|/)\.fathom/concerns\.cue$")),
          ("fathom-layer-packs", re.compile(r"(^|/)\.fathom/layers/[^/]+/layer\.cue$")),
          ("fathom-layer-packs", re.compile(r"(^|/)\.fathom/rules/[^/]+\.cue$")))


def normalized_idx(tokens, idx):
    return [k for n, k in enumerate(idx)
            if tokens[k].text != b"," or n + 1 < len(idx) and tokens[idx[n + 1]].text not in CLOSE]


class Occurrence:
    __slots__ = ("name", "pname", "path", "kind", "start", "end", "label_at", "sig", "body",
                 "sig_idx", "body_idx", "parent", "chain", "raw_label")

    def __repr__(self):
        return f"Occ({self.pname!r},{self.start},{self.end})"


class Side:
    """One file version read natively."""

    def __init__(self, path, raw, receipt, status, tokens):
        self.path = path
        self.raw = raw
        self.populated = len(raw) > 0
        self.status = status
        self.tokens = tokens
        self.occ = []
        self.offered = 0
        self.failures = 0
        self.imports = []
        self.package = None
        self.top = set()
        self.k14 = []
        self.plain = True
        self.analysis = None
        if not self.populated:
            self.status = "empty"
            return
        if receipt is not None and not receipt.get("error"):
            from spans import static_count
            self.offered = static_count(receipt.get("symbols"))
        if status != "eligible" and status != "experiment":
            return
        if tokens is None:
            return
        self.analysis = analyze(raw, tokens)
        self.top = self.analysis.top_level()
        self.k14 = self.analysis.k14()
        self._package_imports()
        if status != "eligible":
            return
        result = observe(raw, receipt, tokens)
        self.failures = len(result["failures"])
        if result["failures"] or len(result["fields"]) != self.offered:
            self.status = "span-gap"
            return
        self._fields(receipt)
        if [(o.start, o.end) for o in self.occ] != [(f["start"], f["end"]) for f in result["fields"]]:
            raise ValueError("native field walk disagrees with the LX-74b observer")
        if not self.occ:
            self.status = "no-occurrence"
        self._parents()
        tops = [(o.start, o.end) for o in self.occ if o.parent is None]
        self.plain = plain_level(raw, tops)

    def _package_imports(self):
        toks = [t for t in self.tokens if t.scope == () and not t.inserted]
        level = self.analysis.level
        index = {t.start: i for i, t in enumerate(self.tokens) if not t.inserted}
        i = 0
        while i < len(toks):
            t = toks[i]
            if level[index[t.start]].opener is not None:
                i += 1
                continue
            nxt = toks[i + 1] if i + 1 < len(toks) else None
            if t.kind == "ident" and t.text == b"package" and nxt is not None and nxt.kind == "ident" \
                    and self.package is None:
                self.package = nxt.text.decode()
            if t.kind == "ident" and t.text == b"import" and nxt is not None and nxt.text not in (b":", b"?", b"!"):
                j = i + 1
                if toks[j].text == b"(":
                    j += 1
                    while j < len(toks) and toks[j].text != b")":
                        if toks[j].kind == "string":
                            self.imports.append(_unquote(toks[j].text))
                        j += 1
                else:
                    while j < len(toks) and toks[j].kind != "string":
                        j += 1
                    if j < len(toks):
                        self.imports.append(_unquote(toks[j].text))
                i = j
            i += 1

    def _fields(self, receipt):
        tokens = self.tokens
        offsets = [t.start for t in tokens]
        positions = Positions(self.raw, receipt["encoding"])

        def visit(rows, parents):
            for row in rows or ():
                name = row["name"]
                split = ALIAS.match(name)
                if static_label(name):
                    start = positions.offset(row["selectionRange"]["start"])
                    lo, hi, sig, body = lex_field(tokens, start, bool(split), offsets)
                    o = Occurrence()
                    o.path = (*parents, name)
                    o.name = ".".join(displayed(ALIAS.sub("", n)) for n in o.path)
                    o.pname = userinfo(o.name)
                    label = ALIAS.sub("", name)
                    o.raw_label = label
                    o.kind = "CUEDefinition" if label.startswith(("#", "_#")) else "CUEField"
                    o.start, o.end = lo, hi
                    first = bisect_left(offsets, lo)
                    while tokens[first].inserted:
                        first += 1
                    label_at = first + 2 if split else first
                    o.label_at = tokens[label_at].start
                    colon = label_at + 1
                    if tokens[colon].text in (b"?", b"!"):
                        colon += 1
                    end = first
                    while end < len(tokens) and tokens[end].start < hi:
                        end += 1
                    # the field's tokens end at its last value token, which ends at hi
                    o.sig_idx = normalized_idx(tokens, list(range(first, colon)))
                    o.body_idx = normalized_idx(tokens, [k for k in range(colon + 1, end)])
                    o.sig = [(tokens[k].kind, tokens[k].text) for k in o.sig_idx]
                    o.body = [(tokens[k].kind, tokens[k].text) for k in o.body_idx]
                    if o.sig != sig or o.body != body:
                        raise ValueError(f"positional stream disagrees at byte {lo}")
                    o.chain = self.analysis.chain(o.label_at)
                    o.parent = None
                    self.occ.append(o)
                visit(row.get("children"), (*parents, name))

        visit(receipt["symbols"], ())

    def _parents(self):
        order = sorted(range(len(self.occ)), key=lambda k: (self.occ[k].start, -self.occ[k].end))
        stack = []
        for k in order:
            o = self.occ[k]
            while stack and not (stack[-1].start <= o.start and o.end <= stack[-1].end
                                 and (stack[-1].start, stack[-1].end) != (o.start, o.end)):
                stack.pop()
            o.parent = stack[-1] if stack else None
            stack.append(o)

    def owner(self):
        return userinfo(self.package if self.package is not None else _stem(self.path))

    def counts(self):
        c = Counter(o.pname for o in self.occ)
        for imp in self.imports:
            c[userinfo(imp)] += 1
        if self.package and self.package != "_":
            c[userinfo("package/" + self.package)] += 1
        return c


def _stem(path):
    base = path.rsplit("/", 1)[-1]
    return base[:base.rfind(".")] if "." in base else base


def _unquote(text):
    try:
        return json.loads(text.decode())
    except (json.JSONDecodeError, UnicodeDecodeError):
        return text.decode("utf-8", "replace")


def native_dialect(path, raw, roots):
    """The LX-74b dialect rule: `timoni` by name, content or a timoni.cue
    above, else `cue`. The `.fathom` globs are reported, not applied: the
    reader built with the CUE option reads those files as `cue`."""
    from native_preflight import dialect
    return dialect(path, raw, {PurePosixPath(r) for r in roots})


def fathom_glob(path):
    for name, rule in FATHOM:
        if rule.search(path):
            return name
    return ""


# --- Q4 -------------------------------------------------------------------
def _segment_cause(o, base_len):
    """Why the written path below the parent is not one static segment."""
    labels = [ALIAS.sub("", n) for n in o.path[base_len:]]
    for label in labels[:-1]:
        if label.startswith("["):
            return "pattern parent"
        if label.startswith("(") or "\\(" in label:
            return "interpolated or parenthesized label"
    last = labels[-1] if labels else ""
    if last.startswith('"') and "." in displayed(last):
        return "quoted label with a dot"
    if o.pname != o.name:
        return "userinfo rewrite"
    return "other"


def _label_cause(o):
    label = o.raw_label
    if o.pname != o.name:
        return "userinfo rewrite"
    if label.startswith('"') and displayed(label)[:1] in ("#", "_"):
        return "quoted # or _ label"
    if label.startswith(('#"', '"""', "'")) or label.startswith("#") and '"' in label:
        return "raw or multi-line string label"
    if "\\" in label:
        return "label with an escape"
    return "other"


class Q4:
    """Q4 on one side, given whether both sides attest a plain file level."""

    def __init__(self, side, counts, both_plain, w1=False):
        self.side = side
        self.counts = counts
        self.both_plain = both_plain
        self.w1 = w1
        self.memo = {}

    def cause(self, o):
        """None when o passes Q4, else (root cause, own) where own is False
        when the refusal comes from an ancestor."""
        key = id(o)
        if key in self.memo:
            return self.memo[key]
        self.memo[key] = ("cycle", True)
        result = self._cause(o)
        self.memo[key] = result
        return result

    def _cause(self, o):
        p = o.parent
        if p is not None:
            prefix = p.pname + "."
            if not o.pname.startswith(prefix) or "." in o.pname[len(prefix):]:
                return (_segment_cause(o, len(p.path)), True)
            segment = o.pname[len(prefix):]
            if self.counts[p.pname] >= 2 and not (self.w1 and self.direct(o, p)):
                return ("repeated parent", True)
            up = self.cause(p)
            if up is not None:
                return (up[0], False)
        else:
            if "." in o.pname:
                return (_segment_cause(o, 0), True)
            segment = o.pname
            if not self.both_plain:
                return ("file level not plain", True)
        if not label_attested(self.side.raw[o.start:o.end], segment):
            return (_label_cause(o), True)
        return None

    def direct(self, o, p):
        """W1: the declaration of p holding o has a plain struct value and o
        sits in it by direct struct membership."""
        if o.chain != p.chain:
            return False
        raw = self.side.raw
        tokens = self.side.tokens
        colon = p.sig_idx[-1] + 1
        if colon >= len(tokens) or tokens[colon].text != b":":
            return False
        start = tokens[colon].end
        out = bytearray(raw[start:p.end])
        for c in self.side.occ:
            if c.parent is p:
                out[c.start - start:c.end - start] = b" " * (c.end - c.start)
        rest = COMMENT.sub(b"", bytes(out))
        rest = re.sub(rb"[\s,]", b"", rest)
        return rest in (b"", b"{}")


# --- one revision ---------------------------------------------------------
def compare(before, after, w1=False):
    """The native expectation for one revision: entries, pairs, residuals."""
    out = {"entries": [], "equal": [], "residual": Counter(), "refused": [],
           "repeat_names": {}, "answered": set(), "answered_eq": set(), "q4": {}}
    sides = (before, after)
    populated = [s for s in sides if s.populated]
    if any(s.status != "eligible" for s in populated):
        out["unusable"] = sorted({s.status for s in populated if s.status != "eligible"})
        return out
    if len(populated) == 2 and before.owner() != after.owner():
        out["owner"] = True
        return out
    counts = (before.counts() if before.populated else Counter(),
              after.counts() if after.populated else Counter())
    both_plain = all(s.plain for s in populated)
    q4 = (Q4(before, counts[0], both_plain, w1), Q4(after, counts[1], both_plain, w1))
    by_name = ({}, {})
    for n, s in enumerate(sides):
        for o in s.occ:
            by_name[n].setdefault(o.pname, []).append(o)
    out["q4"] = q4
    names = sorted(set(by_name[0]) | set(by_name[1]))
    for name in names:
        ob, oa = by_name[0].get(name, []), by_name[1].get(name, [])
        cb, ca = counts[0][name], counts[1][name]
        if cb >= 2 or ca >= 2:
            out["repeat_names"][name] = (cb, ca)
            out["residual"]["unknown-occurrence"] += len(ob) + len(oa)
            continue
        fb = q4[0].cause(ob[0]) if ob else None
        fa = q4[1].cause(oa[0]) if oa else None
        if ob and oa:
            if fb is None and fa is None:
                x, y = ob[0], oa[0]
                sig, body = x.sig != y.sig, x.body != y.body
                if sig or body:
                    out["entries"].append(("changed", name, "both" if sig and body else "signature" if sig else "body"))
                    out["answered"].update((id(x), id(y)))
                else:
                    out["equal"].append(name)
                out["answered_eq"].update((id(x), id(y)))
                continue
            out["refused"].append((name, fb, fa))
            out["residual"]["unknown-identity"] += 2
            continue
        present, other_count, cause = (ob, ca, fb) if ob else (oa, cb, fa)
        if other_count == 0 and cause is None:
            out["entries"].append(("removed" if ob else "added", name, ""))
            out["answered"].add(id(present[0]))
            out["answered_eq"].add(id(present[0]))
            continue
        out["refused"].append((name, fb, fa) if cause is not None else (name, ("present as another symbol", True), None))
        out["residual"]["unknown-identity"] += 1
    return out


def innermost(entries):
    names = [n for _, n, _ in entries]
    inner = []
    for kind, name, how in entries:
        if kind != "changed":
            continue
        if any(other.startswith(name + ".") for other in names):
            continue
        inner.append(name)
    return inner
