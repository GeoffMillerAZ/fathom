#!/usr/bin/env python3
"""LP2-69d installer half. Installs the built archives with pip and npm and compares golden commands.

usage: python3 -I install.py --repo DIR --archives DIR --bare BINARY --pip-wheel FILE --npm PATH --out FILE

Run it with the network off. It installs into a temporary folder and records that no address is reachable.
"""
import argparse, hashlib, json, os, pathlib, platform, shutil, socket, subprocess, sys, tarfile, tempfile

HERE = pathlib.Path(__file__).resolve().parent
SRC = "testdata/golden/src"
# Golden commands, run in cmd/fathom-lang with relative paths.
COMMANDS = [
    ["extract", "-root", SRC, "main.tf", "a.go", "blob.bin", "misc.yaml", "fingerprint.py"],
    ["extract", "-rows", "-root", SRC, "main.tf", "a.go", "blob.bin", "misc.yaml", "fingerprint.py"],
    ["dialects"],
    ["resources", "-root", SRC, "main.tf", "cfn.yaml", "Pulumi.yaml", "a.go"],
    ["resources", "-values", "-root", SRC, "-module", "mod", "cfn.yaml", "Pulumi.yaml"],
    ["outline", "-root", SRC, "main.tf", "a.go", "blob.bin", "misc.yaml", "missing.go"],
    ["outline", "-format", "json", "-root", SRC, "main.tf", "a.go", "blob.bin", "misc.yaml", "missing.go"],
    ["outline", "-skeleton", "-root", "testdata/outline/src", "doc.go"],
    ["outline", "-skeleton", "-root", "../../pkg/lang/testdata/lx6", "c/shapes.c"],
    ["at", "-root", SRC, "main.tf:2", "main.tf:1-3", "main.tf:4", "a.go:3", "a.go:4", "main.tf:5", "blob.bin:1",
     "misc.yaml:1"],
    ["links", "-root", "testdata/links", "-family", "docker-compose"],
    ["version"],
    ["schema", "extract"],
    ["schema", "outline"],
    ["schema", "at"],
    ["schema", "links"],
    ["schema", "needs"],
    ["schema", "window"],
    ["schema", "segment"],
    ["schema", "check"],
    ["check", "-root", SRC, "a.go", "missing.go"],
    ["segment", "-root", SRC, "a.go", "main.tf"],
    ["help"],
]


def run(cmd, cwd=None, env=None):
    return subprocess.run(cmd, cwd=cwd, env=env, capture_output=True)


def must(cmd, env=None):
    out = run(cmd, env=env)
    if out.returncode != 0:
        raise SystemExit("%s: exit %d: %s" % (cmd[:4], out.returncode, out.stderr.decode(errors="replace")[-2000:]))
    return out.stdout.decode().strip()


def network_off():
    """True when no route leaves the machine. Connecting a datagram socket sends nothing."""
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
        try:
            s.connect(("1.1.1.1", 53))
        except OSError:
            return True
    return False


def c_library():
    if platform.system() == "Darwin":
        return "libSystem"
    if platform.libc_ver()[0] == "glibc":
        return "glibc"
    probe = run(["ldd", "--version"])
    if b"musl" in probe.stdout + probe.stderr:
        return "musl"
    return "unknown"


def npm_package(path):
    with tarfile.open(path) as t:
        return json.load(t.extractfile("package/package.json"))


def digest(data):
    return hashlib.sha256(data).hexdigest()


def main():
    ap = argparse.ArgumentParser()
    for flag in ("--repo", "--archives", "--bare", "--pip-wheel", "--npm", "--out"):
        ap.add_argument(flag, required=True)
    a = ap.parse_args()
    repo, archives = pathlib.Path(a.repo).resolve(), pathlib.Path(a.archives).resolve()
    bare, npm = str(pathlib.Path(a.bare).resolve()), str(pathlib.Path(a.npm).absolute())
    system = {"Darwin": "darwin", "Linux": "linux"}[platform.system()]
    arch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine()]
    node_cpu = {"amd64": "x64", "arm64": "arm64"}[arch]
    wheel_arch = {("darwin", "amd64"): "x86_64", ("darwin", "arm64"): "arm64",
                  ("linux", "amd64"): "x86_64", ("linux", "arm64"): "aarch64"}[(system, arch)]
    wheel_os = {"darwin": "macosx", "linux": "linux"}[system]

    wheels = sorted(archives.glob("*.whl"))
    mine = [w for w in wheels if wheel_os in w.name and w.name.endswith(wheel_arch + ".whl")]
    foreign_wheels = [w for w in wheels if w not in mine]
    main_tgz, host_tgz, foreign_tgz = [], [], []
    for tgz in sorted(archives.glob("*.tgz")):
        manifest = npm_package(tgz)
        if "os" not in manifest:
            main_tgz.append(tgz)
        elif manifest["os"] == [system] and manifest["cpu"] == [node_cpu]:
            host_tgz.append(tgz)
        else:
            foreign_tgz.append(tgz)
    if len(mine) != 1 or len(main_tgz) != 1 or len(host_tgz) != 1:
        raise SystemExit("want one wheel, one main package and one platform package, got %d %d %d"
                         % (len(mine), len(main_tgz), len(host_tgz)))

    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        env = {"PATH": os.environ["PATH"], "HOME": str(tmp / "home"), "TMPDIR": str(tmp),
               "PIP_DISABLE_PIP_VERSION_CHECK": "1", "PIP_CONFIG_FILE": os.devnull,
               "npm_config_update_notifier": "false"}
        (tmp / "home").mkdir()

        def venv(name):
            must([sys.executable, "-I", "-m", "venv", str(tmp / name)], env)
            python = str(tmp / name / "bin" / "python")
            must([python, "-I", "-m", "pip", "install", "--no-index", "--no-cache-dir", a.pip_wheel], env)
            return python

        def pip_install(python, wheel):
            return run([python, "-I", "-m", "pip", "install", "--no-index", "--no-cache-dir", str(wheel)], env=env)

        def npm_install(name, tarballs):
            return run([npm, "install", "--offline", "--no-audit", "--no-fund", "--cache", str(tmp / (name + "-cache")),
                        "--prefix", str(tmp / name)] + [str(t) for t in tarballs], env=env)

        python = venv("venv")
        installs = {"pip": pip_install(python, mine[0]), "npm": npm_install("npm", main_tgz + host_tgz)}
        for tool, out in installs.items():
            if out.returncode != 0:
                raise SystemExit("%s install: %s" % (tool, out.stderr.decode(errors="replace")[-2000:]))
        installed = {"pip": str(tmp / "venv/bin/fathom-lang"), "npm": str(tmp / "npm/node_modules/.bin/fathom-lang")}

        commands = []
        cwd = repo / "cmd/fathom-lang"
        for args in COMMANDS:
            entry = {"args": args}
            for name, binary in [("bare", bare)] + sorted(installed.items()):
                out = run([binary] + args, cwd=cwd, env=env)
                entry[name] = {"exit": out.returncode, "sha256": digest(out.stdout), "bytes": len(out.stdout)}
            commands.append(entry)

        refusals = []
        for i, wheel in enumerate(foreign_wheels):
            out = pip_install(venv("venv-foreign%d" % i), wheel)
            refusals.append({"tool": "pip", "archive": wheel.name, "exit": out.returncode,
                             "wrong_platform": b"is not a supported wheel on this platform" in out.stderr})
        for i, tgz in enumerate(foreign_tgz):
            out = npm_install("npm-foreign%d" % i, [tgz])
            refusals.append({"tool": "npm", "archive": tgz.name, "exit": out.returncode,
                             "wrong_platform": b"EBADPLATFORM" in out.stderr})

        record = {
            "platform": "%s-%s" % (system, arch), "c_library": c_library(), "network_off": network_off(),
            "versions": {"python": platform.python_version(), "pip": must([python, "-I", "-m", "pip", "--version"], env).split()[1],
                         "node": must(["node", "--version"], env).lstrip("v"), "npm": must([npm, "--version"], env)},
            "archives": {w.name: digest(w.read_bytes()) for w in mine + main_tgz + host_tgz},
            "commands": commands, "refusals": refusals,
        }
    pathlib.Path(a.out).write_text(json.dumps(record, indent=1, sort_keys=True) + "\n")
    same = sum(c["bare"] == c["pip"] == c["npm"] for c in commands)
    print("%s %s commands %d same %d refusals %d of %d network_off %s" % (
        record["platform"], record["c_library"], len(commands), same,
        sum(r["exit"] != 0 and r["wrong_platform"] for r in refusals), len(refusals), record["network_off"]))


if __name__ == "__main__":
    main()
