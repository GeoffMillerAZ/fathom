"""grade.py CORPUS FATHOM_LANG OUT: compare every GitHub Actions and Compose symbol range with oracle.rb.

CORPUS holds one checkout per entry of subjects.json, in a folder of its subject name. Every YAML file of a
checkout is read. A subject already in OUT is skipped, so a second start goes on from there.
"""
import collections, json, os, subprocess, sys

corpus, lang, out = (os.path.abspath(a) for a in sys.argv[1:4])
here = os.path.dirname(os.path.abspath(__file__))
ROOT = {"GHAWorkflow", "GHAActionDef", "ComposeFile"}
ITEM = {"GHAStep", "GHARunStep", "GHAAction", "GHAPinSHA", "GHAPinRef"}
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
        for f in names if f.endswith((".yml", ".yaml")) and os.path.isfile(os.path.join(d, f)) and not os.path.islink(os.path.join(d, f)))
    count = collections.Counter()
    misses = []
    for start in range(0, len(files), 200):
        batch = files[start:start + 200]
        read = subprocess.run([lang, "extract", "-root", root, *batch], capture_output=True, text=True).stdout
        mine = {f["path"]: f.get("result") or {} for f in json.loads(read)["files"]}
        wanted = [p for p in batch if mine.get(p, {}).get("dialect") in ("github-actions", "docker-compose") and mine[p].get("symbols")]
        ran = subprocess.run(["ruby", os.path.join(here, "oracle.rb")], cwd=root, input="".join(p + "\n" for p in wanted), capture_output=True, text=True, check=True)
        for line in ran.stdout.splitlines():
            want = json.loads(line)
            result = mine[want["path"]]
            if "error" in want:
                count["files_libyaml_refused"] += 1
                continue
            dialect = result["dialect"]
            count["files " + dialect] += 1
            for s in result["symbols"]:
                if s["kind"] in ROOT:
                    count["roots " + dialect] += 1
                    if s["line"] != want["root_start"]:
                        count["symbols " + dialect] += 1
                        misses.append([want["path"], s["kind"], "start", s["line"], want["root_start"]])
                        continue
                    count["root starts equal " + dialect] += 1
                    node = want["root"]
                else:
                    node = want["items" if s["kind"] in ITEM else "pairs"].get(str(s["line"]))
                    if node is None:
                        node = want["pairs" if s["kind"] in ITEM else "items"].get(str(s["line"]))
                count["symbols " + dialect] += 1
                if node is None:
                    count["unmatched " + s["kind"]] += 1
                    misses.append([want["path"], s["kind"], s["line"], s.get("end_line", 0), None])
                    continue
                if node[1]:
                    count["multi_line " + dialect] += 1
                if s.get("end_line", 0) == node[0]:
                    count["agree " + dialect] += 1
                else:
                    misses.append([want["path"], s["kind"], s["line"], s.get("end_line", 0), node[0]])
    row = {"subject": subject, "revision": entry["revision"], "yaml_files": len(files), "counts": dict(sorted(count.items())), "misses": sorted(misses, key=str)}
    with open(out, "a") as f:
        f.write(json.dumps(row) + "\n")
    print(subject, row["counts"], len(misses), flush=True)
    for m in misses[:6]:
        print("  ", m)
