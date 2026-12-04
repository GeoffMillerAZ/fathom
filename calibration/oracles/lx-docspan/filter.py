#!/usr/bin/env python3
"""The written F15-R4 rule (LX-6 doc spans), applied to one native tool's declarations and the source bytes.

  python3 filter.py DIALECT SOURCE NATIVE.json      one native document in, the same with a rule per decl

F52-R4: this filter reads only native output (pyast, clangdoc, tsdoc, JavaDocDump, RoslynDocDump,
rustast) and the source bytes. It imports nothing from pkg/lang or any reader code and shares no code with
the reader. Each declaration gains {rule_doc_line, rule_doc_end_line, shape}.

The rule (F15-R4, design section A, D1), for every dialect but python:
  R1 A doc block is a run of own-line comments: no code before the comment on its first line (a comment
     before it on that line is not code), no blank line inside the run.
  R2 The run's last line is the line directly above the declaration's lead line. The lead is the native
     tool's lead_line (the earliest of the declaration, its template, attributes, annotations,
     decorators, export/default and the const/let/var keyword). A blank line breaks binding.
  R3 Doc forms. c, cpp: any comment. java, javascript, typescript: /** */ only (not /**/). csharp: ///
     (not ////) and /** */ (not /***, not /**/). rust: outer /// (not ////) and /** */ (not /***,
     not /**/); inner //! and /*! */ bind nothing. A comment of another form ends the run; when it is
     the comment directly above the lead nothing binds.
  R4 A trailing same-line comment never binds: a comment with code before it on its first line ends the
     run (directly above the lead: nothing binds), and a comment on the lead line before the lead start
     makes the declaration read 0.
  R5 A doc-form comment inside the declaration prefix (after the lead line, up to the name; or reported by
     the native tool as prefix_doc_line) makes the declaration read 0: no partial range.
  R6 One block binds one declaration: of the declarations whose run is the same block, the first by
     start (lead line, lead column, name line, name column) binds it, the others read 0.
python: the docstring, as the native tool (CPython ast) reports it: the string constant that is the first
statement of the module, class or def body; its lines are the span.

shape names the native-versus-rule difference (raw is the native tool's own binding):
  agree, agree-none                         raw and rule bind the same block, or both nothing
  blank-line-gap                            raw binds a block a blank line above the lead
  directive-between                         raw binds across a preprocessor or #region line
  code-between                              raw binds across a line of code (a sibling, an attribute)
  non-doc-comment-between                   raw binds across a comment of a non-doc form
  not-doc-form                              raw binds a comment of a non-doc form
  trailing-comment-on-line-above            raw binds a comment that has code before it
  comment-on-lead-line                      raw binds a comment on the lead line, before the lead
  native-trailing-comment-of-declaration    raw binds a comment on or after the lead line
  comment-inside-prefix                     R5
  block-bound-to-earlier-declaration        R6
  native-none                               the rule binds a block the native tool binds to nothing
  native-took-trailing-comment              the rule binds a block above; the native tool attributes a
                                            trailing comment of the declaration instead (JavaParser,
                                            Clang for a variable or field)
  rule-run-extends-above-native             both bind, the rule's run reaching above the native block
                                            (two adjacent doc blocks: the native tool takes the last)
  native-position-unknown                   the native tool binds a comment it gives no lines for
  run-extent-differs                        both bind, over other different lines
"""
import json
import re
import sys

DOC_FORM_DIALECTS = {"java", "javascript", "typescript", "csharp", "rust"}
DELIM = re.compile(r"^(?:/\*+|\*+/|/\*+/|\*+|//+!?|/\*!)$")


def form_ok(dialect, text):
    """Whether a comment starting with text is a doc form of the dialect (R3)."""
    if dialect in ("c", "cpp"):
        return True
    if text.startswith("/**/"):
        return False
    if dialect in ("java", "javascript", "typescript"):
        return text.startswith("/**")
    if dialect in ("csharp", "rust"):
        if text.startswith("///"):
            return not text.startswith("////")
        return text.startswith("/**") and not text.startswith("/***")
    return False


def split_lines(src):
    text = src.decode("utf-8", "replace")
    return [l[:-1] if l.endswith("\r") else l for l in text.split("\n")]


def unclosed_open(text):
    """The column of a /* in text that no */ on the line closes, left to right: a // before it makes the
    rest of the line a line comment (so a /* inside one is text), None when there is none."""
    i, n = 0, len(text)
    while i < n:
        if text.startswith("//", i):
            return None
        if text.startswith("/*", i):
            e = text.find("*/", i + 2)
            if e < 0:
                return i
            i = e + 2
            continue
        i += 1
    return None


def own_line_comments(text):
    """The comments of a line made only of comments whose last is a // comment (`/* a */ // b`), left to
    right as (column, kind), or None when the line holds anything else, or a block comment that does not
    close on it."""
    i, out = 0, []
    while True:
        while i < len(text) and text[i] in " \t":
            i += 1
        if text.startswith("//", i):
            return out + [(i, "line")]
        if text.startswith("/*", i):
            e = text.find("*/", i + 2)
            if e < 0:
                return None
            out.append((i, "block"))
            i = e + 2
            continue
        return None


def block_open(lines, j, end):
    """The (line, col) of the /* that opens the block comment whose */ starts at lines[j-1][end]: the first
    /* after the last earlier */, looking upward line by line (at most 5000 lines). Once an opener is
    found, a line above it that holds a /* and no */ is the same comment's earlier part (C comments do not
    nest), so the search goes on; otherwise it stops. None when no opener is found."""
    found = None
    k = j
    while k >= 1 and j - k <= 5000:
        text = lines[k - 1][:end] if k == j else lines[k - 1]
        q = text.rfind("*/")
        o = text.find("/*", q + 2 if q >= 0 else 0)
        if o >= 0:
            found = (k, o)
        if q >= 0:
            break
        if found is not None:
            above = lines[k - 2] if k > 1 else ""
            if unclosed_open(above) is None:
                break
        k -= 1
    return found


def units_above(lines, L):
    """The comment units ending at or above line L, bottom first, each (first_line, last_line, text_start,
    own_line), and why the walk stopped: 'blank', 'code', 'directive', 'top', 'unterminated'."""
    units = []
    j = L
    while j >= 1:
        st = lines[j - 1].strip()
        if st == "":
            return units, "blank"
        if st.startswith("//"):
            units.append((j, j, st, True))
            j -= 1
            continue
        if st.endswith("*/"):
            line = lines[j - 1]
            end = line.rstrip().rfind("*/")
            last = j
            while True:
                op = block_open(lines, last, end)
                if op is None:
                    return units, "unterminated"
                k, col = op
                text = lines[k - 1][col:]
                prefix = lines[k - 1][:col].rstrip()
                if prefix == "":
                    units.append((k, j, text, True))
                    break
                if prefix.endswith("*/"):
                    # another block on the same line, before this one: this one is own-line
                    units.append((k, j, text, True))
                    j, last, end = k, k, prefix.rfind("*/")
                    continue
                if "//" not in prefix and "/*" not in prefix:
                    units.append((k, j, text, False))
                    return units, "code"
                units.append((k, j, text, False))
                return units, "code"
            j = k - 1
            continue
        parts = own_line_comments(lines[j - 1]) if st.startswith("/*") else None
        if parts:
            # `/* a */ // b`: every comment on the line is own-line; bottom first
            line = lines[j - 1]
            for col, kind in reversed(parts):
                units.append((j, j, line[col:], True))
            j -= 1
            continue
        return units, ("directive" if st.startswith("#") and not st.startswith("#[") else "code")
    return units, "top"


CHAR_LIT = re.compile(r"'(?:\\.[^']*|[^\\'])'")


def prefix_doc_comment(dialect, lines, d):
    """R5: whether an own-line comment of a doc form of the dialect sits in the declaration prefix: from the
    lead start to the name, below the lead line, outside any (...) or {...}. Own-line means no code before
    it on its line; white space (spaces, tabs) is not code, so indentation never hides the comment. A body ({...}, a typedef'd
    struct or enum whose name follows it) and an argument list (a decorator's or annotation's) are not
    the prefix, so a comment inside them does not count."""
    lead, lead_col = d["lead_line"], d.get("lead_col") or 1
    last = min(d["line"], len(lines))
    depth, in_block = 0, False
    for k in range(lead, last + 1):
        t = lines[k - 1]
        i = lead_col - 1 if k == lead else 0
        end = max(0, (d.get("col") or 1) - 1) if k == d["line"] else len(t)
        code = False
        while i < end:
            if in_block:
                e = t.find("*/", i)
                if e < 0:
                    break
                i, in_block = e + 2, False
                continue
            if t.startswith("//", i):
                if depth == 0 and k > lead and not code and form_ok(dialect, t[i:]):
                    return True
                break
            if t.startswith("/*", i):
                if depth == 0 and k > lead and not code and form_ok(dialect, t[i:]):
                    return True
                in_block, i = True, i + 2
                continue
            c = t[i]
            if c in " \t\f\v":
                i += 1  # indentation (and any white space) is not code
                continue
            code = True
            if c == '"':
                i += 1
                while i < end and t[i] != '"':
                    i += 2 if t[i] == "\\" else 1
            elif c == "'":
                m = CHAR_LIT.match(t, i)
                if m:
                    i = m.end() - 1
            elif c in "({":
                depth += 1
            elif c in ")}":
                depth = max(0, depth - 1)
            i += 1
    return False


def rule_run(dialect, lines, d):
    """The R1-R5 run for one declaration: (first, last, reason). first is 0 when nothing binds."""
    lead, lead_col = d["lead_line"], d.get("lead_col") or 1
    lead_text = lines[lead - 1] if 0 < lead <= len(lines) else ""
    before = lead_text[: max(0, lead_col - 1)]
    if "/*" in before or "//" in before:
        return 0, 0, "comment-on-lead-line"
    if d.get("prefix_doc_line"):
        return 0, 0, "comment-inside-prefix"
    if prefix_doc_comment(dialect, lines, d):
        return 0, 0, "comment-inside-prefix"
    L = lead - 1
    if L < 1:
        return 0, 0, "top"
    units, stop = units_above(lines, L)
    if not units:
        return 0, 0, stop
    first = last = 0
    for (a, b, text, own) in units:
        if not own:
            if first == 0:
                return 0, 0, "trailing-comment-on-line-above"
            break
        if not form_ok(dialect, text):
            if first == 0:
                return 0, 0, "not-doc-form"
            break
        first = a
        if last == 0:
            last = b
    return first, last, "bound"


def raw_agrees(lines, raw, rule):
    (rb, re_), (b, e) = raw, rule
    if rb == b and re_ == e:
        return True
    if rb < b or re_ > e or rb <= 0:
        return False
    for k in list(range(b, rb)) + list(range(re_ + 1, e + 1)):
        if not DELIM.match(lines[k - 1].strip()):
            return False
    return True


def between_shape(dialect, lines, raw_end, lead):
    """Why a raw block ending above the line directly above the lead does not bind."""
    for k in range(raw_end + 1, lead):
        st = lines[k - 1].strip()
        if st == "":
            return "blank-line-gap"
    for k in range(raw_end + 1, lead):
        st = lines[k - 1].strip()
        if st.startswith("#") and not st.startswith("#["):
            return "directive-between"
    for k in range(raw_end + 1, lead):
        st = lines[k - 1].strip()
        if not (st.startswith("//") or st.startswith("/*") or st.startswith("*")):
            return "code-between"
    return "non-doc-comment-between"


def apply(dialect, src, native):
    lines = split_lines(src)
    decls = native["decls"]
    if dialect == "python":
        for d in decls:
            d["rule_doc_line"], d["rule_doc_end_line"] = d["doc_line"], d["doc_end_line"]
            d["shape"] = "agree" if d["doc_line"] else "agree-none"
        return native
    runs = {}
    for i, d in enumerate(decls):
        b, e, why = rule_run(dialect, lines, d)
        d["rule_doc_line"], d["rule_doc_end_line"], d["_why"] = b, e, why
        if b:
            runs.setdefault((b, e), []).append(i)
    for idxs in runs.values():
        idxs.sort(key=lambda i: (decls[i]["lead_line"], decls[i].get("lead_col") or 0, decls[i]["line"],
                                 decls[i].get("col") or 0, decls[i]["name"]))
        for i in idxs[1:]:
            decls[i]["rule_doc_line"] = decls[i]["rule_doc_end_line"] = 0
            decls[i]["_why"] = "block-bound-to-earlier-declaration"
    for d in decls:
        d["shape"] = shape(dialect, lines, d)
        del d["_why"]
    return native


def shape(dialect, lines, d):
    raw = (d["doc_line"], d["doc_end_line"])
    rule = (d["rule_doc_line"], d["rule_doc_end_line"])
    if raw[0] == 0:
        if rule[0] == 0:
            return "agree-none"
        if d.get("other_comment_line", 0) >= d["lead_line"]:
            return "native-took-trailing-comment"
        return "native-none"
    if raw[0] < 0:
        return "native-position-unknown" if rule[0] else d["_why"] if d["_why"] != "bound" else "native-none"
    if rule[0]:
        if raw_agrees(lines, raw, rule):
            return "agree"
        if raw[0] >= d["lead_line"]:
            return "native-took-trailing-comment"
        if rule[0] < raw[0] and rule[1] == raw[1]:
            return "rule-run-extends-above-native"
        return "run-extent-differs"
    why, lead = d["_why"], d["lead_line"]
    if why in ("comment-inside-prefix", "block-bound-to-earlier-declaration"):
        return why
    if raw[1] >= lead:
        return "comment-on-lead-line" if why == "comment-on-lead-line" else "native-trailing-comment-of-declaration"
    if raw[1] < lead - 1:
        return between_shape(dialect, lines, raw[1], lead)
    if why == "code" and raw[0] == lead - 1:
        return "trailing-comment-on-line-above"  # a // comment after code on the line above
    return why


def main(argv):
    if len(argv) != 4:
        sys.stderr.write(__doc__)
        return 2
    with open(argv[2], "rb") as f:
        src = f.read()
    with open(argv[3]) as f:
        native = json.load(f)
    json.dump(apply(argv[1], src, native), sys.stdout, indent=1)
    print()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
