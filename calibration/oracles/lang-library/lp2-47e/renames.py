#!/usr/bin/env python3
"""LP2-47e: find commits that rename one declared symbol and the code span that names it.

usage: python3 -I renames.py CTAGS LANGUAGE NAME=GITDIR@SHA... > LANGUAGE.jsonl

Needs markdown-it-py 4.0.0. A pair is a code span on a changed Markdown line.
The line before and the line after differ only in their code spans. The span,
less a trailing call, is the old name, or its ctags scope or package, a dot and
the old name. After the commit it is the same form of the new name.
markdown-it-py says that it is an inline code span. universal-ctags says what
was renamed: in one changed file, one name of one kind is gone, one is new, and
they are the old and the new name. A name declared in a function body is no
declared symbol. The commit renames one declaration only. Fathom is not run
here. One line per repository, then one per pair. Bench only.
"""
import collections, json, os, re, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

from markdown_it import MarkdownIt

EXTENSIONS = {
    "Go": (".go",), "Python": (".py", ".pyi"), "TypeScript": (".ts", ".tsx", ".mts", ".cts"),
}
# Kinds that name an import, a package clause, a use or a receiver declare no symbol.
NOT_DECLARED = {
    "Go": {"package", "packageName", "anonMember", "unknown", "receiver"},
    "Python": {"namespace", "module", "unknown"}, "TypeScript": set(),
}
NAME = re.compile(r"[^\W\d][\w$]*(\.[^\W\d][\w$]*)?|\$[\w$]*")
LOCAL = {"function", "func", "method", "member"}
SPAN = re.compile(r"(?<!`)`([^`\n]+)`(?!`)")
CAP = 5


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], check=True, stdout=subprocess.PIPE).stdout


def tags(ctags, language, text, suffix):
    with tempfile.TemporaryDirectory() as folder:
        path = os.path.join(folder, "source" + suffix)
        with open(path, "wb") as handle:
            handle.write(text)
        done = subprocess.run(
            [ctags, "--options=NONE", "--language-force=" + language, "--output-format=json", "--fields=NnKsZ", "-f", "-", path],
            check=True, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, cwd=folder)
    out, package = [], ""
    for line in done.stdout.splitlines():
        tag = json.loads(line)
        if tag.get("_type") != "tag":
            continue
        if tag["kind"] == "package":
            package = tag["name"]
        if tag["kind"] not in NOT_DECLARED[language] and not tag["name"].startswith("__anon") and tag.get("scopeKind") not in LOCAL:
            out.append((tag["kind"], tag["name"], tag.get("scope", ""), tag["line"]))
    return out, package


def spelled(text):
    """The name a span spells: the text less one trailing call."""
    return re.sub(r"\(.*\)$", "", text.strip())


def changed_spans(before, after):
    """Pairs of (column, old text, new text), or none when the lines differ elsewhere."""
    if SPAN.sub("``", before) != SPAN.sub("``", after):
        return []
    return [(a.start(1), spelled(a[1]), spelled(b[1])) for a, b in zip(SPAN.finditer(before), SPAN.finditer(after))
            if spelled(a[1]) != spelled(b[1])]


def document_changes(repo, head):
    """Changed code spans by commit, from the hunks that replace lines one for one."""
    out, commit, path, line, minus, plus = {}, None, None, 0, [], []

    def flush():
        if path and len(minus) == len(plus):
            for i, (a, b) in enumerate(zip(minus, plus)):
                spans = changed_spans(a, b)
                if spans:
                    out.setdefault(commit, []).extend((path, line + i, *span) for span in spans)
    log = subprocess.Popen(
        ["git", "-C", repo, "log", "-p", "-U0", "--full-history", "--no-merges", "--no-renames", "--diff-filter=M", "--no-color", "--no-ext-diff",
         "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", "--format=%x01%H", head, "--", "*.md", "*.markdown"],
        stdout=subprocess.PIPE)
    header = True
    for raw in log.stdout:
        row = raw.decode("utf-8", "replace").rstrip("\n")
        if row.startswith("\x01") or row.startswith("diff --git "):
            flush()
            path, minus, plus, header = None, [], [], True
            if row.startswith("\x01"):
                commit = row[1:]
        elif header and row.startswith("--- a/"):
            path = row[6:].rstrip("\t")
        elif row.startswith("@@"):
            flush()
            header, minus, plus = False, [], []
            line = int(re.match(r"@@ -(\d+)", row)[1])
        elif not header and row.startswith("-"):
            minus.append(row[1:])
        elif not header and row.startswith("+"):
            plus.append(row[1:])
    flush()
    if log.wait():
        sys.exit("git log failed")
    return out


class Blobs:
    """Reads COMMIT:PATH through one git process."""

    def __init__(self, repo):
        self.git = subprocess.Popen(["git", "-C", repo, "cat-file", "--batch"], stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def read(self, commit, path):
        self.git.stdin.write(f"{commit}:{path}\n".encode("utf-8", "surrogateescape"))
        self.git.stdin.flush()
        head = self.git.stdout.readline().split()
        if head[1] != b"blob":
            sys.exit(f"not a blob: {commit}:{path}")
        return self.git.stdout.read(int(head[2]) + 1)[:-1]


def inline_span(source, line, text):
    """Whether CommonMark reads an inline code span of this text in the block that holds the line."""
    for token in MarkdownIt("commonmark").parse(source):
        if token.type == "inline" and token.map[0] < line <= token.map[1]:
            if any(child.type == "code_inline" and spelled(child.content) == text for child in token.children):
                return True
    return False


def commits(repo, head, extensions):
    """Commits with one parent that modify a Markdown file and a source file in place."""
    raw = git(repo, "log", "--no-merges", "--no-renames", "--diff-filter=M", "--name-only", "-z", "--format=%x01%H %P", head)
    for block in raw.decode("utf-8", "surrogateescape").split("\x01")[1:]:
        first, _, rest = block.partition("\0")
        ids = first.split()
        names = [n.lstrip("\n") for n in rest.split("\0") if n.strip()]
        docs = [n for n in names if n.endswith((".md", ".markdown"))]
        code = [n for n in names if n.endswith(extensions)]
        if len(ids) == 2 and docs and code:
            yield ids[0], ids[1], code


def main():
    ctags, language = os.path.abspath(sys.argv[1]), sys.argv[2]
    subjects, pool = [], ThreadPoolExecutor(4)
    for subject in sys.argv[3:]:
        name, _, rest = subject.partition("=")
        repo, _, head = rest.rpartition("@")
        count, pairs = collections.Counter(), []
        documents, blobs = document_changes(repo, head), Blobs(repo)
        for commit, parent, code in commits(repo, head, EXTENSIONS[language]):
            count["commits"] += 1
            changes = [c for c in documents.get(commit, [])
                       if NAME.fullmatch(c[3]) and NAME.fullmatch(c[4]) and c[3].rpartition(".")[2] != c[4].rpartition(".")[2]]
            if not changes:
                continue
            count["commits_with_changed_spans"] += 1
            wanted = {(c[3].rpartition(".")[2], c[4].rpartition(".")[2]) for c in changes}
            renamed = collections.defaultdict(list)
            jobs = []
            for path in code:
                old, new = blobs.read(parent, path), blobs.read(commit, path)
                if any(a.encode() in old and b.encode() in new for a, b in wanted):
                    jobs.append((path, old, new))
            suffixes = [os.path.splitext(path)[1] for path, _, _ in jobs]
            before_all = pool.map(lambda job, suffix: tags(ctags, language, job[1], suffix), jobs, suffixes)
            after_all = pool.map(lambda job, suffix: tags(ctags, language, job[2], suffix), jobs, suffixes)
            for (path, _, _), (before, package), (after, _) in zip(jobs, before_all, after_all):
                for kind in {t[0] for t in before}:
                    had = {t[1] for t in before if t[0] == kind}
                    has = {t[1] for t in after if t[0] == kind}
                    if len(had - has) != 1 or len(has - had) != 1:
                        continue
                    rename = (*(had - has), *(has - had))
                    if rename in wanted:
                        renamed[rename] += [(path, tag[3], kind, tag[2], package) for tag in before if tag[:2] == (kind, rename[0])]
            found = 0
            sources = {}
            for path, line, column, old, new in sorted(changes):
                old_owner, _, old_name = old.rpartition(".")
                new_owner, _, new_name = new.rpartition(".")
                symbols = renamed.get((old_name, new_name), [])
                if len(symbols) > 1:
                    count["spans_of_several_declarations"] += 1
                    continue
                if old_owner:
                    owned = [s for s in symbols if old_owner in (re.split(r"[./]", s[3])[-1], s[4])]
                    if symbols and not owned:
                        count["spans_of_another_owner"] += 1
                    symbols = owned
                if not symbols or bool(old_owner) != bool(new_owner):
                    continue
                if path not in sources:
                    sources[path] = blobs.read(parent, path).decode("utf-8", "replace")
                if not inline_span(sources[path], line, old):
                    count["spans_in_blocks"] += 1
                    continue
                found += 1
                if found > CAP:
                    count["pairs_over_the_cap"] += 1
                    continue
                row = sources[path].split("\n")[line - 1]
                pairs.append({
                    "commit": commit, "parent": parent, "path": path, "line": line,
                    "col": len(row[:column].encode()) + 1, "name": old,
                    "symbol": {"path": symbols[0][0], "line": symbols[0][1], "kind": symbols[0][2]},
                })
        pairs.sort(key=lambda p: (p["commit"], p["path"], p["line"], p["col"]))
        subjects.append({"repository": name, "head": head, **dict(sorted(count.items())), "pairs": pairs})
        print(name, dict(count), len(pairs), len({p["commit"] for p in pairs}), file=sys.stderr)
    for subject in subjects:
        pairs = subject.pop("pairs")
        print(json.dumps({"language": language, **subject}, sort_keys=True))
        for pair in pairs:
            print(json.dumps({"language": language, "repository": subject["repository"], **pair}, sort_keys=True))


if __name__ == "__main__":
    main()
