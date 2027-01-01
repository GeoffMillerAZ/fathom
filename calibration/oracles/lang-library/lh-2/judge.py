"""Record native controls, never Fathom output. Run from the checkout root.

python3 -I calibration/oracles/lang-library/lh-2/judge.py
Requires CPython 3.14 and Docker Compose. Never builds, pulls or runs images.
"""
import ast
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def accepts(source, minor):
    try:
        ast.parse(source, feature_version=(3, minor))
    except SyntaxError:
        return False
    return True


def compose(source, cwd):
    # No project files, env interpolation, network, image resolution or daemon.
    result = subprocess.run(
        ["docker-compose", "-p", "pilot", "-f", "-", "config",
         "--no-interpolate", "--format", "json"],
        input=source, cwd=cwd, capture_output=True, timeout=30,
        env={"PATH": os.environ["PATH"], "HOME": cwd},
    )
    if result.returncode:
        if b"services" not in result.stderr and b"additional properties" not in result.stderr.lower():
            raise RuntimeError("Compose did not produce a schema refusal")
        return None
    return json.loads(result.stdout)["services"]


def judge():
    if sys.implementation.name != "cpython" or sys.version_info[:2] != (3, 14):
        raise RuntimeError("requires CPython 3.14")
    out = {"python": sys.version.split()[0], "compose": subprocess.check_output(
        ["docker-compose", "version", "--short"], text=True, timeout=10).strip(),
           "fixtures": []}
    with tempfile.TemporaryDirectory() as cwd:
        if compose(b"services: []\n", cwd) is not None:
            raise ValueError("negative service control accepted")
        controls = Path("pkg/lang/testdata/lh-2")
        pattern = (controls / "pattern.py").read_bytes()
        service = (controls / "compose.yaml").read_bytes()
        if not accepts(pattern, 10) or accepts(pattern, 9):
            raise ValueError("unexpected pattern matching boundary")
        services = compose(service, cwd)
        if sorted(services) != ["lane"] or services["lane"]["deploy"]["replicas"] != 3:
            raise ValueError("wrong service in independent control")
        out["controls"] = {name: hashlib.sha256(data).hexdigest()
                           for name, data in [("pattern.py", pattern), ("compose.yaml", service)]}
        for dialect, ext in (("go", ".go"), ("python", ".py"), ("docker-compose", ".yaml")):
            table = Path("internal/extractor/dialects", dialect, "versions.json")
            for cohort in json.loads(table.read_bytes())["cohorts"]:
                for name in cohort["constructs"]:
                    src = Path("pkg/lang/testdata/cohorts", dialect, name + ext).read_bytes()
                    row = {"dialect": dialect, "construct": name, "release": cohort["from"],
                           "to": cohort["to"], "oracle": cohort["oracle"],
                           "sha256": hashlib.sha256(src).hexdigest()}
                    if dialect == "go":
                        # Pin the enrolled bytes. The Go test invokes go/types directly.
                        out["fixtures"].append(row)
                        continue
                    if dialect == "python":
                        minor = int(cohort["from"].split(".")[1])
                        if accepts(src + b"\n)\n", 14):
                            raise ValueError("negative syntax control accepted")
                        row["current"] = accepts(src, 14)
                        # Restrict emulation to releases where both modes are available.
                        if minor >= 8:
                            row["accepts"] = accepts(src, minor)
                            row["earlier_accepts"] = accepts(src, minor - 1)
                    else:
                        services = compose(src, cwd)
                        row["current"] = services is not None
                        if services is not None:
                            if sorted(services) != ["web"] or services["web"]["image"] != "alpine":
                                raise ValueError("unexpected service")
                            if name == "deploy_key" and services["web"]["deploy"]["replicas"] != 2:
                                raise ValueError("unexpected deployment")
                    out["fixtures"].append(row)
    return out


if __name__ == "__main__":
    print(json.dumps(judge(), indent=2))
