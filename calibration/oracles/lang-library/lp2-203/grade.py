#!/usr/bin/env python3
"""Grade the names of .proto symbols against protoc descriptors (LP2-203).

usage: grade.py WORK PROTOC FATHOM_LANG [LIMIT]

The corpus, pins and sample rule are those of LP2-41, with one project it did
not hold. A declaration is a message, enum or rpc in the descriptor of a file.
It agrees when fathom-lang lists a symbol of its kind, full name without the
proto package and start line. A proto2 group is counted apart, since it is not
a symbol, and so is an extend block, which is a symbol and has no descriptor.
WORK is a temporary folder with one result file per case, so a second start
goes on from there. The report holds counts and digests only.
"""
import importlib.util
import json
import shutil
import sys
from collections import Counter
from pathlib import Path

sys.dont_write_bytecode = True  # a compiled file holds local paths


def load(row):
    spec = importlib.util.spec_from_file_location(row, Path(__file__).parent.parent / row / "grade.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


lp241, lp2188 = load("lp2-41"), load("lp2-188")
digest, run, wire = lp241.digest, lp241.run, lp2188.wire
KINDS = {"ProtoMessage": "message", "ProtoEnum": "enum", "ProtoRPC": "rpc"}
PROJECTS = {name: (repo, commit, [include]) for name, (repo, commit, include) in lp241.PROTO.items()
            if name in ("googleapis", "grpc-proto", "protobuf")}
PROJECTS["protovalidate"] = ("bufbuild/protovalidate", "4baed765070e580226a0a30bf2a357cc027dc1f7",
                             ["proto/protovalidate", "proto/protovalidate-testing"])


def declarations(fd):
    """(kind, full name, start line) of each declaration, and the group count."""
    starts = {}
    for location in wire(fd.get(9, [b""])[0]).get(1, []):
        fields = wire(location)
        path = tuple(lp2188.packed(fields.get(1, [b""])[0]))
        starts.setdefault(path, next(lp2188.packed(fields[2][0])) + 1)
    out, groups = [], 0

    def name_of(node):
        return node[1][0].decode()

    def grouped(fields):
        return {f[6][0].decode().rsplit(".", 1)[-1] for f in map(wire, fields) if f.get(5) == [lp2188.TYPE_GROUP]}

    def enums(node, scope, path, number):
        for i, e in enumerate(node.get(number, [])):
            out.append(("enum", scope + name_of(wire(e)), starts[path + (number, i)]))

    def messages(node, scope, path, number, group_names):
        nonlocal groups
        for i, raw in enumerate(node.get(number, [])):
            m = wire(raw)
            if wire(m.get(7, [b""])[0]).get(7) == [1]:  # a map entry is not written
                continue
            here, full = path + (number, i), scope + name_of(m)
            if name_of(m) in group_names:
                groups += 1
            else:
                out.append(("message", full, starts[here]))
            messages(m, full + ".", here, 3, grouped(m.get(2, []) + m.get(6, [])))
            enums(m, full + ".", here, 4)

    messages(fd, "", (), 4, grouped(fd.get(7, [])))
    enums(fd, "", (), 5)
    for i, s in enumerate(fd.get(6, [])):
        service = wire(s)
        for j, m in enumerate(service.get(2, [])):
            out.append(("rpc", name_of(service) + "." + name_of(wire(m)), starts[(6, i, 2, j)]))
    return out, groups


def case(work, protoc, tool, roots, rel, files):
    out = work / "set.bin"
    built = run(protoc, *(f"-I{r}" for r in roots), "--include_source_info", f"--descriptor_set_out={out}", rel)
    if built.returncode:
        return {"skip": "protoc refused"}
    stage = work / "stage"
    shutil.rmtree(stage, ignore_errors=True)
    stage.mkdir()
    shutil.copy(files[rel], stage / "file.proto")
    answer = json.loads(run(tool, "extract", "-root", str(stage), "file.proto").stdout)["files"][0]["result"]
    if answer.get("incomplete"):
        return {"skip": "not read whole"}
    native, groups = declarations(wire(wire(out.read_bytes())[1][0]))
    lines = files[rel].read_bytes().split(b"\n")
    ours, keys, extend_keys, extends = Counter(), Counter(), set(), 0
    for s in answer.get("symbols") or []:
        if lines[s["line"] - 1].lstrip().startswith(b"extend "):
            extends += 1
            extend_keys.add(s["key"])
            continue
        keys[s["key"]] += 1
        if s["kind"] in KINDS:
            ours[(KINDS[s["kind"]], s["name"], s["line"])] += 1
    want = Counter(native)
    agreed = want & ours
    count = Counter(native=len(native), agreed=sum(agreed.values()), extra=sum((ours - want).values()),
                    groups=groups, extends=extends, shared=sum(n for n in keys.values() if n > 1),
                    extend_shared=len(extend_keys & set(keys)))
    for key in native:
        count["native " + key[0]] += 1
    bad = [f"{k[0]} at line {k[2]}" for k in (want - agreed).elements()]
    return {"count": count, "bad": sorted(bad)}


def main():
    work = Path(sys.argv[1]).resolve()
    protoc, tool = sys.argv[2:4]
    limit = int(sys.argv[4]) if len(sys.argv) > 4 else 0
    saved = work / "cases"
    saved.mkdir(parents=True, exist_ok=True)
    roots = {}
    for name, (repo, commit, includes) in PROJECTS.items():
        sparse = "src" if name == "protobuf" else ""
        root = lp241.fetch(work, name, repo, commit, sparse)
        roots[name] = [root / i for i in includes]
    total, graded, skipped, inputs, failed = Counter(), Counter(), Counter(), {}, []
    unread = []
    for name, own in roots.items():
        search = own + roots["googleapis"]
        found = {p.relative_to(r).as_posix(): p for r in own for p in r.rglob("*.proto")}
        taken = 0
        for rel in sorted(found, key=digest):
            if taken == (limit or lp241.SAMPLE):
                break
            files = lp241.closure(rel, search)
            if files is None:
                skipped[(name, "import not in the corpus")] += 1
                unread.append((name, rel, "import not in the corpus"))
                continue
            taken += 1
            out = saved / (digest(name + "/" + rel) + ".json")
            if not out.exists():
                out.write_text(json.dumps(case(work, protoc, tool, search, rel, files)))
            result = json.loads(out.read_text())
            if "skip" in result:
                skipped[(name, result["skip"])] += 1
                unread.append((name, rel, result["skip"]))
                continue
            graded[name] += 1
            inputs.setdefault(name, []).append(digest(files[rel].read_bytes()))
            total.update(result["count"])
            if result["bad"] or result["count"]["extra"]:
                failed.append((name, out.stem, result["bad"]))
    for name, n in sorted(graded.items()):
        print(f"graded {name}: {n} files, inputs {digest(''.join(sorted(inputs[name])))}")
    for (name, why), n in sorted(skipped.items()):
        print(f"skipped {name}: {n} {why}")
    for name, rel, why in sorted(unread):
        print(f"not read {name} {rel}: {why}")
    for kind in KINDS.values():
        print(f"native {kind}: {total['native ' + kind]}")
    print(f"agreed {total['agreed']}/{total['native']} = {total['agreed'] / max(total['native'], 1):.3f}")
    print(f"symbols with no matching declaration: {total['extra']}")
    print(f"declarations on a shared key: {total['shared']}")
    print(f"groups, not symbols: {total['groups']}; extend blocks, no descriptor: {total['extends']}, "
          f"sharing a key with a declaration: {total['extend_shared']}")
    print(f"disagreeing files: {len(failed)}")
    for name, stem, bad in sorted(failed):
        print(f"  {name} {stem} {len(bad)} {bad[:3]}")


if __name__ == "__main__":
    main()
