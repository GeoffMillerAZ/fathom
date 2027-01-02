#!/usr/bin/env python3
"""LP2-69d type half. tsc and mypy, both strict, over the committed goldens and seeded wrong documents.

usage: python3 -I types.py --repo DIR --tsc PATH --mypy PATH --bare BINARY --out FILE
"""
import argparse, copy, json, pathlib, re, shutil, subprocess, tempfile

HERE = pathlib.Path(__file__).resolve().parent
GOLDEN = "cmd/fathom-lang/testdata/golden"
SCHEMAS = "docs/schema/fathom-lang"

# Golden file to schema. A golden that no schema describes is named in NO_SCHEMA. An unlisted golden stops the run.
TABLE = {
    "align.json": "align", "annotate.jsonl": "annotate", "at.json": "at", "bisect-exported.jsonl": "bisect",
    "bisect.jsonl": "bisect", "catalog-diff.json": "catalog-diff", "check.json": "check", "cite.json": "cite",
    "claim-set-answer.json": "claim-set", "deps-go-kind-complete.json": "deps", "deps-rows.jsonl": "deps-rows",
    "deps-coverage-mixed.jsonl": "deps-rows",
    "deps-tree-companion.json": "deps-tree", "deps.json": "deps", "dialects.json": "dialects",
    "extract.json": "extract", "find.jsonl": "find", "graph-affected.json": "affected",
    "graph-closure-depskinds-import.json": "closure", "graph-closure-depth.json": "closure",
    "graph-closure-go-config.json": "closure", "graph-closure-go-packages.json": "closure-go-packages",
    "graph-closure-order.json": "closure", "graph-closure-outsidetree.json": "closure",
    "graph-closure-reverse.json": "closure", "graph-closure-rows.jsonl": "closure-rows", "graph-closure.json": "closure",
    "graph-cue-closure.json": "closure", "graph-cue-cycles.json": "cycles", "graph-cue-paths.json": "paths",
    "graph-cycles-depskinds.json": "cycles", "graph-cycles.json": "cycles", "graph-paths-depskinds.json": "paths",
    "graph-paths-none.json": "paths", "graph-paths-outsidetree.json": "paths", "graph-paths.json": "paths",
    "graph-stoppers-reverse.json": "stoppers", "graph-stoppers.json": "stoppers", "links-checkov.json": "links",
    "links-kubernetes.json": "links", "links-kustomize.json": "links", "links-ports.json": "links",
    "links.json": "links", "needs.json": "needs", "outline.json": "outline", "rows.jsonl": "rows",
    "segment.json": "segment", "window-docspan-c.json": "window", "window.json": "window",
}
NO_SCHEMA = [
    "boundaries.json", "contract-attr.json", "contract-catalog.json", "contract-type.json", "delta-markdown.json",
    "delta-parameters-script.json", "delta-parameters.json", "delta.json", "deps-declared.json",
    "facts-coverage.json", "pathfilters.json", "resources-coverage.json", "resources-kubernetes.json",
    "resources-values.json", "resources.json", "review-replacements.json", "sbom.json",
]
# Goldens pin a measured level as this placeholder. It is replaced with one level before the check.
PLACEHOLDER, LEVEL = '"<level>"', '"L1"'
# A shape golden holds type names where the document holds values, so it is no document of its schema. The output of
# the command it pins is checked in its place.
SHAPE = {"dialects.json": ["dialects"]}
WRONG_MEMBER = "unknown-member"


def type_name(schema):
    return "".join(p[:1].upper() + p[1:] for p in schema.split("-") if p)


def resolve(node, root):
    while isinstance(node, dict) and "$ref" in node:
        node = root["$defs"][node["$ref"].rsplit("/", 1)[1]]
    return node


def walk(doc, node, root, at, found):
    """Collect seeding positions in document order with sorted keys."""
    node = resolve(node, root)
    if not isinstance(node, dict):
        return
    for key in ("oneOf", "anyOf"):
        if key in node and "type" not in node:
            for branch in node[key]:
                b = resolve(branch, root)
                if isinstance(doc, dict) and set(b.get("required", [])) <= set(doc) and "properties" in b:
                    walk(doc, b, root, at, found)
                    return
            return
    if isinstance(doc, list):
        for i, v in enumerate(doc):
            if "enum" in (resolve(node.get("items"), root) or {}):
                found["enum"].append(at + [i])
            walk(v, node.get("items"), root, at + [i], found)
    elif isinstance(doc, dict):
        props = node.get("properties", {})
        for key in sorted(doc):
            if key in node.get("required", []):
                found["missing"].append(at + [key])
            child = resolve(props.get(key, node.get("additionalProperties")), root)
            if not isinstance(child, dict):
                continue
            if "enum" in child:
                found["enum"].append(at + [key])
            elif "const" not in child and "type" in child:
                found["type"].append((at + [key], child["type"]))
            walk(doc[key], child, root, at + [key], found)


def mutate(doc, path, kind, declared=None):
    out = copy.deepcopy(doc)
    parent = out
    for step in path[:-1]:
        parent = parent[step]
    if kind == "missing":
        del parent[path[-1]]
    elif kind == "enum":
        parent[path[-1]] = WRONG_MEMBER
    else:
        kinds = declared if isinstance(declared, list) else [declared]
        parent[path[-1]] = 12345 if "string" in kinds else "wrong-type"
    return out


def has_enum(node):
    if isinstance(node, dict):
        return "enum" in node or any(map(has_enum, node.values()))
    return isinstance(node, list) and any(map(has_enum, node))


def seed(doc, schema):
    """Three wrong documents, or None when the document has no position for one of them.

    A second wrong type stands in for the unknown enum member only where the schema has no enum.
    """
    found = {"missing": [], "enum": [], "type": []}
    walk(doc, schema, schema, [], found)
    if not found["type"] or not found["missing"]:
        return None
    path, declared = found["type"][0]
    out = [("wrong-type", path, mutate(doc, path, "type", declared))]
    path = found["missing"][0]
    out.append(("missing-required", path, mutate(doc, path, "missing")))
    if found["enum"]:
        out.append(("unknown-enum", found["enum"][0], mutate(doc, found["enum"][0], "enum")))
    elif not has_enum(schema) and len(found["type"]) > 1:
        path, declared = found["type"][1]
        out.append(("second-wrong-type", path, mutate(doc, path, "type", declared)))
    else:
        return None
    return out


def load(repo, name, bare):
    if name in SHAPE:
        text = subprocess.run([bare] + SHAPE[name], capture_output=True, text=True, check=True).stdout
    else:
        text = (repo / GOLDEN / name).read_text().replace(PLACEHOLDER, LEVEL)
    if name.endswith(".jsonl"):
        return [json.loads(line) for line in text.splitlines() if line]
    return [json.loads(text)]


def write_case(work, stem, schema, docs):
    name = type_name(schema)
    py = ["from schema_types import %s" % name]
    ts = ['import type { %s } from "./fathom_lang";' % name]
    for i, doc in enumerate(docs):
        py.append("d%d: %s = %r" % (i, name, doc))
        ts.append("export const d%d: %s = %s;" % (i, name, json.dumps(doc)))
    (work / (stem + ".py")).write_text("\n".join(py) + "\n")
    (work / (stem + ".ts")).write_text("\n".join(ts) + "\n")


def rejected(cmd, work, pattern):
    """The case files the checker names in an error. Any other failure stops the run."""
    run = subprocess.run(cmd, cwd=work, capture_output=True, text=True)
    names = set(re.findall(pattern, run.stdout, re.M))
    if run.returncode not in (0, 1, 2) or (run.returncode != 0 and not names):
        raise SystemExit("checker failed with exit %d: %s" % (run.returncode, (run.stdout + run.stderr)[:2000]))
    return names


def version(cmd):
    return re.search(r"\d+\.\d+\.\d+", subprocess.run([cmd, "--version"], capture_output=True, text=True).stdout).group()


def main():
    ap = argparse.ArgumentParser()
    for flag in ("--repo", "--tsc", "--mypy", "--bare", "--out"):
        ap.add_argument(flag, required=True)
    a = ap.parse_args()
    repo = pathlib.Path(a.repo).resolve()
    goldens = sorted(p.name for p in (repo / GOLDEN).glob("*.json*") if not p.name.startswith("schema-"))
    unlisted = [g for g in goldens if g not in TABLE and g not in NO_SCHEMA]
    if unlisted:
        raise SystemExit("goldens not in the table: %s" % unlisted)
    with tempfile.TemporaryDirectory() as tmp:
        work = pathlib.Path(tmp)
        for f in ("schema_types.py", "fathom_lang.d.ts"):
            shutil.copy(repo / "cmd/langdist/types" / f, work / f)
        accepted, wrong, seeded = [], [], set()
        for i, golden in enumerate(sorted(TABLE)):
            schema, docs = TABLE[golden], load(repo, golden, str(pathlib.Path(a.bare).absolute()))
            stem = "good%03d" % i
            write_case(work, stem, schema, docs)
            accepted.append({"golden": golden, "schema": schema, "documents": len(docs), "stem": stem})
            if schema in seeded:
                continue
            document = json.loads((repo / SCHEMAS / (schema + ".schema.json")).read_text())
            # The first line of a JSONL golden that has all three positions.
            cases = next(filter(None, (seed(d, document) for d in docs)), None)
            if cases is None:
                continue
            seeded.add(schema)
            for kind, path, doc in cases:
                stem = "wrong%03d" % len(wrong)
                write_case(work, stem, schema, [doc])
                wrong.append({"schema": schema, "golden": golden, "kind": kind,
                              "schema_has_enum": has_enum(document),
                              "position": "/".join(map(str, path)), "stem": stem})
        stems = [c["stem"] for c in accepted + wrong]
        py = rejected([str(pathlib.Path(a.mypy).absolute()), "--strict", "--no-incremental", "--no-error-summary"]
                      + [s + ".py" for s in stems], work, r"^((?:good|wrong)\d+)\.py:\d+: error")
        ts = rejected([str(pathlib.Path(a.tsc).absolute()), "--strict", "--noEmit", "--pretty", "false",
                       "--target", "es2022", "--module", "es2022", "--moduleResolution", "bundler"]
                      + [s + ".ts" for s in stems], work, r"^((?:good|wrong)\d+)\.ts\(\d+")
    for c in accepted:
        stem = c.pop("stem")
        c["tsc_accepts"], c["mypy_accepts"] = stem not in ts, stem not in py
    for c in wrong:
        stem = c.pop("stem")
        c["tsc_rejects"], c["mypy_rejects"] = stem in ts, stem in py
    record = {
        "typescript": version(a.tsc), "mypy": version(a.mypy),
        "schemas_accepting": len({c["schema"] for c in accepted}),
        "level_placeholder_replaced": True, "shape_goldens_read_live": sorted(SHAPE), "without_schema": sorted(set(NO_SCHEMA) & set(goldens)),
        "accepted": accepted, "wrong": wrong,
        "not_seeded": sorted({c["schema"] for c in accepted} - seeded),
    }
    pathlib.Path(a.out).write_text(json.dumps(record, indent=1, sort_keys=True) + "\n")
    print("goldens %d schemas %d tsc refused %d mypy refused %d" % (
        len(accepted), record["schemas_accepting"], sum(not c["tsc_accepts"] for c in accepted),
        sum(not c["mypy_accepts"] for c in accepted)))
    print("wrong %d schemas %d tsc rejects %d mypy rejects %d" % (
        len(wrong), len(seeded), sum(c["tsc_rejects"] for c in wrong), sum(c["mypy_rejects"] for c in wrong)))


if __name__ == "__main__":
    main()
