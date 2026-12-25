# python3 -I kinds.py DIALECTS_DIR: the table of symbol kind to YAML path, from the dialect documents.
import json, sys
out = {}
for d in "cloudformation gitlab-ci openapi ansible kyverno gatekeeper argo flux crossplane prometheus alertmanager otel-collector envoy traefik".split():
    base = sys.argv[1] + "/" + d
    spec = json.load(open(base + "/dialect.json"))
    table = {}
    for e in json.load(open(base + "/doc.json"))["entities"]:
        kind = e.get("source_kind") or spec["kinds"][e["kind"]]["source_kind"]
        sel = e.get("select", "$")
        if sel not in table.setdefault(kind, []):
            table[kind].append(sel)
    out[d] = table
print(json.dumps(out, indent=1, sort_keys=True))
