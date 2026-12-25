"""grade.py CORPUS FATHOM_LANG HCL_ORACLE OUT: seed edits from libyaml's node marks and the hclsyntax block
ranges and compare what `delta` lists.

CORPUS holds one checkout per subject of subjects.json, in a folder of its subject name. HCL_ORACLE is the built
command of the hcl folder. The candidates of an entry are its YAML files libyaml reads at least one resource in, or
its .tf files hclsyntax reads at least one block in, ordered by the SHA-256 of their path. Edit i of 50 per entry
takes file i modulo the number of files and kind i modulo 5. A file whose dialect as `fathom-lang check` reads it is not
the dialect being graded is skipped for the next file in that order, and the skipped files are counted by that
dialect. Its block or line is picked by the same digest. An edit
the oracle refuses takes the next pick. OUT holds names and counts only. An edit
already in OUT is skipped. A row leaves out an empty list.
"""
import collections, hashlib, json, os, re, subprocess, sys, tempfile

KINDS = ("change", "add", "remove", "rename", "outside")
PER_ENTRY = 50
corpus, lang, hcl, out = (os.path.abspath(a) for a in sys.argv[1:5])
here = os.path.dirname(os.path.abspath(__file__))


def digest(*parts):
    return int(hashlib.sha256("\0".join(map(str, parts)).encode()).hexdigest(), 16)


def marks(dialect, root, paths):
    command = [hcl] if dialect == "terraform" else ["ruby", os.path.join(here, "oracle.rb")]
    run = subprocess.run(command, input="".join(p + "\n" for p in paths), cwd=root, capture_output=True,
                         text=True, check=True, timeout=300)
    return [json.loads(line) for line in run.stdout.splitlines()]


def read_dialects(root, paths):
    """The dialect fathom-lang reads each file as. A file it gives none is "none"."""
    found = {}
    for at in range(0, len(paths), 100):
        run = subprocess.run([lang, "check", "-root", root, "--", *paths[at:at + 100]], capture_output=True,
                             text=True, timeout=600)
        found.update((f["path"], f.get("dialect") or "none") for f in json.loads(run.stdout)["files"])
    return found


def seed(dialect, kind, lines, entries, pick):
    """Returns the new lines and the entries delta has to list, or None when the kind does not fit."""
    new = list(lines)
    if kind == "outside":
        inside = {n for e in entries for n in range(e[1], e[2] + 1)}
        free = [n for n in range(1, len(lines) + 1) if n not in inside and lines[n - 1].strip()]
        if free:
            new[free[pick % len(free)] - 1] += " # lp2172"
        else:
            new.insert(0, "# lp2172")
        return new, []
    count = collections.Counter(e[0] for e in entries)
    unique = [e for e in entries if count[e[0]] == 1]
    if not unique:
        return None
    identity, first, last, named = unique[pick % len(unique)]
    if kind == "change":
        new[first - 1 + (pick >> 16) % (last - first + 1)] += " # lp2172"
        return new, [["changed", identity]]
    if kind == "add":
        if dialect == "terraform":
            new += ['variable "lp2172" {}', ""]
            return new, [["added", "var.lp2172"]]
        new += ["---", "apiVersion: v1", "kind: ConfigMap", "metadata:", "  name: lp2172-added", ""]
        return new, [["added", "ConfigMap/lp2172-added"]]
    if kind == "remove":
        if len(entries) < 2:
            return None
        del new[first - 1:last]
        return new, [["removed", identity]]
    name = identity.rsplit("/", 1)[-1] if dialect == "kubernetes" else identity.rsplit(".", 1)[-1]
    if dialect == "kubernetes":
        old, fresh = r"(name:\s*[\"']?)" + re.escape(name), name + "-lp2172"
    elif identity.startswith("local."):
        old, fresh = r"^(\s*)" + re.escape(name), name + "_lp2172"
    else:
        old, fresh = r'(")' + re.escape(name) + r'(?="\s*\{)', name + "_lp2172"
    new[named - 1], n = re.subn(old, lambda m: m.group(1) + fresh, new[named - 1], count=1)
    if not n:
        return None
    return new, [["added", identity[:-len(name)] + fresh], ["removed", identity]]


done = set()
if os.path.exists(out):
    done = {(r["subject"], r["dialect"], r["edit"]) for r in map(json.loads, open(out))}
for entry in json.load(open(os.path.join(here, "subjects.json"))):
    subject, dialect = entry["subject"], entry["kind"]
    root = os.path.join(corpus, subject)
    suffixes = (".tf",) if dialect == "terraform" else (".yml", ".yaml")
    found = [os.path.relpath(os.path.join(folder, name), root) for folder, _, names in os.walk(root)
             for name in names if name.endswith(suffixes) and not os.path.islink(os.path.join(folder, name))]
    files = sorted((m for m in marks(dialect, root, found) if m.get("entries")),
                   key=lambda m: digest(subject, m["path"]))
    read_as = read_dialects(root, [m["path"] for m in files])
    skipped = collections.Counter(read_as[m["path"]] for m in files if read_as[m["path"]] != dialect)
    print(subject, dialect, "candidates", len(files), "skipped", sum(skipped.values()),
          *(f"read-as-{name}={n}" for name, n in sorted(skipped.items())), flush=True)
    for i in range(PER_ENTRY):
        if (subject, dialect, i) in done:
            continue
        kind = KINDS[i % len(KINDS)]
        for attempt in range(len(files) * 3):
            doc = files[(i + attempt) % len(files)]
            path = doc["path"]
            if read_as[path] != dialect:
                continue
            text = open(os.path.join(root, path), encoding="utf-8", newline="").read().replace("\r\n", "\n")
            seeded = seed(dialect, kind, text.split("\n"), doc["entries"], digest(subject, path, i, attempt))
            if seeded is None:
                continue
            with tempfile.TemporaryDirectory() as work:
                for side, body in (("old", text), ("new", "\n".join(seeded[0]))):
                    target = os.path.join(work, side, path)
                    os.makedirs(os.path.dirname(target), exist_ok=True)
                    open(target, "w", encoding="utf-8", newline="").write(body)
                if "error" in marks(dialect, work, ["new/" + path])[0]:
                    continue
                run = subprocess.run([lang, "delta", "-root", work, "old/" + path, "new/" + path],
                                     capture_output=True, text=True, timeout=120)
            report = json.loads(run.stdout)
            listed = sorted([e["kind"], e["identity"]["name"]] for e in report["entries"])
            want = sorted(seeded[1])
            row = {"subject": subject, "dialect": dialect, "edit": i, "kind": kind, "path": path,
                   "missing": [w for w in want if w not in listed],
                   "extra": [g for g in listed if g not in want],
                   "outside": any(r["reason"] == "outside-blocks" for r in report["residuals"]),
                   "unknown": sorted({r["reason"] for r in report["residuals"] if r["record"] == "symbol"})}
            with open(out, "a") as f:
                kept = {k: v for k, v in row.items() if v != []}
                f.write(json.dumps(kept, separators=(",", ":")) + "\n")
            break

rows = [json.loads(line) for line in open(out)]
for dialect in ("kubernetes", "terraform"):
    for kind in KINDS:
        of = [r for r in rows if r["kind"] == kind and r["dialect"] == dialect]
        print(dialect, kind, "edits", len(of), "missing", sum("missing" in r for r in of),
              "extra", sum("extra" in r for r in of), "outside", sum(r["outside"] for r in of),
              "unknown", sum("unknown" in r for r in of))
