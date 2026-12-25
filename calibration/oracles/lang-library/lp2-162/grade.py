"""grade.py CORPUS FATHOM_LANG OUT: compare every Taskfile, Kustomize and package.json symbol range with oracle.rb.

CORPUS holds one checkout per entry of subjects.json, in a folder of its subject name. Every file of a checkout with
a name the three dialects read, and every .yml and .yaml file, is read. A symbol agrees when libyaml has an entry of
its own section with the same first and last line. A subject already in OUT is skipped.
"""
import collections, json, os, subprocess, sys

SECTIONS = {
    "TaskfileTask": ["tasks"],
    "KustomizeResource": ["resources", "bases", "components"],
    "KustomizePatch": ["patchesStrategicMerge", "patches", "patchesJson6902"],
    "KustomizeImage": ["images"],
    "KustomizeConfigMap": ["configMapGenerator"],
    "KustomizeSecret": ["secretGenerator"],
    "PackageJSONScript": ["scripts"],
    "PackageJSONBin": ["bin"],
    "PackageJSONExport": ["exports"],
}
ROOT = {"Taskfile", "Kustomization", "PackageJSONPackage"}
DIALECTS = ("taskfile", "kustomize", "package-json")

corpus, lang, out = (os.path.abspath(a) for a in sys.argv[1:4])
here = os.path.dirname(os.path.abspath(__file__))
done = set()
if os.path.exists(out):
    done = {json.loads(line)["subject"] for line in open(out)}
for entry in json.load(open(os.path.join(here, "subjects.json"))):
    subject = entry["subject"]
    if subject in done:
        continue
    root = os.path.join(corpus, subject)
    files = sorted(
        os.path.relpath(os.path.join(d, f), root)
        for d, dirs, names in os.walk(root) if ".git" not in d.split(os.sep)
        for f in names if (f.endswith((".yml", ".yaml")) or f == "package.json")
        and os.path.isfile(os.path.join(d, f)) and not os.path.islink(os.path.join(d, f)))
    count = collections.Counter()
    misses = []
    for start in range(0, len(files), 200):
        batch = files[start:start + 200]
        read = subprocess.run([lang, "extract", "-root", root, *batch], capture_output=True, text=True).stdout
        mine = {f["path"]: f.get("result") or {} for f in json.loads(read)["files"]}
        wanted = [p for p in batch if mine.get(p, {}).get("dialect") in DIALECTS]
        ran = subprocess.run(["ruby", os.path.join(here, "oracle.rb")], cwd=root, input="".join(p + "\n" for p in wanted),
                             capture_output=True, text=True, check=True)
        for line in ran.stdout.splitlines():
            want = json.loads(line)
            result = mine[want["path"]]
            dialect = result["dialect"]
            if "error" in want:
                count["files_libyaml_refused " + dialect] += 1
                continue
            count["files " + dialect] += 1
            if not result.get("symbols"):
                count["files_without_symbols " + dialect] += 1
            left = {}
            for s in result.get("symbols") or []:
                kind = s["kind"]
                got = [s["line"], s.get("end_line", 0)]
                if kind in ROOT:
                    ranges = [want["root"]]
                else:
                    ranges = left.setdefault(kind, [r for k in SECTIONS.get(kind, []) for r in want["sections"].get(k, [])])
                count["symbols " + kind] += 1
                if got in ranges:
                    count["agree " + kind] += 1
                    ranges.remove(got)
                else:
                    near = [r for r in ranges if r and (r[0] == got[0] or r[1] == got[1])]
                    misses.append([want["path"], kind, got, near[:1]])
    row = {"subject": subject, "revision": entry["revision"], "files_read": len(files), "counts": dict(sorted(count.items())),
           "misses": sorted(misses, key=str)}
    with open(out, "a") as f:
        f.write(json.dumps(row) + "\n")
    print(subject, row["counts"], len(misses), flush=True)
    for m in misses[:8]:
        print("  ", m)
