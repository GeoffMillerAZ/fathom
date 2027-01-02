"""Offline policy evidence only. No installed hook or provider configuration is changed."""

import json
import re
import subprocess
import tempfile
from pathlib import Path

TOOLS = {"codex": "collaborationspawn_agent", "claude": "Agent"}
# The installed policy engine performs the version comparison. This filter
# excludes all aliases and context suffixes even if the host permits them.
EXPLICIT = {
    "codex": r"gpt-[0-9]+(?:\.[0-9]+){0,2}-[a-z][a-z0-9]{0,31}",
    "claude": r"claude-[a-z][a-z0-9]{0,31}-[0-9]+(?:-[0-9]+){0,3}",
}


def policy_result(events, host, model, effort, role, out):
    if len(events) != 1 or not isinstance(events[0], dict) or not isinstance(out, dict):
        return None
    event = events[0]
    expected = {
        "host": host,
        "tool": TOOLS[host],
        "model": model,
        "effort": effort,
        "class": role,
        "decision": "allow",
        "session": "isolated",
        "kind": "spawn",
        "codes": ["allowed"],
    }
    if any(event.get(k) != v for k, v in expected.items()):
        return None
    extra = out.get("hookSpecificOutput", {})
    if not isinstance(extra, dict) or extra.get("permissionDecision") not in (None, "allow"):
        return None
    if out.get("continue") is False or out.get("decision") is not None:
        return None
    return event.get("tier") or None


def classify(host, model, effort, role, binary, policy):
    if (
        host not in EXPLICIT
        or not re.fullmatch(EXPLICIT[host], model)
        or role not in ("worker", "critic")
        or not re.fullmatch("[a-z]{1,15}", effort)
    ):
        return None
    brief = (
        "[critic] Independent review of a test fixture."
        if role == "critic"
        else "[worker] Implement a test fixture."
    )
    params = {"model": model}
    if host == "codex":
        params.update(
            fork_turns="none", task_name="fixture", reasoning_effort=effort, message=brief
        )
    else:
        params.update(prompt=brief, description="fixture", effort=effort)
    with tempfile.TemporaryDirectory() as folder:
        path = Path(folder)
        env = {
            "HOME": folder,
            "AGENT_HOOKS_POLICY": str(policy.resolve()),
            "AGENT_HOOKS_STATE": str(path / "state"),
            "PATH": "/usr/bin:/bin",
        }
        event = dict(
            hook_event_name="PreToolUse",
            tool_name=TOOLS[host],
            cwd=folder,
            session_id="isolated",
            tool_use_id="trial",
            tool_input=params,
        )
        result = subprocess.run(
            [binary, "hook", "--host", host],
            input=json.dumps(event),
            cwd=folder,
            env=env,
            timeout=5,
            capture_output=True,
            text=True,
        )
        log = path / "state/ledger.jsonl"
        if result.returncode or result.stderr or not log.is_file():
            return None
        events = [json.loads(line) for line in log.read_text().splitlines()]
        return policy_result(events, host, model, effort, role, json.loads(result.stdout or "{}"))
