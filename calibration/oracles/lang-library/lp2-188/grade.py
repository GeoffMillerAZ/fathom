#!/usr/bin/env python3
"""Grade .proto start and end lines against protoc descriptors (LP2-188).

usage: grade.py WORK PROTOC FATHOM_LANG

The corpus, its pins and the sample rule are those of LP2-41. A declaration is
a message, enum, service or rpc with a source location in the descriptor of the
file protoc builds with --include_source_info. It agrees when fathom-lang lists
a symbol of its kind and name with the same start and end line. A proto2 group
is counted apart, since it is not a symbol, and so is an extend block, which is
a symbol and has no descriptor. WORK is a temporary folder with one result file
per case, so a second start goes on from there. The report holds counts and
digests only.
"""
import importlib.util
import json
import shutil
import sys
from collections import Counter
from pathlib import Path

sys.dont_write_bytecode = True  # a compiled file holds local paths
spec = importlib.util.spec_from_file_location("lp241", Path(__file__).parent.parent / "lp2-41" / "grade.py")
lp241 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(lp241)
digest, run = lp241.digest, lp241.run
KINDS = {"ProtoMessage": "message", "ProtoEnum": "enum", "ProtoService": "service", "ProtoRPC": "rpc"}
TYPE_GROUP = 10


def varint(data, i):
    value = shift = 0
    while True:
        value |= (data[i] & 0x7F) << shift
        shift += 7
        i += 1
        if data[i - 1] < 0x80:
            return value, i


def wire(data):
    """The fields of one encoded message, by number."""
    out, i = {}, 0
    while i < len(data):
        key, i = varint(data, i)
        if key & 7 == 0:
            value, i = varint(data, i)
        elif key & 7 == 2:
            size, i = varint(data, i)
            value, i = data[i:i + size], i + size
        else:
            size = 8 if key & 7 == 1 else 4
            value, i = data[i:i + size], i + size
        out.setdefault(key >> 3, []).append(value)
    return out


def packed(data):
    i = 0
    while i < len(data):
        value, i = varint(data, i)
        yield value


def declarations(fd):
    """(kind, name, start line, end line) of each declaration, and the groups."""
    spans = {}
    for location in wire(fd.get(9, [b""])[0]).get(1, []):
        fields = wire(location)
        span = list(packed(fields[2][0]))
        spans.setdefault(tuple(packed(fields.get(1, [b""])[0])), (span[0] + 1, span[-2 if len(span) == 4 else 0] + 1))
    out, groups = [], 0

    def add(kind, node, path):
        out.append((kind, node[1][0].decode(), *spans[path]))

    def message(node, path):
        nonlocal groups
        nested = {wire(n)[1][0].decode(): (i, wire(n)) for i, n in enumerate(node.get(3, []))}
        grouped = set()
        for member in [wire(f) for f in node.get(2, []) + node.get(6, [])]:
            if member.get(5) == [TYPE_GROUP]:
                grouped.add(member[6][0].decode().rsplit(".", 1)[-1])
        for name, (i, child) in nested.items():
            if wire(child.get(7, [b""])[0]).get(7) == [1]:  # a map entry is not written
                continue
            if name in grouped:
                groups += 1
            else:
                add("message", child, path + (3, i))
            message(child, path + (3, i))
        enums(node, path, 4)

    def enums(node, path, number):
        for i, e in enumerate(node.get(number, [])):
            add("enum", wire(e), path + (number, i))

    extensions = [wire(f) for f in fd.get(7, [])]
    grouped = {f[6][0].decode().rsplit(".", 1)[-1] for f in extensions if f.get(5) == [TYPE_GROUP]}
    for i, m in enumerate(fd.get(4, [])):
        if wire(m)[1][0].decode() in grouped:
            groups += 1
        else:
            add("message", wire(m), (4, i))
        message(wire(m), (4, i))
    enums(fd, (), 5)
    for i, s in enumerate(fd.get(6, [])):
        service = wire(s)
        add("service", service, (6, i))
        for j, m in enumerate(service.get(2, [])):
            add("rpc", wire(m), (6, i, 2, j))
    return out, groups


def case(work, protoc, tool, roots, rel, files):
    out = work / "set.bin"
    built = run(protoc, *(f"-I{r}" for r in roots), "--include_source_info", f"--descriptor_set_out={out}", rel)
    if built.returncode:
        return {"skip": "protoc refused"}
    fd = wire(wire(out.read_bytes())[1][0])
    stage = work / "stage"
    shutil.rmtree(stage, ignore_errors=True)
    stage.mkdir()
    shutil.copy(files[rel], stage / "file.proto")
    got = run(tool, "extract", "-root", str(stage), "file.proto")
    answer = json.loads(got.stdout)
    answer = answer["files"][0]["result"]
    if answer.get("incomplete"):
        return {"skip": "not read whole"}
    native, groups = declarations(fd)
    lines = files[rel].read_bytes().split(b"\n")
    ours, extends = Counter(), 0
    for s in answer.get("symbols") or []:
        if lines[s["line"] - 1].lstrip().startswith(b"extend "):
            extends += 1
            continue
        ours[(KINDS[s["kind"]], s["name"], s["line"], s["end_line"])] += 1
    want = Counter(native)
    agreed = want & ours
    count = Counter(native=len(native), agreed=sum(agreed.values()), extra=sum((ours - want).values()),
                    groups=groups, extends=extends)
    for key, n in want.items():
        count["native " + key[0]] += n
    bad = [f"{k[0]} at line {k[2]}" for k in (want - agreed).elements()]
    return {"count": count, "bad": sorted(bad)}


def main():
    work = Path(sys.argv[1]).resolve()
    protoc, tool = sys.argv[2:4]
    saved = work / "cases"
    saved.mkdir(parents=True, exist_ok=True)
    roots = {name: lp241.fetch(work, name, repo, commit, include if include != "." else "") / include
             for name, (repo, commit, include) in lp241.PROTO.items()}
    total, graded, skipped, inputs, failed = Counter(), Counter(), Counter(), {}, []
    limit = int(sys.argv[4]) if len(sys.argv) > 4 else 0
    done = 0
    for name, root in roots.items():
        taken = 0
        for rel in sorted((p.relative_to(root).as_posix() for p in root.rglob("*.proto")), key=digest):
            if taken == (limit or lp241.SAMPLE):
                break
            files = lp241.closure(rel, [root, roots["googleapis"]])
            if files is None:
                skipped[(name, "import not in the corpus")] += 1
                continue
            taken += 1
            out = saved / (digest(name + "/" + rel) + ".json")
            if not out.exists():
                out.write_text(json.dumps(case(work, protoc, tool, [root, roots["googleapis"]], rel, files)))
            result = json.loads(out.read_text())
            done += 1
            if "skip" in result:
                skipped[(name, result["skip"])] += 1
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
    for kind in KINDS.values():
        print(f"native {kind}: {total['native ' + kind]}")
    print(f"agreed {total['agreed']}/{total['native']} = {total['agreed'] / max(total['native'], 1):.3f}")
    print(f"symbols with no matching declaration: {total['extra']}")
    print(f"groups, not symbols: {total['groups']}; extend blocks, no descriptor: {total['extends']}")
    print(f"disagreeing files: {len(failed)}")
    for name, stem, bad in sorted(failed):
        print(f"  {name} {stem} {len(bad)} {bad[:3]}")


if __name__ == "__main__":
    main()
