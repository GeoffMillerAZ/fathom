"""Freeze an operator-owned complete Markdown selection without any reader."""
import base64
import hashlib
import json
from pathlib import Path
import sys

from selection import Objects, git, tree

def main(manifest_path, output):
    targets = json.loads(manifest_path.read_bytes())
    output.mkdir()
    digest = hashlib.sha256()
    pins = {}
    files = {}
    with (output / "sources.jsonl").open("wb") as stream:
        for entry in targets:
            label, pin, repo = entry["label"], entry["sha"], Path(entry["root"])
            if label in pins or git(repo, "rev-parse", f"{pin}^{{commit}}").decode().strip() != pin:
                raise ValueError("duplicate label or unresolved registered pin")
            pins[label] = pin
            files[label] = 0
            with Objects(repo) as objects:
                for path, oid in tree(repo,pin):
                    row = {"subject":label,"path":path,"blob":oid,
                           "src":base64.b64encode(objects.read(oid)).decode()}
                    record = (json.dumps(row,separators=(",",":"))+"\n").encode()
                    stream.write(record)
                    digest.update(record)
                    files[label] += 1
    (output/"input.json").write_text(json.dumps({
        "pins":pins,"files":files,"source_sha256":digest.hexdigest(),
    },indent=2)+"\n")

if __name__ == "__main__":
    main(*map(Path,sys.argv[1:]))
