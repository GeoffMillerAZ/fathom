#!/usr/bin/env python3
"""Grade live facts with the exact T26 proof policies and both native engines."""

import argparse
from collections import Counter
import json
import os
from pathlib import Path
import shutil
import subprocess

OPA_VERSION = "1.21.2"
CONFTEST_PIN = "744c5637a97d60d9cbc06ff41881749c2dc766b9"
REPO = Path(__file__).resolve().parents[4]
PROOF = Path(__file__).with_name("policy")
SCOPES = (
    "actions", "checks", "contents", "deployments", "issues",
    "packages", "pages", "pull-requests", "security-events", "statuses",
)


def workflow(top="", job=""):
    return f"""on: push
{top}
jobs:
  test:
    runs-on: ubuntu-latest
{job}
    steps:
      - run: echo fixture
"""


def execute(args, env=None):
    return subprocess.run(args, check=False, capture_output=True, text=True, timeout=45, env=env)


def pins(opa, conftest):
    standalone = execute([opa, "version"])
    linked = execute([conftest, "--version"])
    identity = execute(["go", "version", "-m", conftest])
    if standalone.returncode or f"Version: {OPA_VERSION}" not in standalone.stdout.splitlines():
        raise RuntimeError("unexpected standalone OPA version")
    if linked.returncode or f"OPA: {OPA_VERSION}" not in linked.stdout.splitlines():
        raise RuntimeError("Conftest links an unexpected OPA version")
    info = identity.stdout
    if identity.returncode or f"vcs.revision={CONFTEST_PIN}" not in info or "vcs.modified=false" not in info:
        raise RuntimeError("Conftest lacks a clean build stamp for the pinned commit")


def source_cases():
    path = ".github/workflows/test.yml"
    for number in range(20):
        reference = f"example/base-{number}"
        yield ("images_pinned", "fail", f"tag-{number:02d}", "Dockerfile",
               f"FROM {reference}:v1\n")
        yield ("images_pinned", "unknown", f"digest-{number:02d}", "Dockerfile",
               f"FROM {reference}@sha256:{number:064x}\n")
        scope = SCOPES[number % len(SCOPES)]
        for grant, outcome in (("write", "fail"), ("read", "unknown")):
            if number < len(SCOPES):
                source = workflow(top=f"permissions:\n  {scope}: {grant}")
            else:
                source = workflow(job=f"    permissions:\n      {scope}: {grant}")
            yield ("limited_workflow_token", outcome, f"{grant}-{number:02d}", path, source)

    for number in range(6):
        yield ("images_pinned", "fail", f"untagged-{number:02d}", "Dockerfile",
               f"FROM example/base-{number}\n")
        for form, source in (("short", "example/base"), ("written", "registry.example/base")):
            yield ("allowed_base_registry", "unknown", f"{form}-{number:02d}", "Dockerfile",
                   f"FROM {source}:v{number}\n")
    for name, image in (
        ("defaulted", "ARG BASE=example/base:v1\nFROM $BASE\n"),
        ("expression", "ARG BASE\nFROM ${BASE}\n"),
        ("scratch", "FROM scratch\n"),
        ("stage", "FROM scratch AS base\nFROM base\n"),
    ):
        yield ("images_pinned", "unknown", name, "Dockerfile", image)

    for name, outcome, top, job in (
        ("workflow-write-all", "fail", "permissions: write-all", ""),
        ("job-write-all", "fail", "", "    permissions: write-all"),
        ("multiple-workflow-grants", "fail", "permissions:\n  contents: read\n  packages: write", ""),
        ("multiple-job-grants", "fail", "", "    permissions:\n      packages: read\n      actions: write"),
        ("write-with-unresolved", "fail", "permissions:\n  contents: write\n  packages: unsupported", ""),
        ("job-write-with-workflow-read", "fail", "permissions: read-all", "    permissions:\n      contents: write"),
        ("unwritten", "unknown", "", ""),
        ("read-all", "unknown", "permissions: read-all", ""),
        ("unsupported", "unknown", "permissions:\n  contents: unsupported", ""),
        ("empty", "unknown", "permissions: {}", ""),
    ):
        yield ("limited_workflow_token", outcome, name, path, workflow(top=top, job=job))


def grade(opa, conftest, policy, data, name, document, expected):
    first = execute([opa, "eval", "--strict", "--fail", "--format", "raw",
                     "-d", policy, "-d", data, "-i", document, f"data.{name}.result"])
    if first.returncode:
        raise RuntimeError(f"{name}/{expected} OPA exit {first.returncode}: {first.stderr}")
    answer = json.loads(first.stdout)
    if set(answer) != {"verdict", "reason"} or answer["verdict"] != expected or not answer["reason"]:
        raise RuntimeError(f"{name}/{expected} OPA returned {answer!r}")
    second = execute([conftest, "test", "--namespace", name, "--policy", policy,
                      "--data", data, "--output", "json", document])
    if second.returncode != 1 or not second.stdout:
        raise RuntimeError(f"{name}/{expected} Conftest exit {second.returncode}: {second.stderr}")
    rows = json.loads(second.stdout)
    if len(rows) != 1:
        raise RuntimeError(f"{name}/{expected} Conftest returned {len(rows)} rows")
    row = rows[0]
    messages = [failure["msg"] for failure in row.get("failures") or []]
    if messages != [f"{expected}:{answer['reason']}"] or row["successes"] != 0:
        raise RuntimeError(f"{name}/{expected} Conftest disagreed with typed verdict: {row!r}")
    if row.get("warnings") or row.get("exceptions"):
        raise RuntimeError(f"{name}/{expected} Conftest counted a warning or exception")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("facts-cli", "opa", "conftest", "scratch"):
        parser.add_argument(f"--{arg}", type=Path, required=True)
    args = parser.parse_args()
    pins(args.opa, args.conftest)
    policy = args.scratch / "policy"
    policy.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(REPO / "docs/use-cases/lang-policy/verdict.rego", policy / "verdict.rego")
    packages = {"images_pinned", "limited_workflow_token", "allowed_base_registry"}
    for name in sorted(packages):
        shutil.copyfile(PROOF / f"{name}.rego", policy / f"{name}.rego")

    counts = Counter()
    for name, expected, label, source_path, source_text in source_cases():
        root = args.scratch / "fixtures" / name / label
        source = root / source_path
        source.parent.mkdir(parents=True, exist_ok=True)
        source.write_text(source_text)
        reads = []
        for workers in ("1", "4"):
            reply = execute([args.facts_cli, "facts", "-root", root],
                            env={**os.environ, "GOMAXPROCS": workers})
            if reply.returncode or reply.stderr:
                raise RuntimeError(f"{name}/{label} facts exit {reply.returncode}: {reply.stderr}")
            reads.append(reply.stdout)
        if reads[0] != reads[1]:
            raise RuntimeError(f"{name}/{label} facts changed with worker count")
        doc = args.scratch / f"{name}-{label}.json"
        doc.write_text(reads[0])
        grade(args.opa, args.conftest, policy, PROOF / "allowlist.json", name, doc, expected)
        if name == "limited_workflow_token" and label == "write-02":
            consumer = args.scratch / "consumer.json"
            consumer.write_text(json.dumps({"fathom_policy": {"allowed_workflow_write_scopes": ["contents"]}}))
            grade(args.opa, args.conftest, policy, consumer, name, doc, "unknown")
        counts[f"{name}/{expected}"] += 1

    expected_counts = {
        "images_pinned/fail": 26, "images_pinned/unknown": 24,
        "limited_workflow_token/fail": 26, "limited_workflow_token/unknown": 24,
        "allowed_base_registry/unknown": 12,
    }
    if counts != expected_counts:
        raise RuntimeError(f"fixture population changed: {counts!r}")
    print(json.dumps(dict(counts), sort_keys=True))


if __name__ == "__main__":
    main()
