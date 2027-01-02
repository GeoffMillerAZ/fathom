"""Replay pinned Terraform fixtures with local archives. Never fetch or apply."""

import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess
import sys
import tempfile
import time
import zipfile

here = Path("pkg/lang/testdata/lh-5-terraform")
table = json.loads(Path("internal/extractor/dialects/terraform/versions.json").read_bytes())[
    "cohorts"
]
cfg = json.loads((here / "selection.json").read_bytes())
artifacts = json.loads((here / "integrity.json").read_bytes())
fixtures = Path("pkg/lang/testdata/cohorts/terraform")


def check(ok, why):
    if not ok:
        raise ValueError(why)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def binary(tag):
    r = artifacts[tag]
    if r.get("unavailable"):
        return None
    exe = root / r["member"]
    check(
        exe.resolve() == exe
        and exe.is_relative_to(root)
        and digest(exe.read_bytes()) == r["binary"],
        "changed executable",
    )
    return exe


def command(tool, work, args, env):
    start = time.monotonic_ns()
    proc = subprocess.run(
        prefix + [tool] + args,
        cwd=work,
        capture_output=True,
        timeout=60,
        env=env,
        stdin=subprocess.DEVNULL,
    )
    return dict(
        rc=proc.returncode,
        ns=time.monotonic_ns() - start,
        stdout=proc.stdout.decode(),
        stderr=proc.stderr.decode(),
    )


def validate(v, name):
    tool = binary("terraform_" + v)
    if not tool:
        return dict(version=v, case=name, blocked=cfg["platform"])
    with tempfile.TemporaryDirectory(dir=root / "t") as temp:
        base = Path(temp)
        work = base / "project"
        work.mkdir()
        env = dict(
            TMPDIR=str(root / "t"),
            HOME=str(base),
            PATH="/usr/bin:/bin",
            CHECKPOINT_DISABLE="1",
            TF_IN_AUTOMATION="1",
            TF_INPUT="0",
            TF_CLI_CONFIG_FILE=str(root / "local.tfrc"),
            GOMAXPROCS="1",
            LANG="C",
        )
        for fn, source in cfg["support"].get(name, {}).items():
            f = work / fn
            f.parent.mkdir(exist_ok=True)
            f.write_text(source)
        provider = {
            "ephemeral_block": "random",
            "import_block": "null",
            "precondition_block": "null",
        }.get(name)
        if provider:
            version = cfg["providers"][provider]
            check(binary("terraform-provider-" + provider + "_" + version), "unavailable provider")
            (work / "providers.tf").write_text(
                "terraform {\n  required_providers {\n    "
                + provider
                + ' = {\n      source = "hashicorp/'
                + provider
                + '"\n      version = "='
                + version
                + '"\n    }\n  }\n}\n'
            )
        if name in cfg["controls"]:
            data = cfg["controls"][name].encode()
        else:
            data = (fixtures / (name + ".tf")).read_bytes()
            check(digest(data) == cfg["inputs"][name], "fixture changed")
        report = dict(version=v, case=name, source=digest(data))
        if provider or name == "module_for_each":
            if name == "module_for_each":
                (work / "case.tf").write_bytes(data)
            init = command(tool, work, ["init", "-backend=false", "-input=false", "-no-color"], env)
            report["init"] = init
            if init["rc"] or init["stderr"]:
                return dict(report, blocked="init")
        (work / "case.tf").write_bytes(data)
        val = command(tool, work, ["validate", "-json", "-no-color"], env)
        report["validate"] = val
        check(
            (work / "case.tf").read_bytes() == data and not (work / "terraform.tfstate").exists(),
            "input changed",
        )
        if val["stderr"] or val["rc"] not in (0, 1):
            return dict(report, blocked="execution")
        try:
            j = json.loads(val["stdout"])
        except ValueError:
            return dict(report, blocked="non-JSON")
        diag = [d for d in j["diagnostics"] if d["severity"] == "error"]
        if not (
            j["valid"] is (val["rc"] == 0)
            and (len(diag) == 0) == j["valid"]
            and len(diag) == j["error_count"]
        ):
            return dict(report, blocked="inconsistent diagnostics")
        return dict(
            report,
            valid=j["valid"],
            warnings=j["warning_count"],
            errors=[
                dict(file=d.get("range", {}).get("filename"), summary=d["summary"]) for d in diag
            ],
        )


def selected():
    pairs = []
    for v in cfg["releases"].values():
        pairs.extend((v, x) for x in ("good", "bad"))
    for row in table:
        major, minor = map(int, row["from"].split("."))
        previous = str(major) + "." + str(minor - 1)
        for minor in dict.fromkeys((previous, row["from"], row["to"])):
            for case in row["constructs"]:
                pairs.append((cfg["releases"][minor], case))
    for minor in ("1.2", "1.3", "1.4"):
        pairs.append((cfg["releases"][minor], "heldout"))
    return pairs


# Require a diagnostic on the original construct, never an initialization failure.
FAILURE = {
    "bad": ("Invalid expression", 1),
    "moved_block": ("Unsupported block type", 1),
    "precondition_block": ("Unsupported block type", 3),
    "optional_attribute": ("Invalid type specification", 3),
    "import_block": ("Unsupported block type", 1),
    "check_block": ("Unsupported block type", 1),
    "removed_block": ("Unsupported block type", 1),
    "provider_function": ("Missing newline after argument", 2),
    "ephemeral_block": ("Unsupported block type", 1),
    "heldout": ("Invalid type specification", 2),
}


def grade(inputs):
    declared = [(cfg["releases"][minor], "provider_function") for minor in ("1.7", "1.8", "1.9")]
    trials = []
    answered = set()
    missing = 0
    before = {}
    for row in table:
        major, first = map(int, row["from"].split("."))
        for name in row["constructs"]:
            before[name] = cfg["releases"][f"{major}.{first - 1}"]
    before["heldout"] = cfg["releases"]["1.2"]
    for kind, pairs in (("all", selected()), ("declared", declared)):
        rows = inputs[kind]
        check([(r["version"], r["case"]) for r in rows] == pairs, "different trial population")
        for (v, name), r in zip(pairs, rows, strict=True):
            trial = dict(case=name, version=v, context=kind)
            trials.append(trial)
            if v in (cfg["releases"]["0.12"], cfg["releases"]["0.13"]):
                check(
                    r == dict(case=name, version=v, blocked=cfg["platform"]), "unavailable series"
                )
                missing += 1
                trial["blocked"] = cfg["platform"]
                continue
            check("blocked" not in r, "setup or process failure")
            if name in cfg["controls"]:
                source = cfg["controls"][name].encode()
            else:
                source = (fixtures / (name + ".tf")).read_bytes()
                check(digest(source) == cfg["inputs"][name], "changed fixture")
            check(digest(source) == r["source"], "different input")
            trial["sha256"] = digest(source)
            init = name in (
                "import_block",
                "ephemeral_block",
                "precondition_block",
                "module_for_each",
            )
            check(
                ("init" in r) == init
                and (not init or r["init"]["rc"] == 0 and not r["init"]["stderr"]),
                "initialization required",
            )
            report = r["validate"]
            native = json.loads(report["stdout"])
            errors = [d for d in native["diagnostics"] if d["severity"] == "error"]
            rejection = name == "bad" or before.get(name) == v
            unresolved = name == "provider_function" and kind == "all" and before[name] != v
            accepted = not rejection and not unresolved
            check(
                not report["stderr"]
                and report["rc"] == (0 if accepted else 1)
                and type(report["rc"]) is int
                and native["valid"] is accepted
                and native["warning_count"] == 0
                and native["error_count"] == len(errors) == len(native["diagnostics"])
                and (not errors) == accepted
                and r["valid"] is accepted,
                "unexpected verdict for " + v + " " + name,
            )
            trial["accepted"] = accepted
            if errors:
                want = ("Unknown provider function", 2) if unresolved else FAILURE[name]
                for error in errors:
                    where = error["range"]
                    check(
                        where["filename"] == "case.tf"
                        and (error["summary"], where["start"]["line"]) == want,
                        "unrelated diagnostic",
                    )
                    if name == "provider_function" and not unresolved:
                        check(
                            source[where["start"]["byte"] :].startswith(b"::"), "namespace mismatch"
                        )
                trial["diagnostic"], trial["line"] = want
            if not unresolved:
                answered.add((v, name))
    complete = []
    for row in table:
        if all(
            (v, name) in answered
            for name in row["constructs"]
            for v in (before[name], cfg["releases"][row["from"]], cfg["releases"][row["to"]])
        ):
            complete.append(row["id"])
    return dict(boundaries=complete, unavailable=missing, trials=trials)


def prepare(archives):
    for spec in artifacts.values():
        if "unavailable" in spec:
            continue
        archive = archives / spec["archive"]
        check(archive.parent == archives and archive.resolve() == archive, "archive path")
        check(digest(archive.read_bytes()) == spec["sha256"], "unexpected ZIP digest")
        binary_path = root / spec["member"]
        check(
            binary_path.resolve() == binary_path and binary_path.is_relative_to(root),
            "unsafe member",
        )
        binary_path.parent.mkdir(parents=True, exist_ok=True)
        with zipfile.ZipFile(archive) as z:
            data = z.read(binary_path.name)
        check(digest(data) == spec["binary"], "unexpected binary")
        with binary_path.open("xb") as f:
            f.write(data)
        binary_path.chmod(0o500)


def replay(archives):
    prepare(archives)
    (root / "t").mkdir(exist_ok=True)
    (root / "local.tfrc").write_text(
        'disable_checkpoint = true\nprovider_installation {\n  filesystem_mirror {\n    path = "'
        + str(root / "mirror")
        + '"\n  }\n}\n'
    )
    probe = 'import socket,errno\ntry: socket.socket().bind(("127.0.0.1",0))\nexcept OSError as e: assert e.errno in (errno.EACCES,errno.EPERM)\nelse: raise SystemExit(3)'
    subprocess.run(
        prefix + [sys.executable, "-I", "-B", "-c", probe],
        check=True,
        cwd=root,
        env=dict(PATH="/usr/bin:/bin", HOME=str(root)),
    )

    inputs = {"all": [validate(v, n) for v, n in selected()]}
    amendment = json.loads((here / "declaration.json").read_bytes())
    cfg["support"]["provider_function"] = {"builtin.tf": amendment["declaration"]}
    inputs["declared"] = [
        validate(cfg["releases"][v], "provider_function") for v in ("1.7", "1.8", "1.9")
    ]
    result = grade(inputs)
    result["inputs"] = {
        name: digest((here / name).read_bytes())
        for name in ("selection.json", "integrity.json", "declaration.json")
    }
    result["judge"] = digest(Path(__file__).read_bytes())
    return result


if __name__ == "__main__":
    if len(sys.argv) != 2 or sys.platform != "darwin" or platform.machine() != "arm64":
        raise SystemExit("usage on darwin_arm64: python3 -I judge.py ARCHIVE_DIRECTORY")
    os.umask(0o077)
    with tempfile.TemporaryDirectory() as temp:
        root = Path(temp).resolve()
        check(all(c.isalnum() or c in "/.-_" for c in str(root)), "unsupported scratch path")
        policy = f'(version 1) (allow default) (deny network*) (allow network* (local unix-socket) (remote unix-socket)) (deny file-write*) (allow file-write* (subpath "{root}/t") (literal "/dev/null"))'
        prefix = ["/usr/bin/sandbox-exec", "-p", policy]
        print(json.dumps(replay(Path(sys.argv[1]).resolve()), sort_keys=True, indent=2))
