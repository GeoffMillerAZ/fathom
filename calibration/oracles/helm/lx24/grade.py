"""LX-24. Replay the public LP2-165 pins. See lx-24-helm.md for the five binary and directory arguments."""
from collections import Counter
from pathlib import Path
import hashlib
import json
import subprocess
import sys
import tempfile

import yaml

PINS = Path(__file__).resolve().parents[2] / "lang-library/lp2-165/subjects.json"


def run(root, *args):
    return subprocess.check_output(args, cwd=root)


def selection(root, revision):
    assert run(root, "git", "rev-parse", "HEAD").decode().strip() == revision
    siblings, charts, templates = [], [], []
    for record in run(root, "git", "ls-tree", "-rz", "HEAD").split(b"\0"):
        if not record:
            continue
        meta, name = record.split(b"\t", 1)
        rel = name.decode()
        assert "\n" not in rel
        siblings.append(rel)
        path = Path(rel)
        if not meta.startswith(b"100"):
            continue
        if path.name == "Chart.yaml":
            charts.append(rel)
        elif "templates" in path.parts[:-1] and path.suffix in (".yml", ".yaml", ".tpl"):
            templates.append(rel)
        else:
            continue
        src = root / path
        assert src.is_file() and not src.is_symlink()
        data = src.read_bytes()
        blob = b"blob %d\0" % len(data) + data
        assert hashlib.sha1(blob).hexdigest() == meta.split()[2].decode(), rel
    assert charts and templates
    return siblings, charts, templates


def mapping(node):
    assert isinstance(node, yaml.MappingNode)
    pairs = {k.value: v for k, v in node.value}
    assert len(pairs) == len(node.value)
    return pairs


def inputs(root, charts, cli, loader, work):
    # The inventory sees exactly the chart metadata that Helm loaded.
    only = work / "charts"
    for rel in charts:
        dest = only / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes((root / rel).read_bytes())
    native = [json.loads(row) for row in run(only, loader, *charts).splitlines()]
    assert [r["Path"] for r in native] == charts
    inv = json.loads(run(only, cli, "inventory", "-root", only))
    assert not inv["skipped"] and inv["files_read"] == len(charts)
    expected = []
    counts = Counter(charts=len(charts))
    for row in native:
        path = row["Path"]
        assert not row["Refused"], path
        doc = mapping(yaml.compose((only / path).read_bytes(), Loader=yaml.CSafeLoader))
        items = doc["dependencies"].value if "dependencies" in doc else []
        deps = row["Dependencies"] or []
        assert len(items) == len(deps)
        for index, (dep, item) in enumerate(zip(deps, items)):
            counts[dep["Site"]] += 1
            if dep["Site"] != "remote":
                continue
            fields = mapping(item)
            key = "version" if "version" in fields else "name"
            fact = "input.constraint" if key == "version" else "helm.dependency.input"
            source = dict(path=path, entity=f"dependencies[{index}]", fact=fact,
                          line=fields[key].start_mark.line + 1)
            entry = dict(kind="helm-chart", reference=dep["Name"], pin_class="unknown", source=source)
            if dep["Version"]:
                entry.update(constraint=dep["Version"], pin_class="constraint")
            expected.append(entry)
    def bag(rows):
        return Counter(json.dumps(row, sort_keys=True) for row in rows)
    assert bag(expected) == bag(inv["inputs"])
    counts["matched"] = len(expected)
    return counts


def extract(cli, root, listing, batch):
    result = json.loads(run(root, cli, "extract", "-root", root, "-siblings", listing, "--", *batch))
    files = result["files"]
    assert sorted(f["path"] for f in files) == sorted(batch) and not any(f["error"] for f in files)
    return {f["path"]: f["result"] for f in files}


def calls(root, listing, paths, before, after, oracle):
    result = json.loads(run(root, oracle, "-subject", root))
    expected = Counter((d["path"], d["name"], d["line"]) for d in result["definitions"]
                       if d["kind"] == "macro_ref")
    got = Counter()
    generated = set()
    counts = Counter(paths=len(paths))
    for start in range(0, len(paths), 60):
        batch = paths[start:start + 60]
        old = extract(before, root, listing, batch)
        for rel, new in extract(after, root, listing, batch).items():
            prior = old[rel]
            for field in ("dialect", "skipped", "symbols", "facts", "language", "level"):
                assert new[field] == prior[field], (rel, field)
            assert not prior["references"] and not prior["unresolved"]
            if new["dialect"] != "helm":
                assert new == prior and new["skipped"] == "generated"
                generated.add(rel)
                counts["generated"] += 1
                continue
            lines = (root / rel).read_text().split("\n")
            counts["helm"] += 1
            counts["incomplete"] += int(new["incomplete"])
            counts["parse_refused"] += int(any("template syntax error" in n for n in new["notes"]))
            counts["symbols"] += len(new["symbols"])
            counts["with_calls"] += int(bool(new["references"]))
            for u in new["unresolved"]:
                assert u["reason"] == "needs-render" and u["line"] > 0 and not u["raw"]
                counts["dynamic"] += 1
            for ref in new["references"]:
                assert ref["strategy"] == "template-name" and not ref["to_key"] and ref["line"] > 0
                assert ref["edge"] in ("include", "template")
                text = lines[ref["line"] - 1]
                name = ref["to"]
                assert json.dumps(name, ensure_ascii=False) in text or f"`{name}`" in text, (rel, ref["line"])
                counts[ref["edge"]] += 1
                got[rel, ref["to"], ref["line"]] += 1
    # Only compare the declared population, retaining every repeated occurrence.
    admitted = set(paths) - generated
    excluded = Counter(k[0] for k in expected.elements() if k[0] in generated)
    counts["generated_sites"] = excluded.total()
    wanted = Counter({k: v for k, v in expected.items() if k[0] in admitted})
    counts.update(native=wanted.total(), emitted=got.total(), matched=(got & wanted).total())
    return dict(counts=counts, excluded=excluded, missing=sorted((wanted - got).elements()),
                extra=sorted((got - wanted).elements()))


def main(corpus, before, after, oracle, loader):
    bad = False
    for pin in json.loads(PINS.read_text()):
        root = corpus / pin["subject"]
        siblings, charts, paths = selection(root, pin["revision"])
        with tempfile.TemporaryDirectory() as temp:
            work = Path(temp)
            listing = work / "siblings"
            listing.write_text("".join(rel + "\n" for rel in siblings))
            chart_counts = inputs(root, charts, after, loader, work)
            sites = calls(root, listing, paths, before, after, oracle)
            scope = hashlib.sha256(listing.read_bytes()).hexdigest()
            print(json.dumps(dict(subject=pin["subject"], revision=pin["revision"], siblings_sha256=scope,
                                  inputs=chart_counts, calls=sites), sort_keys=True), flush=True)
            bad |= bool(sites["missing"] or sites["extra"])
    if bad:
        raise SystemExit(1)


if __name__ == "__main__":
    main(*(Path(p).resolve() for p in sys.argv[1:]))
