"""Loaded by each Python test process: the seeded fault and the record of what it raised."""
import json
import os
import traceback


def seed():
    raise RuntimeError("seeded")


def pytest_runtest_makereport(item, call):
    out = os.environ["LP2_OUT"]
    error = call.excinfo.value if call.excinfo else None
    if error is None or os.path.exists(out):
        return
    chain, seen, seeded = [], set(), False
    while error is not None and id(error) not in seen:
        seen.add(id(error))
        chain.append(error)
        seeded = seeded or str(error) == "seeded"
        error = error.__cause__ or (None if error.__suppress_context__ else error.__context__)
    if not seeded:
        return
    # Cause first, as printed; extract_tb lists the failing frame last.
    native = []
    for e in reversed(chain):
        native += [[f.filename, f.lineno] for f in reversed(traceback.extract_tb(e.__traceback__))]
    with open(out, "w") as f:
        json.dump({"trace": "".join(traceback.format_exception(chain[0])), "native": native}, f)
