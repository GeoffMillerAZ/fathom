# Writes the second half of the oracle cache: schemas.zip, the us-east-1 registry
# schema of every type in records.jsonl, spec.json, the resource specification of
# the same region, differences.txt, where the two state different things about a
# property of those types, and digests.txt. Both sources are the copies cdk's
# service specification is built from, at one commit. That project keeps them in
# Git LFS, so each file is checked against the digest its pointer states. The
# same records give the same bytes. Nothing written here is committed.
#
#   python3 -I schemas.py CACHE
import hashlib, io, json, subprocess, sys, tempfile, urllib.request, zipfile

project = "cdklabs/awscdk-service-spec"
commit = "a0a14b5a9359d8b49be425e131dada57411cf849"
directory = "sources/CloudFormationSchema/us-east-1"
specification = ("sources/CloudFormationResourceSpecification/us-east-1/000_cloudformation/"
                 "000_CloudFormationResourceSpecification.json")

cache = sys.argv[1]
with open(cache + "/records.jsonl") as records:
    types = {c["type"] for line in records for c in json.loads(line)["changes"]}
wanted = {t.lower().replace("::", "-") + ".json" for t in types}

with tempfile.TemporaryDirectory() as clone:
    def git(*args):
        return subprocess.run(["git", "-C", clone, *args], check=True, capture_output=True).stdout.decode()

    def content(path, pointer):
        oid = git("cat-file", "blob", pointer).split("oid sha256:")[1].split()[0]
        url = f"https://media.githubusercontent.com/media/{project}/{commit}/{path}"
        with urllib.request.urlopen(url, timeout=120) as response:
            data = response.read()
        if hashlib.sha256(data).hexdigest() != oid:
            sys.exit(path + ": not the pinned bytes")
        return data

    git("init", "--quiet", "--bare")
    git("remote", "add", "origin", "https://github.com/" + project + ".git")
    git("fetch", "--quiet", "--no-tags", "--depth=1", "--filter=blob:none", "origin", commit)
    ids = {}
    for line in git("ls-tree", commit + ":" + directory).splitlines():
        meta, name = line.split("\t")
        if name in wanted:
            ids[name] = meta.split()[2]
    spec_id = git("rev-parse", commit + ":" + specification).strip()
    git("-c", "fetch.negotiationAlgorithm=noop", "fetch", "--quiet", "--no-tags", "--filter=blob:none",
        "origin", spec_id, *ids.values())
    spec = content(specification, spec_id)
    schemas = {name: content(directory + "/" + name, ids[name]) for name in sorted(ids)}

archive = io.BytesIO()
with zipfile.ZipFile(archive, "w", zipfile.ZIP_STORED) as out:
    for name, data in schemas.items():
        out.writestr(zipfile.ZipInfo(name), data)

# A property the specification calls Immutable or Conditional, or a schema lists
# as create-only, against what the other source states for it.
resources = json.loads(spec)["ResourceTypes"]
differences = []
for data in schemas.values():
    schema = json.loads(data)
    kind = schema["typeName"]
    stated = resources.get(kind, {}).get("Properties", {})
    for name in schema.get("properties", {}):
        if name not in stated:
            continue
        pointer = "/properties/" + name
        listed = ("replace" if pointer in schema.get("createOnlyProperties", [])
                  else "conditional" if pointer in schema.get("conditionalCreateOnlyProperties", [])
                  else "none")
        update = stated[name].get("UpdateType")
        if listed != {"Immutable": "replace", "Conditional": "conditional", "Mutable": "none"}.get(update):
            differences.append(f"{kind} {name} schema={listed} specification={update}\n")

files = {"records.jsonl": None, "schemas.zip": archive.getvalue(), "spec.json": spec,
         "differences.txt": "".join(sorted(differences)).encode()}
digests = []
for name, data in files.items():
    if data is None:
        with open(cache + "/" + name, "rb") as f:
            data = f.read()
    else:
        with open(cache + "/" + name, "wb") as f:
            f.write(data)
    digests.append(hashlib.sha256(data).hexdigest() + "  " + name + "\n")
with open(cache + "/digests.txt", "w") as f:
    f.write("".join(digests))
print(len(ids), "of", len(wanted), "types,", len(differences), "differences")
