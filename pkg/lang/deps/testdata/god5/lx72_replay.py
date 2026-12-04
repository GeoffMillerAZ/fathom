"""Compare exact SDK reader output before and after the LX-72 workspace change."""

from collections import Counter
import argparse
import json
from pathlib import Path

from lx72_native import site_key
from native import cov_go


def indexed_edges(file):
    edges = set(map(cov_go.encoded, file.get("edges", [])))
    if len(edges) != len(file.get("edges", [])):
        raise ValueError("SDK output repeats an edge")
    return edges


def compare_workspace(before, after, modeled, independently_graded):
    counts = Counter()
    for old, new in zip(before, after):
        if old["path"] != new["path"]:
            raise ValueError("SDK replay selected a different file")
        old_edges, new_edges = indexed_edges(old), indexed_edges(new)
        if old_edges - new_edges:
            raise ValueError("workspace recognition dropped an existing edge")
        bound_sites = set()
        for edge in map(json.loads, new_edges - old_edges):
            if edge["kind"] == "config-ref" and edge["resolution"] == "file" and Path(edge["to"]).name == "go.mod":
                counts["ManifestReferencesAdded"] += 1
                continue
            if (edge["kind"], edge["resolution"], edge["provenance"]) != ("import", "directory", "builtin"):
                raise ValueError("workspace recognition emitted an unrelated edge")
            key = (new["path"], edge["line"], edge["raw"])
            if key not in modeled or modeled[key] != edge["to"]:
                raise ValueError("workspace reader emitted an unmeasured or different target")
            bound_sites.add((edge["line"], edge["raw"]))
            counts["NewBindings"] += 1
            counts["GradedBindings" if key in independently_graded else "UngradedBindings"] += 1
        old_unknowns = set(map(cov_go.encoded, old.get("unknowns", [])))
        new_unknowns = set(map(cov_go.encoded, new.get("unknowns", [])))
        if new_unknowns - old_unknowns:
            raise ValueError("workspace recognition added an unrelated unknown")
        for unknown in map(json.loads, old_unknowns - new_unknowns):
            code, raw, line = unknown["code"], unknown.get("raw", ""), unknown.get("line", 0)
            if code == "unsupported-construct" and line == 0 and Path(raw).name == "go.work":
                counts["WorkspaceUnknownsDischarged"] += 1
            elif code != "unresolved-alias" or (line, raw) not in bound_sites:
                raise ValueError("workspace recognition dropped an unrelated unknown")
        counts["BeforeComplete"] += old["complete"]
        counts["AfterComplete"] += new["complete"]
        counts["LostComplete"] += old["complete"] and not new["complete"]
    return dict(sorted(counts.items()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("campaign", type=Path)
    args = parser.parse_args()
    root = args.campaign
    pinned = {"cobra": 36, "cli": 737, "prometheus": 618, "caddy": 389}
    for subject, count in pinned.items():
        before = (root / "before" / f"{subject}.json").read_bytes()
        after = (root / "after" / f"{subject}.json").read_bytes()
        if before != after or len(json.loads(before)) != count:
            raise ValueError(f"SDK output changed outside the workspace: {subject}")
    sites = json.loads((root / "sites.json").read_text())
    modeled = {site_key(site): site["Target"] for site in sites}
    graded = set()
    for mode in ("0", "1"):
        rows = json.loads((root / f"outcomes-cgo{mode}.json").read_text())
        for site, result, _ in rows:
            if result == "disagree":
                raise ValueError("F78 workspace comparison contains a disagreement")
            if result == "agree":
                graded.add(site_key(site))
    before = json.loads((root / "before" / "etcd.json").read_bytes())
    after = json.loads((root / "after" / "etcd.json").read_bytes())
    if len(before) != 1100 or len(after) != 1100:
        raise ValueError("SDK replay changed the frozen workspace population")
    workspace = compare_workspace(before, after, modeled, graded)
    summary = {"ByteIdenticalWithoutWorkspace": pinned, "Workspace": workspace, "WrongBindings": 0}
    (root / "build-aggregate.json").write_bytes(cov_go.encoded(summary))
    print(json.dumps(summary, sort_keys=True))
    print(f"LX-72 development build aggregate SHA-256 {cov_go.digest(summary)}.")


if __name__ == "__main__":
    main()
