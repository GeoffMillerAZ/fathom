"""Audit resumed native baselines and challenge Kit report admission. No job launch."""

import json
import subprocess
import sys
from pathlib import Path

from enroll import measured, private_snapshot, strict_plan
from grade import capture, timestamp
from journal import Journal, require
from snapshot import canonical, digest, leaf, read_input
from toolset import pin


def challenge(plan_file, tools, reports):
    def send(items):
        tools.check()
        result = subprocess.run(
            [tools.kit, plan_file],
            input=b"".join(map(canonical, items)),
            capture_output=True,
            timeout=20,
        )
        tools.check()
        return result

    first = reports[0]
    good = send(reports)
    require(not good.returncode and not good.stderr, "rejected replay")
    receipt = read_input(good.stdout)
    require(
        receipt["reports"] == len(reports)
        and receipt["failed"] == sum(item["end"] == "failed" for item in reports),
        "incomplete Kit replay",
    )
    invalid = {
        "duplicate": reports + [first],
        "foreign": [dict(first, part="other")] + reports[1:],
        "budget": [dict(first, attempt=3)] + reports[1:],
    }
    for index, report in enumerate(reports):
        if report.get("end") == "found" and report.get("answers"):
            mixed = reports.copy()
            mixed[index] = dict(report, end="failed", by="error", error="conflict")
            invalid["mixed"] = mixed
            break
    if len(reports) > 1:
        invalid["incomplete"] = reports[:-1]
    rejected = {}
    for name, case in invalid.items():
        denial = send(case)
        require(
            denial.returncode == 1 and denial.stderr and not denial.stdout,
            "invalid result accepted " + name,
        )
        rejected[name] = denial.stderr.decode().strip()
        if name == "mixed":
            require(
                rejected[name] == "unexpected failure type or mixed evidence",
                "wrong conflict rejection",
            )
    return receipt, rejected


def replay(snapshot, run):
    ident = read_input(leaf(run, "context.json").read_bytes())
    bundle = measured(snapshot, ident["batch"])
    plan = strict_plan(run, bundle)
    queue = run.parent
    directory = leaf(queue, "tools")
    tools = pin(queue, leaf(directory, "indexbench"), leaf(directory, "checksplit"))
    data = leaf(run, "reports.jsonl").read_bytes()
    reports = [read_input(line) for line in data.splitlines()]
    require(len(reports) == len(plan["parts"]) > 0, "incomplete split")
    dbfile = leaf(queue, "state.sqlite")
    require(dbfile.is_file(), "missing journal")
    db = Journal(dbfile, ident["rev"], ident["queue"], 2, existing=True)
    try:
        require(
            data == capture(db, plan, queue, tools, ident["rev"], replay_only=True),
            "report changed",
        )
        attempts = 0
        durations = []
        for part in plan["parts"]:
            (key,) = part["items"]
            events = db.history(key)
            attempts += sum(event["state"] == "leased" for event in events)
            chosen = read_input(events[-1]["body"])
            payload = leaf(queue, chosen["ticket"] + ".json").read_bytes()
            require(digest(payload) == chosen["receipt"], "stale receipt")
            value = read_input(payload)["elapsed_ns"]
            require(type(value) is int and value > 0, "missing elapsed time")
            durations.append(value)
        first = db.db.execute(
            "SELECT min(at) FROM events JOIN jobs USING(key) WHERE jobs.state='queued'"
        ).fetchone()[0]
        receipt, rejections = challenge(run / "plan.json", tools, reports)
        strict_plan(run, bundle)
        return dict(
            revision=ident["rev"],
            scope=ident["scope"],
            verified=0,
            reports=digest(data),
            states=db.counts(),
            oldest_queued=first,
            observed=timestamp(),
            attempts=attempts,
            measured_jobs=len(durations),
            total_duration_ns=sum(durations),
            retries=attempts - len(durations),
            tools=tools.binding,
            rejections=rejections,
            kit=receipt,
        )
    finally:
        db.close()


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("usage: python3 -B reconcile.py SNAPSHOT ASSIGNMENT")
    snapshot = private_snapshot(sys.argv[1])
    run = Path(sys.argv[2]).absolute()
    require(
        run.parent.parent == snapshot.parent and run.resolve(strict=True) == run,
        "wrong assignment root",
    )
    print(json.dumps(replay(snapshot, run), indent=2))
