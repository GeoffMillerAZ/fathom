"""grade.py CORPUS FATHOM_LANG OUT: compare every Kubernetes resource, container and fact key range with oracle.rb.

CORPUS holds one checkout per entry of subjects.json, in a folder of its subject name. Every .yml and .yaml file
of a checkout is read, and those the kubernetes dialect answers are graded. A symbol agrees when libyaml has an
matching node with the same first and last lines. Facts use the field path and key alone. A subject already in OUT is skipped.
"""
import collections, json, os, subprocess, sys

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
        for f in names if f.endswith((".yml", ".yaml"))
        and os.path.isfile(os.path.join(d, f)) and not os.path.islink(os.path.join(d, f)))
    count = collections.Counter()
    misses = []
    for start in range(0, len(files), 100):
        batch = files[start:start + 100]
        read = subprocess.run([lang, "extract", "-root", root, *batch], capture_output=True, text=True).stdout
        mine = {f["path"]: f.get("result") or {} for f in json.loads(read)["files"]}
        count["files_without_answer"] += sum(1 for p in batch if p not in mine)
        wanted = [p for p in batch if mine.get(p, {}).get("dialect") == "kubernetes"]
        ran = subprocess.run(["ruby", os.path.join(here, "oracle.rb")], cwd=root, input="".join(p + "\n" for p in wanted),
                             capture_output=True, text=True, check=True)
        for line in ran.stdout.splitlines():
            want = json.loads(line)
            symbols = mine[want["path"]].get("symbols") or []
            if "error" in want:
                count["files_libyaml_refused"] += 1
                count["symbols_in_refused_files"] += len(symbols)
                count.update("refused " + s["kind"] for s in symbols)
                continue
            count["files"] += 1
            left = {"K8sWorkload": want["documents"] + want["items"], "K8sContainer": want["containers"]}
            for s in symbols:
                kind, got = s["kind"], [s["line"], s.get("end_line", 0)]
                if kind == "K8sFact":
                    key = s["name"].partition("#")[2]
                    ranges = want["facts"].get(key, [])
                elif kind in left:
                    ranges = left[kind]
                else:
                    count["other " + kind] += 1
                    count["other_symbols"] += 1
                    count["other_without_range"] += got[1] < got[0]
                    continue
                count["symbols " + kind] += 1
                if got in ranges:
                    count["agree " + kind] += 1
                    ranges.remove(got)
                else:
                    near = [r for r in ranges if r[0] == got[0] or r[1] == got[1]]
                    misses.append([want["path"], kind, got, near[:1]])
    row = {"subject": subject, "revision": entry["revision"], "files_read": len(files), "counts": dict(sorted(count.items())),
           "misses": sorted(misses, key=str)}
    with open(out, "a") as f:
        f.write(json.dumps(row) + "\n")
    print(subject, row["counts"], len(misses), flush=True)
    for m in misses[:8]:
        print("  ", m)
