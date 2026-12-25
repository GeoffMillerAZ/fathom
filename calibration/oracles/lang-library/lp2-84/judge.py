"""What bash 5 says about a script, read without running any of it."""
import re
import subprocess

HEAD = re.compile(r"^(?:\}[^\n]*; )?(?:function )?([^\s;(){}]+) \(\) $", re.M)
ENV = {"PATH": "/usr/bin:/bin", "LC_ALL": "C"}


def run(bash, args, src=b""):
    return subprocess.run([bash, "--norc", "--noprofile", *args], input=src,
                          capture_output=True, timeout=30, env=ENV)


def version(bash):
    line = run(bash, ["--version"]).stdout.decode().splitlines()[0]
    if "version 5." not in line:
        raise SystemExit("need bash 5")
    return line


def parses(bash, src):
    return run(bash, ["-n"], src).returncode == 0


def pretty(bash, path):
    """The canonical form of a file, or None when bash rejects it."""
    if run(bash, ["-n", path]).returncode != 0:
        return None
    out = run(bash, ["--pretty-print", path])
    return out.stdout.decode("utf-8", "replace") if out.returncode == 0 else None


def keywords(bash):
    return sorted(run(bash, ["-c", "compgen -k"]).stdout.decode().split())
