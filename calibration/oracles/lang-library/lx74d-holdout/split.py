"""T106-R10 c, development only: per-subject natural clean-pair and R4 j cases,
and usable repeat endpoints capped at 200 per file revision. Native side only."""
import collections, importlib.util, json, sys
from pathlib import Path
H = Path(sys.argv[1]); sel, node, oracle = sys.argv[2:5]
sys.path.insert(0, str(H))
spec = importlib.util.spec_from_file_location("ev", H / "lx74d-evidence.py"); EV = importlib.util.module_from_spec(spec); spec.loader.exec_module(EV)
P, COUNT = EV.P, EV.COUNT
plan = json.loads(Path(sel).read_bytes())
stream = COUNT.Stream([node, str(H / "lx74d-native.cjs"), oracle])
J = ("added", "removed", "changed:body", "unknown-occurrence")
out = {}
tot = collections.Counter()
for subject in plan["selection"]:
    blobs = COUNT.Stream(["git", "-C", subject["root"], "cat-file", "--batch"])
    c = collections.Counter()
    for site in subject["files"]:
        raw = [blobs.blob(site[k]) for k in ("before", "after")]
        sides = [COUNT.snapshot(stream, site["path"], x) for x in raw]
        found = EV.labels(sides, P.predict(site["path"], sides))
        c["revisions"] += 1
        c["clean-pair"] += "clean-pair" in found
        for k in J:
            c[k] += k in found
        c["j"] += sum(k in found for k in J)
        g = [COUNT.groups(s["sections"], lambda x: x["name"]) for s in sides]
        names = {n for n in g[0].keys() | g[1].keys() if len(g[0].get(n, [])) >= 2 or len(g[1].get(n, [])) >= 2}
        n1 = sum(len(x.get(n, [])) for x in g for n in names) if all(s["usable"] for s in sides) else 0
        c["n1_usable"] += n1
        c["n1_usable_cap200"] += min(n1, 200)
        c["revisions_over_200"] += n1 > 200
    blobs.close()
    out[subject["name"]] = dict(sorted(c.items()))
    tot.update(c)
stream.close()
out["pooled"] = dict(sorted(tot.items()))
out["k_floor"] = min(1000, tot["n1_usable_cap200"] // 5)
print(json.dumps(out, indent=1, sort_keys=True))
