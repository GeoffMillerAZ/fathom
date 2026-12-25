#!/usr/bin/env python3
"""LP2-166 oracle: `fathom-lang links` against actionlint and docker compose config.

usage: oracle.py FATHOM_LANG ACTIONLINT COMPOSE OUT.jsonl REPO...

Every declared job id, step id, service, volume, network, secret and config of
each workflow and Compose file is renamed in a copy, one at a time. The native
tool says which references broke. Each case is appended to OUT.jsonl, and a
second start skips the cases already there. Only names and positions are kept.
"""
import collections, json, pathlib, re, shutil, subprocess, sys, tempfile

fathom, actionlint, compose, out_path = sys.argv[1:5]
repos = [pathlib.Path(r).resolve() for r in sys.argv[5:]]
done = {}
if pathlib.Path(out_path).exists():
    for line in open(out_path):
        row = json.loads(line)
        done[row["case"]] = row
out = open(out_path, "a")


def run(*args, **kw):
    return subprocess.run(args, capture_output=True, text=True, timeout=120, **kw)


def links(root, base=None):
    args = [fathom, "links", "-root", str(root), "-broken"] + (["-base", str(base)] if base else [])
    r = run(*args)
    rows = json.loads(r.stdout)["links"]
    return [l for l in rows if l["strategy"] == "in-file-name"]


def lint(path):
    r = run(actionlint, "-shellcheck=", "-pyflakes=", "-format", "{{json .}}", "-", input=path.read_text())
    lines = path.read_text().split("\n")
    found = []
    for e in json.loads(r.stdout or "[]"):
        m = re.match(r'job "([^"]+)" needs job "([^"]+)" which does not exist', e["message"])
        if m:
            found.append(("needs", m[1].lower(), m[2].lower()))
            continue
        m = re.match(r'property "([^"]+)" is not defined in object type', e["message"])
        source = lines[e["line"] - 1][e["column"] - 1:].lower()
        if m and not source.startswith("jobs"):
            # actionlint misplaces an error inside a folded or multi-line
            # expression, so such an error is counted and its line is not.
            found.append(("property", e["line"] if source.startswith(("needs", "steps")) else 0, m[1].lower()))
    return found


def config(path):
    # With --no-interpolate Compose skips the check for undefined names.
    return run(compose, "--profile", "*", "-f", str(path), "config", "--format", "json",
               "--no-env-resolution")


def compose_refs(path):
    r = config(path)
    if r.returncode:
        return None
    refs = []
    for service, spec in (json.loads(r.stdout).get("services") or {}).items():
        refs += [("services", name, service) for name in spec.get("depends_on") or {}]
        refs += [("volumes", v["source"], service) for v in spec.get("volumes") or []
                 if v.get("type") == "volume" and v.get("source")]
        refs += [("networks", n, service) for n in spec.get("networks") or {} if n != "default"]
        for kind in ("secrets", "configs"):
            refs += [(kind, s["source"], service) for s in spec.get(kind) or []]
    return refs


def children(lines, start, end):
    """The keys one indent below the block that starts after line `start`."""
    indent, found = None, []
    for i in range(start + 1, end):
        m = re.match(r"^( *)([\"']?)([A-Za-z0-9_.-]+)\2\s*:", lines[i])
        body = lines[i].strip()
        if not body or body.startswith("#"):
            continue
        depth = len(lines[i]) - len(lines[i].lstrip(" "))
        if depth == 0:
            return found, i
        indent = depth if indent is None else indent
        if m and depth == indent:
            found.append((m[3], i, m.start(3)))
    return found, end


def section(lines, name):
    for i, line in enumerate(lines):
        if re.match(rf"^{name}\s*:\s*(#.*)?$", line):
            return children(lines, i, len(lines))
    return [], 0


def workflow_declarations(lines):
    jobs, end = section(lines, "jobs")
    for n, (job, line, col) in enumerate(jobs):
        yield "job", job, line, col
        stop = jobs[n + 1][1] if n + 1 < len(jobs) else end
        for i in range(line + 1, stop):
            m = re.match(r"^ *(?:- )?id\s*:\s*([\"']?)([A-Za-z0-9_-]+)\1\s*(?:#.*)?$", lines[i])
            if m:
                yield "step", m[2], i, m.start(2)


def renamed(lines, name, line, col):
    copy = list(lines)
    copy[line] = copy[line][:col + len(name)] + "-zz" + copy[line][col + len(name):]
    return "\n".join(copy)


def case(key, compute):
    if key not in done:
        row = {"case": key, **compute()}
        out.write(json.dumps(row, sort_keys=True) + "\n")
        out.flush()
        done[key] = row
    return done[key]


def rename_case(path, rel, mutated, native_of):
    with tempfile.TemporaryDirectory() as tmp:
        old, new = pathlib.Path(tmp, "old"), pathlib.Path(tmp, "new")
        for root in (old, new):
            (root / rel).parent.mkdir(parents=True)
            shutil.copy(path, root / rel)
            for sibling in path.parent.glob("*compose*.y*ml"):
                shutil.copy(sibling, root / rel.parent / sibling.name)
        (new / rel).write_text(mutated)
        ours = [(l["edge"], l["from"]["key"], l["line"], l["target"]["key"]) for l in links(new, old)]
        return native_of(new / rel), ours


for repo in repos:
    tag = repo.name
    case(f"{tag} unchanged", lambda: {
        "kind": "unchanged",
        "missing": [[l["from"]["path"], l["line"], l["edge"], l["target"]["key"]] for l in links(repo)]})
    files = sorted(p for p in repo.rglob("*.y*ml") if not p.is_symlink())
    for path in files:
        rel = path.relative_to(repo)
        workflow = rel.parent.as_posix() == ".github/workflows"
        if not workflow and not re.match(r"(docker-)?compose.*\.ya?ml$", path.name):
            continue
        lines = path.read_text().split("\n")
        if workflow:
            base = None
            for kind, name, line, col in workflow_declarations(lines):
                def compute():
                    before = lint(path)
                    native, ours = rename_case(path, rel, renamed(lines, name, line, col), lint)
                    broke = [e for e in native if e[0] == "needs" or e[2] == name.lower()]
                    for e in before:
                        if e in broke:
                            broke.remove(e)
                    # actionlint places a needs error at its job, the others at their line.
                    want = sorted(f"needs {e[1]} {e[2]}" if e[0] == "needs" else f"{e[1]} {e[2]}" for e in broke)
                    got = sorted(f"needs {f.rsplit('.', 1)[-1].lower()} {t.lower()}" if edge == "needs"
                                 else f"{at} {t.lower()}" for edge, f, at, t in ours)
                    # An extra row must sit on a line that writes the old name.
                    stray = [g for g in got if not g.startswith("needs ")
                             and name.lower() not in lines[int(g.split()[0]) - 1].lower()]
                    return {"kind": "workflow", "refs": len(want), "native": want, "ours": got, "stray": stray}
                case(f"{tag} {rel} {kind} {line + 1}", compute)
        else:
            refs = compose_refs(path)
            if refs is None:
                case(f"{tag} {rel} refused", lambda: {"kind": "refused"})
                continue
            for kind in ("services", "volumes", "networks", "secrets", "configs"):
                for name, line, col in section(lines, kind)[0]:
                    want = sorted(service for k, n, service in refs if k == kind and n == name)
                    if not want:
                        continue

                    def compute():
                        def native(p):
                            r = config(p)
                            return r.returncode != 0 and name in r.stderr

                        failed, ours = rename_case(path, rel, renamed(lines, name, line, col), native)
                        got = sorted(f.split(".", 1)[-1] for _, f, _, t in ours if t == name)
                        return {"kind": "compose", "refs": len(want), "native": want, "ours": got,
                                "native_failed": failed}
                    case(f"{tag} {rel} {kind} {line + 1}", compute)

rows = list(done.values())
renames = [r for r in rows if r["kind"] in ("workflow", "compose") and r["refs"]]
def missed(r):
    """A native reference with no row of ours, or a row nothing explains."""
    if r["kind"] == "compose":
        return r["native"] != r["ours"] or not r["native_failed"]
    ours = collections.Counter(r["ours"])
    placed = collections.Counter(n for n in r["native"] if not n.startswith("0 "))
    return bool(placed - ours) or len(r["ours"]) < r["refs"] or bool(r["stray"])


differ = [r for r in renames if missed(r)]
print("native references without a line", sum(n.startswith("0 ") for r in renames if r["kind"] == "workflow" for n in r["native"]))
print("rows of ours", sum(len(r["ours"]) for r in renames))
for r in rows:
    if r["kind"] == "unchanged":
        print(r["case"], "missing", len(r["missing"]), r["missing"][:10])
for kind in ("workflow", "compose"):
    part = [r for r in renames if r["kind"] == kind]
    print(kind, "renames", len(part), "references", sum(r["refs"] for r in part),
          "not all missing", sum(r in differ for r in part))
print("refused", sum(r["kind"] == "refused" for r in rows))
print("total renames", len(renames), "references", sum(r["refs"] for r in renames), "differ", len(differ))
for r in differ[:25]:
    print(r["case"], "native", r["native"][:6], "ours", r["ours"][:6])
