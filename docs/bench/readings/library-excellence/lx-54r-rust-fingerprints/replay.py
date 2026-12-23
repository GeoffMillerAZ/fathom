#!/usr/bin/env python3
"""Rust fingerprint replay: rustc's own lexer judges equality.

usage: replay.py SUBJECTS_DIR FATHOM_LANG_BIN

For every symbol of the pinned subjects (the LX-3r pins), the file is read
again reformatted by rustfmt and again with small edits inside symbols. A
proc macro built here asks rustc for the token stream of each symbol's node on
both sides. The fingerprints must differ whenever rustc's tokens do.
"""
import collections, json, os, random, re, shutil, subprocess, sys, tempfile

SUBJECTS = ("clap", "crossbeam", "regex", "ripgrep", "serde", "tokio")

MACRO = r'''
extern crate proc_macro;
use proc_macro::{Delimiter, Spacing, TokenStream, TokenTree};

fn walk(ts: TokenStream, out: &mut String) {
    for t in ts {
        match t {
            TokenTree::Group(g) => {
                let (a, b) = match g.delimiter() {
                    Delimiter::Parenthesis => ("(", ")"),
                    Delimiter::Brace => ("{", "}"),
                    Delimiter::Bracket => ("[", "]"),
                    Delimiter::None => ("", ""),
                };
                out.push_str(&format!("O{a}\x1f"));
                walk(g.stream(), out);
                out.push_str(&format!("C{b}\x1f"));
            }
            TokenTree::Punct(p) => {
                let j = if p.spacing() == Spacing::Joint { 'J' } else { 'A' };
                out.push_str(&format!("{j}{}\x1f", p.as_char()));
            }
            other => {
                let s = other.to_string().replace('\\', "\\\\").replace('\n', "\\n").replace('\x1f', "\\u");
                out.push_str(&format!("T{s}\x1f"));
            }
        }
    }
}

#[proc_macro]
pub fn dump(_: TokenStream) -> TokenStream {
    let dir = std::env::var("DUMP_DIR").unwrap();
    let count: usize = std::env::var("DUMP_COUNT").unwrap().parse().unwrap();
    for i in 0..count {
        let src = std::fs::read_to_string(format!("{dir}/{i}.in")).unwrap();
        let out = match src.parse::<TokenStream>() {
            Ok(ts) => {
                let mut s = String::new();
                walk(ts, &mut s);
                s
            }
            Err(_) => "!".to_string(),
        };
        std::fs::write(format!("{dir}/{i}.out"), out).unwrap();
    }
    TokenStream::new()
}
'''

GLUE = ["<<=", ">>=", "...", "..=", "==", "!=", "<=", ">=", "&&", "||", "->", "=>", "::",
        "..", "<<", ">>", "+=", "-=", "*=", "/=", "%=", "^=", "&=", "|=", "<-"]


def canonical(dumped):
    """rustc's tokens with joint punctuation glued the way its lexer glues it."""
    items, out, i = dumped.split("\x1f")[:-1], [], 0
    while i < len(items):
        if items[i][0] in "JA":
            run = items[i][1]
            j = i
            while items[j][0] == "J" and j + 1 < len(items) and items[j + 1][0] in "JA":
                j += 1
                run += items[j][1]
            at = 0
            while at < len(run):
                piece = next((g for g in GLUE if run.startswith(g, at)), run[at])
                out.append("P" + piece)
                at += len(piece)
            i = j + 1
        else:
            out.append(items[i])
            i += 1
    return out


KEYWORDS = set("as async await break const continue dyn else enum extern fn for if impl in let loop match mod move mut "
               "pub ref return static struct trait type unsafe use where while yield".split())


def without_trailing_commas(tokens):
    """Drops a comma before a closer, but keeps the one in a tuple "(x,)", so
    losing that one reads as wrong. A group is a tuple here unless a name calls
    it or it holds a parameter list's ":" or "self"."""
    out, groups = [], [{"commas": 0, "call": False, "colon": False}]
    for i, t in enumerate(tokens):
        if t[0] == "O":
            before = tokens[i - 1] if i else ""
            groups.append({"commas": 0, "colon": False,
                           "call": before.startswith("T") and before[1:].isidentifier() and before[1:] not in KEYWORDS})
        elif t[0] == "C":
            groups.pop()
        elif t in ("P:", "Tself"):
            groups[-1]["colon"] = True
        elif t == "P,":
            g = groups[-1]
            g["commas"] += 1
            after = tokens[i + 1] if i + 1 < len(tokens) else ""
            tuple_comma = after == "C)" and g["commas"] == 1 and not g["call"] and not g["colon"]
            if after in ("P>", "P>>") or (after.startswith("C") and not tuple_comma):
                continue
        out.append(t)
    return out


def extract(binary, root, rels):
    rows = {}
    for start in range(0, len(rels), 50):
        run = subprocess.run([binary, "extract", "-root", root] + rels[start:start + 50], capture_output=True)
        for f in json.loads(run.stdout)["files"]:
            rows[f["path"]] = f.get("result") or {}
    return rows


def keyed(result):
    seen, out = collections.Counter(), {}
    for s in result.get("symbols", []):
        k = (s["name"], s["kind"])
        out[k + (seen[k],)] = s
        seen[k] += 1
    return out


def mutate(src, symbols, rng):
    """One edit inside each of up to six symbols of the file."""
    edits = [
        ("split_operator", rb"==|!=|<=|>=|&&|\|\||->|=>|::|\.\.=|\+=|-=|<<|>>", lambda t: t[:1] + b" " + t[1:]),
        ("digit", rb"(?<![\w.])[1-8](?![\w.])", lambda t: str(int(t) + 1).encode()),
        ("string_space", rb'"[A-Za-z]+ ', lambda t: t + b" "),
        ("comment", rb"(?<=[;{]) ?\n", lambda t: b" /* note */" + t),
        ("rename", rb"(?<=let )[a-z_]{3,}", lambda t: t + b"_x"),
        ("bang", rb"(?<=if )(?=[a-z_])", lambda t: b"!"),
        ("newline", rb"(?<=[,(]) ", lambda t: b"\n\n    "),
    ]
    nodes = [s["node"] for s in symbols if s.get("node") and s.get("body_fingerprint")]
    for node in rng.sample(nodes, min(6, len(nodes))):
        body = src[node["start_byte"]:node["end_byte"]]
        choices = [(n, m, f) for n, p, f in edits for m in re.finditer(p, body)]
        if not choices:
            continue
        kind = rng.choice(sorted({n for n, _, _ in choices}))
        _, m, f = rng.choice([c for c in choices if c[0] == kind])
        at, to = node["start_byte"] + m.start(), node["start_byte"] + m.end()
        yield kind, src[:at] + f(src[at:to]) + src[to:]


def main():
    subjects, binary = sys.argv[1:3]
    work = tempfile.mkdtemp(prefix="lx54r-")
    rng = random.Random("lx-54r")
    emitted = collections.Counter()
    eligible = withheld_field = 0
    pairs = []  # (kind, path, key, before_symbol, after_symbol, before_bytes, after_bytes)
    files = 0
    for name in SUBJECTS:
        root = os.path.join(subjects, name)
        rels = [f for f in subprocess.check_output(["git", "-C", root, "ls-files", "-z", "*.rs"]).decode().split("\0")
                if f and os.path.isfile(os.path.join(root, f)) and not os.path.islink(os.path.join(root, f))]
        rels.sort()
        files += len(rels)
        base = extract(binary, root, rels)
        variants = []  # (kind, rel, dir, bytes)
        for index, rel in enumerate(rels):
            src = open(os.path.join(root, rel), "rb").read()
            symbols = base[rel].get("symbols", [])
            for s in symbols:
                emitted[s["kind"]] += 1
                eligible += bool(s.get("signature_fingerprint"))
                withheld_field += s.get("fingerprint_withheld") == "field"
            if index % 3:
                continue
            fmt = subprocess.run(["rustfmt", "--edition", "2021", "--emit", "stdout", "--quiet",
                                  "--config", "max_width=60"], input=src, capture_output=True)
            if fmt.returncode == 0 and fmt.stdout and fmt.stdout != src:
                variants.append(("rustfmt", rel, fmt.stdout))
            variants += [(k, rel, data) for k, data in mutate(src, symbols, rng)]
        paths = []
        for i, (kind, rel, data) in enumerate(variants):
            os.makedirs(os.path.join(work, name, str(i)))
            p = f"{i}/{os.path.basename(rel)}"
            open(os.path.join(work, name, p), "wb").write(data)
            paths.append(p)
        after = extract(binary, os.path.join(work, name), paths)
        for (kind, rel, data), p in zip(variants, paths):
            src = open(os.path.join(root, rel), "rb").read()
            old, new = keyed(base[rel]), keyed(after[p])
            for k, a in old.items():
                b = new.get(k)
                if b and a.get("signature_fingerprint") and b.get("signature_fingerprint"):
                    cut = lambda d, s: d[s["node"]["start_byte"]:s["node"]["end_byte"]]
                    before, now = cut(src, a), cut(data, b)
                    if kind == "rustfmt" or before != now:
                        pairs.append((kind, f"{name}/{rel}", k, a, b, before, now))
    open(os.path.join(work, "dump.rs"), "w").write(MACRO)
    open(os.path.join(work, "drive.rs"), "w").write("dump::dump!();\nfn main() {}\n")
    for i, pair in enumerate(pairs):
        for side, data in enumerate(pair[5:7]):
            open(os.path.join(work, f"{2 * i + side}.in"), "wb").write(data)
    env = {**os.environ, "DUMP_DIR": work, "DUMP_COUNT": str(2 * len(pairs))}
    subprocess.run(["rustc", "--crate-type", "proc-macro", "--crate-name", "dump", "--edition", "2021", "dump.rs"],
                   cwd=work, check=True, capture_output=True)
    lib = next(f for f in os.listdir(work) if f.startswith("libdump"))
    subprocess.run(["rustc", "--edition", "2021", "--emit", "metadata", "--extern", f"dump={os.path.join(work, lib)}",
                    "drive.rs"], cwd=work, env=env, check=True, capture_output=True)
    tally = collections.Counter()
    wrong, noisy = [], []
    for i, (kind, path, key, a, b, *_) in enumerate(pairs):
        left, right = (open(os.path.join(work, f"{2 * i + s}.out"), encoding="utf-8").read() for s in (0, 1))
        if "!" in (left, right):
            tally[kind, "ungraded"] += 1
            continue
        left, right = canonical(left), canonical(right)
        ours = (a.get("body_fingerprint"), a["signature_fingerprint"]) == (b.get("body_fingerprint"), b["signature_fingerprint"])
        if ours:
            if left == right:
                tally[kind, "both_equal"] += 1
            elif without_trailing_commas(left) == without_trailing_commas(right):
                tally[kind, "equal_but_for_trailing_commas"] += 1
            else:
                tally[kind, "WRONG_equal"] += 1
                wrong.append((kind, path, key))
        elif left == right:
            tally[kind, "changed_but_rustc_equal"] += 1
            noisy.append((kind, path, key))
        else:
            tally[kind, "both_changed"] += 1
    total = sum(emitted.values())
    print(f"files {files} eligible {eligible} emitted {total} field_withheld {withheld_field} pairs {len(pairs)}")
    for k in sorted(tally):
        print(*k, tally[k])
    print("wrong", len(wrong), wrong[:8])
    print("noisy", len(noisy), noisy[:8])
    shutil.rmtree(work)


if __name__ == "__main__":
    main()
