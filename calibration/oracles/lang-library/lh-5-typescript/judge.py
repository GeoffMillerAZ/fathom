"""Replay local tsc release archives. Never install, resolve packages or pull a tool."""
import base64
import hashlib
import io
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile


def unpack(archive, dest, integrity):
    data = archive.read_bytes()
    if "sha512-" + base64.b64encode(hashlib.sha512(data).digest()).decode() != integrity:
        raise ValueError("compiler integrity mismatch")
    dest.mkdir()
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tgz:
        for member in tgz:
            # Only the command, its driver and standard library definitions.
            path = re.fullmatch(r"package/lib/((?:_?tsc|typescript)\.js|lib[a-zA-Z0-9.\-]*\.d\.ts)", member.name)
            if not path:
                continue
            if not member.isfile() or member.size > 32 * 1024 * 1024:
                raise ValueError("unexpected compiler file")
            with (dest / path[1]).open("xb") as f:
                f.write(tgz.extractfile(member).read())


def trial(root, node, version, inputs, spec):
    directory = root / version
    directory.mkdir()
    (directory / "empty").mkdir()
    (directory / "a.d.ts").write_text(spec["support"])
    cmd = [node, "--permission", "--allow-fs-read=" + str(root), str(root / "lib/tsc.js")]

    def run(*args):
        result = subprocess.run(cmd + list(args), cwd=directory, env={"HOME": str(directory), "LANG": "C"},
                                text=True, capture_output=True, timeout=90)
        if result.stderr or result.returncode not in (0, 1, 2):
            raise RuntimeError((version, result.returncode, result.stderr[:350]))
        return result

    if run("--version").stdout.strip() != "Version " + version:
        raise ValueError("wrong compiler version")
    results = {}
    for label, src in sorted(inputs.items()):
        file = directory / (label + ".ts")
        file.write_bytes(src)
        result = run("--noEmit", "--pretty", "false", "--skipLibCheck", "--lib", "esnext",
                     "--typeRoots", "./empty", file.name)
        diagnostics = []
        for line in result.stdout.splitlines():
            m = re.fullmatch(re.escape(file.name) + r"\(([0-9]+),([0-9]+)\): error (TS[0-9]+): .*", line)
            if not m:
                raise ValueError((version, label, "diagnostic outside construct", line[:220]))
            diagnostics.append([int(m[1]), int(m[2]), m[3]])
        if bool(result.returncode) != bool(diagnostics):
            raise ValueError((version, label, "ambiguous result"))
        results[label] = diagnostics
    if results["positive"] or not results["negative"]:
        raise ValueError((version, "controls"))
    return results


def main(scratch):
    here = Path("pkg/lang/testdata/lh-5-typescript")
    def sha(path):
        return hashlib.sha256(path.read_bytes()).hexdigest()

    result = {"selection": sha(here / "selection.json"), "integrity": sha(here / "integrity.json"),
              "judge": sha(Path(__file__)), "releases": []}
    spec = json.loads((here / "selection.json").read_bytes())
    pins = json.loads((here / "integrity.json").read_bytes())
    tables = json.loads(Path("internal/extractor/dialects/typescript/versions.json").read_bytes())["cohorts"]
    corpus = Path("pkg/lang/testdata/cohorts/typescript")
    common = {k: spec[k].encode() for k in ("positive", "negative")}
    matrix = {k: dict(common) for k in spec["versions"]}
    for row in tables:
        for name in row["constructs"]:
            src = (corpus / (name + ".ts")).read_bytes()
            for minor in {row["from"], row["to"], spec["previous"][row["from"]]}:
                matrix[minor][name] = src
    for minor in ("4.8", "4.9"):
        matrix[minor]["held_out"] = spec["held_out"].encode()
    node = shutil.which("node")
    if not node:
        raise RuntimeError("node with --permission is required")
    for minor, inputs in matrix.items():
        version = spec["versions"][minor]
        with tempfile.TemporaryDirectory(dir=scratch) as temp:
            root = Path(temp).resolve()
            unpack(scratch / (version + ".tgz"), root / "lib", pins[version])
            diagnostics = trial(root, node, version, inputs, spec)
        result["releases"].append({
            "version": version,
            "diagnostics": diagnostics,
            "fixtures": {k: hashlib.sha256(src).hexdigest() for k, src in inputs.items()},
        })
    print(json.dumps(result, sort_keys=True, indent=2))


if __name__ == "__main__":
    main(Path(sys.argv[1]))
