#!/usr/bin/env python3
"""Grade `fathom-lang agent-config` against native parsers.

Entries come from jsonc-parser and tomllib, package specs from npm-package-arg and packaging, images from the
distribution reference parser. The reading of a command line is written here a second time, apart from the Go.

  oracle.py --setup TOOLS                 install the native parsers into an empty directory
  oracle.py --tools TOOLS --record ROOT   write the native answers for the hand-written test tree
  oracle.py --tools TOOLS --binary B --work EMPTY_DIRECTORY   grade the pinned public repositories

Fetching needs the network. No fetched file is run. Only counts, repository pins and positions are printed.
"""

import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tomllib

HERE = Path(__file__).resolve().parent
FILES = [(".codex/config.toml", "mcp_servers"), (".cursor/mcp.json", "mcpServers"),
         (".mcp.json", "mcpServers"), (".vscode/mcp.json", "servers")]
ROOTS = ("${workspaceFolder}", "${CLAUDE_PROJECT_DIR}", "${CLAUDE_PROJECT_DIR:-.}")
TOOLS = None


def run(*args, **kw):
    return subprocess.run(args, check=True, capture_output=True, **kw).stdout


def setup(tools):
    tools.mkdir(parents=True, exist_ok=True)
    assert not any(tools.iterdir()), "the tools directory must be empty"
    run("npm", "install", "--ignore-scripts", "--prefix", str(tools), "jsonc-parser@3.3.1", "npm-package-arg@13.0.1")
    run("uv", "venv", "--python", "3.13", str(tools / "venv"))
    run("uv", "pip", "install", "--python", str(tools / "venv/bin/python"), "packaging==25.0")
    module = tools / "ref"
    module.mkdir()
    shutil.copy(HERE / "ref.go", module / "main.go")
    (module / "main.go").write_text((module / "main.go").read_text().replace("//go:build ignore\n", ""))
    env = dict(os.environ, GOWORK="off", GOFLAGS="-mod=mod")
    run("go", "mod", "init", "ref", cwd=module, env=env)
    run("go", "get", "github.com/distribution/reference@v0.6.0", cwd=module, env=env)
    run("go", "build", "-o", str(tools / "refparse"), ".", cwd=module, env=env)


def node(request):
    env = dict(os.environ, NODE_PATH=str(TOOLS / "node_modules"))
    return json.loads(run("node", str(HERE / "native.js"), input=json.dumps(request).encode(), env=env))


def npm_class(spec):
    if "${" in spec:
        return "unknown"
    return node({"npm": spec})["class"]


def python_class(spec):
    from packaging.requirements import InvalidRequirement, Requirement
    from packaging.version import InvalidVersion, Version

    def version(text):
        try:
            Version(text)
            return True
        except InvalidVersion:
            return False

    def git(url):
        rest = url.split("://", 1)[-1].split("#")[0]
        commit = rest.rsplit("/", 1)[-1].partition("@")[2]
        return "exact" if re.fullmatch("[0-9a-fA-F]{40}", commit) else "floating"

    if "${" in spec or spec.startswith((".", "/", "~", "file:", "http://", "https://")):
        return "unknown"
    if spec.startswith("git+"):
        return git(spec)
    at = re.fullmatch(r"([A-Za-z0-9._-]+(\[[^\]]*\])?)@(.+)", spec)
    if at and "://" not in at[3]:
        return "floating" if at[3] == "latest" else "exact" if version(at[3].strip()) else "unknown"
    try:
        requirement = Requirement(spec)
    except InvalidRequirement:
        return "unknown"
    if requirement.url:
        return git(requirement.url) if requirement.url.startswith("git+") else "unknown"
    for clause in requirement.specifier:
        if clause.operator == "===" or clause.operator == "==" and "*" not in clause.version:
            return "exact"
    return "floating"


def rooted(p):
    for root in ROOTS:
        if p == root or p.startswith(root + "/"):
            return "./" + p[len(root):].lstrip("/"), True
    return p, False


def absolute(p):
    return p.startswith(("/", "~")) or re.match("[A-Za-z]:/", p) is not None


def file_start(tree, cwd, target, from_root, resolved):
    base = "."
    if cwd is not None and not from_root:
        if not isinstance(cwd, str):
            return "file unknown"
        base = rooted(cwd)[0]
        if "${" in base or absolute(base):
            return "file unknown"
    name = os.path.normpath(os.path.join(base, target))
    if name == ".." or name.startswith("../") or name.startswith("/"):
        return "file unknown"
    if (tree / name).exists():
        return "file present"
    if resolved and not os.path.splitext(name)[1]:
        return "file unknown"
    return "file missing"


NPM = ({"-y", "--yes", "--no", "-q", "--quiet", "-s", "--silent", "--no-install", "--prefer-offline",
        "--prefer-online", "--offline", "--ignore-existing", "--bun"},
       {"--registry", "--cache", "--prefix", "-w", "--workspace", "--loglevel"}, {"-p", "--package"},
       {"-c", "--call", "--shell-mode"})
PYTHON = ({"-q", "--quiet", "-v", "--verbose", "-n", "--no-cache", "--isolated", "--refresh", "--offline",
           "--native-tls", "--no-progress"},
          {"-p", "--python", "--index-url", "--extra-index-url", "--index", "--default-index", "--prerelease",
           "--env-file", "--directory", "--pip-args", "--index-strategy"}, {"--from", "--spec", "--with"},
          {"--with-requirements", "--with-editable", "--editable", "-e"})


def package_start(runner, args, flags, classify):
    bare, valued, package, opaque = flags
    specs, replaced, command = [], False, ""
    args = list(args)
    while args:
        arg = args.pop(0)
        if arg == "--":
            command = args[0] if args else ""
            break
        if not arg.startswith("-"):
            command = arg
            break
        name, joined, value = arg.partition("=")
        if name in bare:
            continue
        if name in opaque or name not in valued | package:
            return f"unknown {runner}"
        if not joined:
            if not args:
                return f"unknown {runner}"
            value = args.pop(0)
        if name in package:
            specs.append(value)
            replaced = replaced or name != "--with"
    if not replaced:
        if not command:
            return f"unknown {runner}"
        specs.append(command)
    classes = {classify(spec) for spec in specs}
    worst = next(c for c in ("floating", "unknown", "exact") if c in classes)
    return f"package {runner} {worst}"


def dlx_start(runner, args):
    i = 0
    while i < len(args):
        if args[i] == "dlx":
            return package_start(runner, args[:i] + args[i + 1:], NPM, npm_class)
        if not args[i].startswith("-"):
            break
        name, joined, _ = args[i].partition("=")
        if not joined and name not in NPM[0]:
            if name in NPM[1] | NPM[2]:
                if args[i + 1:i + 2] != ["dlx"]:
                    i += 1
            elif "dlx" in args[i + 1:]:
                return f"unknown {runner}"
        i += 1
    return "program"


CONTAINER_BARE = {"--rm", "--interactive", "--tty", "--detach", "--init", "--privileged", "--read-only",
                  "--no-healthcheck", "--publish-all", "--quiet", "--sig-proxy"}
CONTAINER_VALUE = set("""-e --env -v --volume --mount -p --publish --name --network --net -w --workdir -u --user
--entrypoint --env-file -l --label --platform --pull -m --memory --cpus --security-opt --cap-add --cap-drop
--add-host --dns -h --hostname --restart --tmpfs --device --gpus --shm-size --ulimit --log-driver --ipc --pid
--userns""".split())


def container_start(runner, args):
    args = list(args)
    if args[:1] == ["container"]:
        args = args[1:]
    if args[:1] != ["run"]:
        return f"unknown {runner}" if args and args[0].startswith("-") else "program"
    args = args[1:]
    while args:
        arg = args.pop(0)
        if arg == "--":
            continue
        if not arg.startswith("-"):
            found = "unknown" if "$" in arg else run(str(TOOLS / "refparse"), arg).decode().strip()
            return f"container {runner} {found}"
        name, joined, _ = arg.partition("=")
        if name in CONTAINER_BARE:
            continue
        if name in CONTAINER_VALUE:
            if not joined:
                del args[:1]
        elif not arg.startswith("--"):
            for i, letter in enumerate(arg[1:], 1):
                if "-" + letter in CONTAINER_VALUE:
                    if i == len(arg) - 1:
                        del args[:1]
                    break
                if letter not in "itdPq":
                    return f"unknown {runner}"
        else:
            return f"unknown {runner}"
    return f"unknown {runner}"


SCRIPTS = {
    "node": ({"--no-warnings", "--enable-source-maps", "--no-deprecation"},
             {"-r", "--require", "--import", "--loader", "--experimental-loader", "--env-file"},
             {"-e", "--eval", "-p", "--print"}),
    "python": ({"-u", "-B", "-O", "-I", "-E", "-s"}, {"-X", "-W"}, {"-c", "-m"}),
    "sh": ({"-e", "-u", "-x", "-l"}, set(), {"-c", "-lc", "-ic"}),
    "ruby": (set(), set(), {"-e"}),
    "bun": ({"--silent", "--smol"}, set(), {"-e", "--eval", "x"}),
    "deno": ({"-A", "-q", "--quiet", "--no-check", "--no-lock"}, set(), {"eval"}),
}


def script_start(tree, cwd, runner, args):
    kind = {"python3": "python", "bash": "sh", "zsh": "sh"}.get(runner, runner)
    bare, valued, opaque = SCRIPTS[kind]
    args = list(args)
    if kind in ("bun", "deno") and args[:1] == ["run"]:
        args = args[1:]
    while args:
        arg = args.pop(0)
        name, joined, _ = arg.partition("=")
        if name in opaque:
            return "program"
        if not arg.startswith("-"):
            target, from_root = rooted(arg.replace("\\", "/"))
            if "${" in target:
                return f"unknown {runner}"
            if absolute(target) or ":" in target:
                return "program"
            if (kind in ("bun", "deno") and not from_root and "/" not in target
                    and not re.search(r"\.(js|mjs|cjs|jsx|ts|mts|tsx|py|rb|sh)$", target)):
                return "program"
            return file_start(tree, cwd, target, from_root, kind == "node")
        if (name in bare or kind == "node" and name.startswith("--experimental-") and name != "--experimental-loader"
                or kind == "deno" and name.startswith("--allow-")):
            continue
        if name in valued:
            if not joined:
                del args[:1]
        elif not (joined and name.startswith("--")):
            return f"unknown {runner}"
    return "program"


def start(tree, server):
    command, args = server.get("command"), server.get("args", [])
    if not isinstance(command, str) or not command or not isinstance(args, list) or not all(
            isinstance(a, str) for a in args):
        return "unknown"
    if re.search(r"[ \t\r\n]", command):
        return "unknown"
    command, from_root = rooted(command.replace("\\", "/"))
    if "${" in command:
        return "unknown"
    cwd = server.get("cwd")
    if from_root or not absolute(command) and "/" in command:
        return file_start(tree, cwd, command, from_root, False)
    runner = re.sub(r"(\.cmd)?(\.exe)?(\.bat)?$", "", command.rsplit("/", 1)[-1].lower())
    if runner in ("npx", "bunx"):
        return package_start(runner, args, NPM, npm_class)
    if runner in ("pnpm", "yarn"):
        return dlx_start(runner, args)
    if runner == "uvx":
        return package_start(runner, args, PYTHON, python_class)
    if runner == "uv" and args[:2] == ["tool", "run"]:
        return package_start("uvx", args[2:], PYTHON, python_class)
    if runner == "pipx" and args[:1] == ["run"]:
        return package_start(runner, args[1:], PYTHON, python_class)
    if runner in ("docker", "podman"):
        return container_start(runner, args)
    if runner in ("node", "python", "python3", "ruby", "bun", "deno", "sh", "bash", "zsh"):
        return script_start(tree, cwd, runner, args)
    return "program"


def transport(server):
    command, url = "command" in server, "url" in server
    kind = None
    if "type" in server:
        written = server["type"].lower() if isinstance(server["type"], str) else ""
        kind = {"stdio": "process"}.get(written)
        if written in ("http", "sse", "streamable-http", "streamable_http", "streamablehttp", "ws", "remote"):
            kind = "remote"
        if not kind:
            return "unknown(unrecognized-type)"
    if command and url:
        return "unknown(command-and-url)"
    if not command and not url:
        return "unknown(no-command-or-url)"
    if command and kind == "remote" or url and kind == "process":
        return "unknown(type-disagrees)"
    return "process" if command else "remote"


def entries(server, codex):
    """The environment and header entries as "name=form" words, in the order the reader prints them."""
    def written(value):
        if isinstance(value, str):
            return "reference" if re.search(r"\$\{[^}]+\}", value) else "literal"
        return "unknown" if isinstance(value, (dict, list)) else "literal"

    def table(key, form):
        value = server.get(key)
        return [(name, form(v)) for name, v in value.items()] if isinstance(value, dict) else []

    if codex:
        env = table("env", lambda _: "literal")
        for item in server.get("env_vars", []):
            env.append((item if isinstance(item, str) else item["name"], "reference"))
        headers = table("http_headers", lambda _: "literal") + table("env_http_headers", lambda _: "reference")
        if "bearer_token_env_var" in server:
            headers.append(("Authorization", "reference"))
    else:
        env, headers = table("env", written), table("headers", written)
    return "".join(f" env:{n}={f}" for n, f in sorted(env)) + "".join(f" header:{n}={f}" for n, f in sorted(headers))


def toml_line(text, name):
    quoted = rf"""(?:{re.escape(name)}|"{re.escape(name)}"|'{re.escape(name)}')"""
    for number, line in enumerate(text.split("\n"), 1):
        if re.match(rf"\s*\[*\s*mcp_servers\s*\.\s*{quoted}\s*[\].=]", line):
            return number
    return 0


def native(tree):
    """(file, status, servers) for every configuration file in the tree. A server is (line, name, brief)."""
    for path, key in FILES:
        file = tree / path
        if not file.is_file():
            continue
        text = file.read_bytes().decode("utf-8-sig", errors="replace")
        codex = path.endswith(".toml")
        if codex:
            try:
                root = tomllib.loads(text)
            except tomllib.TOMLDecodeError:
                yield path, "unknown", []
                continue
            lines = {name: toml_line(text, name) for name in root.get(key, {})}
        else:
            parsed = node({"json": {"text": text, "comments": path == ".vscode/mcp.json"}})
            if parsed.get("error") or parsed["duplicate"] or not isinstance(parsed["value"], dict):
                yield path, "unknown", []
                continue
            root, lines = parsed["value"], parsed["lines"].get(key, {})
        servers = root.get(key, {})
        if not isinstance(servers, dict):
            yield path, "unknown", []
            continue
        found = []
        for name, server in servers.items():
            if not isinstance(server, dict):
                found.append((lines.get(name, 0), name, "unknown(bad-shape)"))
                continue
            brief = transport(server)
            if brief == "process":
                brief += " " + start(tree, server)
            found.append((lines.get(name, 0), name, brief + entries(server, codex)))
        yield path, "read", found


def ours(server):
    """The reader's server in the words of native(). Reasons of an unknown start are not compared."""
    brief = server["transport"]
    if "transport_unknown" in server:
        brief += f"({server['transport_unknown']})"
    if "start" in server:
        s = server["start"]
        brief += " " + " ".join(s[k] for k in ("kind", "runner", "class", "file") if k in s)
    for field, tag in (("env", "env"), ("headers", "header")):
        brief += "".join(f" {tag}:{e.get('name', '?')}={e['form']}" for e in server.get(field, []))
    return server["line"], server.get("name", "?"), brief


def record(root):
    servers = [f"{path}:{line} {name} {brief}" for path, _, found in native(root) for line, name, brief in found]
    body = ",\n".join("    " + json.dumps(s) for s in sorted(servers))
    out = root.parent / "agentconfig-native.json"
    out.write_text('{\n  "Parsers": "jsonc-parser 3.3.1, tomllib, npm-package-arg 13.0.1, packaging 25.0, '
                   f'distribution/reference 0.6.0",\n  "Servers": [\n{body}\n  ]\n}}\n')
    print(len(servers), "servers")


def fetch(repo, commit, work):
    clone, tree = work / "git" / repo.replace("/", "__"), work / "tree" / repo.replace("/", "__")
    clone.mkdir(parents=True)
    tree.mkdir(parents=True)
    git = ("git", "-C", str(clone), "-c", "core.hooksPath=/dev/null")
    run(*git, "init", "-q")
    run(*git, "remote", "add", "origin", f"https://github.com/{repo}")
    run(*git, "fetch", "-q", "--depth", "1", "--filter=blob:none", "origin", commit)
    # Every path becomes an empty file, so presence reads as in a checkout. Only the four files have bytes.
    wanted = {path for path, _ in FILES}
    for row in run(*git, "ls-tree", "-r", "-z", commit).split(b"\0"):
        if not row:
            continue
        meta, name = row.split(b"\t", 1)
        mode, kind, blob = meta.split()
        name = name.decode("utf-8", "surrogateescape")
        if kind != b"blob" or mode == b"120000" or ".." in name.split("/"):
            continue
        target = tree / name
        try:
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(run(*git, "cat-file", "blob", blob.decode()) if name in wanted else b"")
        except OSError:
            pass
    return tree


def grade(binary, work):
    work.mkdir(parents=True, exist_ok=True)
    assert not any(work.iterdir()), "the work directory must be empty"
    pins = json.loads((HERE / "pins.json").read_bytes())
    total, kinds, repos, failures = Counter(), Counter(), 0, 0
    digest = hashlib.sha256()
    for repo, commit in pins:
        tree = fetch(repo, commit, work)
        args = (str(binary), "agent-config", "-root", str(tree))
        out = subprocess.run(args, capture_output=True).stdout
        assert subprocess.run(args, capture_output=True).stdout == out, "rerun differs"
        digest.update(out)
        mine = {f["path"]: f for f in json.loads(out)["files"]}
        theirs = {path: (status, found) for path, status, found in native(tree)}
        repos += any(found for _, found in theirs.values())
        for path in sorted(mine.keys() | theirs.keys()):
            status, found = theirs.get(path, ("absent", []))
            file = mine.get(path, {"status": "absent"})
            if file["status"] != status:
                failures += 1
                print("FAIL status", repo, path, file["status"], file.get("reason", ""), "native", status)
                continue
            if status != "read":
                total["files_unknown"] += 1
                continue
            total["files_read"] += 1
            got = [ours(s) for s in file["servers"]]
            # A withheld name is compared by its line.
            hidden = {line for line, name, _ in got if name == "?"}
            total["names_withheld"] += len(hidden)
            want = Counter((line, "?" if line in hidden else name, brief) for line, name, brief in found)
            have = Counter(got)
            for line, _, brief in sorted((have - want).elements()):
                failures += 1
                print("FAIL ours only", repo, path, line, brief.split(" env:")[0].split(" header:")[0])
            for line, _, brief in sorted((want - have).elements()):
                failures += 1
                print("FAIL native only", repo, path, line, brief.split(" env:")[0].split(" header:")[0])
            for server in file["servers"]:
                total["servers"] += 1
                kinds[path] += 1
                s = server.get("start", {})
                total[server["transport"]] += 1
                if s:
                    total["start_" + s["kind"]] += 1
                    if "class" in s:
                        total[s["kind"] + "_" + s["class"]] += 1
                    if "file" in s:
                        total["file_" + s["file"]] += 1
    print("repositories with a server", repos)
    print("servers by file", json.dumps(dict(sorted(kinds.items()))))
    print("totals", json.dumps(dict(sorted(total.items()))))
    print("output sha256", digest.hexdigest())
    short = (total["servers"] < 150 or repos < 50 or len(kinds) < 3 or total["start_package"] < 60
             or total["remote"] < 30 or total["start_container"] < 15)
    print("failures", failures, "SHORT" if short else "")
    sys.exit(1 if failures or short else 0)


def main():
    global TOOLS
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--setup", type=Path)
    parser.add_argument("--tools", type=Path)
    parser.add_argument("--record", type=Path)
    parser.add_argument("--binary", type=Path)
    parser.add_argument("--work", type=Path)
    args = parser.parse_args()
    if args.setup:
        return setup(args.setup.resolve())
    TOOLS = args.tools.resolve()
    # packaging is installed in the tools directory only.
    sys.path.extend(str(p) for p in (TOOLS / "venv/lib").glob("python*/site-packages"))
    if args.record:
        return record(args.record.resolve())
    grade(args.binary.resolve(), args.work.resolve())


if __name__ == "__main__":
    main()
