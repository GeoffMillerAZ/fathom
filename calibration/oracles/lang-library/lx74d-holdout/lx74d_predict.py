"""The native LX-74d delta document: what P1 to P6 say the product emits.

Every value here comes from the native side (lx74d-native.cjs) and the bytes.
Names and paths are the public names the reader reports (D4): credentials
withheld, the ssh `git` account and digest images kept (`scrubbed`).
"""
import collections
import importlib.util
from pathlib import Path

HERE = Path(__file__).resolve().parent
_SPEC = importlib.util.spec_from_file_location("lx74d_count", HERE / "lx74d-count.py")
COUNT = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(COUNT)
scrubbed, m8, public_name, public_path = COUNT.scrubbed, COUNT.m8, COUNT.public_name, COUNT.public_path


def record(row, owner):
    """The before or after symbol record, projected to what the native side knows."""
    return {"name": public_name(row), "package": owner, "kind": "DocChunk", "signature": f"h{row['level']}",
            "line": row["start"], "end_line": row["end"], "start_byte": row["spanStart"], "end_byte": row["spanEnd"]}


def product_record(symbol):
    node = symbol.get("node") or {}
    return {"name": symbol.get("name"), "package": symbol.get("package"), "kind": symbol.get("kind"),
            "signature": symbol.get("signature"), "line": symbol.get("line"), "end_line": symbol.get("end_line"),
            "start_byte": node.get("start_byte"), "end_byte": node.get("end_byte")}


def project(entry):
    """A product entry projected for comparison: kind, full identity, both records."""
    out = {"kind": entry["kind"], "identity": dict(entry["identity"])}
    for side in ("before", "after"):
        if entry.get(side):
            out[side] = product_record(entry[side])
    return out


def path_order(path):
    # Go sorts an absent path first, then element by element (byte order).
    return (0, ()) if path is None else (1, tuple(p.encode() for p in path))


def entry_order(entry):
    identity = entry["identity"]
    return (identity["dialect"].encode(), identity["kind"].encode(), identity["name"].encode(),
            identity["owner"].encode(), identity["occurrence"], path_order(identity.get("heading_path")))


def ancestors_pair(z, w):
    if len(z["ancestors"]) != len(w["ancestors"]):
        return False
    return all(m8(a, b) for a, b in zip(z["ancestors"], w["ancestors"]))


def predict(path, sides):
    """The expected document and the path-tier outcomes, or None for a skipped side.

    A skipped side is handled as on main (P6), and the native side has no
    document for it; the replay grades those revisions by main's bytes."""
    if any(side["present"] and side["skip"] for side in sides):
        return None
    owner = Path(path).stem
    doc = {"entries": [], "residuals": [{"record": "<document>", "reason": "outside-exact-scope",
                                         "before": int(sides[0]["present"]), "after": int(sides[1]["present"])}]}
    counts = collections.Counter()
    outcomes = []
    if not all(side["usable"] for side in sides if side["present"]):
        counts["no-fingerprint", 0] = len(sides[0]["sections"])
        counts["no-fingerprint", 1] = len(sides[1]["sections"])
        tier = tier_names(sides)
        for name in tier:
            outcomes.append(("unusable-side-members", name, None))
    else:
        old, new = (COUNT.groups(side["sections"], public_name) for side in sides)
        path_usable = all(side["pathUsable"] for side in sides if side["present"])
        for name in sorted(old.keys() | new.keys()):
            xs, ys = old.get(name, []), new.get(name, [])
            identity = {"dialect": "markdown", "kind": "DocChunk", "name": name, "owner": owner, "occurrence": 1}
            if len(xs) < 2 and len(ys) < 2:
                emit(doc, counts, identity, xs[0] if xs else None, ys[0] if ys else None, owner, None)
                continue
            if not path_usable:
                counts["unknown-identity", 0] += len(xs)
                counts["unknown-identity", 1] += len(ys)
                outcomes.append(("unknown-identity-tiling", name, None))
                continue
            xp, yp = COUNT.groups(xs, COUNT.pathkey), COUNT.groups(ys, COUNT.pathkey)
            for key in sorted(xp.keys() | yp.keys()):
                x, y = xp.get(key, []), yp.get(key, [])
                path_identity = dict(identity, heading_path=list(key))
                if len(x) > 1 or len(y) > 1:
                    counts["unknown-occurrence", 0] += len(x)
                    counts["unknown-occurrence", 1] += len(y)
                    outcomes.append(("unknown-occurrence", name, list(key)))
                    continue
                z, w = (x[0] if x else None), (y[0] if y else None)
                if z and w and not ancestors_pair(z, w):
                    counts["unknown-identity", 0] += 1
                    counts["unknown-identity", 1] += 1
                    outcomes.append(("unknown-identity-ancestor", name, list(key)))
                    continue
                label = emit(doc, counts, path_identity, z, w, owner, "path")
                outcomes.append((label, name, list(key)))
    for reason in sorted({reason for reason, _ in counts}):
        before, after = counts[reason, 0], counts[reason, 1]
        if before or after:
            doc["residuals"].append({"record": "symbol", "reason": reason, "before": before, "after": after})
    doc["entries"].sort(key=entry_order)
    return doc, outcomes


def emit(doc, counts, identity, a, b, owner, tier):
    """Compare one occurrence pair under M5 and M8; return the outcome label."""
    if a and b:
        if not m8(a, b):
            counts["unknown-identity", 0] += 1
            counts["unknown-identity", 1] += 1
            return "unknown-identity-section"
        level, body = a["level"] != b["level"], a["body"] != b["body"]
        if not (level or body):
            return "clean-pair"
        kind, label = "changed", "changed:" + ("both" if level and body else "level" if level else "body")
    else:
        kind = label = "added" if b else "removed"
    item = {"kind": kind, "identity": identity}
    for side, row in (("before", a), ("after", b)):
        if row:
            item[side] = record(row, owner)
    doc["entries"].append(item)
    return label


def tier_names(sides):
    old, new = (COUNT.groups(side["sections"], public_name) for side in sides)
    return sorted(n for n in old.keys() | new.keys() if len(old.get(n, [])) >= 2 or len(new.get(n, [])) >= 2)
