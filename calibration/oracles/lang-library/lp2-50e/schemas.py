# Writes the schema archive of the oracle cache: the us-east-1 registry schema of
# every type in records.jsonl, from the copy cdk's service specification is built
# from, at one commit. That project keeps them in Git LFS, so each file is checked
# against the digest its pointer states. The same records give the same bytes.
#
#   python3 -I schemas.py CACHE
import hashlib, json, subprocess, sys, tempfile, urllib.request, zipfile

project = "cdklabs/awscdk-service-spec"
commit = "a0a14b5a9359d8b49be425e131dada57411cf849"
directory = "sources/CloudFormationSchema/us-east-1"

cache = sys.argv[1]
with open(cache + "/records.jsonl") as records:
    wanted = {c["type"].lower().replace("::", "-") + ".json"
              for line in records for c in json.loads(line)["changes"]}

with tempfile.TemporaryDirectory() as clone:
    def git(*args):
        return subprocess.run(["git", "-C", clone, *args], check=True, capture_output=True).stdout.decode()

    git("init", "--quiet", "--bare")
    git("remote", "add", "origin", "https://github.com/" + project + ".git")
    git("fetch", "--quiet", "--no-tags", "--depth=1", "--filter=blob:none", "origin", commit)
    ids = {}
    for line in git("ls-tree", commit + ":" + directory).splitlines():
        meta, name = line.split("\t")
        if name in wanted:
            ids[name] = meta.split()[2]
    git("-c", "fetch.negotiationAlgorithm=noop", "fetch", "--quiet", "--no-tags", "--filter=blob:none",
        "origin", *ids.values())
    with zipfile.ZipFile(cache + "/schemas.zip", "w", zipfile.ZIP_STORED) as archive:
        for name in sorted(ids):
            oid = git("cat-file", "blob", ids[name]).split("oid sha256:")[1].split()[0]
            url = f"https://media.githubusercontent.com/media/{project}/{commit}/{directory}/{name}"
            with urllib.request.urlopen(url) as response:
                data = response.read()
            if hashlib.sha256(data).hexdigest() != oid:
                sys.exit(name + ": not the pinned bytes")
            archive.writestr(zipfile.ZipInfo(name), data)
print(len(ids), "of", len(wanted), "types")
