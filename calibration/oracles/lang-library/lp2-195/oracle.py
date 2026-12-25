"""LP2-195 reading. Compare facts declared_versions literals with a second reader.

usage: python3 -I oracle.py FATHOM_LANG WORK OUT.jsonl

WORK is an empty scratch folder. Every version file of the named kinds in each
pinned tree is read, so nothing is sampled. C# project files are evaluated with
dotnet msbuild -getProperty, which runs no target. Ruby files are only parsed,
with Ripper. composer.json and global.json are read with Ruby's JSON.parse. For
CMake one set or target_compile_features command at a time is run with cmake -P,
never a project file. It prints names, paths, lines and counts only. A file
already in OUT.jsonl is not read again.
"""

import collections
import fnmatch
import json
import os
import re
import shutil
import subprocess
import sys

PINS = {
    "csharp": [("App-vNext/Polly", "2f2627dd1dc7e28d3112aef375ad55f4152c45fb"),
               ("JamesNK/Newtonsoft.Json", "52fa3aef1f2cadcd3a3f874251eddc98d3efbbaa"),
               ("AutoMapper/AutoMapper", "6fb123e235695267d63355a5871773c206db200b")],
    "php": [("symfony/symfony", "8acd3be956c0a662446e0813f3f7080db20b173e"),
            ("laravel/framework", "140cabc12ca4dacf61c87e63390694dafa89ff8f"),
            ("guzzle/guzzle", "fbc5dc33a2e3acbac915b72caa9a61340c4103e4")],
    "ruby": [("rails/rails", "24b33779f469e9271d594c8460f24876a6f910c1"),
             ("rubocop/rubocop", "573153665829ab6768c6d1534583cf5fce68a0bd"),
             ("jekyll/jekyll", "97c3bdc822df9d5bea4c269b29a28de5a5e29d70")],
    "c": [("curl/curl", "456d285aae6083e6b472375b1693539cc8283856"),
          ("libuv/libuv", "44a28327d156ae18ef3787ff6abae544d40c810b"),
          ("DaveGamble/cJSON", "6d9f2443ab071f86e5d9b43025a40929ec41c46c")],
    "cpp": [("fmtlib/fmt", "ec3aa082b5df5b3bf57add08f065d8a74fe75bc9"),
            ("catchorg/Catch2", "0b6d5ed30b2ee59437c016d0587ced3b778470a4"),
            ("gabime/spdlog", "c8143c8df9ba3c3034be0e8f7b0a48409d1914d1")],
}
KINDS = {
    "csharp": ["*.csproj", "Directory.Build.props", "global.json"],
    "php": ["composer.json"],
    "ruby": [".ruby-version", "Gemfile", "*.gemspec"],
    "c": ["CMakeLists.txt", "*.cmake"],
    "cpp": ["CMakeLists.txt", "*.cmake"],
}
RIPPER = r"""
require "ripper"; require "json"
def strings(n, out)
  return out unless n.is_a?(Array)
  return out << n[1] if n[0] == :@tstring_content
  return out if n[0] == :bare_assoc_hash
  n.each { |c| strings(c, out) }
  out
end
def walk(n, gemfile, out)
  return unless n.is_a?(Array)
  if !gemfile && n[0] == :assign && n[1].is_a?(Array) && n[1][0] == :field && n[1][3][1] == "required_ruby_version"
    strings(n[2], out)
  elsif gemfile && n[0] == :command && n[1][1] == "ruby"
    strings(n[2], out)
  end
  n.each { |c| walk(c, gemfile, out) }
end
tree = Ripper.sexp(File.read(ARGV[0], encoding: "UTF-8"))
abort "parse" unless tree
out = []; walk(tree, File.basename(ARGV[0]) == "Gemfile", out); puts JSON.generate(out)
"""
JSONREAD = r"""
require "json"
d = JSON.parse(File.read(ARGV[0], encoding: "bom|utf-8"), allow_nan: true)
puts JSON.generate({"require.php" => d.dig("require", "php"),
  "config.platform.php" => d.dig("config", "platform", "php"),
  "sdk.version" => d.dig("sdk", "version")}.compact)
"""
PROPS = ["TargetFramework", "TargetFrameworks", "TargetFrameworkVersion", "LangVersion"]

fathom, work, out = (os.path.abspath(a) for a in sys.argv[1:4])
done = {}
if os.path.exists(out):
    with open(out) as f:
        for line in f:
            case = json.loads(line)
            done[case["id"]] = case
neutral = os.path.join(work, "neutral")
os.makedirs(neutral, exist_ok=True)


def run(args, cwd=neutral):
    env = dict(os.environ, DOTNET_CLI_TELEMETRY_OPTOUT="1", DOTNET_NOLOGO="1")
    return subprocess.run(args, cwd=cwd, env=env, capture_output=True, text=True, timeout=180)


def clone(repo, pin):
    at = os.path.join(work, "c", repo)
    if run(["git", "-C", at, "rev-parse", "HEAD"]).stdout.strip() != pin:
        shutil.rmtree(at, ignore_errors=True)
        os.makedirs(at)
        for args in (["init", "-q"], ["fetch", "-q", "--depth", "1", "https://github.com/" + repo, pin],
                     ["checkout", "-q", "FETCH_HEAD"]):
            subprocess.run(["git", "-C", at] + args, check=True, timeout=600)
    return at


def cmake_command(src, at):
    """The command around byte at."""
    starts = [m.start() for m in re.finditer(rb"(?i)\b(set|target_compile_features)\s*\(", src[:at])]
    i, depth, quoted = starts[-1], 0, False
    for j in range(i, len(src)):
        c = src[j:j + 1]
        if c == b'"' and src[j - 1:j] != b"\\":
            quoted = not quoted
        elif not quoted and c == b"(":
            depth += 1
        elif not quoted and c == b")":
            depth -= 1
            if depth == 0:
                return src[i:j + 1].decode()


def agree_cmake(tree, row):
    with open(os.path.join(tree, row["path"]), "rb") as f:
        snippet = cmake_command(f.read(), row["start_byte"])
    script = os.path.join(neutral, "one.cmake")
    feature = row["key"].endswith("_std")
    with open(script, "w") as f:
        f.write('function(target_compile_features)\nforeach(a IN LISTS ARGN)\nmessage("F ${a}")\nendforeach()\nendfunction()\n')
        f.write(snippet + "\n")
        if not feature:
            f.write('message("V ${%s}")\n' % row["key"])
    got = run(["cmake", "-P", script]).stderr.splitlines()
    want = "F %s_%s" % (row["key"], row["constraint"]) if feature else "V " + row["constraint"]
    return want in got


def agreements(lang, tree, path, rows):
    """For each literal row whether the tool reads it, and the values the tool
    reads that no row holds, neither as a literal nor as a gap."""
    literal = [r for r in rows if r.get("constraint")]
    full = os.path.join(tree, path)
    base = os.path.basename(path)
    if lang in ("c", "cpp"):
        return [agree_cmake(tree, r) for r in literal], 0
    if base.endswith((".csproj", ".props")):
        if not literal:
            return [], 0
        got = run(["dotnet", "msbuild", full, "-getProperty:" + ",".join(PROPS)])
        if got.returncode:
            return [False] * len(literal), 0
        props = json.loads(got.stdout)["Properties"]
        return [r["constraint"] in [v.strip() for v in props[r["key"]].split(";")] for r in literal], 0
    if base == ".ruby-version":
        with open(full) as f:
            values = [f.read().strip()]
        return [r["constraint"] in values for r in literal], 0
    got = run(["ruby", "-e", JSONREAD if base.endswith(".json") else RIPPER, full])
    if got.returncode:
        return [False] * len(literal), 0
    values = json.loads(got.stdout)
    if base.endswith(".json"):
        missed = [k for k in values if k not in {r.get("key") for r in rows}]
        return [values.get(r["key"]) == r["constraint"] for r in literal], len(missed)
    return [r["constraint"] in values for r in literal], 0 if rows else len(values)


for lang, pins in PINS.items():
    for repo, pin in pins:
        tree = clone(repo, pin)
        names = run(["git", "-C", tree, "ls-files", "-z"]).stdout.split("\0")
        files = sorted(n for n in names if any(fnmatch.fnmatchcase(os.path.basename(n), k) for k in KINDS[lang])
                       and os.path.isfile(os.path.join(tree, n)) and not os.path.islink(os.path.join(tree, n)))
        if all(f"{lang}:{repo}:{n}" in done for n in files):
            continue
        copy = os.path.join(work, "v", lang, repo)
        shutil.rmtree(copy, ignore_errors=True)
        for n in files:
            os.makedirs(os.path.dirname(os.path.join(copy, n)), exist_ok=True)
            shutil.copyfile(os.path.join(tree, n), os.path.join(copy, n))
        report = json.loads(run([fathom, "facts", "-root", copy]).stdout)
        rows = collections.defaultdict(list)
        for row in report["declared_versions"]:
            if lang in row["dialects"]:
                rows[row.get("path", "")].append(row)
        for n in files:
            case_id = f"{lang}:{repo}:{n}"
            if case_id in done:
                continue
            agreed, missed = agreements(lang, tree, n, rows[n])
            literal = [r for r in rows[n] if r.get("constraint")]
            case = {"id": case_id, "lang": lang, "repo": repo, "literals": len(literal), "agreed": sum(agreed),
                    "missed": missed, "gaps": [r["reason"] for r in rows[n] if r.get("reason")],
                    "differ": [f"{r['key']}:{r['line']}" for r, ok in zip(literal, agreed) if not ok]}
            done[case_id] = case
            with open(out, "a") as f:
                f.write(json.dumps(case, sort_keys=True) + "\n")

for lang in PINS:
    cases = [c for c in done.values() if c["lang"] == lang]
    gaps = collections.Counter(g for c in cases for g in c["gaps"])
    print(lang, "files", len(cases), "literals", sum(c["literals"] for c in cases), "agreed", sum(c["agreed"] for c in cases),
          "missed", sum(c["missed"] for c in cases), "gaps", dict(sorted(gaps.items())))
    for repo, _ in PINS[lang]:
        mine = [c for c in cases if c["repo"] == repo]
        print("  ", repo, "files", len(mine), "literals", sum(c["literals"] for c in mine), "agreed", sum(c["agreed"] for c in mine))
    for c in cases:
        if c["differ"]:
            print("   differ", c["id"], c["differ"])
print("distinct files", len({(c["repo"], c["id"].split(":", 2)[2]) for c in done.values()}))
