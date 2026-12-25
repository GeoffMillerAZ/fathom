#!/usr/bin/env python3
"""Grade `fathom-lang links -family terraform` against `tofu validate`.

usage: oracle.py TOFU FATHOM_LANG REPO OUT.jsonl [--per-module N] [--limit N]

Each directory of REPO that holds .tf files (the root and modules/*) is a module.
It must validate unchanged. Then each declaration is renamed, one at a time, in a
copy of the repository. The places where tofu then refuses a name are the native
references of that declaration. Each must read linked before the rename and
missing after it. A module has at most --per-module renames, those with the
smallest sha256 of "file:line". Cases are appended to OUT.jsonl and are not run
again. Records hold paths, lines and addresses, never values.
"""

import hashlib, json, os, pathlib, re, shutil, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor
import queue

opts = dict(zip(sys.argv[5::2], sys.argv[6::2]))
tofu, fathom = (os.path.abspath(p) for p in sys.argv[1:3])
repo, out = pathlib.Path(sys.argv[3]).resolve(), pathlib.Path(sys.argv[4]).resolve()
per_module, limit, workers = int(opts.get("--per-module", 60)), int(opts.get("--limit", 0)), 3
env = dict(os.environ, TF_PLUGIN_CACHE_DIR=str(out.parent / "plugins"), TF_IN_AUTOMATION="1")
os.makedirs(env["TF_PLUGIN_CACHE_DIR"], exist_ok=True)

BLOCK = re.compile(r'^(variable|output|module|resource|data)\s+"([^"]+)"(?:\s+"([^"]+)")?\s*\{')


def declarations(module):
    """(file, line, address, start, end) of each name declared in the module."""
    for tf in sorted((repo / module).glob("*.tf")):
        locals_block = False
        for number, line in enumerate(tf.read_text().split("\n"), 1):
            name = str(tf.relative_to(repo))
            block = BLOCK.match(line)
            if block:
                kind, first, second = block.groups()
                last = 3 if second else 2
                prefix = {"variable": "var.", "output": "output.", "module": "module.", "resource": "", "data": "data."}[kind]
                address = prefix + first + ("." + second if second else "")
                yield name, number, address, block.start(last), block.end(last)
            if re.match(r"^locals\s*\{\s*$", line):
                locals_block = True
            elif line.startswith("}"):
                locals_block = False
            elif locals_block and (local := re.match(r"^  ([A-Za-z_][\w-]*)\s*=(?!=)", line)):
                yield name, number, "local." + local[1], local.start(1), local.end(1)


def validate(tree, module):
    run = subprocess.run([tofu, "validate", "-json"], cwd=tree / module, env=env, capture_output=True, text=True, timeout=300)
    return json.loads(run.stdout)


def links(tree, *args):
    run = subprocess.run([fathom, "links", "-root", str(tree), "-family", "terraform", *args], capture_output=True, text=True, timeout=600)
    if run.returncode not in (0, 1):
        raise RuntimeError(f"links exit {run.returncode}: {run.stderr[:200]}")
    return json.loads(run.stdout)["links"]


def refused(result, tree, module):
    """(file, line) of each diagnostic that refuses a name."""
    sites = set()
    for d in result["diagnostics"]:
        if d["severity"] == "error" and (d["summary"].startswith("Reference to undeclared") or d["summary"] == "Unsupported attribute") and "range" in d:
            path = os.path.normpath(os.path.join(module, d["range"]["filename"]))
            sites.add((path, d["range"]["start"]["line"]))
    return sorted(sites)


def copy(to):
    shutil.copytree(repo, to, symlinks=True, ignore=shutil.ignore_patterns(".git"), dirs_exist_ok=True)


def main():
    modules = [m for m in ["."] + sorted("modules/" + p.name for p in (repo / "modules").glob("*")) if list((repo / m).glob("*.tf"))]
    done = {}
    if out.exists():
        done = {json.loads(l)["case"]: json.loads(l) for l in out.read_text().split("\n") if l}
    scratch = pathlib.Path(tempfile.mkdtemp(dir=out.parent))
    pool = queue.Queue()
    for i in range(workers):
        copy(scratch / str(i))
        pool.put(scratch / str(i))

    def record(case, value):
        done[case] = value = {"case": case, **value}
        with out.open("a") as f:
            f.write(json.dumps(value, sort_keys=True) + "\n")

    ready = []
    for module in modules:
        # Every copy needs the installed providers and modules.
        trees = [scratch / str(i) for i in range(workers)]
        first = subprocess.run([tofu, "init", "-backend=false", "-input=false", "-no-color"], cwd=trees[0] / module, env=env, capture_output=True, text=True, timeout=900)
        valid = first.returncode == 0 and validate(trees[0], module)["valid"]
        if "base " + module not in done:
            record("base " + module, {"module": module, "valid": valid})
        if not valid:
            continue
        for tree in trees[1:]:
            shutil.copytree(trees[0] / module / ".terraform", tree / module / ".terraform", symlinks=True, dirs_exist_ok=True)
            if (trees[0] / module / ".terraform.lock.hcl").exists():
                shutil.copy(trees[0] / module / ".terraform.lock.hcl", tree / module)
        ready.append(module)

    cases = []
    for module in ready:
        # A child module's output is read by its callers, so tofu checks it there.
        found = sorted(declarations(module), key=lambda d: hashlib.sha256(f"{d[0]}:{d[1]}".encode()).hexdigest())
        callers = [m for m in ready if m != module and any(f'"../{os.path.basename(module)}"' in p.read_text() or f'"./{module}"' in p.read_text() for p in (repo / m).glob("*.tf"))]
        outputs = [d for d in found if d[2].startswith("output.")][: per_module // 3] if callers else []
        others = [d for d in found if not d[2].startswith("output.")][: per_module - len(outputs)]
        cases += [(module, [module], d) for d in others] + [(module, callers, d) for d in outputs]
    cases.sort(key=lambda c: hashlib.sha256(f"{c[2][0]}:{c[2][1]}".encode()).hexdigest())
    if limit:
        cases = cases[:limit]

    def run(case):
        module, checkers, (file, line, address, start, end) = case
        key = f"rename {file}:{line} {address}"
        if key in done:
            return
        tree = pool.get()
        try:
            path = tree / file
            before = path.read_text()
            lines = before.split("\n")
            lines[line - 1] = lines[line - 1][:end] + "_zz" + lines[line - 1][end:]
            path.write_text("\n".join(lines))
            sites = sorted({s for m in checkers for s in refused(validate(tree, m), tree, m)})
            value = {"module": module, "address": address, "sites": sites}
            if sites:
                got = {(l["from"]["path"], l["line"]) for l in links(tree, "-broken") if l["target"]["key"] == address}
                value["not_missing"] = [s for s in sites if tuple(s) not in got]
            record(key, value)
            path.write_text(before)
        finally:
            pool.put(tree)

    with ThreadPoolExecutor(workers) as threads:
        list(threads.map(run, cases))

    base = links(scratch / "0")
    linked = {(l["from"]["path"], l["line"], l["to"]["key"]) for l in base if l["status"] == "linked" and l["edge"] == "references"}

    def has(site, address):
        return any((p, n) == tuple(site) and (k == address or k.endswith("." + address)) for p, n, k in linked)

    renames = [v for k, v in done.items() if k.startswith("rename ")]
    native = sorted({(tuple(s), v["address"]) for v in renames for s in v["sites"]})
    unlinked = [[*s, a] for s, a in native if not has(s, a)]
    summary = {
        "modules": len(modules), "valid": len(ready), "renames": len(renames),
        "refused": sum(bool(v["sites"]) for v in renames), "refused_all_missing": sum(bool(v["sites"]) and not v["not_missing"] for v in renames),
        "native": len(native), "native_linked": len(native) - len(unlinked), "unlinked": unlinked,
        "missing_unchanged": [[l["from"]["path"], l["line"], l["target"]["key"]] for l in base if l["status"] == "missing"],
        "digest": hashlib.sha256(json.dumps(sorted(renames, key=lambda v: v["case"]), sort_keys=True).encode()).hexdigest(),
    }
    shutil.rmtree(scratch)
    print(json.dumps(summary, indent=1, sort_keys=True))


main()
