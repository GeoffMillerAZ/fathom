"""Check every public occurrence against tokens from the original source.

This check uses original source and a frozen F5 occurrence census. It
uses no native index, product parser output or call oracle.
"""
import argparse
from bisect import bisect_right
from collections import Counter, defaultdict
from functools import cache
from importlib import import_module
from itertools import zip_longest
import json
from pathlib import Path
import re

from tree_sitter import Language, Parser


@cache
def parser(dialect, suffix):
    module = import_module("tree_sitter_" + {"csharp": "c_sharp"}.get(dialect, dialect))
    if dialect == "typescript":
        grammar = module.language_tsx if suffix == ".tsx" else module.language_typescript
    else:
        grammar = module.language
    return Parser(Language(grammar()))


def tokens(source, dialect, suffix, root=None):
    """Return physical rows of complete code tokens and written string names."""
    rows = defaultdict(set)
    if dialect == "csharp":
        # The grammar can omit alternate preprocessor branches. A lexer
        # sees both branches of the unchanged source, including their trivia.
        from pygments.lexers.dotnet import CSharpLexer
        from pygments.token import Keyword, Name, Operator, Punctuation
        text = source.decode("utf8", "replace")
        starts = [0, *(m.end() for m in re.finditer("\n", text))]
        for offset, kind, spelling in CSharpLexer().get_tokens_unprocessed(text):
            if any(kind in token for token in (Keyword, Name, Operator, Punctuation)):
                rows[bisect_right(starts, offset)].add(spelling)
    aliases = defaultdict(dict)
    stack = [root if root is not None else parser(dialect, suffix).parse(source).root_node]
    while stack:
        node = stack.pop()
        kind = node.type
        if "comment" in kind or kind in {"regex", "jsx_text", "shebang", "hash_bang_line"}:
            continue
        if kind in {"string", "string_literal", "raw_string_literal", "verbatim_string_literal",
                    "interpreted_string_literal", "character_literal", "char_literal"}:
            if (node.parent is not None
                    and node.parent.type in {"subscript_expression", "element_access_expression"}
                    and node.parent.child_by_field_name("index") == node):
                rows[node.start_point.row + 1].add(node.text.decode("utf8", "replace"))
            stack.extend(child for child in node.named_children if child.type in {
                "interpolation", "template_substitution", "interpolation_expression"})
            continue
        if kind in {"template_chars", "string_content", "string_fragment", "escape_sequence"}:
            continue
        if dialect in {"typescript", "javascript"} and kind == "call_expression":
            callee = node.child_by_field_name("function")
            if callee is not None and callee.type == "non_null_expression":
                # The legacy reader compacts a recovered TypeScript callee.
                # Reconstruct that exact edge spelling from the expression,
                # and retain the actual identifier and its own row.
                expr = callee.named_children[0]
                name = None
                if expr.type == "new_expression":
                    name = expr.child_by_field_name("constructor")
                elif expr.type == "binary_expression":
                    right = expr.child_by_field_name("right")
                    if right is not None and right.type == "unary_expression":
                        name = right.child_by_field_name("argument")
                if name is not None and name.type == "identifier":
                    text = expr.text.decode("utf8", "replace")
                    key = "".join(text.split())
                    aliases[name.start_point.row + 1][key] = name.text.decode("utf8", "replace")
        if kind == "destructor_name":
            rows[node.start_point.row + 1].add(node.text.decode("utf8", "replace"))
        if kind == "operator_name":
            spelling = node.text.decode("utf8", "replace")
            if spelling.startswith("operator"):
                op = spelling[len("operator"):].strip()
                if op:
                    line = node.start_point.row + 1 + spelling[:spelling.index(op, len("operator"))].count("\n")
                    rows[line].add(op)
            continue
        if node.child_count:
            stack.extend(node.children)
        elif not node.is_missing and node.start_point.row == node.end_point.row:
            rows[node.start_point.row + 1].add(node.text.decode("utf8", "replace"))
    return rows, aliases


def written_name(target, dialect):
    member = re.search(r"""\[(["'])(?:\\.|(?!\1).)*\1\]$""", target)
    if member:
        return member[0][1:-1]
    # Qualification belongs to the immutable edge. An explicit C++ operator
    # name identifies the operator token; e.g. operator+= is the token +=.
    operator = re.search(r"(?:^|[.:])operator\s*([+*/%<>=!&|^~,\[\]()-]+|new(?:\[\])?|delete(?:\[\])?)$", target)
    if operator:
        return operator[1]
    if dialect == "c":
        # C retains whole indirect callees. A named operand can occur
        # inside parentheses or before a subscript.
        parenthesized = re.search(r"\(\s*\*?\s*((?:[\w]+(?:\.|->))*[\w]+)\s*\)$", target)
        if parenthesized:
            target = parenthesized[1]
        indexed = re.fullmatch(r"((?:[\w]+(?:\.|->))*[\w]+)\[[^]\n]+\]", target)
        if indexed:
            target = indexed[1]
    return re.split(r"\.|::|->|\?->", target)[-1].strip()


def miss_reason(ref, line, token_view, line_count, dialect):
    if not isinstance(line, int) or line < 1 or line > line_count:
        return "missing or invalid location"
    rows, aliases = token_view
    target = ref["to"]
    if dialect == "cpp" and (target.endswith(".") or re.search(r"[;\\].*[;{}]", target)):
        return "recovered target has no identifiable written callee"
    name = written_name(target, dialect)
    present = rows.get(line, ())
    if name not in present and aliases.get(line, {}).get(target) not in present:
        return "written token absent"
    return None


def walk(node):
    stack = [node]
    while stack:
        node = stack.pop()
        yield node
        stack.extend(reversed(node.named_children))


def text(node):
    return node.text.decode("utf8", "replace")


def row(node):
    return node.start_point.row + 1


def collapse(s):
    return "".join(s.split())


def receiver_key(s):
    # Only used to join exceptional source shapes to their frozen edge.
    # Keep group delimiters, collapsing their interiors as in legacy names.
    depth = 0
    quote = None
    escaped = False
    out = []
    for i, c in enumerate(s):
        if quote:
            if escaped:
                escaped = False
            elif c == "\\":
                escaped = True
            elif c == quote:
                quote = None
        elif depth and (c in '"`' or c == "'" and not re.match(r"\w", s[i-1])):
            quote = c
        elif c in "([{":
            if depth == 0:
                out.append(c)
            depth += 1
        elif c in ")]}" and depth:
            depth -= 1
            if depth == 0:
                out.append(c)
        elif depth == 0 and not c.isspace():
            out.append(c)
    return "".join(out) if depth == 0 else None


def scoped_key(s):
    # Match the historical qualified-name spelling after removing template
    # arguments. Error evidence is obtained from the tree before this join.
    tail = ""
    operator = re.search(r"(?<!\w)operator(?!\w)", s)
    if operator:
        tail = " ".join(s[operator.start():].split())
        s = s[:operator.start()]
    out = []
    depth = parens = 0
    for c in s:
        if c == "<" and parens == 0:
            depth += 1
        elif c == ">" and parens == 0 and depth:
            depth -= 1
        elif c == "(" and depth:
            parens += 1
        elif c == ")" and depth and parens:
            parens -= 1
        elif depth == 0:
            out.append(c)
    head = s if depth or parens else "".join(out)
    return collapse(head).replace("::", ".").removeprefix(".") + tail


def recovery(node):
    if node is None or not node.has_error:
        return None
    for err in walk(node):
        if err.type != "ERROR":
            continue
        fragment = text(err)
        if re.search(r"(?m)^\s*#\s*\w+", fragment):
            return "recovery across preprocessor directives"
        if re.search(r"\b(?:class|struct)\s+\w+\s*\{", fragment):
            return "recovery across class declaration"
        if re.search(r";[^\S\n]*(?:\\[^\S\n]*)?\n", fragment):
            return "recovery across statement or declaration boundaries"
    return None


def typedef_names(root):
    return {
        text(declarator)
        for node in walk(root) if node.type == "type_definition"
        for declarator in node.children_by_field_name("declarator")
        for declarator in walk(declarator)
        if declarator.type == "type_identifier"
    }


@cache
def header_typedefs(path):
    return typedef_names(parser("c", ".h").parse(path.read_bytes()).root_node)


def visible_c_typedefs(tree, path, subject):
    names = typedef_names(tree)
    for node in walk(tree):
        if node.type != "preproc_include":
            continue
        quoted = node.child_by_field_name("path")
        if quoted is None or quoted.type != "string_literal":
            continue
        header = (path.parent / text(quoted)[1:-1]).resolve()
        if header.is_relative_to(subject) and header.is_file():
            names.update(header_typedefs(header))
    return names


def c_pointer_declarator(callee, typedefs):
    # C's syntax grammar can read T (*name)(T) as two nested calls.
    # A locally written typedef for T disambiguates the named operand.
    head = callee.child_by_field_name("function")
    arguments = callee.child_by_field_name("arguments")
    if head is None or head.type != "identifier" or text(head) not in typedefs or arguments is None:
        return None
    nodes = [node for node in arguments.named_children if node.type != "comment"]
    if len(nodes) == 1 and nodes[0].type == "pointer_expression" and nodes[0].children[0].type == "*":
        name = nodes[0].child_by_field_name("argument")
        if name is not None and name.type == "identifier":
            return name
    return None


def source_exceptions(root, dialect, c_typedefs=frozenset()):
    """Index exceptions by their written expression and F5 anchor.

    Read each call's function and argument nodes from the source tree.
    Only actual missing names or ERROR nodes crossing boundaries can
    produce a no-line entry. A parse error elsewhere supplies no evidence.
    """
    exceptions = defaultdict(list)
    if dialect not in {"c", "cpp", "javascript", "typescript"}:
        return exceptions
    for call in walk(root):
        if call.type != "call_expression":
            continue
        callee = call.child_by_field_name("function")
        args = call.child_by_field_name("arguments")
        if callee is None or args is None:
            continue
        kind = callee.type
        anchor = row(callee)
        invocation = row(args)
        case = None
        if dialect == "cpp" and kind == "field_expression":
            name = callee.child_by_field_name("field")
            receiver = callee.child_by_field_name("argument")
            if name is None or receiver is None:
                continue
            reason = "missing member name after .* or ->*" if name.is_missing else recovery(receiver)
            if reason:
                key = receiver_key(text(receiver))
                if key is not None:
                    key = scoped_key(key.replace("->", ".") + "." + text(name))
                    if name.is_missing or re.search(r"[;\\].*[;{}]", key):
                        case = (key, row(name), "no_line", reason, None)
        elif dialect == "cpp" and kind == "qualified_identifier":
            if reason := recovery(callee):
                key = scoped_key(text(callee))
                if re.search(r"[;\\].*[;{}]", key):
                    case = (key, anchor, "no_line", reason, None)
        elif kind == "call_expression":
            if dialect == "c" and not callee.has_error:
                if name := c_pointer_declarator(callee, c_typedefs):
                    case = (text(callee), anchor, "named", "function-pointer declarator", row(name))
                else:
                    case = (text(callee), anchor, "unnamed", "returned callable", invocation)
            elif dialect == "typescript" and (reason := recovery(callee)):
                case = (collapse(text(callee)), anchor, "no_line", reason, None)
            elif dialect in {"javascript", "typescript"} and not callee.has_error:
                case = (collapse(text(callee)), anchor, "unnamed", "returned callable", invocation)
        elif dialect in {"javascript", "typescript"} and kind == "parenthesized_expression":
            functions = [n for n in callee.named_children if n.type != "comment"]
            if (len(functions) == 1 and functions[0].type in {"function_expression", "arrow_function"}
                    and functions[0].child_by_field_name("name") is None and not callee.has_error):
                case = (collapse(text(callee)), anchor, "unnamed", "anonymous IIFE", invocation)
        if case:
            key, anchor, category, construct, at = case
            exceptions[key, anchor].append((category, construct, at, callee.start_byte, callee.end_byte))
    return exceptions


def check_ref(old, ref, view, special, line_count, dialect):
    """Return one receipt per occurrence and any reference-level failure."""
    old_lines = old.get("lines")
    if not old_lines:
        return [], "frozen occurrence census has no locations"
    expected = []
    evidence = []
    for anchor, multiplicity in Counter(old_lines).items():
        sites = special.get((ref["to"], anchor), ())
        if len(sites) > multiplicity:
            return evidence, "source occurrences cannot be paired unambiguously"
        for category, construct, at, start, end in sites:
            evidence.append({"kind": category, "construct": construct, "f5_line": anchor,
                             "line": at, "callee_start_byte": start, "callee_end_byte": end})
            if category == "named":
                if reason := miss_reason(ref, at, view, line_count, dialect):
                    return evidence, reason
            if at is not None:
                expected.append(at)
        for _ in range(multiplicity - len(sites)):
            reason = miss_reason(ref, anchor, view, line_count, dialect)
            if reason:
                return evidence, reason
            evidence.append({"kind": "named", "line": anchor})
            expected.append(anchor)
    if ref.get("lines", []) != sorted(expected) or ref["line"] != min(expected, default=0):
        return evidence, "reported lines differ from source evidence"
    if not expected and "lines" in ref:
        return evidence, "unlocated reference must omit lines"
    return evidence, None


def check(root, public, frozen, dialect):
    counts = Counter()
    root = root.resolve()
    with public.open() as after, frozen.open() as before:
        for raw, frozen_raw in zip_longest(after, before):
            assert raw is not None and frozen_raw is not None, "file census changed"
            file, old_file = json.loads(raw), json.loads(frozen_raw)
            path = file["path"]
            assert path == old_file["path"], "ordered file census changed"
            counts["files"] += 1
            suffix = Path(path).suffix
            source = (root / path).read_bytes()
            tree = parser(dialect, suffix).parse(source)
            view = tokens(source, dialect, suffix, root=tree.root_node)
            c_typedefs = visible_c_typedefs(tree.root_node, root / path, root) if dialect == "c" else frozenset()
            special = source_exceptions(tree.root_node, dialect, c_typedefs)
            line_count = 1 + source.count(b"\n")
            refs, old_refs = file["result"]["references"], old_file["result"]["references"]
            assert len(refs) == len(old_refs), "reference count changed"
            witnessed = set()
            for edge, (old, ref) in enumerate(zip(old_refs, refs, strict=True)):
                assert (old["from"], old["to"], old["edge"]) == (ref["from"], ref["to"], ref["edge"])
                counts["references"] += 1
                counts["sites"] += len(old.get("lines", ()))
                counts["reported"] += len(ref.get("lines", ()))
                evidence, reason = check_ref(old, ref, view, special, line_count, dialect)
                if reason:
                    counts["misses"] += 1
                    print(json.dumps({"path": path, "edge": edge, "from": ref["from"],
                                      "to": ref["to"], "lines": ref.get("lines"), "reason": reason}))
                    continue
                for site in evidence:
                    counts[site["kind"]] += 1
                    if "construct" in site:
                        span = (site["callee_start_byte"], site["callee_end_byte"])
                        assert span not in witnessed, "source exception paired to multiple emitted sites"
                        witnessed.add(span)
                        print(json.dumps({"path": path, "edge": edge, "from": ref["from"],
                                          "to": ref["to"], **site}))
    print(json.dumps({"subject": public.stem, **counts}))
    return not counts["misses"]


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("dialect")
    cli.add_argument("subject", type=Path)
    cli.add_argument("public", type=Path)
    cli.add_argument("frozen_f5", type=Path)
    args = cli.parse_args()
    raise SystemExit(0 if check(args.subject, args.public, args.frozen_f5, args.dialect) else 1)
