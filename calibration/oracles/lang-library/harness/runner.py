"""Run coordinator-selected local processes. No shell or model-supplied command.

A process group bounds ordinary cooperating tools. It is not a sandbox for
untrusted code. Uncertain termination must hold the lease for reconciliation.
"""

import math
import os
import selectors
import signal
import subprocess
import sys
import time

from journal import require


class Stopped(RuntimeError):
    pass


def isolated_environment(scratch):
    require(scratch.resolve(strict=True) == scratch, "unresolved scratch")
    home = scratch / "home"
    tmp = scratch / "tmp"
    for path in (home, tmp):
        require(path.resolve() == path, "unexpected symlink")
        path.mkdir(mode=0o700, exist_ok=True)
    return dict(
        HOME=str(home),
        TMPDIR=str(tmp),
        GOTMPDIR=str(tmp),
        PATH=os.defpath,
        LANG="C",
        GIT_TERMINAL_PROMPT="0",
        GOMAXPROCS="1",
        GOPROXY="off",
        GOTOOLCHAIN="local",
        GOWORK="off",
    )


def alive(group):
    try:
        os.killpg(group, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        # A group may become inaccessible between termination and reap.
        # Absence is known only after ESRCH.
        return True
    return True


def stop(proc):
    for sig in (signal.SIGTERM, signal.SIGKILL):
        try:
            os.killpg(proc.pid, sig)
        except (ProcessLookupError, PermissionError):
            # Keep polling our own child even if a signal cannot be sent.
            pass
        deadline = time.monotonic() + 1.0
        while time.monotonic() < deadline:
            if proc.poll() is not None and not alive(proc.pid):
                return
            time.sleep(0.02)
    if proc.poll() is None or alive(proc.pid):
        raise Stopped("termination uncertain")


def identify(pid):
    # A pid alone is unsafe across restart. Never signal a recovered pid.
    output = subprocess.check_output(
        ["/bin/ps", "-p", str(pid), "-o", "pgid=", "-o", "lstart="],
        text=True,
        timeout=5,
        env={"LANG": "C", "TZ": "UTC", "PATH": os.defpath},
    )
    fields = output.split()
    require(len(fields) == 6 and int(fields[0]) == pid, "unexpected worker group")
    return dict(pgid=pid, start=" ".join(fields[1:]))


def status(handle):
    group = handle["pgid"]
    if not alive(group):
        return "exited"
    try:
        return "active" if identify(group) == handle else "changed"
    except (OSError, subprocess.SubprocessError, ValueError):
        return "unknown" if alive(group) else "exited"


# The child starts without authority to run its command. EOF before the
# coordinator commits the process identity is a refusal, even after SIGKILL.
WAIT = """import os,sys
if os.read(0,1)!=b'1': raise SystemExit(125)
os.execv(sys.argv[1],sys.argv[1:])
"""


def execute(argv, cwd, env, timeout, stopping, limit=4096, *, register=None):
    requested = False

    def terminate(_signum, _frame):
        nonlocal requested
        requested = True

    def check():
        if requested:
            raise Stopped("termination requested")
        return stopping()

    previous = signal.signal(signal.SIGTERM, terminate)
    try:
        answer = _run(argv, cwd, env, timeout, check, limit, register)
        if requested:
            raise Stopped("termination requested")
        return answer
    finally:
        signal.signal(signal.SIGTERM, previous)


def _run(argv, cwd, env, timeout, stopping, limit, register):
    require(
        os.name == "posix"
        and type(timeout) in (int, float)
        and math.isfinite(timeout)
        and 0 < timeout <= 3600
        and type(limit) is int
        and 0 < limit <= 1024 * 1024,
        "unbounded job",
    )
    if stopping():
        raise Stopped("cancel before start")
    deadline = time.monotonic() + timeout
    command = argv if register is None else [sys.executable, "-I", "-B", "-c", WAIT, *argv]
    proc = subprocess.Popen(
        command,
        cwd=cwd,
        env=env,
        stdin=subprocess.DEVNULL if register is None else subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        start_new_session=True,
        # Private parents protect receipts. Tests need ordinary fixture modes.
        umask=0o022,
    )
    try:
        if register is not None:
            register(identify(proc.pid))
            if stopping():
                raise Stopped("cancel before dispatch")
            proc.stdin.write(b"1")
            proc.stdin.close()
        with selectors.DefaultSelector() as fds:
            data = {proc.stdout: bytearray(), proc.stderr: bytearray()}
            for file in data:
                fds.register(file, selectors.EVENT_READ)
            remaining = limit
            while True:
                if stopping():
                    raise Stopped("cancel during execution")
                left = deadline - time.monotonic()
                if left <= 0:
                    raise Stopped("timeout")
                dead = proc.poll() is not None
                if dead and alive(proc.pid):
                    raise Stopped("descendant running after parent exit")
                if not fds.get_map():
                    if dead:
                        break
                    try:
                        proc.wait(timeout=min(left, 0.15))
                    except subprocess.TimeoutExpired:
                        pass
                    continue
                for key, _ in fds.select(min(left, 0.15)):
                    buf = os.read(key.fd, min(16384, remaining + 1))
                    if not buf:
                        fds.unregister(key.fileobj)
                        continue
                    remaining -= len(buf)
                    if remaining < 0:
                        raise Stopped("output limit exceeded")
                    data[key.fileobj].extend(buf)
        return subprocess.CompletedProcess(
            argv, proc.returncode, bytes(data[proc.stdout]), bytes(data[proc.stderr])
        )
    except BaseException:
        stop(proc)
        raise
    finally:
        if proc.stdin is not None:
            proc.stdin.close()
        proc.stdout.close()
        proc.stderr.close()
