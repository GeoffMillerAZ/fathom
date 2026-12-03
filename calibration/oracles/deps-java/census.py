"""LX-15 count before build (C1, C4): import sites the plain forms decide.

Bench only. Reads the JavaParser dump (calibration/oracles/javaparser) of each
pinned subject and the checked-in JDK inventory; no reader code.

    python3 -I census.py <packages.txt> <pins.json> <clone-dir> <dump-dir>

<clone-dir>/<name> is a checkout of each pin, <dump-dir>/jp-<name>.json its
dump with the subject scope as root.
"""
import json, re, subprocess, sys, collections
jdk = set(open(sys.argv[1]).read().split())
pins = json.load(open(sys.argv[2]))
corpus, out = sys.argv[3], sys.argv[4]
subjects = [(s["name"], s["name"], s["scope"]) for s in pins["subjects"]]
pkgre = re.compile(r'^\s*package\s+([\w.]+)\s*;', re.M)
def jdkpkg(segs):
    return any('.'.join(segs[:i]) in jdk for i in range(1, len(segs)))
tot = collections.Counter()
for name, repo, sub in subjects:
    d = json.load(open(f"{out}/jp-{name}.json"))
    files = subprocess.run(["git", "-C", f"{corpus}/{repo}", "ls-files", "--", sub], capture_output=True, text=True).stdout.split("\n")
    other = [f for f in files if f.endswith((".kt", ".kts", ".groovy", ".scala"))]
    java = [f for f in files if f.endswith(".java")]
    pkgs, types = set(), set()
    for f in java:
        src = open(f"{corpus}/{repo}/{f}", encoding="utf-8", errors="replace").read()
        m = pkgre.search(src)
        p = m.group(1) if m else ""
        pkgs.add(p)
    pkgof = {}
    for f in java:
        rel = f[len(sub)+1:] if sub != "." else f
        src = open(f"{corpus}/{repo}/{f}", encoding="utf-8", errors="replace").read()
        m = pkgre.search(src); pkgof[rel] = m.group(1) if m else ""
    for df in d["definitions"]:
        if df["kind"] in ("class", "interface", "enum", "record", "annotation"):
            types.add(pkgof.get(df["path"], "?") + "." + df["name"])
    c = collections.Counter()
    for im in d["imports"]:
        mod = im["module"]; static = mod.startswith("static "); mod = mod.removeprefix("static ")
        wild = mod.endswith(".*"); mod = mod.removesuffix(".*"); segs = mod.split(".")
        c["sites"] += 1
        if im["to_path"] and not wild:
            c["E3 static" if static else "E2 single"] += 1; continue
        if (wild and not static and mod in jdk) or jdkpkg(segs if not wild or static else segs + ["*"]):
            c["E5 jdk"] += 1; continue
        if wild and not static and mod in pkgs:
            c["stopper wildcard tree package"] += 1; continue
        if wild and static and im["to_path"]:
            c["static wildcard"] += 1; continue
        declared = any('.'.join(segs[:i]) in types for i in range(2, len(segs)+1)) or (wild and mod in pkgs)
        if not declared:
            c["E4 absent" + (" (voided: non-Java JVM source)" if other else "")] += 1
        else:
            c["other (tree name, no JavaParser file)"] += 1
    dec = c["E2 single"] + c["E3 static"] + c["E5 jdk"]
    print(f"## {name} files={len(java)} non-java-jvm={len(other)} sites={c['sites']} decided={dec} share={dec/c['sites']:.4f}")
    for k, v in sorted(c.items()): print(f"  {k}: {v}")
    tot.update(c)
dec = tot["E2 single"] + tot["E3 static"] + tot["E5 jdk"]
print(f"## total sites={tot['sites']} decided={dec} share={dec/tot['sites']:.4f}")
