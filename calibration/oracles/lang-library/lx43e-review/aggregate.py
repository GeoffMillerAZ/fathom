#!/usr/bin/env python3
"""LX-43e: read N43e-B1 (JavaScript), N43e-B2, N43e-B3 and F213-R6 c from compare.py's results and count.py's
sealed members. Usage: aggregate.py RESULTS.jsonl MEMBERS.jsonl"""
import collections, json, sys
results = [json.loads(l) for l in open(sys.argv[1])]
members = [json.loads(l) for l in open(sys.argv[2])]
out = collections.OrderedDict()
pairs = [r for r in results if r.get("label", "").startswith(("pool\t", "corpus\t"))]
native = [r for r in results if r.get("label") == "corpus-native"]
out["corpus_native_disagreements_with_receipt"] = native[0]["disagreements_with_receipt"] if native else None
pool = [r for r in pairs if r["label"].startswith("pool\t")]
corpus = [r for r in pairs if r["label"].startswith("corpus\t")]
out["pairs"] = dict(pool=len(pool), corpus=collections.Counter(r["label"].split("\t")[1] for r in corpus))
diff = [r["label"] for r in pairs if not r["equal"]]
out["B2_differences"] = len(diff)
out["B2_difference_labels"] = diff[:50]
out["B2_listed_entries"] = sum(len(r["review_syntax"]) for r in pairs)
ef = collections.Counter(); efp = collections.Counter()
for r in pairs:
    for d, n in r["error_files"].items():
        ef[d] += n
        if r["label"].startswith("pool\t"):
            efp[d] += n
ds = collections.Counter(); dsp = collections.Counter()
for r in pairs:
    for d, k in r["decided_sides"].items():
        ds[d] += k
        if r["label"].startswith("pool\t"):
            dsp[d] += k
out["B2_decided_sides_per_dialect"] = dict(ds)
out["B2_decided_sides_pool_alone"] = dict(dsp)
out["B2_error_files_per_dialect"] = dict(ef)
out["B2_error_files_pool_alone"] = dict(efp)
out["B2_left_out_by_reason"] = dict(collections.Counter(x["reason"] for r in pairs for x in r["left_out"]))
out["B2_left_out_that_would_list"] = sum(1 for r in pairs for x in r["left_out"] if x["would_list"])
out["syntax_failures"] = sum(len(r["syntax_failures"]) for r in pairs)
out["D8_violations"] = sum(1 for r in pairs if r["new_syntax_error"] != ("yes" if r["review_syntax"] else "unknown"))
out["limits_hit_pairs"] = sum(1 for r in pairs if r["limits_hit"])
# B1: no member listed.
by_corpus = {tuple(r["label"].split("\t")[1:]): r for r in corpus}
by_pool = {}
pool_pairs_seen = set()
for r in pool:
    _, n, repo, old, new = r["label"].split("\t")
    pool_pairs_seen.add((repo, old, new))
    for e in r["review_syntax"]:
        by_pool[(repo, old, new, e["path"])] = e
fy = collections.Counter(); seen = collections.Counter(); fyl = []
for m in members:
    if m["source"] == "corpus":
        r = by_corpus.get(tuple(m["new"]))
        if r is None:
            continue
        seen[(m["dialect"], "corpus")] += 1
        if r["review_syntax"]:
            fy[(m["dialect"], "corpus")] += 1; fyl.append(m)
    else:
        if (m["repo"], m["old"], m["new"]) not in pool_pairs_seen:
            continue
        seen[(m["dialect"], "pool")] += 1
        if (m["repo"], m["old"], m["new"], m["path"]) in by_pool:
            fy[(m["dialect"], "pool")] += 1; fyl.append(m)
out["B1_members_reviewed"] = {f"{d}/{s}": n for (d, s), n in sorted(seen.items())}
out["B1_false_yes"] = {f"{d}/{s}": fy[(d, s)] for (d, s) in sorted(seen)}
out["B1_false_yes_cases"] = fyl[:30]
# B3: corpus pairs whose new side the native tool rejects: share listed per dialect.
b3 = collections.defaultdict(lambda: [0, 0])
for r in corpus:
    if r["native_new"] is False:
        d = r["label"].split("\t")[1]
        b3[d][1] += 1
        b3[d][0] += bool(r["review_syntax"])
out["B3_rejected_mutant_pairs_listed"] = {d: f"{a} of {b}" for d, (a, b) in sorted(b3.items())}
old_native = collections.Counter()
for r in pool:
    for path, v in r.get("listed_old_native", {}).items():
        old_native[{True: "old side accepted", False: "old side rejected", None: "old side ungraded"}[v]] += 1
out["B3_pool_listed_old_native"] = dict(old_native)
out["B3_pool_listed_added"] = sum(1 for r in pool for e in r["review_syntax"] if e["case"] == "added")
# R6 c: Go listed files whose new side go/parser accepts.
go_corpus = sum(1 for r in corpus if r["label"].split("\t")[1] == "go" and r["review_syntax"] and r["native_new"] is True)
go_pool = sum(1 for r in pool for v in r.get("listed_go_new_native", {}).values() if v is not False)
out["R6c_go_listed_new_native_accepts"] = dict(corpus=go_corpus, pool=go_pool,
    go_listed=dict(corpus=sum(1 for r in corpus if r["label"].split("\t")[1] == "go" and r["review_syntax"]),
                   pool=sum(len(r.get("listed_go_new_native", {})) for r in pool)))
print(json.dumps(out, indent=2, default=str))
