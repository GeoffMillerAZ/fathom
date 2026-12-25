"""LP2-196: ask javac and csc about each cohort fixture at its release and one release earlier.

Usage: python3 -I judge.py REPO JAVAC DOTNET_ROOT > pkg/lang/testdata/cohorts/managed-verdicts.json
The output holds names, releases, digests and diagnostic codes. It holds no message text.
"""

import glob
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile


def run(args, cwd):
    return subprocess.run(args, cwd=cwd, capture_output=True, text=True, timeout=120)


def javac(tool, path, release, out):
    p = run([tool, "--release", release, "-XDrawDiagnostics", "-d", out, path], out)
    codes = re.findall(r"^\S+:\d+:\d+: (compiler\.err\.[\w.]+)", p.stderr, re.M)
    codes += re.findall(r"^error: .*?(compiler\.err\.[\w.]+)", p.stderr, re.M)
    return p.returncode == 0, sorted(set(codes))


def csc(root, path, release, out):
    sdk = sorted(glob.glob(os.path.join(root, "sdk", "*")))[-1]
    refs = sorted(glob.glob(os.path.join(root, "packs", "Microsoft.NETCore.App.Ref", "*", "ref", "*", "*.dll")))
    if not refs:
        sys.exit("no reference assemblies")
    target = "exe" if os.path.basename(path) == "top_level_statements.cs" else "library"
    args = [os.path.join(root, "dotnet"), os.path.join(sdk, "Roslyn", "bincore", "csc.dll")]
    args += ["-noconfig", "-nologo", "-nostdlib", "-target:" + target, "-langversion:" + release]
    args += ["-out:" + os.path.join(out, "a.dll")] + ["-r:" + r for r in refs] + [path]
    p = run(args, out)
    return p.returncode == 0, sorted(set(re.findall(r"error (CS\d+)", p.stdout)))


def version(args):
    p = run(args, None)
    return re.search(r"\d+\.\d+\.\d+[\w.-]*", p.stdout or p.stderr).group(0)


def main():
    repo, java, dotnet = (os.path.abspath(a) for a in sys.argv[1:4])
    sdk = sorted(glob.glob(os.path.join(dotnet, "sdk", "*")))[-1]
    tools = {
        "csc": version([os.path.join(dotnet, "dotnet"), os.path.join(sdk, "Roslyn", "bincore", "csc.dll"), "-version"]),
        "javac": version([java, "-version"]),
    }
    fixtures = []
    for dialect, ext, judge, tool in (("csharp", ".cs", csc, dotnet), ("java", ".java", javac, java)):
        with open(os.path.join(repo, "internal/extractor/dialects", dialect, "versions.json")) as f:
            cohorts = json.load(f)["cohorts"]
        for cohort in cohorts:
            release = cohort["from"]
            earlier = "7.3" if (dialect, release) == ("csharp", "8") else str(int(release) - 1)
            for name in cohort["constructs"]:
                path = os.path.join(repo, "pkg/lang/testdata/cohorts", dialect, name + ext)
                with open(path, "rb") as f:
                    digest = hashlib.sha256(f.read()).hexdigest()
                row = {"dialect": dialect, "construct": name, "sha256": digest, "release": release, "earlier": earlier}
                for key, rel in (("", release), ("earlier_", earlier)):
                    with tempfile.TemporaryDirectory() as out:
                        row[key + "accepts"], row[key + "codes"] = judge(tool, path, rel, out)
                fixtures.append(row)
    fixtures.sort(key=lambda r: (r["dialect"], r["construct"]))
    rows = ",\n".join("    " + json.dumps(r, sort_keys=True) for r in fixtures)
    print('{\n  "tools": %s,\n  "fixtures": [\n%s\n  ]\n}' % (json.dumps(tools, sort_keys=True), rows))


main()
