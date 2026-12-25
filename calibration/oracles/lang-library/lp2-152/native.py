"""Write the shfmt parser's shell name ranges, one JSON object per line.

Run as: python3 -I native.py SHFMT CORPUS_DIR > rows.jsonl
SHFMT is the shfmt v3.15.0 binary. CORPUS_DIR holds one git checkout per
subject. The files are the tracked regular files ending .sh or .bash. A file
shfmt refuses is not accepted and has no names. Ranges are byte offsets.

A name is: a function name; a command name written as one literal word; the
name of an assignment or declaration; the parameter of an expansion; a variable
in an arithmetic place (also [[ -eq ]] operands and subscripts of an array the
file does not declare with -A); a for or select name; the target of a
declare -n; and the name arguments of read, unset, getopts, mapfile,
readarray, printf -v, complete -F, compgen -F, wait -p, test -v and a bare trap
handler. Any other argument is text.
"""
import base64
import json
import pathlib
import re
import subprocess
import sys

IDENT = re.compile(r"[A-Za-z_][A-Za-z0-9_]*\Z")
ARITH_TEST = {"-eq", "-ne", "-lt", "-le", "-gt", "-ge"}
# Option letters that take a value, per builtin.
VALUED = {"read": "adinNptu", "mapfile": "dnOsuCc", "readarray": "dnOsuCc",
          "printf": "v", "complete": "oAGWFCXPS", "compgen": "oAGWFCXPSV", "wait": "p"}
NAMING = {"read": "a", "mapfile": "C", "readarray": "C", "printf": "v",
          "complete": "F", "compgen": "F", "wait": "p"}


def literal(word):
    """The offset and text of a word that is one literal, quoted or not."""
    parts = (word or {}).get("Parts") or []
    if len(parts) != 1:
        return None
    part = parts[0]
    if part["Type"] == "Lit":
        return part["Pos"].get("Offset", 0), part["Value"]
    if part["Type"] == "SglQuoted" and not part.get("Dollar"):
        return part["Pos"].get("Offset", 0) + 1, part.get("Value", "")
    if part["Type"] == "DblQuoted":
        inner = part.get("Parts") or []
        if len(inner) == 1 and inner[0]["Type"] == "Lit":
            return inner[0]["Pos"].get("Offset", 0), inner[0]["Value"]
    return None


def names_of(tree):
    found, assoc = {}, set()

    def add(at, text):
        if text.startswith("\\"):
            at, text = at + 1, text[1:]
        if text and not re.search(r"""[$`'"\\*?\s=(){}<>;|&]""", text):
            found[at] = len(text.encode())

    def lit(node):
        if node:
            add(node["Pos"].get("Offset", 0), node["Value"])

    def prefix(word):
        """A name argument, which may carry a subscript."""
        parts = (word or {}).get("Parts") or []
        if not parts:
            return
        first, shift, whole = parts[0], 0, len(parts) == 1
        if first["Type"] == "DblQuoted" and first.get("Parts"):
            whole = whole and len(first["Parts"]) == 1
            first = first["Parts"][0]
        elif first["Type"] == "SglQuoted":
            shift = 1
        if first["Type"] in ("Lit", "SglQuoted"):
            text = first.get("Value", "")
            match = re.match(r"([A-Za-z_][A-Za-z0-9_]*)(\[|\Z)", text)
            subscript = len(parts) > 1 and parts[1].get("Value") == "["
            if match and (match[2] or whole or subscript):
                add(first["Pos"].get("Offset", 0) + shift, match[1])
            elif literal(word) and shift == 0:
                add(*literal(word))

    def arith(node):
        """The variables written as bare words of an arithmetic expression."""
        if not node:
            return
        kind = node.get("Type")
        if kind == "Word":
            parts = node.get("Parts") or []
            if len(parts) == 1 and parts[0]["Type"] == "Lit" and IDENT.match(parts[0]["Value"]):
                add(parts[0]["Pos"].get("Offset", 0), parts[0]["Value"])
        elif kind == "BinaryArithm":
            arith(node.get("X"))
            arith(node.get("Y"))
        elif kind in ("UnaryArithm", "ParenArithm"):
            arith(node.get("X"))

    def command(args):
        first = literal(args[0])
        parts = args[0].get("Parts") or []
        if len(parts) == 1 and parts[0]["Type"] == "Lit" and first[1] != "[":
            add(*first)
        if not first:
            return
        name, rest = first[1].lstrip("\\"), args[1:]
        texts = [(literal(a) or (0, None))[1] for a in rest]
        if name in ("test", "["):
            for i, text in enumerate(texts[:-1]):
                if text == "-v" and texts[i + 1] != "]":
                    prefix(rest[i + 1])
        elif name == "trap":
            words = [a for a, t in zip(rest, texts) if t != "--"]
            if len(words) > 1:
                p = words[0].get("Parts") or []
                if len(p) == 1 and p[0]["Type"] == "Lit" and not p[0]["Value"].startswith("-"):
                    add(*literal(words[0]))
        elif name in ("unset", "getopts") or name in NAMING:
            plain, i, options = [], 0, True
            while i < len(rest):
                text = texts[i]
                head = ((rest[i].get("Parts") or [{}])[0]).get("Value", "")
                if options and text == "--":
                    options = False
                elif options and head.startswith("-") and len(head) > 1:
                    for at in range(1, len(head)):
                        if head[at] in VALUED.get(name, ""):
                            if at + 1 < len(head):
                                if head[at] == NAMING.get(name):
                                    add(literal_at(rest[i]) + at + 1, head[at + 1:])
                            elif i + 1 < len(rest):
                                i += 1
                                if head[at] == NAMING.get(name):
                                    prefix(rest[i])
                            break
                else:
                    plain.append(rest[i])
                    options = False
                i += 1
            if name in ("unset", "read"):
                for word in plain:
                    prefix(word)
            elif name == "getopts" and len(plain) > 1:
                prefix(plain[1])
            elif name in ("mapfile", "readarray") and plain:
                prefix(plain[0])

    def literal_at(word):
        return word["Parts"][0]["Pos"].get("Offset", 0)

    def visit(node):
        if isinstance(node, list):
            for child in node:
                visit(child)
            return
        if not isinstance(node, dict):
            return
        kind = node.get("Type")
        if kind == "ExtGlob":
            # shfmt keeps the pattern as text, but bash expands the names in it.
            pattern = node["Pattern"]
            for match in re.finditer(r"\$\{?([A-Za-z_][A-Za-z0-9_]*)", pattern["Value"]):
                add(pattern["Pos"].get("Offset", 0) + match.start(1), match[1])
        if kind == "FuncDecl":
            lit(node.get("Name"))
            for name in node.get("Names") or []:
                lit(name)
        elif kind == "CallExpr" and node.get("Args"):
            command(node["Args"])
        elif kind == "DeclClause":
            flags = "".join((literal(a.get("Value")) or (0, ""))[1][1:] for a in node.get("Args") or []
                            if not a.get("Name") and (literal(a.get("Value")) or (0, ""))[1].startswith("-"))
            for a in node.get("Args") or []:
                if a.get("Name"):
                    if "A" in flags:
                        assoc.add(a["Name"]["Value"])
                    value = literal(a.get("Value"))
                    if "n" in flags and value and IDENT.match(value[1]):
                        add(*value)
                elif not (literal(a.get("Value")) or (0, "-"))[1].startswith(("-", "+")):
                    prefix(a.get("Value"))
        elif kind == "CoprocClause":
            prefix(node.get("Name"))
        elif kind == "ParamExp":
            index = node.get("Index")
            if index and node["Param"]["Value"] not in assoc:
                arith(index)
            part = node.get("Slice") or {}
            arith(part.get("Offset"))
            arith(part.get("Length"))
            lit(node.get("Param")) if re.match(r"[A-Za-z0-9_]+\Z", node["Param"]["Value"]) else None
        elif kind in ("ArithmExp", "ArithmCmd"):
            arith(node.get("X"))
        elif kind == "LetClause":
            for expr in node.get("Exprs") or []:
                arith(expr)
        elif kind == "BinaryTest" and node.get("OpStr", node.get("Op")) in ARITH_TEST:
            arith(node.get("X"))
            arith(node.get("Y"))
        elif kind == "UnaryTest" and node.get("OpStr", node.get("Op")) == "-v":
            prefix(node.get("X"))
        if "Loop" in node or kind == "ForClause":
            loop = node.get("Loop") or {}
            lit(loop.get("Name"))
            for key in ("Init", "Cond", "Post"):
                arith(loop.get(key))
        # An assignment has no Type: it is a named entry of Assigns or of Args.
        if "Name" in node and ("Value" in node or "Array" in node or "Naked" in node or "Index" in node):
            name = node.get("Name")
            if name:
                lit(name)
                if node.get("Index") and name["Value"] not in assoc:
                    arith(node["Index"])
                for elem in (node.get("Array") or {}).get("Elems") or []:
                    if name["Value"] not in assoc:
                        arith(elem.get("Index"))
        elif kind is None and set(node) >= {"Name"} and set(node) <= {"Name", "Pos", "End", "Append"}:
            lit(node["Name"])
        for child in node.values():
            visit(child)

    visit(tree)
    return [[at, at + found[at]] for at in sorted(found)]


def main(shfmt, corpus):
    for root in sorted(p for p in pathlib.Path(corpus).iterdir() if p.is_dir()):
        listed = subprocess.run(["git", "-C", str(root), "ls-files", "-s", "-z"], capture_output=True, check=True)
        for entry in sorted(listed.stdout.decode().split("\0")):
            if not entry.startswith("100"):
                continue
            name = entry[entry.index("\t") + 1:]
            if not name.endswith((".sh", ".bash")):
                continue
            source = (root / name).read_bytes()
            run = subprocess.run([shfmt, "-ln=bash", "--to-json"], input=source, capture_output=True, timeout=60)
            print(json.dumps({
                "path": root.name + "/" + name,
                "source": base64.b64encode(source).decode(),
                "accepted": run.returncode == 0,
                "names": names_of(json.loads(run.stdout)) if run.returncode == 0 else [],
            }, sort_keys=True))


if __name__ == "__main__":
    main(*sys.argv[1:])
