"""Read-only preflight for the registered calibration sample, never a promotion."""

import os
import re
import subprocess
import sys
import tempfile
import time
from contextlib import ExitStack
from pathlib import Path

import runner
from checkout import checkout
from enroll import measured, private_snapshot, strict_plan
from journal import Journal, require
from snapshot import binary_revision, canonical, clean_head, digest, leaf, read_input
from toolset import pin


def verdict(key, status, log):
    axis, dialect, fact = key.split("/")
    require(
        axis == "fact" and 0 < len(log) <= 3072 and log.endswith(b"\n"), "incomplete cell report"
    )
    cell = dialect + "/" + fact
    if (
        status == 0
        and fact == "span"
        and log == ("pass " + cell + ": 1 oracle comparison\n").encode()
    ):
        return "passed"
    lines = log.decode("utf-8").splitlines()
    if (
        status == 0
        and len(lines) == 1
        and re.fullmatch("pass " + re.escape(cell) + ": [1-9][0-9]* tests", lines[0])
    ):
        return "passed"
    if status == 1 and len(lines) > 1 and lines[0] == "miss " + cell:
        if all(re.fullmatch(r"  .+: [1-9][0-9]*, example .+", line) for line in lines[1:]):
            return "missed"
    if (
        status == 2
        and len(lines) == 2
        and lines[0] == "unknown " + cell
        and lines[1]
        in {
            "  no evidence entry for this cell",
            "  the cell state is partial",
            "  the cell state is unmeasured",
        }
    ):
        return "unmeasured"
    if status == 2 and log == ("unknown " + cell + "\n  the cell state is not known\n").encode():
        return "missing-state"
    raise ValueError("operational failure or unsupported report for " + key)


def timestamp():
    return time.time_ns() // 1_000_000_000


def capture(journal, plan, run, tools, revision, *, replay_only=False):
    with ExitStack() as cleanup:
        return _capture(journal, plan, run, tools, revision, replay_only, cleanup)


def _capture(journal, plan, run, tools, revision, replay_only, cleanup):
    tree = None
    # Only the owner executes the built-in grader with fixed arguments. No
    # command comes from the plan, a worker report or a provider response.
    reports = []
    for part in plan["parts"]:
        tools.check()
        (key,) = part["items"]
        events = journal.history(key)
        require(re.fullmatch(r"grade-[0-9]+", part["id"]), "invalid part")
        if events[-1]["state"] in {"needs_work", "blocked"}:
            detail = read_input(events[-1]["body"])
            require(detail.get("receipt"), "unreconciled grader failure")
            require(
                re.fullmatch(r"[0-9a-f]{32}", detail.get("ticket", "")), "missing baseline ticket"
            )
            path = leaf(run, detail["ticket"] + ".json")
            data = path.read_bytes()
            require(digest(data) == detail["receipt"], "modified baseline")
            record = read_input(data)
            require(
                detail["signal"] == record["answer"]
                and (events[-1]["state"] == "blocked") == (record["answer"] == "missing-state"),
                "inconsistent outcome",
            )
        else:
            require(events[-1]["state"] == "queued" and not replay_only, "reconcile before retry")
            require(clean_head() == revision, "stale revision")
            lease = journal.claim(
                "native-grade", timestamp(), part["limit"]["minutes"] * 60 + 15, 1, expected=key
            )
            require(lease is not None and lease.key == key, "queue order changed")
            try:
                if tree is None:
                    tree = cleanup.enter_context(checkout(Path.cwd(), revision))
                tree.check()
            except (ValueError, OSError, subprocess.SubprocessError) as exc:
                journal.failure(lease, "transient", "checkout: " + str(exc), timestamp())
                raise
            _, dialect, fact = key.split("/")
            start = time.monotonic_ns()
            try:
                command = [
                    tools.bench,
                    "cell-grade",
                    "-root",
                    tree.path,
                    "-dialect",
                    dialect,
                    "-fact",
                    fact,
                ]

                def stopping():
                    return (
                        journal.history(key)[-1]["state"] != "leased"
                        or timestamp() >= lease.expires
                    )

                def register(handle):
                    journal.started(lease, handle, timestamp())
                    journal.dispatch(lease, handle, timestamp())

                with tempfile.TemporaryDirectory() as directory:
                    env = runner.isolated_environment(Path(directory).resolve())
                    result = runner.execute(
                        command,
                        tree.path,
                        env,
                        part["limit"]["minutes"] * 60,
                        stopping,
                        register=register,
                    )
                elapsed = time.monotonic_ns() - start
                tools.check()
                tree.check()
                report_file = run / (lease.ticket + ".log")
                with report_file.open("xb") as log_file:
                    log_file.write(result.stdout + result.stderr)
                require(not result.stderr, "grader stderr requires review")
                answer = verdict(key, result.returncode, result.stdout)
                require(
                    answer != "passed",
                    "unexpected passing preflight invalidates the open projection",
                )
                require(clean_head() == revision, "tree changed during grade")
            except runner.Stopped as exc:
                if journal.history(key)[-1]["state"] == "leased" and timestamp() < lease.expires:
                    signal = "timeout" if str(exc) == "timeout" else "unknown-effect"
                    journal.failure(lease, signal, str(exc), timestamp())
                raise
            except (ValueError, OSError, subprocess.SubprocessError) as exc:
                journal.failure(lease, "grade-error", str(exc), timestamp())
                raise
            record = dict(
                job=key,
                revision=revision,
                elapsed_ns=elapsed,
                exit=result.returncode,
                log=report_file.name,
                sha256=digest(result.stdout),
                tokens=0,
                tools=tools.binding,
                isolation="shallow-local-v1",
                answer=answer,
                attempt=lease.attempt,
            )
            data = canonical(record)
            path = leaf(run, lease.ticket + ".json")
            with path.open("xb") as file:
                file.write(data)
            journal.baseline(lease, answer, digest(data), timestamp())
        claim = read_input(
            next(e["body"] for e in reversed(journal.history(key)) if e["state"] == "leased")
        )
        require(
            claim["attempt"] == record["attempt"]
            and claim["owner"] == "native-grade"
            and re.fullmatch(r"[0-9a-f]{32}", claim["ticket"])
            and record["log"] == claim["ticket"] + ".log"
            and path.name == claim["ticket"] + ".json",
            "mismatched grade attempt",
        )
        log = leaf(run, record["log"]).read_bytes()
        require(
            digest(log) == record["sha256"]
            and record["job"] == key
            and record["revision"] == revision
            and record.get("tools") == tools.binding
            and record.get("isolation") == "shallow-local-v1",
            "stale grader evidence",
        )
        if record["exit"] is None:
            require(
                record["answer"] == "missing-state"
                and events[-2]["state"] == "blocked"
                and read_input(events[-2]["body"])["signal"] == "grade-error"
                and log
                == (
                    "unknown " + key.removeprefix("fact/") + "\n  the cell state is not known\n"
                ).encode(),
                "unreconciled legacy failure",
            )
        else:
            require(verdict(key, record["exit"], log) == record["answer"], "inconsistent result")
        if record["answer"] == "missing-state":
            reports.append(
                dict(
                    v=1,
                    split=plan["id"],
                    part=part["id"],
                    attempt=record["attempt"],
                    end="failed",
                    by="error",
                    error="Missing explicit state for " + key + " in the native grader.",
                )
            )
            continue
        reports.append(
            dict(
                v=1,
                split=plan["id"],
                part=part["id"],
                attempt=record["attempt"],
                end="found",
                answers=[
                    dict(
                        item=key,
                        say=record["answer"],
                        shown=[
                            dict(
                                type="command",
                                command="indexbench cell-grade -dialect "
                                + key.split("/")[1]
                                + " -fact "
                                + key.split("/")[2],
                                exit=record["exit"],
                                quote=log.decode().strip(),
                            )
                        ],
                    )
                ],
            )
        )
    return b"".join(map(canonical, reports))


def publish(path, data):
    """Publish fully written bytes without replacing any previous evidence."""
    if not path.exists():
        with tempfile.NamedTemporaryFile(dir=path.parent) as temp:
            temp.write(data)
            temp.flush()
            os.fsync(temp.fileno())
            require(Path(temp.name).read_bytes() == data, "short report write")
            try:
                os.link(temp.name, path)
            except FileExistsError:
                pass
    require(not path.is_symlink() and path.read_bytes() == data, "different replay")


def preflight(snapshot, run, bench, kit):
    context = read_input(leaf(run, "context.json").read_bytes())
    bundle = measured(snapshot, context["batch"])
    plan = strict_plan(run, bundle)
    revision = bundle[0]["rev"]
    plan_file = run / "plan.json"

    def validate(bench, kit):
        info = subprocess.check_output(["go", "version", "-m", kit], text=True, timeout=30)
        require(
            any(
                line.split()[:2] == ["dep", "github.com/geoffmilleraz/agentic-kit"]
                for line in info.splitlines()
            ),
            "wrong Kit checker",
        )
        binary_revision(
            subprocess.check_output(["go", "version", "-m", bench], text=True, timeout=30),
            "indexbench",
            revision,
        )
        advice = read_input(subprocess.check_output([kit, plan_file], input=b"", timeout=15))
        require(advice["advice"]["use"] in ("one", "one_after_another"), "unexpected split")

    tools = pin(run.parent, bench, kit, validate=validate)
    kit = tools.kit
    queue = run.parent
    db = Journal(leaf(queue, "state.sqlite"), revision, context["queue"], 2, existing=True)
    try:
        require(
            [r[0] for r in db.db.execute("SELECT key FROM jobs ORDER BY rowid")] == bundle[2],
            "wrong queue contents",
        )
        reports = capture(db, plan, queue, tools, revision)
        tools.check()
        strict_plan(run, bundle)
        final = read_input(subprocess.check_output([kit, plan_file], input=reports, timeout=15))
        tools.check()
        require(final["reports"] == len(plan["parts"]), "incomplete split")
        require(clean_head() == revision, "revision changed")
        require(
            final["failed"]
            == sum(read_input(line)["end"] == "failed" for line in reports.splitlines()),
            "inconsistent failure count",
        )
        publish(leaf(run, "reports.jsonl"), reports)
        print(revision, final, db.counts(), digest(reports))
        return 2 if final["failed"] else 0
    finally:
        db.close()


if __name__ == "__main__":
    if len(sys.argv) != 5:
        raise SystemExit("usage: python3 -B grade.py SNAPSHOT ASSIGNMENT INDEXBENCH CHECKSPLIT")

    os.umask(0o077)
    snapshot = private_snapshot(sys.argv[1])
    run = Path(sys.argv[2]).absolute()
    require(
        run.parent.parent == snapshot.parent and run.resolve(strict=True) == run,
        "wrong assignment root",
    )
    raise SystemExit(preflight(snapshot, run, *(Path(arg).absolute() for arg in sys.argv[3:])))
