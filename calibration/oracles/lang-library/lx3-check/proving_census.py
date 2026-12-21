"""F270 census frame, complete stock-stage evidence and kept-case admission."""

from pathlib import Path, PurePosixPath
import subprocess
from tempfile import TemporaryDirectory

import later_population as base


POLICY = "F270"
PROVING_SEED = 12307612064284345438
REHEARSAL_SEED = 15008264631512900108
SCOPE = "F263-tracked-python"
EXCLUDED = {"vendor", "node_modules", "_vendor", "vendored", "externals", "_distutils"}
MEMORY = "module-memory-limit"
STOP_CLASSES = {MEMORY, "parse-deadline", "unclassified"}

STOCK_PARENT = "c154e0d31680a651539924f1c3196f8b8a8261b7"
PATCHED_PARENT = "47a7e6428ff581898ab4790b317ff961dc5c22c1"
RAW_BLOBS = {
    "stock": "ef1216ec19691690d3d237759d5ab8c3521e362423eef44f5e5234f7cb507ffc",
    "patched": "e4558b547b4878fcc22a3143d4db3e9dab5f456b5d9c6dc9b6d5abeaa5ca0666",
}
DOOR_FILES = {f"calibration/oracles/lang-library/lx3-check/{file}" for file in ("main.go", "main_test.go")}
STOCK_FILES = DOOR_FILES | {"pkg/lang/reader.go", "pkg/lang/types.go"}

# The reviewed F264-R7 counter distribution. Its hosts use patch 0001 only.
COUNTER_FILES = {
    "counter.py": "8fe9ee85b55d90c8fc33dec3ea88b0ff7fc429dbf1c9b997a21567b1cf6d8b12",
    "native_sites.py": "14ee7299105b5139de7e2c29e755834d529e57c52cc9f14eeb42d6e597b62100",
    "hosts/pristine.cjs": "02e872c860d060c83aa25a95439e9aeaa7632535b1ccc9c6dfdd33d1db08d01a",
    "hosts/derived.cjs": "507a824f9d2e8e3bad6ad2724dd882ccb2e5b6a62b7cd8713fc0d771070b2ea1",
    "hosts/0001.wasm.gz": "5bebd77c564e03f158176b54ce842207535e117e70075b8d8c6029021df5f754",
}
FORM_FLOORS = {"F1": (1, 5), "F2": (1, 5), "F3": (1, 2), "F4": (1, 5), "F5": (1, 5)}
RULE = "9acb15f1d5169265a0d4532746a35e3c27631ee699d83feae2a6ad6aaf4b3510"


def seed_for(mode):
    return {"later": PROVING_SEED, "rehearsal": REHEARSAL_SEED}[mode]


def frame(mode, scope, seed, originals):
    if (mode not in ("later", "rehearsal") or scope != SCOPE
            or type(seed) is not int or seed != seed_for(mode) or originals != "all"):
        raise ValueError("wrong F270 census mode, scope, seed or size")


def in_scope(name):
    path = PurePosixPath(name)
    return (path.as_posix() == str(name) and not path.is_absolute() and ".." not in path.parts
            and path.suffix == ".py" and not EXCLUDED.intersection(path.parts))


def verify_door_diffs(prereg, repository):
    for role, parent, paths in (("stock", STOCK_PARENT, STOCK_FILES),
                                ("patched", PATCHED_PARENT, DOOR_FILES)):
        commit = prereg[role]["commit"]
        if base.offline_git(repository, "rev-list", "--parents", "-n", "1", commit).decode().split() != [commit, parent]:
            raise ValueError(f"{role} door parent differs")
        changed = base.offline_git(repository, "diff", "--no-renames", "--name-only", "-z", parent, commit)
        if set(changed.decode().split("\0")[:-1]) != paths:
            raise ValueError(f"{role} door changed paths differ")
        diff = base.offline_git(repository, "diff", "--no-ext-diff", "--no-renames", "--full-index",
                                "--binary", parent, commit)
        if base.digest(diff) != prereg["door_diff_sha256"][role]:
            raise ValueError(f"{role} door full source diff differs")
    for path in sorted(DOOR_FILES):
        stock = base.offline_git(repository, "show", f"{prereg['stock']['commit']}:{path}")
        patched = base.offline_git(repository, "show", f"{prereg['patched']['commit']}:{path}")
        if stock != patched:
            raise ValueError("the two calibration door sources differ")


def applicable_indexes(cases):
    return [i for i, case in enumerate(cases) if "unavailable" not in case]


def observations(data, cases):
    rows = base.observations(data, cases)
    for row in rows:
        if row["observed"] and "stop_class" not in row:
            continue
        if (not row["observed"] and isinstance(row.get("stop_class"), str)
                and row["stop_class"] in STOP_CLASSES):
            continue
        # A completed reading in another dialect has no typed Python stop.
        if not row["observed"] and row["dialect"] != "python" and "stop_class" not in row:
            row["stop_class"] = "unclassified"
            continue
        raise ValueError("invalid stop_class for calibration observation")
    return rows


def read_stage(cases, native, stock):
    indexes = applicable_indexes(cases)
    outcomes, grades, doors = [], [], []
    for batch in base.chunks(indexes):
        group = [cases[i] for i in batch]
        try:
            native_rows = base.native_grades(native, group, census=True)
        except (OSError, ValueError, RecursionError, subprocess.SubprocessError):
            native_rows = [{"accepted": None}] * len(group)
        try:
            reply = base.invoke([stock], base.batch_request(group), timeout=2400)
            door_rows = observations(reply, group)
        except (OSError, ValueError, RecursionError, subprocess.SubprocessError):
            door_rows = [None] * len(group)
        for i, grade, door in zip(batch, native_rows, door_rows, strict=True):
            summary = None if door is None else {
                k: door[k] for k in ("observed", "skipped", "stop_class") if k in door
            }
            outcomes.append(dict(index=i, graded=type(grade["accepted"]) is bool, door=summary))
        grades.extend(native_rows)
        doors.extend(door_rows)
    return outcomes, grades, doors


def refused(row):
    return not row["graded"] or row["door"] is None or not row["door"]["observed"]


def projection(cases, outcomes, binding, stage):
    originals = {base.file_identity(case): i for i, case in enumerate(cases) if case["mutation"] == "original"}
    rows = []
    for row in outcomes:
        if refused(row):
            case = cases[row["index"]]
            original = originals[base.file_identity(case)]
            rows.append({**row, "sha256": case["sha256"], "bytes": base.projection_source_size(case),
                         "original_index": original, "original_bytes": base.projection_source_size(cases[original])})
    sizes = {row["original_index"]: row["original_bytes"] for row in rows}
    return dict(binding=binding, stage=stage, complete=True, outcomes=outcomes,
                refused=len(rows), rows_written=len(rows), rows=rows,
                refused_files=len(sizes), refused_file_byte_sizes=sorted(sizes.values()))


def validate_projection(cases, record, binding, stage):
    outcomes = record["outcomes"]
    actual = [row["index"] for row in outcomes]
    if actual != applicable_indexes(cases):
        raise ValueError("stock projection omitted, duplicated or reordered cases")
    for row in outcomes:
        if type(row["index"]) is not int or type(row["graded"]) is not bool or set(row) != {"index", "graded", "door"}:
            raise ValueError("invalid stock projection outcome")
        door = row["door"]
        if door is not None:
            if (not isinstance(door, dict) or type(door.get("observed")) is not bool
                    or not isinstance(door.get("skipped"), str)):
                raise ValueError("invalid stock projection door outcome")
            fields = {"observed", "skipped"}
            if not door["observed"]:
                fields.add("stop_class")
                if door.get("stop_class") not in STOP_CLASSES:
                    raise ValueError("invalid stock projection stop class")
            if set(door) != fields or (door["observed"] and door["skipped"]):
                raise ValueError("inconsistent stock projection door outcome")
    if base.json_bytes(record) != base.json_bytes(projection(cases, outcomes, binding, stage)):
        raise ValueError("stock projection incomplete or misbound")
    return outcomes


def memory_only(row):
    door = row["door"]
    return door is not None and door == dict(observed=False, skipped="", stop_class=MEMORY)


def classify(scope, cases, stages):
    if len(stages) not in (1, 2) or (len(stages) == 2) != any(map(refused, stages[0])):
        raise ValueError("a first stock fault requires exactly one whole retry")
    if any(not row["graded"] for row in stages[-1]):
        raise ValueError("missing native grade after the whole stock retry")

    families = {}
    for i, case in enumerate(cases):
        families.setdefault(base.file_identity(case), []).append(i)
    slots = {pair[0]["index"]: pair for pair in zip(*stages, strict=True)}
    separated = []
    for original in scope:
        key = base.file_identity({**original, "source_path": original["path"]})
        family = families[key]
        paired = [slots[index] for index in family if index in slots]
        unobserved = [
            row for pair in paired for row in pair
            if row["door"] is None or not row["door"]["observed"]
        ]
        if not unobserved:
            continue
        if (len(stages) != 2 or not all(map(memory_only, unobserved))
                or any(first["door"] != retry["door"] for first, retry in paired)):
            raise ValueError("unobserved stock case outside the two-stage memory rule")
        unobserved_cases = len(unobserved) // 2
        separated.append(dict(project=key[0], origin=key[1], source_path=key[2],
                              sha256=original["sha256"], bytes=base.projection_source_size(original),
                              cases=len(family), unobserved_cases=unobserved_cases,
                              observed_cases_removed=len(paired) - unobserved_cases,
                              unavailable_cases=len(family) - len(paired)))
    if 100 * len(separated) > len(scope):
        raise ValueError("set-apart exceeds 1 percent of scoped originals")
    return dict(scoped_originals=len(scope), case_slots=len(cases), set_apart=separated)


def stock_stages(directory, scope, cases, prereg_sha, projects, native, stock):
    # A directory is claimed before the first call. An interrupted phase
    # cannot be replayed under this preregistration.
    directory.mkdir()
    binding = base.digest(base.json_bytes(dict(preregistration_sha256=prereg_sha, projects=projects,
                                               scope=scope, cases=cases)))
    sealed, stages = [], []
    try:
        for stage in (1, 2):
            outcomes, grades, doors = read_stage(cases, native, stock)
            receipt = projection(cases, outcomes, binding, stage)
            validate_projection(cases, receipt, binding, stage)
            sealed.append(base.emit(directory / f"projection-{stage}.json", receipt))
            stages.append(outcomes)
            if stage == 1 and not receipt["refused"]:
                break
        decision = classify(scope, cases, stages)
    except BaseException:
        base.emit(directory / "stop.json", dict(binding=binding, stages=sealed))
        raise
    decision["stages"] = sealed
    return decision, grades, doors


def kept_cases(cases, disposition):
    excluded = {base.file_identity(row) for row in disposition["set_apart"]}
    return [case for case in cases if base.file_identity(case) not in excluded]


def read_disposition(run, active_projects, prereg, pre_sha, stock, source):
    scope = source["scope"]
    if any(not in_scope(row["path"]) for row in scope):
        raise ValueError("source inventory exceeds the F263 scope")
    cases = list(base.population_cases(scope, prereg["seed"], "all"))
    binding = base.digest(base.json_bytes(dict(preregistration_sha256=pre_sha, projects=stock["projects"],
                                               scope=scope, cases=cases)))
    directory = run / f"proof-stock-{active_projects}"
    if (directory / "stop.json").exists():
        raise ValueError("a stopped stock stage cannot admit cases")
    decision = base.read_sealed_json(directory / "disposition.json", stock["disposition_sha256"])
    sealed = decision["stages"]
    if not isinstance(sealed, list) or len(sealed) not in (1, 2):
        raise ValueError("invalid stock disposition stage count")
    if len(sealed) == 1 and (directory / "projection-2.json").exists():
        raise ValueError("a stock disposition omitted the retry projection")
    stages = [validate_projection(cases, base.read_sealed_json(directory / f"projection-{i}.json", seal),
                                  binding, i) for i, seal in enumerate(sealed, 1)]
    expected = {**classify(scope, cases, stages), "stages": sealed}
    if (decision != expected or source["cases"] != kept_cases(cases, decision)
            or stock["census"] != summary(decision)):
        raise ValueError("stock disposition or kept complement differs")
    for row in stock["rows"]:
        if "unavailable" not in row and (not row["door"]["observed"] or type(row["door"]["native"]) is not bool):
            raise ValueError("kept stock case lacks an observation or native grade")
    return decision


def summary(disposition):
    apart = disposition["set_apart"]
    return dict(scoped_originals=disposition["scoped_originals"], case_slots=disposition["case_slots"],
                files=len(apart), cases=sum(row["cases"] for row in apart),
                unobserved_cases=sum(row["unobserved_cases"] for row in apart),
                observed_cases_removed=sum(row["observed_cases_removed"] for row in apart),
                unavailable_cases=sum(row["unavailable_cases"] for row in apart),
                byte_sizes=sorted(row["bytes"] for row in apart))


def counter_view(source, stock, disposition):
    kept = {base.file_identity(row) for row in source["cases"] if row["mutation"] == "original"}
    scoped = [row for row in source["scope"] if (row["project"], row["origin"], row["path"]) in kept]
    excluded = {base.file_identity(row) for row in disposition["set_apart"]}
    full = {(row["project"], row["origin"], row["path"]) for row in source["scope"]}
    if source["cases"] != kept_cases(source["cases"], disposition) or kept != full - excluded:
        raise ValueError("counter view differs from kept stock originals")
    source_view = {**source, "scope": scoped}
    stock_view = {**stock, "sources_sha256": base.digest(base.json_bytes(source_view))}
    return source_view, stock_view


def counter_counts(counter_dir, directory, native, node, source, stock, disposition):
    for name, seal in COUNTER_FILES.items():
        base.ensure_digest(counter_dir / name, seal, name)
    source_view, stock_view = counter_view(source, stock, disposition)
    # The counter consumes the kept originals only. The view binds the same
    # disposition as the full-scope stock reading.
    with TemporaryDirectory(dir=directory, prefix=".counter-") as scratch:
        sources_path, stock_path = Path(scratch) / "sources.json", Path(scratch) / "reading.json"
        base.emit(sources_path, source_view)
        seal = base.emit(stock_path, stock_view)
        reply = base.invoke([native, "-B", counter_dir / "counter.py", "--stock", stock_path,
                             "--stock-sha256", seal, "--sources", sources_path, "--node", node], timeout=14400)
    receipt = base.parsed(reply)
    forms = counter_forms(receipt, source_view, stock_view)
    receipt_sha = base.emit(directory / "counter.json", receipt)
    return forms, receipt_sha


def counter_forms(receipt, source_view, stock_view):
    if (receipt["status"] != "counted" or receipt["rule_sha256"] != RULE
            or receipt["stock_sha256"] != base.digest(base.json_bytes(stock_view))
            or receipt["sources_sha256"] != stock_view["sources_sha256"]
            or receipt["scope_rows"] != len(source_view["scope"])):
        raise ValueError("per-form count does not bind the kept stock view")
    return {form: [receipt["forms"][form]["D"], receipt["forms"][form]["C"]] for form in FORM_FLOORS}


def read_counter(directory, exercise_record, source, stock, disposition):
    receipt = base.read_sealed_json(directory / "counter.json", exercise_record["counter_sha256"])
    forms = counter_forms(receipt, *counter_view(source, stock, disposition))
    return forms, exercise_record["counter_sha256"]


def exercise(stock, source, forms, counter_sha, floors, active_projects, remaining, pre_sha, stock_sha):
    if (not isinstance(forms, dict) or set(forms) != FORM_FLOORS.keys()
            or any(not isinstance(pair, list) or len(pair) != 2
                   or any(type(n) is not int or n < 0 for n in pair) for pair in forms.values())):
        raise ValueError("invalid D/C exercise receipt")
    kept = {base.file_identity(row) for row in source["cases"] if row["mutation"] == "original"}
    stock_view = {**stock, "scope_trees": [tree for path, tree in zip(source["scope"], stock["scope_trees"], strict=True)
                                         if (path["project"], path["origin"], path["path"]) in kept]}
    result = base.exercise(stock_view, floors, active_projects, remaining, pre_sha, stock_sha)
    not_exercised = sorted(form for form, (minimum, _) in FORM_FLOORS.items() if forms[form][0] < minimum)
    pooled_or_clean_short = (result["decision"] != "pass"
                             or any(forms[form][1] < minimum for form, (_, minimum) in FORM_FLOORS.items()))
    if (pooled_or_clean_short or not_exercised) and active_projects < 5 and remaining > 0:
        decision = "extend"
    elif pooled_or_clean_short:
        decision = "stop"
    else:
        decision = "pass"
    result.update(decision=decision, next_project_count=active_projects + 1 if decision == "extend" else None)
    if decision == "pass":
        result.update(coverage="scoped" if not_exercised else "full", not_exercised=not_exercised)
    return {**result, "forms": forms, "counter_sha256": counter_sha,
            "disposition_sha256": stock["disposition_sha256"]}


def verify_exercise(path, seal, stock, source, disposition, floors, active_projects, remaining, pre_sha, stock_sha):
    filed = base.read_sealed_json(path, seal)
    forms, counter_sha = read_counter(path.parent, filed, source, stock, disposition)
    expected = exercise(stock, source, forms, counter_sha, floors, active_projects, remaining, pre_sha, stock_sha)
    if base.json_bytes(filed) != base.json_bytes(expected):
        raise ValueError("filed stock exercise differs")
    return expected


def reporting(stock, source, disposition, tree_misses):
    excluded = {base.file_identity(row) for row in disposition["set_apart"]}
    misses = {(row["project"], row["path"], row["sha256"]) for row in tree_misses}
    covered = {(row["project"], row["path"], row["sha256"])
               for row, tree in zip(source["scope"], stock["scope_trees"], strict=True)
               if tree["clean"] and (row["project"], row["origin"], row["path"]) in excluded}
    return {**summary(disposition), "disposition_sha256": stock["disposition_sha256"],
            "tree_compared": len(covered), "tree_misses": len(covered & misses)}
