"""grade.py CORPUS FATHOM_LANG OUT: seed edits from libyaml's node marks and compare what `delta` lists.

CORPUS holds one checkout per entry of subjects.json, in a folder of its subject name. The candidates of a project
are its workflows and Taskfiles that libyaml reads with at least one block-style entry, ordered by the SHA-256 of
their path. Edit i of 100 per project takes file i modulo the number of files and kind i modulo 5. Its entry or line
is picked by the same digest. An edit libyaml refuses takes the next pick. OUT holds names and counts only. An edit
already in OUT is skipped.
"""
import hashlib, json, os, re, subprocess, sys, tempfile

KINDS = ("change", "add", "remove", "rename", "outside")
PER_PROJECT = 100
TASKFILE = re.compile(r"^[Tt]askfile(\.[\w-]+)*\.ya?ml$")
corpus, lang, out = (os.path.abspath(a) for a in sys.argv[1:4])
here = os.path.dirname(os.path.abspath(__file__))


def digest(*parts):
    return int(hashlib.sha256("\0".join(map(str, parts)).encode()).hexdigest(), 16)


def marks(root, paths):
    run = subprocess.run(["ruby", os.path.join(here, "oracle.rb")], input="".join(p + "\n" for p in paths),
                         cwd=root, capture_output=True, text=True, check=True)
    return [json.loads(line) for line in run.stdout.splitlines()]


def seed(kind, lines, entries, pick, workflow):
    """Returns the new lines and the entries delta has to list, or None when the kind does not fit."""
    inside = {n for _, first, last in entries for n in range(first, last + 1)}
    new = list(lines)
    if kind == "outside":
        free = [n for n in range(1, len(lines) + 1) if n not in inside and lines[n - 1].strip()]
        if not free:
            return None
        n = free[pick % len(free)]
        new[n - 1] += " # lp2171"
        return new, []
    name, first, last = entries[pick % len(entries)]
    key = lines[first - 1]
    indent = key[: len(key) - len(key.lstrip(" "))]
    if kind == "change":
        new[first - 1 + (pick >> 16) % (last - first + 1)] += " # lp2171"
        return new, [["changed", name]]
    if kind == "add":
        body = "{runs-on: ubuntu-latest, steps: [{run: x}]}" if workflow else "echo x"
        new.insert(last, indent + "lp2171-added: " + body)
        return new, [["added", "lp2171-added"]]
    if kind == "remove":
        if len(entries) < 2:
            return None
        del new[first - 1:last]
        return new, [["removed", name]]
    renamed, count = re.subn(r"^( *[\"']?)" + re.escape(name), lambda m: m.group(1) + name + "-lp2171", key, count=1)
    if not count:
        return None
    new[first - 1] = renamed
    return new, [["added", name + "-lp2171"], ["removed", name]]


done = set()
if os.path.exists(out):
    done = {(r["subject"], r["edit"]) for r in map(json.loads, open(out))}
for entry in json.load(open(os.path.join(here, "subjects.json"))):
    subject = entry["subject"]
    root = os.path.join(corpus, subject)
    found = []
    for folder, _, names in os.walk(root):
        for name in names:
            path = os.path.relpath(os.path.join(folder, name), root)
            workflow = os.path.dirname(path).endswith(".github/workflows") and name.endswith((".yml", ".yaml"))
            if (workflow or TASKFILE.match(name)) and not os.path.islink(os.path.join(folder, name)):
                found.append(path)
    files = sorted((m for m in marks(root, found) if m.get("entries")), key=lambda m: digest(subject, m["path"]))
    for i in range(PER_PROJECT):
        if (subject, i) in done:
            continue
        kind = KINDS[i % len(KINDS)]
        for attempt in range(len(files) * 3):
            doc = files[(i + attempt) % len(files)]
            path = doc["path"]
            text = open(os.path.join(root, path), encoding="utf-8", newline="").read().replace("\r\n", "\n")
            seeded = seed(kind, text.split("\n"), doc["entries"], digest(subject, path, i, attempt),
                          ".github/workflows" in path)
            if seeded is None:
                continue
            with tempfile.TemporaryDirectory() as work:
                for side, body in (("old", text), ("new", "\n".join(seeded[0]))):
                    target = os.path.join(work, side, path)
                    os.makedirs(os.path.dirname(target), exist_ok=True)
                    open(target, "w", encoding="utf-8", newline="").write(body)
                if "error" in marks(work, ["new/" + path])[0]:
                    continue
                run = subprocess.run([lang, "delta", "-root", work, "old/" + path, "new/" + path],
                                     capture_output=True, text=True, timeout=120)
            report = json.loads(run.stdout)
            listed = sorted([e["kind"], e["identity"]["name"]] for e in report["entries"])
            want = sorted(seeded[1])
            row = {"subject": subject, "edit": i, "kind": kind, "path": path,
                   "missing": [w for w in want if w not in listed],
                   "extra": [g for g in listed if g not in want],
                   "outside": any(r["reason"] == "outside-blocks" for r in report["residuals"]),
                   "unknown": sorted({r["reason"] for r in report["residuals"]
                                      if r["record"] == "symbol"})}
            with open(out, "a") as f:
                f.write(json.dumps(row) + "\n")
            break

rows = [json.loads(line) for line in open(out)]
for kind in KINDS:
    of = [r for r in rows if r["kind"] == kind]
    print(kind, "edits", len(of), "missing", sum(bool(r["missing"]) for r in of),
          "extra", sum(bool(r["extra"]) for r in of), "outside", sum(r["outside"] for r in of))
