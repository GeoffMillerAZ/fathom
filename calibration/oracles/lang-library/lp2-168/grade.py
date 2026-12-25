"""Grade the Compose reads of `fathom-lang links` against `docker compose config`.

Usage: python3 -I grade.py FATHOM_LANG DOCKER_COMPOSE OUT.json CHECKOUT...
Each checkout is a throwaway copy at a pinned commit. The rename cases move one
file at a time and put it back. A finished case is kept in OUT.json.
"""

import collections, json, os, random, re, subprocess, sys

fathom, compose, out, checkouts = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4:]
BASE = re.compile(r"^(docker-)?compose\.ya?ml$")
NAMED = re.compile(r"^(docker-)?compose.*\.ya?ml$")
done = json.load(open(out)) if os.path.exists(out) else {"graded": {}, "renames": {}}


def save():
    with open(out + ".tmp", "w") as f:
        json.dump(done, f, indent=1, sort_keys=True)
    os.replace(out + ".tmp", out)


def links(root):
    p = subprocess.run([fathom, "links", "-family", "docker-compose", "-root", root], capture_output=True, timeout=300)
    return json.loads(p.stdout)["links"]


def reads(root):
    return [l for l in links(root) if l["edge"] == "reads"]


def owner(path, key):
    """A service has a dotted symbol key. A config or secret has its bare name."""
    for prefix in (os.path.splitext(os.path.basename(path))[0] + ".", "compose."):
        if key.startswith(prefix):
            return ("service", key.removeprefix(prefix))
    return ("declared", key)


def closure(start, edges):
    seen, todo = set(), list(start)
    while todo:
        at = todo.pop()
        if at not in seen:
            seen.add(at)
            todo += edges.get(at, [])
    return seen


def match(refs, pool):
    """Give each native reference of one owner its own row. Returns, for each
    reference, the status of its row or None. A row with the reference's
    target goes first. An unknown row then serves where its reason allows."""
    free, got = list(pool), [None] * len(refs)

    def take(i, fits):
        if got[i] is None:
            for r in free:
                if fits(r):
                    free.remove(r)
                    got[i] = r["status"]
                    return

    for i, (path, _, _) in enumerate(refs):
        take(i, lambda r: r["status"] != "unknown" and (r.get("to") or r.get("target"))["path"] == path)
    for i, (path, outside, present) in enumerate(refs):
        reason = "outside-tree" if outside else None if present else "target-not-in-tree"
        take(i, lambda r: r.get("reason") == reason and r["status"] == "unknown")
    for i, _ in enumerate(refs):
        take(i, lambda r: r["status"] == "unknown" and r["reason"] not in ("outside-tree", "target-not-in-tree"))
    return got


def config(root, entry):
    folder = os.path.dirname(os.path.join(root, entry))
    files = [os.path.join(root, entry)]
    if BASE.match(os.path.basename(entry)):
        for n in ("compose.override.yml", "compose.override.yaml", "docker-compose.override.yml", "docker-compose.override.yaml"):
            if os.path.exists(os.path.join(folder, n)):
                files.append(os.path.join(folder, n))
    args = [compose, "--project-directory", folder]
    for f in files:
        args += ["-f", f]
    args += ["--profile", "*", "config", "--format", "json", "--no-env-resolution", "--no-consistency"]
    env = {"PATH": os.environ["PATH"], "HOME": os.path.dirname(os.path.abspath(out))}
    p = subprocess.run(args, capture_output=True, timeout=60, env=env)
    if p.returncode:
        return None, []
    cfg, refs = json.loads(p.stdout), []
    for n, s in (cfg.get("services") or {}).items():
        refs += [(n, e["path"], "env_file") for e in s.get("env_file", [])]
        refs += [(n, e, "label_file") for e in s.get("label_file", [])]
        refs += [(n, v["source"], "bind") for v in s.get("volumes", []) if v["type"] == "bind"]
    for section in ("configs", "secrets"):
        refs += [(n, s["file"], section) for n, s in (cfg.get(section) or {}).items() if "file" in s]
    refs = sorted((n, os.path.relpath(p, root), k) for n, p, k in refs)
    return refs, [os.path.relpath(f, root) for f in files]


def grade(root):
    every = links(root)
    rows = [l for l in every if l["edge"] == "reads"]
    includes, extends, parents = collections.defaultdict(list), collections.defaultdict(list), collections.defaultdict(list)
    for l in every:
        if l["edge"] in ("includes", "extends") and l["status"] == "linked":
            includes[l["from"]["path"]].append(l["to"]["path"])
        if l["edge"] == "extends" and l["status"] == "linked":
            child = (l["from"]["path"], owner(l["from"]["path"], l["from"]["key"])[1])
            parents[child].append((l["to"]["path"], owner(l["to"]["path"], l["to"]["key"])[1]))
    entries = {r["from"]["path"] for r in rows}
    for folder, dirs, files in os.walk(root):
        dirs[:] = [d for d in dirs if d != ".git"]
        entries |= {os.path.relpath(os.path.join(folder, f), root) for f in files if NAMED.match(f)}
    entries = sorted(e for e in entries if "override" not in os.path.basename(e))
    g = collections.Counter()
    natives, covered, problems, everywhere = [], set(), [], set()
    for entry in entries:
        refs, files = config(root, entry)
        if refs is None:
            g["entries_config_refused"] += 1
            continue
        g["entries_read"] += 1
        covered |= set(files)
        natives += [(entry, files, *ref) for ref in refs]
        everywhere |= {(n, p) for n, p, _ in refs}
    keys = collections.Counter((r["from"]["path"], r["from"]["key"], r["line"], json.dumps(r.get("to") or r.get("target"))) for r in rows if r["status"] != "unknown")
    g["rows_listed_twice"] = sum(n - 1 for n in keys.values())
    # Unknown rows of one owner on one line. Each needs its own written entry.
    same_line = collections.Counter((r["from"]["path"], r["from"]["key"], r["line"], r["reason"]) for r in rows if r["status"] == "unknown")
    twins = sorted([f, k, line, n] for (f, k, line, _), n in same_line.items() if n > 1)
    g["unknown_rows_sharing_a_line"] = sum(t[3] - 1 for t in twins)
    for r in rows:
        g["rows_" + r["status"]] += 1
        end = r.get("to") or r.get("target")
        if r["status"] == "missing" and os.path.exists(os.path.join(root, end["path"])):
            g["false_missing"] += 1
            problems.append(["false-missing", r["from"]["path"], r["line"]])
        if end is None:
            g["unknown_" + r["reason"]] += 1
        elif r["from"]["path"] not in covered:
            g["rows_config_did_not_read"] += 1
        elif (owner(r["from"]["path"], r["from"]["key"])[1], end["path"]) in everywhere:
            g["rows_equal"] += 1
        else:
            g["rows_unequal"] += 1
            problems.append(["unequal", r["from"]["path"], r["line"]])
    owners = collections.defaultdict(list)
    for entry, files, name, target, kind in natives:
        section = "declared" if kind in ("configs", "secrets") else "service"
        owners[entry, tuple(files), section, name].append((target, kind))
    for (entry, files, section, name), refs in sorted(owners.items()):
        read = closure(files, includes)
        # A service that extends another also reads what that one writes.
        names = closure([(f, name) for f in read], parents) if section == "service" else {(f, name) for f in read}
        pool = [r for r in rows if owner(r["from"]["path"], r["from"]["key"])[0] == section
                and (r["from"]["path"], owner(r["from"]["path"], r["from"]["key"])[1]) in names]
        got = match([(t, t.startswith(".."), os.path.exists(os.path.join(root, t))) for t, _ in refs], pool)
        for (target, kind), status in zip(refs, got):
            where = "outside" if target.startswith("..") else "native"
            if where == "native":
                g["native"] += 1
                g["native_" + kind] += 1
            else:
                g["native_outside_tree"] += 1
            if status is None:
                g[where + "_unlisted"] += 1
                problems.append(["unlisted-" + where, entry, name, kind])
            else:
                g[where + "_" + status] += 1
    # A rename must read missing where a required file was linked. Compose
    # creates a bind source, so a bind is not a case.
    required = {(n, p) for _, _, n, p, k in natives if k != "bind"}
    bound = {p for _, _, _, p, k in natives if k == "bind"}
    cases = collections.defaultdict(list)
    for r in rows:
        if r["status"] == "linked" and (owner(r["from"]["path"], r["from"]["key"])[1], r["to"]["path"]) in required and r["to"]["path"] not in bound:
            if os.path.isfile(os.path.join(root, r["to"]["path"])):
                cases[r["to"]["path"]].append([r["from"]["path"], r["line"]])
    return {"counts": dict(g), "problems": sorted(problems), "twins": twins, "cases": cases}


for root in checkouts:
    name = os.path.basename(root.rstrip("/"))
    if name not in done["graded"]:
        done["graded"][name] = grade(root)
        save()
population = sorted((os.path.basename(r.rstrip("/")), t, r) for r in checkouts for t in done["graded"][os.path.basename(r.rstrip("/"))]["cases"])
for name, target, root in random.Random(168).sample(population, min(50, len(population))):
    case = name + " " + target
    if case in done["renames"]:
        continue
    path = os.path.join(root, target)
    os.rename(path, path + ".renamed")
    try:
        now = {(r["from"]["path"], r["line"], r["target"]["path"]) for r in reads(root) if r["status"] == "missing"}
    finally:
        os.rename(path + ".renamed", path)
    done["renames"][case] = all((f, l, target) in now for f, l in done["graded"][name]["cases"][target])
    save()

total = collections.Counter()
for g in done["graded"].values():
    total.update(g["counts"])
print(json.dumps({"total": total, "projects": {k: v["counts"] for k, v in done["graded"].items()},
                  "rename_population": len(population), "renames": len(done["renames"]),
                  "renames_missing": sum(done["renames"].values())}, indent=1, sort_keys=True))
