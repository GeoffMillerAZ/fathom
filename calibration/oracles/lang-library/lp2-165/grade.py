"""grade.py CORPUS FATHOM_LANG OUT: compare every Helm values key, chart and dependency range with oracle.rb.

CORPUS holds one checkout per entry of subjects.json, in a folder of its subject name. Every Chart.yaml and
values.yaml of a checkout is read. Symbols are matched by name and first line. A subject already in OUT is
skipped, so a second start goes on from there.
"""
import collections, json, os, subprocess, sys

corpus, lang, out = (os.path.abspath(a) for a in sys.argv[1:4])
here = os.path.dirname(os.path.abspath(__file__))
KINDS = {"HelmValue": "keys", "HelmChart": "charts", "HelmDependency": "dependencies"}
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
        for f in names if f in ("Chart.yaml", "values.yaml") and os.path.isfile(os.path.join(d, f)) and not os.path.islink(os.path.join(d, f)))
    count = collections.Counter()
    misses = []
    for start in range(0, len(files), 100):
        batch = files[start:start + 100]
        read = subprocess.run([lang, "extract", "-root", root, *batch], capture_output=True, text=True).stdout
        mine = {f["path"]: f.get("result") or {} for f in json.loads(read)["files"]}
        ran = subprocess.run(["ruby", os.path.join(here, "oracle.rb")], cwd=root, input="".join(p + "\n" for p in batch), capture_output=True, text=True, check=True)
        for line in ran.stdout.splitlines():
            want = json.loads(line)
            path = want["path"]
            got = [s for s in mine[path].get("symbols", []) if s["kind"] in KINDS]
            if "error" in want:
                count["files_libyaml_refused"] += 1
                continue
            count["files"] += 1
            theirs = collections.defaultdict(list)
            for name, first, last in want["symbols"]:
                theirs[name, first].append(last)
            for s in got:
                kind = KINDS[s["kind"]]
                count[kind] += 1
                ends = theirs.get((s["name"], s["line"]))
                if not ends:
                    misses.append([path, kind, s["line"], s.get("end_line", 0), None])
                    continue
                end = ends.pop(0)
                if s.get("end_line", 0) == end:
                    count["agree " + kind] += 1
                else:
                    misses.append([path, kind, s["line"], s.get("end_line", 0), end])
            for (_, first), ends in theirs.items():
                misses.extend([path, "unread", first, 0, end] for end in ends)
    row = {"subject": subject, "revision": entry["revision"], "files_found": len(files), "counts": dict(sorted(count.items())), "misses": sorted(misses, key=str)}
    with open(out, "a") as f:
        f.write(json.dumps(row) + "\n")
    print(subject, row["counts"], len(misses), flush=True)
    for m in misses[:8]:
        print("  ", m)
