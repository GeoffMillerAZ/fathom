#!/usr/bin/env python3
"""Grade the IDL surface family against buf and oasdiff (LP2-41).

usage: grade.py WORK BUF OASDIFF DUMP

WORK is a temporary folder. It receives the corpus at the pins below and one
result file per case, so a second start goes on from there. The report holds
counts and digests only. Failing cases are named by the digest of their path.
"""
import hashlib
import json
import re
import shutil
import subprocess
import sys
from collections import Counter
from pathlib import Path

PROTO = {  # name: (repository, commit, include root)
    "googleapis": ("googleapis/googleapis", "172e6463a2dfae51c381cbeff940454b04f62bff", "."),
    "grpc-proto": ("grpc/grpc-proto", "a0515b76877ff1298b0f430198043705a216541d", "."),
    "protobuf": ("protocolbuffers/protobuf", "b79e03025205c47871f021088bc632c70af9512c", "src"),
    # Added for LP2-140 and pinned before its run.
    "opentelemetry": ("open-telemetry/opentelemetry-proto", "0373fe874d44dc914aff4d7e9bc1e064d4a10a50", "."),
    "temporal": ("temporalio/api", "13ddbfdd06c1d987be9e07c2820150f6500b5655", "."),
}
# The files LP2-41 found refused, under src/google/protobuf of the protobuf project.
REFUSED = """cpp_file_options edition_unittest json_enumvalue_options late_loaded_option_user sample_messages_edition
unittest_legacy_features unittest_no_field_presence unittest_no_package unittest_string_type unittest""".split()
OPENAPI = {  # name: (repository, commit, sparse folder, spec pattern)
    "github": ("github/rest-api-description", "969698b2f8d0d511d3ed208a3868d0772d4f5df6",
               "descriptions/api.github.com", r"descriptions/api\.github\.com/api\.github\.com\.json"),
    "stripe": ("stripe/openapi", "2b75040c793dde22a3382eed6054a4bdbcf6e028", "latest",
               r"latest/openapi\.spec3\.yaml"),  # the JSON copy is one line, too slow to decode
    "digitalocean": ("digitalocean/openapi", "535aaebf08336e80169b17e3719e351cc82e1f02", "specification",
                     r"specification/DigitalOcean-public\.v2\.yaml"),
    "kubernetes": ("kubernetes/kubernetes", "99bf58449c7bc01d5de02b645c60b9f9ab7c2a98", "api/openapi-spec/v3",
                   r"api/openapi-spec/v3/.*\.json"),
    "learn": ("OAI/learn.openapis.org", "e2a7747e4483544babff9210c1ac98e8ff667fae", "examples",
              r"examples/v3\.[01]/.*\.(json|yaml)"),
}
SAMPLE = 150  # files per project, the lowest sha256 of the path first


def digest(data):
    return hashlib.sha256(data if isinstance(data, bytes) else data.encode()).hexdigest()[:12]


def run(*args):
    return subprocess.run(args, capture_output=True, timeout=120, check=False)


def fetch(work, name, repo, commit, sparse):
    root = work / "corpus" / name
    if (root / ".done").exists():
        return root
    shutil.rmtree(root, ignore_errors=True)
    root.mkdir(parents=True)
    git = ["git", "-C", str(root)]
    steps = [["init", "-q"], ["remote", "add", "origin", "https://github.com/" + repo]]
    if sparse:
        steps.append(["sparse-checkout", "set", sparse])
    steps += [["fetch", "-q", "--depth", "1", "--filter=blob:none", "origin", commit],
              ["checkout", "-q", "FETCH_HEAD"]]
    for step in steps:
        subprocess.run(git + step, check=True, timeout=600)
    (root / ".done").touch()
    return root


def closure(start, roots):
    """The files start imports, found under roots; None when one is missing."""
    seen, todo = {}, [start]
    while todo:
        rel = todo.pop()
        if rel in seen:
            continue
        found = next((r / rel for r in roots if (r / rel).is_file()), None)
        if found is None:
            if rel.startswith("google/protobuf/"):
                continue  # buf carries the well-known types
            return None
        seen[rel] = found
        todo += re.findall(r'^\s*import\s+(?:public\s+|weak\s+|option\s+)?"([^"]+)"',
                           found.read_text(errors="replace"), re.M)
    return seen


def native_proto(fd):
    out = {}

    def message(m, prefix):
        if m.get("options", {}).get("mapEntry"):
            return
        name = prefix + m["name"]
        out[("type", name, "")] = "message"
        for f in m.get("field", []):
            opts = f.get("options", {}).get("features", {})
            required = f.get("label") == "LABEL_REQUIRED" or opts.get("fieldPresence") == "LEGACY_REQUIRED"
            out[("field", name, f["name"])] = "required" if required else "optional"
        for n in m.get("nestedType", []):
            message(n, name + ".")
        for e in m.get("enumType", []):
            out[("type", name + "." + e["name"], "")] = "enum"

    for m in fd.get("messageType", []):
        message(m, "")
    for e in fd.get("enumType", []):
        out[("type", e["name"], "")] = "enum"
    for s in fd.get("service", []):
        out[("type", s["name"], "")] = "service"
        for r in s.get("method", []):
            out[("operation", s["name"] + "." + r["name"], "")] = "declared"
    return out


def native_openapi(added, stubbed):
    out = {}
    for name in added.get("components", {}).get("schemas", {}).get("added", []):
        out[("type", name, "")] = "schema"
    for section in ("paths", "webhooks"):
        for route, item in stubbed.get(section, {}).get("modified", {}).items():
            for method in item.get("operations", {}).get("added", []):
                out[("operation", method + " " + route, "")] = "declared"
    for name, diff in stubbed.get("components", {}).get("schemas", {}).get("modified", {}).items():
        required = set(diff.get("required", {}).get("added", []))
        for field in diff.get("properties", {}).get("added", []):
            out[("field", name, field)] = "required" if field in required else "optional"
    return out


def covered(key, unread):
    kind, entity, _ = key
    owners = {entity}
    if kind == "operation":
        # an rpc is covered on its service, an operation on its path or section
        owners |= {entity.split(" ", 1)[-1], entity.rsplit(".", 1)[0], "paths", "webhooks"} \
            if " " in entity else {entity.rsplit(".", 1)[0]}
    elif kind == "type":
        owners |= {"components", "components.schemas"}
    else:
        owners |= {"components", "components.schemas"}
    return bool((owners | {""}) & unread)  # "" states the whole file unread


def compare(facts, native):
    ours, unread = {}, set()
    for entity, key, value in facts:
        if key == "idl.unread":
            unread.add(entity)
        elif key == "idl.type":
            ours[("type", entity, "")] = value
        elif key == "idl.operation":
            ours[("operation", entity, "")] = value
        else:
            ours[("field", entity, key[len("idl.field."):])] = value
    count, bad = Counter(), []
    for key, value in ours.items():
        if key not in native:
            bad.append("extra " + key[0])
        elif value != native[key] and value != "unknown":
            bad.append("differs " + key[0])
    for key, value in native.items():
        count[key[0]] += 1
        if key in ours and ours[key] == value:
            count["agreed " + key[0]] += 1
        elif key in ours and ours[key] == "unknown":
            count["unknown " + key[0]] += 1
        elif key not in ours and covered(key, unread):
            count["unknown " + key[0]] += 1
        elif key not in ours:
            bad.append("uncovered " + key[0])
    return count, bad


def dump(tool, *args):
    out = run(tool, *args)
    if out.returncode:
        return None
    return json.loads(out.stdout)


def proto_case(work, buf, tool, rel, files):
    stage = work / "stage"
    shutil.rmtree(stage, ignore_errors=True)
    for name, source in files.items():
        (stage / name).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy(source, stage / name)
    out = run(buf, "build", str(stage), "-o", "-#format=json", "--path", str(stage / rel))
    if out.returncode:
        return {"skip": "buf refused"}
    fd = next(f for f in json.loads(out.stdout)["file"] if f["name"] == rel)
    got = dump(tool, str(stage / rel))
    count, bad = compare(got["facts"], native_proto(fd))
    return {"count": count, "bad": bad, "incomplete": got["incomplete"]}


def openapi_case(work, oasdiff, tool, spec):
    empty, stub = work / "empty.json", work / "stub.json"
    empty.write_text('{"openapi":"3.0.0","info":{"title":"t","version":"1"},"paths":{}}')
    got = dump(tool, str(spec), str(stub))
    if got is None:
        return {"skip": "dump refused"}
    answers = []
    for base in (empty, stub):
        out = run(oasdiff, "diff", str(base), str(spec), "-f", "json")
        if out.returncode:
            return {"skip": "oasdiff refused"}
        answers.append(json.loads(out.stdout or b"{}"))
    count, bad = compare(got["facts"], native_openapi(*answers))
    if got["incomplete"]:
        bad.append("file read incomplete")
    return {"count": count, "bad": bad}


def cases(work, buf, oasdiff, tool):
    roots = {}
    for name, (repo, commit, include) in PROTO.items():
        roots[name] = fetch(work, name, repo, commit, include if include != "." else "") / include
    for name, root in roots.items():
        paths = sorted((p.relative_to(root).as_posix() for p in root.rglob("*.proto")), key=digest)
        taken = 0
        for rel in paths:
            if taken == SAMPLE:
                break
            files = closure(rel, [root, roots["googleapis"]])
            if files is None:
                yield "protobuf", name, rel, None, lambda: {"skip": "import not in the corpus"}
                continue
            taken += 1
            yield "protobuf", name, rel, files[rel], lambda r=rel, f=files: proto_case(work, buf, tool, r, f)
    for name, (repo, commit, sparse, pattern) in OPENAPI.items():
        root = fetch(work, name, repo, commit, sparse)
        for rel in sorted(p.relative_to(root).as_posix() for p in root.rglob("*")):
            if re.fullmatch(pattern, rel):
                yield "openapi", name, rel, root / rel, lambda s=root / rel: openapi_case(work, oasdiff, tool, s)


def main():
    work = Path(sys.argv[1]).resolve()
    buf, oasdiff, tool = sys.argv[2:5]
    saved = work / "cases"
    saved.mkdir(parents=True, exist_ok=True)
    totals, graded, skipped, failed, inputs = {}, Counter(), Counter(), [], {}
    partial, whole = Counter(), set()
    for fmt, name, rel, source, grade in cases(work, buf, oasdiff, tool):
        out = saved / (digest(name + "/" + rel) + ".json")
        if not out.exists():
            out.write_text(json.dumps(grade()))
        result = json.loads(out.read_text())
        if "skip" in result:
            skipped[(name, result["skip"])] += 1
            continue
        graded[(fmt, name)] += 1
        if result.get("incomplete"):
            partial[name] += 1
        elif name == "protobuf":
            whole.add(rel)
        inputs.setdefault(name, []).append(digest(source.read_bytes()))
        totals.setdefault(fmt, Counter()).update(result["count"])
        if result["bad"]:
            failed.append((name, out.stem, dict(Counter(result["bad"]))))
    for (fmt, name), n in sorted(graded.items()):
        print(f"graded {fmt} {name}: {n} files, inputs {digest(''.join(sorted(inputs[name])))}")
    for (name, why), n in sorted(skipped.items()):
        print(f"skipped {name}: {n} {why}")
    for fmt, count in sorted(totals.items()):
        for kind in ("type", "field", "operation"):
            print(f"{fmt} {kind}: native {count[kind]} agreed {count['agreed ' + kind]} unknown {count['unknown ' + kind]}")
        n = sum(count[k] for k in ("type", "field", "operation"))
        u = sum(count["unknown " + k] for k in ("type", "field", "operation"))
        print(f"{fmt} unknown share: {u}/{n} = {u / max(n, 1):.3f}")
    for name, n in sorted(partial.items()):
        print(f"not read whole {name}: {n} files")
    print(f"LP2-41 refused files read whole: {sum(f'google/protobuf/{f}.proto' in whole for f in REFUSED)}/{len(REFUSED)}")
    bad = Counter()
    for _, _, b in failed:
        bad.update(b)
    print(f"disagreeing files: {len(failed)}; entries: {dict(sorted(bad.items()))}")
    for name, case, b in sorted(failed):
        print(f"  {name} {case} {dict(sorted(b.items()))}")


if __name__ == "__main__":
    main()
