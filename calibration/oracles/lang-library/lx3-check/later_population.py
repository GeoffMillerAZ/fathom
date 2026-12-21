#!/usr/bin/env python3
"""Run the independently operated Python later-population instrument."""

import argparse
import base64
import codecs
from contextlib import contextmanager
import fcntl
import gzip
from hashlib import sha256
from itertools import zip_longest
import json
import os
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import tempfile
import tokenize
from urllib.parse import urlsplit

from receipt_counts import check_state, compact_receipt
from replay import invoke, prefetch, ranked_sources, tally, variants
from verify_projection import validate_positions

HERE = Path(__file__).resolve().parent
LATER_SEED = 14013687105548239571
REHEARSAL_SEED = 2815093755226662103
EXERCISE_FLOORS = (10, 100)
ORIGINALS = 256
REFUSED_STOCK_ROWS = 2000
NATIVE_VERSION = "3.13.17"
CONTROL_IDS = ("R-a-star", "X-default-order")
CONTROLS = HERE / "later-controls.json"
SCRIPTS = ("later_population.py", "prepare.py", "replay.py", "receipt_counts.py", "verify_projection.py")
DOOR_PATHS = {
    "internal/extractor/dialects/python/testdata/python-grammar-identifiers.py",
    "internal/extractor/dialects/python/testdata/python-grammar-identifiers.py.golden.json",
    "internal/extractor/dialects/python/testdata/python-grammar-syntax-controls.json",
    "internal/extractor/tsengine/generated_grammar_controls_test.go",
    "internal/extractor/tsengine/grammars/PROVENANCE.md",
    "internal/extractor/tsengine/grammars/grammars.lock.json",
    "internal/extractor/tsengine/grammars/patches/python/0001-annotated-generic-comparison.patch",
    "internal/extractor/tsengine/grammars/patches/python/README.md",
    "internal/extractor/tsengine/grammars/python.wasm.gz",
    "internal/extractor/tsengine/python_grammar_test.go",
}
DOORS = ("stock", "patched")
SCOPE = "tracked-python-outside-vendor-and-node_modules"
LOCK_PATH = "internal/extractor/tsengine/grammars/grammars.lock.json"


def digest(data):
    return sha256(data).hexdigest()


def hex_id(value, width=64):
    return isinstance(value, str) and re.fullmatch(rf"[0-9a-f]{{{width}}}", value) is not None


def json_bytes(value):
    return (json.dumps(value, sort_keys=True, indent=2) + "\n").encode()


def unique_object(fields):
    result = {}
    for key, value in fields:
        if key in result:
            raise ValueError(f"duplicate receipt field: {key}")
        result[key] = value
    return result


def parsed(data):
    return json.loads(data, object_pairs_hook=unique_object)


def read_sealed_json(path, expected):
    data = path.read_bytes()
    if not hex_id(expected) or digest(data) != expected:
        raise ValueError(f"{path.name} digest differs")
    return parsed(data)


def emit(path, value):
    data = json_bytes(value)
    with path.open("xb") as f:
        f.write(data)
    return digest(data)


def exercise_decision(counts, floors, active, remaining):
    if all(actual >= minimum for actual, minimum in zip(counts, floors, strict=True)):
        return "pass"
    return "extend" if active < 5 and remaining > 0 else "stop"


def diagnostic_key(error):
    if (not isinstance(error, dict) or set(error) !=
            {"class", "message", "lineno", "offset", "end_lineno", "end_offset"}):
        raise ValueError("invalid native diagnostic fields")
    name, message = error["class"], error["message"]
    if not isinstance(name, str) or not name or not isinstance(message, str) or not message:
        raise ValueError("invalid native diagnostic identity")
    if any(error[k] is not None and type(error[k]) is not int
           for k in ("lineno", "offset", "end_lineno", "end_offset")):
        raise ValueError("invalid native diagnostic positions")
    return name, message


def loss_classes(controls):
    if not isinstance(controls, dict) or set(controls) != set(CONTROL_IDS):
        raise ValueError("the two control diagnostics are required")
    by_error = {}
    for ident in CONTROL_IDS:
        key = diagnostic_key(controls[ident])
        if ((key[1] == "invalid syntax" and ident != "R-a-star")
                or any(seen[1] == key[1] for seen in by_error)):
            raise ValueError("ambiguous control diagnostic requires an architect ruling")
        by_error[key] = ident
    return by_error


def byte_span(raw, encoding, start, end):
    """Map code-point boundaries without re-encoding untouched bytes."""
    decoder = codecs.getincrementaldecoder(encoding)()
    offsets = {0: len(codecs.BOM_UTF8) if raw.startswith(codecs.BOM_UTF8) else 0}
    count = 0
    for i in range(len(raw)):
        count += len(decoder.decode(raw[i:i + 1]))
        if count in (start, end):
            offsets.setdefault(count, i + 1)
        if count >= end:
            break
    if start in offsets and end in offsets:
        return offsets[start], offsets[end]
    return None


def repair_at_span(raw, error, control):
    line, column, end_line, end_column = (error[key] for key in ("lineno", "offset", "end_lineno", "end_offset"))
    if (any(type(position) is not int or position < 1 for position in (line, column, end_line, end_column))
            or line != end_line or column > end_column):
        return None
    physical = (match[0] for match in re.finditer(rb"[^\r\n]*(?:\r\n?|\n|$)", raw))
    try:
        encoding, _ = tokenize.detect_encoding(lambda: next(physical, b""))
        source = raw.decode(encoding)
        parts = re.split(r"(\r\n?|\n)", source)
        line_index = 2 * (line - 1)
        if line_index >= len(parts) or end_column > len(parts[line_index]) + 1:
            return None
        line_text = parts[line_index]
        line_start = sum(map(len, parts[:line_index]))
        start, end = line_start + column - 1, line_start + end_column - 1
        if control == "R-a-star":
            if (end - start != 1 or source[start:end] != "*"
                    or not line_text[:column - 1].rstrip(" \t").endswith("==")):
                return None
            inserted, inserted_bytes = "", b""
        elif control == "X-default-order":
            start = end
            inserted, inserted_bytes = "=0", b"=0"
        else:
            return None
        span = byte_span(raw, encoding, start, end)
        if span is None:
            return None
        first, last = span
        repaired = raw[:first] + inserted_bytes + raw[last:]
        if repaired.decode(encoding) == source[:start] + inserted + source[end:]:
            return repaired
    except (LookupError, SyntaxError, UnicodeError):
        return None
    return None


def encoded_source(raw):
    return {"sha256": digest(raw), "source": base64.b64encode(raw).decode()}


def mark_loss_repairs(exe, cases, grades, classes):
    candidates = []
    for index, (case, row) in enumerate(zip(cases, grades, strict=True)):
        if case.get("mutation") == "original" or row["accepted"] is not False:
            continue
        error = row["error"]
        control = classes.get((error["class"], error["message"]))
        if control is None:
            continue
        repaired = repair_at_span(data_bytes(case), error, control)
        if repaired is not None:
            candidates.append((index, control, encoded_source(repaired)))

    marks = {}
    for group in chunks(candidates):
        try:
            repaired_grades = native_grades(exe, [source for _, _, source in group])
        except ValueError:
            continue
        for (index, control, source), row in zip(group, repaired_grades, strict=True):
            if row == {"accepted": True}:
                marks[index] = {"control": control, "repaired_source_base64": source["source"]}
    return marks


def assert_patch_unspent(run):
    if (run / "patched-ledger.json").exists() or any(
            f.stat().st_size for f in (run / "patched-batches").glob("*.json")):
        raise ValueError("a patched output has already been written")


def census_module(prereg):
    if prereg.get("census_policy") == "F270":
        import proving_census

        return proving_census
    return None


def validate_originals(mode, originals):
    if mode not in ("later", "rehearsal", "extension-rehearsal"):
        raise ValueError("unknown population mode")
    if originals != ORIGINALS and not (originals == "all" and mode in ("later", "rehearsal")):
        raise ValueError("wrong population scope, seed or draw size")


def load_prereg(path, expected, diagnostics=None, *, withheld_path=None):
    prereg = read_sealed_json(path, expected)
    keys = {"schema_version", "mode", "scope", "seed", "originals", "exercise",
            "pins_sha256", "reserve_sha256", "controls_sha256", "diagnostics_sha256",
            "native", "node", "tree_host_sha256", "stock", "patched", "door_diff_sha256",
            "scripts", "selection", "planned_counts", "run_directory"}
    typed_census = isinstance(prereg, dict) and "census_policy" in prereg
    if typed_census:
        proof = census_module(prereg)
        if proof is None or "withheld_sha256" in prereg or withheld_path is not None:
            raise ValueError("wrong F270 census policy or legacy withheld list")
        keys.add("census_policy")
        keys.add("counter_files")
        if prereg.get("counter_files") != proof.COUNTER_FILES:
            raise ValueError("wrong F264 per-form counter file seals")
    if (not isinstance(prereg, dict) or set(prereg) - {"withheld_sha256"} != keys
            or type(prereg["schema_version"]) is not int or prereg["schema_version"] != 1):
        raise ValueError("invalid preregistration fields")
    mode = prereg["mode"]
    validate_originals(mode, prereg["originals"])
    if "withheld_sha256" in prereg:
        if prereg["originals"] != "all":
            raise ValueError("a withheld list requires a census")
        if withheld_path is None:
            raise ValueError("the preregistered withheld list is required")
        withheld = read_sealed_json(withheld_path, prereg["withheld_sha256"])
        if (not isinstance(withheld, list) or not withheld or not all(hex_id(value) for value in withheld)
                or len(set(withheld)) != len(withheld)):
            raise ValueError("a withheld list must contain distinct original digests")
        prereg["withheld"] = withheld
    elif withheld_path is not None:
        raise ValueError("the withheld list is absent from the preregistration")
    run = prereg["run_directory"]
    if not isinstance(run, str) or not Path(run).is_absolute() or str(Path(run).resolve()) != run:
        raise ValueError("preregistration must bind a canonical absolute run directory")
    if typed_census:
        proof.frame(mode, prereg["scope"], prereg["seed"], prereg["originals"])
    else:
        seed = LATER_SEED if mode == "later" else REHEARSAL_SEED
        if prereg["scope"] != SCOPE or prereg["seed"] != seed or type(prereg["seed"]) is not int:
            raise ValueError("wrong population scope, seed or draw size")
    floors = prereg["exercise"]
    if (not isinstance(floors, list) or len(floors) != 2 or
            any(type(n) is not int or n < 1 for n in floors)):
        raise ValueError("invalid stock exercise minimums")
    if mode != "extension-rehearsal" and tuple(floors) != EXERCISE_FLOORS:
        raise ValueError("wrong stock exercise minimums")
    for key in ("pins_sha256", "reserve_sha256", "controls_sha256", "tree_host_sha256"):
        if not hex_id(prereg[key]):
            raise ValueError(f"invalid preregistered {key}")
    door_diff = prereg["door_diff_sha256"]
    if typed_census:
        if (not isinstance(door_diff, dict) or set(door_diff) != set(DOORS)
                or any(not hex_id(seal) for seal in door_diff.values())):
            raise ValueError("F270 requires a full diff digest per door")
    elif not hex_id(door_diff):
        raise ValueError("invalid preregistered door_diff_sha256")
    if prereg["diagnostics_sha256"] is None:
        if mode == "later":
            raise ValueError("later population requires filed control diagnostics")
    elif not hex_id(prereg["diagnostics_sha256"]):
        raise ValueError("invalid control diagnostic digest")
    if mode == "later":
        if diagnostics is None:
            raise ValueError("filed rehearsal diagnostics are required before preparation or draw")
        loss_classes(read_sealed_json(diagnostics, prereg["diagnostics_sha256"]))
    scripts = prereg["scripts"]
    required_scripts = (*SCRIPTS, "proving_census.py") if typed_census else SCRIPTS
    if not isinstance(scripts, dict) or set(scripts) != set(required_scripts):
        raise ValueError("incomplete instrument script seal")
    for name, seal in scripts.items():
        ensure_digest(HERE / name, seal, name)
    selection = prereg["selection"]
    if mode == "later":
        if (not isinstance(selection, dict) or set(selection) != {"commitment_sha256", "architect_value"}
                or any(not hex_id(value) for value in selection.values())):
            raise ValueError("incomplete selection seals")
    elif selection is not None:
        raise ValueError("rehearsal must use spent pins")
    planned = prereg["planned_counts"]
    if (not isinstance(planned, dict) or set(planned) != {"accepted_originals", "rejected_mutants"}
            or any(type(n) is not int or n < 0 for n in planned.values())):
        raise ValueError("file the planned counts against the grade minimums")
    for role in DOORS:
        item = prereg[role]
        if (not isinstance(item, dict) or set(item) != {"commit", "exe_sha256", "raw_sha256"}
                or not hex_id(item["commit"], 40) or not hex_id(item["exe_sha256"])
                or not hex_id(item["raw_sha256"])):
            raise ValueError(f"invalid {role} door identity")
    if prereg["stock"]["raw_sha256"] == prereg["patched"]["raw_sha256"]:
        raise ValueError("stock and patched raw digests must differ")
    if typed_census and any(prereg[role]["raw_sha256"] != proof.RAW_BLOBS[role] for role in DOORS):
        raise ValueError("wrong F270 raw door blobs")
    native = prereg["native"]
    if (not isinstance(native, dict) or set(native) != {"version", "exe_sha256", "grader_sha256"}
            or native["version"] != NATIVE_VERSION or not hex_id(native["exe_sha256"])
            or not hex_id(native["grader_sha256"])):
        raise ValueError("invalid native oracle identity")
    node = prereg["node"]
    if (not isinstance(node, dict) or set(node) != {"version", "exe_sha256"}
            or node["version"] != "v26.12.0" or not hex_id(node["exe_sha256"])):
        raise ValueError("invalid tree host identity")
    return prereg


def load_project_list(path, expected):
    rows = read_sealed_json(path, expected)
    if not isinstance(rows, list):
        raise ValueError("pin manifest must be an ordered list")
    for row in rows:
        if not isinstance(row, dict) or set(row) != {"directory", "sha", "url"}:
            raise ValueError("invalid project pin fields")
        name, url = row["directory"], row["url"]
        if not isinstance(name, str) or not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]*", name):
            raise ValueError("invalid project directory")
        if not isinstance(url, str) or any(c.isspace() for c in url):
            raise ValueError("invalid project URL")
        origin = urlsplit(url)
        if (origin.scheme != "https" or not origin.hostname or origin.username or origin.password
                or origin.query or origin.fragment or not origin.path.strip("/")):
            raise ValueError("invalid project URL")
        if not hex_id(row["sha"], 40):
            raise ValueError("invalid project pin")
    return rows


def admitted_projects(prereg, pins, reserve):
    initial = load_project_list(pins, prereg["pins_sha256"])
    tail = load_project_list(reserve, prereg["reserve_sha256"])
    need = 1 if prereg["mode"] == "extension-rehearsal" else 3
    if census_module(prereg) is not None:
        if prereg["mode"] == "rehearsal" and len(tail) != 4:
            raise ValueError("F270 rehearsal requires its four ordered reserve pins")
    elif prereg.get("originals") == "all":
        need = 4 if prereg["mode"] == "later" else 3
        if tail:
            raise ValueError("a census requires an empty reserve")
    rows = initial + tail
    if len(initial) != need:
        raise ValueError("wrong number of initial project pins")
    for key in ("directory", "url"):
        if len({row[key] for row in rows}) != len(rows):
            raise ValueError(f"repeated project {key}")
    return initial, tail


def verify_checkout(clone, pin, read_git):
    if read_git(clone, "rev-parse", "refs/heads/corpus").decode().strip() != pin["sha"]:
        raise ValueError(f"{pin['directory']}: wrong checkout pin")
    origin = read_git(clone, "remote", "get-url", "origin").decode().strip()
    if origin != pin["url"]:
        raise ValueError(f"{pin['directory']}: wrong checkout origin")


def offline_git(root, *args):
    env = {**os.environ, "GIT_NO_LAZY_FETCH": "1", "GIT_ALLOW_PROTOCOL": ""}
    return subprocess.run(["git", "-C", root, *args], capture_output=True, check=True,
                          timeout=900, env=env).stdout


def isolated_clone(repos, pin):
    clone = repos / pin["directory"]
    if clone.is_symlink() or not (clone / ".git").is_dir():
        raise ValueError("every project requires its own isolated clone")
    return clone


def census_clone(repos, pin):
    clone = isolated_clone(repos, pin)
    verify_checkout(clone, pin, offline_git)
    offline_git(clone, "cat-file", "-e", f"{pin['sha']}^{{commit}}")
    return clone


def tracked_python(clone, pin, *, census=False, proving=False):
    read_git = offline_git if census else git
    verify_checkout(clone, pin, read_git)
    result = []
    for item in read_git(clone, "ls-tree", "-r", "-z", pin["sha"]).split(b"\0"):
        if not item:
            continue
        meta, raw = item.split(b"\t", 1)
        mode, kind, blob = meta.decode("ascii").split()
        path = PurePosixPath(raw.decode("utf-8"))
        if proving:
            if not proving.in_scope(path):
                continue
        elif path.suffix != ".py" or {"vendor", "node_modules"}.intersection(path.parts):
            continue
        if kind != "blob" or mode not in ("100644", "100755"):
            raise ValueError(f"{pin['directory']}: nonregular path in Python scope: {path}")
        if path.is_absolute() or ".." in path.parts or not hex_id(blob, 40):
            raise ValueError("invalid tracked Python path or blob")
        result.append((path.as_posix(), blob))
    return result


def git(root, *args):
    return invoke(["git", "-C", root, *args], timeout=900)


def population_cases(sources, seed, originals):
    rank = seed.to_bytes(8, "big")
    ranked = ranked_sources("python", sources, lambda r: (r["project"], r["origin"], r["path"]), rank)
    if originals == "all":
        identities = {(row["project"], row["origin"], row["path"]) for row in ranked}
        if not ranked or len(identities) != len(ranked):
            raise ValueError("census scope is empty or contains duplicate originals")
    else:
        if len(ranked) < ORIGINALS:
            raise ValueError("too few scoped files for the preregistered draw")
        ranked = ranked[:ORIGINALS]
    for entry in ranked:
        path, commit = entry["path"], entry["origin"]
        identity = f"python/{commit}/{path}"
        source = data_bytes(entry) if originals == "all" else base64.b64decode(entry["source"])
        for mutation, raw, applies in variants(source, identity, 2, rank):
            case = dict(dialect="python", project=entry["project"], origin=commit, source_path=path,
                        path=path, mutation=mutation)
            if applies:
                case.update(encoded_source(raw))
            else:
                case["unavailable"] = "no site for this mutation"
            yield case


def file_identity(case):
    return case["project"], case["origin"], case["source_path"]


def withheld_originals(cases, digests):
    originals = [case for case in cases if case["mutation"] == "original"]
    if 100 * len(digests) > len(originals):
        raise ValueError("withheld list exceeds 1 percent of the scoped files")
    listed = set(digests)
    matched = {}
    for rank, case in enumerate(originals):
        sha = case["sha256"]
        if sha not in listed:
            continue
        if sha in matched:
            raise ValueError("a withheld digest matches more than one scoped original")
        matched[sha] = (rank, file_identity(case))
    if matched.keys() != listed:
        raise ValueError("a withheld digest matches no scoped original")
    if any(rank < ORIGINALS for rank, _ in matched.values()):
        raise ValueError("a withheld original is in the first 256")
    return {identity: sha for sha, (_, identity) in matched.items()}


def remove_withheld(cases, originals):
    counts = dict.fromkeys(originals, 0)
    retained = []
    for case in cases:
        identity = file_identity(case)
        if identity in counts:
            counts[identity] += 1
        else:
            retained.append(case)
    record = [{"sha256": sha, "cases": counts[identity]} for identity, sha in originals.items()]
    return retained, record


def verify_census_sources(sources, seed, *, withheld_digests=None, withheld_record=None):
    expected = population_cases(sources["scope"], seed, "all")
    if withheld_digests:
        complete = list(expected)
        expected, record = remove_withheld(complete, withheld_originals(complete, withheld_digests))
        if json_bytes(withheld_record) != json_bytes(record):
            raise ValueError("withheld stock record differs from the scoped originals")
    missing = object()
    ordered = zip_longest(sources["cases"], expected, fillvalue=missing)
    for index, (actual, wanted) in enumerate(ordered, 1):
        if actual != wanted:
            raise ValueError(f"census case {index} differs from the ordered scoped population")


def population(repos, projects, seed, minimum_files, originals=ORIGINALS, *, proving=False):
    census = originals == "all"
    sources = []
    read_git = offline_git if census else git
    for pin in projects:
        directory, commit = pin["directory"], pin["sha"]
        clone = isolated_clone(repos, pin)
        paths = tracked_python(clone, pin, census=census, proving=proving)
        if len(paths) < minimum_files:
            raise ValueError("admitted project falls below the tracked Python supply floor")
        if not census:
            prefetch(clone, commit, [path for path, _ in paths])
        for path, blob in paths:
            content = read_git(clone, "cat-file", "blob", blob)
            sources.append(dict(project=directory, origin=commit, path=path, **encoded_source(content)))
    return sources, list(population_cases(sources, seed, originals))


def data_bytes(row):
    raw = base64.b64decode(row["source"], validate=True)
    if digest(raw) != row["sha256"]:
        raise ValueError("source digest differs")
    return raw


def chunks(rows, width=96):
    for start in range(0, len(rows), width):
        yield rows[start:start + width]


def batch_request(rows):
    for case in rows:
        data_bytes(case)
    return json_bytes([{"Path": case["path"], "Source": case["source"], "Oracle": ""} for case in rows])


def observations(data, cases):
    rows = parsed(data)
    if not isinstance(rows, list) or len(rows) != len(cases):
        raise ValueError("product reply differs from the population")
    result = []
    for row in rows:
        if not isinstance(row, dict) or row.get("native") is not None:
            raise ValueError("invalid product observation")
        if type(row.get("count")) is not int or row["count"] < 0:
            raise ValueError("invalid product diagnostic count")
        validate_positions(row.get("positions"), row["count"])
        observed = (row.get("dialect") == "python" and row.get("observed") is True
                    and row.get("incomplete") is False and row.get("skipped") == "")
        result.append({**row, "observed": observed})
    return result


def native_grades(exe, sources, *, census=False):
    native = HERE / "native-python.py"
    results = []
    with tempfile.TemporaryDirectory() as folder:
        root = Path(folder)
        for group in chunks(sources):
            paths = []
            for i, source in enumerate(group):
                path = root / f"{i}.py"
                path.write_bytes(data_bytes(source))
                paths.append(path)
            try:
                reply = invoke([exe, "-B", "-I", native, "python-diagnostics", *paths], timeout=60)
                replies = parsed(reply)
            except (OSError, subprocess.SubprocessError, ValueError, RecursionError) as error:
                results.extend({"accepted": None, "problem": type(error).__name__} for _ in group)
                continue
            if not isinstance(replies, list) or len(replies) != len(paths):
                if census:
                    raise ValueError(f"census stock incomplete native reply for {case_names(group)}")
                raise ValueError("native oracle gave an incomplete reply")
            for case, row in zip(group, replies, strict=True):
                if row == {"accepted": True}:
                    continue
                try:
                    if (not isinstance(row, dict) or row.get("accepted") is not False
                            or set(row) != {"accepted", "error"}):
                        raise ValueError("invalid native diagnostic reply")
                    diagnostic_key(row["error"])
                except ValueError as error:
                    if census:
                        name = case_names([case])
                        raise ValueError(f"census stock unusable native reply for {name}: {error}") from error
                    raise
            results.extend(replies)
    return results


def trees(node, blob, raw_sha, sources):
    rows = [{"sha256": r["sha256"], "source": r["source"]} for r in sources]
    response = parsed(invoke([node, "--disable-warning=ExperimentalWarning", HERE / "population_trees.cjs",
                              blob, raw_sha], json_bytes(rows), timeout=2400))
    if not isinstance(response, list) or len(response) != len(rows):
        raise ValueError("tree reply differs from the tracked source scope")
    for expected, observed in zip(rows, response, strict=True):
        if (not isinstance(observed, dict) or observed.get("sha256") != expected["sha256"]
                or type(observed.get("clean")) is not bool or type(observed.get("subscripted_type")) is not bool
                or not hex_id(observed.get("tree_sha256"))):
            raise ValueError("invalid tree observation")
    return response


def ensure_digest(path, expected, label):
    if not hex_id(expected) or digest(path.resolve().read_bytes()) != expected:
        raise ValueError(f"{label} digest differs")


def verify_doors(prereg, repository, artifacts):
    census = prereg.get("originals") == "all"
    read_git = offline_git if census else git
    go = ["env", "GOTOOLCHAIN=local", "go"] if census else ["go"]
    stock, patch = (prereg[which]["commit"] for which in DOORS)
    proof = census_module(prereg)
    if proof is not None:
        proof.verify_door_diffs(prereg, repository)
    else:
        if read_git(repository, "rev-parse", f"{patch}^").decode().strip() != stock:
            raise ValueError("stock is not the patched door's first parent")
        changed = read_git(repository, "diff", "--name-only", "-z", stock, patch).decode().split("\0")
        if set(filter(None, changed)) != DOOR_PATHS:
            raise ValueError("door diff contains files outside the cleared embedding commit")
        diff = read_git(repository, "diff", "--no-ext-diff", "--no-renames", "--full-index", "--binary", stock, patch,
                        "--", "pkg/lang", "internal/extractor", "calibration/oracles/lang-library/lx3-check")
        if digest(diff) != prereg["door_diff_sha256"]:
            raise ValueError("door source diff differs")
    for role in DOORS:
        identity = prereg[role]
        exe, blob = artifacts[role + "_exe"], artifacts[role + "_blob"]
        ensure_digest(exe, identity["exe_sha256"], role + " product executable")
        info = invoke([*go, "version", "-m", exe]).decode().splitlines()
        if (not any(line.strip() == f"build\tvcs.revision={identity['commit']}" for line in info)
                or not any(line.strip() == "build\tvcs.modified=false" for line in info)
                or not any(line.strip().endswith("/calibration/oracles/lang-library/lx3-check")
                           and line.strip().startswith("path\t") for line in info)):
            raise ValueError("product executable source identity differs")
        lock = parsed(read_git(repository, "show", f"{identity['commit']}:{LOCK_PATH}"))
        rows = [row for row in lock["grammars"] if row["blob"] == "python"]
        if (len(rows) != 1 or rows[0]["blob_sha256"] != identity["raw_sha256"]
                or digest(gzip.decompress(blob.read_bytes())) != identity["raw_sha256"]):
            raise ValueError(f"{role} grammar blob differs")


def verify_oracles(prereg, artifacts):
    native, node = artifacts["native"], artifacts["node"]
    for exe, role in [(native, "native"), (node, "node")]:
        ensure_digest(exe, prereg[role]["exe_sha256"], role + " executable")
    if invoke([native, "--version"]).decode().strip() != f"Python {NATIVE_VERSION}":
        raise ValueError("wrong native oracle version")
    if invoke([node, "--version"]).decode().strip() != prereg["node"]["version"]:
        raise ValueError("wrong Node host version")
    ensure_digest(HERE / "native-python.py", prereg["native"]["grader_sha256"], "native grader")
    ensure_digest(HERE / "population_trees.cjs", prereg["tree_host_sha256"], "tree host")


def run_control_diagnostics(prereg, controls_path, native):
    controls = read_sealed_json(controls_path, prereg["controls_sha256"])
    if controls != parsed(CONTROLS.read_bytes()):
        raise ValueError("native control source drift")
    if not isinstance(controls, dict) or set(controls) != {*CONTROL_IDS, "repair_controls"}:
        raise ValueError("expected diagnostic and repair control sources")
    data = []
    for ident in CONTROL_IDS:
        source = controls[ident]
        if not isinstance(source, str):
            raise ValueError("invalid native control source")
        data.append(encoded_source(source.encode()))
    actual = native_grades(native, data)
    if any(r["accepted"] is not False for r in actual):
        raise ValueError("native control diagnostic drift")
    diagnostic = dict(zip(CONTROL_IDS, [row["error"] for row in actual], strict=True))
    classes = loss_classes(diagnostic)
    if prereg["mode"] == "later" and digest(json_bytes(diagnostic)) != prereg["diagnostics_sha256"]:
        raise ValueError("native control diagnostic drift")
    repair_controls = controls["repair_controls"]
    data = [encoded_source(row["source"].encode(row.get("encoding", "utf-8"))) for row in repair_controls]
    grades = native_grades(native, data)
    marks = mark_loss_repairs(native, data, grades, classes)
    for i, (row, grade) in enumerate(zip(repair_controls, grades, strict=True)):
        actual = marks.get(i, {}).get("control")
        if grade["accepted"] is not False or actual != row["mark"]:
            raise ValueError(f"repair control {row['id']}: expected rejected with mark {row['mark']!r}, "
                             f"got {grade!r} and mark {actual!r}")
    return diagnostic


def attach_grade(case, observed, native):
    row = {key: value for key, value in case.items() if key != "source"}
    if "unavailable" not in row:
        row["door"] = {**observed, "native": native["accepted"]}
        if "error" in native:
            row["native_error"] = native["error"]
        if "problem" in native:
            row["native_problem"] = native["problem"]
    return row


def stock_observations(exe, applicable, *, census):
    result = []
    for group in chunks(applicable) if census else [applicable]:
        request = batch_request(group)
        try:
            reply = invoke([exe], request, timeout=2400)
            result.extend(observations(reply, group))
        except (OSError, subprocess.SubprocessError, ValueError, RecursionError) as error:
            if census:
                raise ValueError(f"census stock unusable door reply for {case_names(group)}: {error}") from error
            raise
    return result


def case_names(cases):
    return ", ".join(f"{case['project']}:{case['path']}:{case['mutation']}" for case in cases)


def projection_token(value):
    if value is None or isinstance(value, bool):
        return value
    return value if isinstance(value, str) and re.fullmatch(r"[A-Za-z0-9_.+-]{0,48}", value) else "other"


def projection_source_size(case):
    try:
        return len(base64.b64decode(case["source"], validate=True))
    except (KeyError, TypeError, ValueError):
        return None


def write_refused_stock(run, cases, failed, reason):
    originals, ranks = {}, {}
    for index, case in enumerate(cases):
        identity = case.get("project"), case.get("path")
        ranks.setdefault(identity, len(ranks))
        if case.get("mutation") == "original":
            originals.setdefault(identity, index)
    rows = []
    for index, case, reply in failed:
        identity = case.get("project"), case.get("path")
        sha = case.get("sha256")
        row = dict(index=index, sha256=sha if hex_id(sha) else None, bytes=projection_source_size(case),
                   kind="original" if case.get("mutation") == "original" else "mutant",
                   original_index=originals.get(identity), file_rank=ranks.get(identity))
        if reason == "door did not observe":
            count, positions = reply.get("count"), reply.get("positions")
            row.update(dialect=projection_token(reply.get("dialect")),
                       incomplete=projection_token(reply.get("incomplete")),
                       skipped=projection_token(reply.get("skipped")),
                       count=count if type(count) is int else None,
                       positions=len(positions) if type(positions) is list else None,
                       observed=projection_token(reply.get("observed")))
        else:
            row.update(accepted_type=type(reply.get("accepted")).__name__,
                       problem=projection_token(reply.get("problem")))
        rows.append(row)
    record = dict(ruling="F254", reason=reason if reason in ("missing native grade", "door did not observe") else "other",
                  cases=len(cases), refused=len(rows),
                  refused_originals=sum(row["kind"] == "original" for row in rows),
                  distinct_original_indexes=len({row["original_index"] for row in rows}),
                  rows_written=min(len(rows), REFUSED_STOCK_ROWS), rows=rows[:REFUSED_STOCK_ROWS])
    body = (json.dumps(record, sort_keys=True, indent=1) + "\n").encode()
    with tempfile.NamedTemporaryFile(dir=run, prefix="refused-stock-", suffix=".json", delete=False) as file:
        file.write(body)
        file.flush()
        os.fsync(file.fileno())


def refuse_stock_cases(cases, verdicts, predicate, reason, *, run, withheld=()):
    failed = [(index, case, row) for index, (case, row) in enumerate(zip(cases, verdicts, strict=True))
              if file_identity(case) not in withheld and not predicate(row)]
    if failed:
        write_refused_stock(run, cases, failed, reason)
        raise ValueError(f"census stock {reason}: {case_names(case for _, case, _ in failed)}")


def verify_withheld_observations(applicable, rows, withheld):
    for case, row in zip(applicable, rows, strict=True):
        if file_identity(case) in withheld and not (
            row.get("dialect") == "python" and row.get("incomplete") is True and row.get("skipped") == ""
            and type(row.get("count")) is int and row["count"] == 0 and row.get("positions") == []
            and row.get("observed") is False
        ):
            raise ValueError("withheld file has a stock row outside the incomplete Python class")


def stock_read(args, prereg, pre_sha, projects, artifacts):
    directory = args.run / f"stock-{args.projects}"
    if prereg.get("originals") != "all":
        return write_stock(directory, args, prereg, pre_sha, projects, artifacts)
    if directory.exists() or directory.is_symlink():
        raise ValueError("the stock reading for this prefix already exists")
    args.run.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=args.run, prefix=".census-stock-") as staging:
        pending = Path(staging) / "reading"
        seal = write_stock(pending, args, prereg, pre_sha, projects, artifacts)
        pending.rename(directory)
    return seal


def write_stock(directory, args, prereg, pre_sha, projects, artifacts):
    directory.mkdir(parents=True, exist_ok=True)
    if (directory / "reading.json").exists() or (directory / "sources.json").exists():
        raise ValueError("the stock reading for this prefix already exists")
    control = run_control_diagnostics(prereg, args.controls, artifacts["native"])
    minimum = 150 if prereg["mode"] == "later" else 1
    originals = prereg.get("originals", ORIGINALS)
    census = originals == "all"
    proof = census_module(prereg)
    if proof is not None:
        paths, cases = population(args.repos, projects, prereg["seed"], minimum, originals, proving=proof)
    else:
        paths, cases = population(args.repos, projects, prereg["seed"], minimum, originals)
    source_record = {"cases": cases, "scope": paths}
    if census:
        verify_census_sources(source_record, prereg["seed"])
    withheld = withheld_originals(cases, prereg["withheld"]) if "withheld" in prereg else {}
    applicable = [c for c in cases if "unavailable" not in c]
    control_sha = emit(directory / "diagnostics.json", control)
    disposition = None
    if proof is not None:
        evidence = args.run / f"proof-stock-{args.projects}"
        disposition, native, raw = proof.stock_stages(evidence, paths, cases, pre_sha, projects,
                                                      artifacts["native"], artifacts["stock_exe"])
        cases = proof.kept_cases(cases, disposition)
        kept = {file_identity(case) for case in cases}
        filtered = [(case, grade, door) for case, grade, door in zip(applicable, native, raw, strict=True)
                    if file_identity(case) in kept]
        applicable = [case for case, _, _ in filtered]
        native = [grade for _, grade, _ in filtered]
        raw = [door for _, _, door in filtered]
        source_record["cases"] = cases
    else:
        native = native_grades(artifacts["native"], applicable, census=census)
        if census:
            refuse_stock_cases(applicable, native, lambda row: type(row["accepted"]) is bool,
                               "missing native grade", run=args.run)
        raw = stock_observations(artifacts["stock_exe"], applicable, census=census)
        if census:
            if withheld:
                verify_withheld_observations(applicable, raw, withheld)
            refuse_stock_cases(applicable, raw, lambda row: row["observed"] is True,
                               "door did not observe", run=args.run, withheld=withheld)
    marks = mark_loss_repairs(artifacts["native"], applicable, native, loss_classes(control))
    observed = iter(enumerate(zip(raw, native, strict=True)))
    rows = []
    for case in cases:
        if "unavailable" in case:
            rows.append(attach_grade(case, None, None))
            continue
        index, (product, grade) = next(observed)
        row = attach_grade(case, product, grade)
        if index in marks:
            row["loss_repair"] = marks[index]
        rows.append(row)
    if withheld:
        source_record["cases"], withheld_record = remove_withheld(cases, withheld)
        rows = [row for row in rows if file_identity(row) not in withheld]
    scope_trees = trees(artifacts["node"], artifacts["stock_blob"], prereg["stock"]["raw_sha256"], paths)
    source_sha = emit(directory / "sources.json", source_record)
    record = dict(preregistration_sha256=pre_sha, projects=projects, sources_sha256=source_sha,
                  native_controls=control, diagnostics_sha256=control_sha, rows=rows, scope_trees=scope_trees)
    if withheld:
        record["withheld"] = withheld_record
    if disposition is not None:
        record["disposition_sha256"] = emit(evidence / "disposition.json", disposition)
        record["census"] = proof.summary(disposition)
    return emit(directory / "reading.json", record)


def read_stock(run, active, pre_sha, expected_stock, *, census_seed=None, withheld_digests=None,
               proving_prereg=None):
    directory = run / f"stock-{active}"
    stock = read_sealed_json(directory / "reading.json", expected_stock)
    if stock["preregistration_sha256"] != pre_sha:
        raise ValueError("stock reading belongs to another preregistration")
    if (("withheld" in stock) != bool(withheld_digests)
            or (withheld_digests and census_seed is None)):
        raise ValueError("withheld stock record does not match the preregistration")
    control = read_sealed_json(directory / "diagnostics.json", stock["diagnostics_sha256"])
    if control != stock["native_controls"]:
        raise ValueError("stock reading diagnostic controls differ")
    sources = read_sealed_json(directory / "sources.json", stock["sources_sha256"])
    cases, scope = sources["cases"], sources["scope"]
    case_keys = lambda case: {k: v for k, v in case.items()
                              if k not in ("source", "door", "native_error", "native_problem", "loss_repair")}
    if (len(cases) != len(stock["rows"]) or
            any(case_keys(a) != case_keys(b) for a, b in zip(cases, stock["rows"], strict=True))):
        raise ValueError("stock reading population differs")
    if len(scope) != len(stock["scope_trees"]):
        raise ValueError("stock tree scope differs")
    for case in cases:
        if "unavailable" not in case:
            data_bytes(case)
    for case, tree in zip(scope, stock["scope_trees"], strict=True):
        data_bytes(case)
        if case["sha256"] != tree["sha256"]:
            raise ValueError("stock tree source differs")
    if ("disposition_sha256" in stock) != (proving_prereg is not None):
        raise ValueError("stock disposition belongs to another census policy")
    if proving_prereg is not None:
        census_module(proving_prereg).read_disposition(run, active, proving_prereg, pre_sha, stock, sources)
    elif census_seed is not None:
        verify_census_sources(sources, census_seed, withheld_digests=withheld_digests,
                              withheld_record=stock.get("withheld"))
    return stock, sources


def read_prefix_inputs(sources_path, stock_path, expected_stock):
    stock = read_sealed_json(stock_path, expected_stock)
    sources = read_sealed_json(sources_path, stock["sources_sha256"])
    cases, rows = sources["cases"], stock["rows"]
    if len(cases) != len(rows):
        raise ValueError("stock reading population differs")
    return cases, rows


def compare_prefix(draw_sources, draw_stock, draw_sha, census_sources, census_stock, census_sha):
    earlier, earlier_rows = read_prefix_inputs(draw_sources, draw_stock, draw_sha)
    current, current_rows = read_prefix_inputs(census_sources, census_stock, census_sha)
    starts = [i for i, case in enumerate(current) if case["mutation"] == "original"]
    if (sum(case["mutation"] == "original" for case in earlier) != ORIGINALS
            or len(starts) < ORIGINALS):
        raise ValueError("expected the first 256 originals in both readings")
    end = starts[ORIGINALS] if len(starts) > ORIGINALS else len(current)
    if (json_bytes(current[:end]) != json_bytes(earlier)
            or json_bytes(current_rows[:end]) != json_bytes(earlier_rows)):
        raise ValueError("cases or stock rows differ for the first 256 ranked originals")
    return dict(originals=ORIGINALS, cases=end, draw_stock_sha256=draw_sha, census_stock_sha256=census_sha)


def prefix_command(argv):
    parser = argparse.ArgumentParser(description="Compare sealed stock rows on the first 256 originals")
    for role in ("draw", "census"):
        parser.add_argument(role + "_sources", type=Path)
        parser.add_argument(role + "_stock", type=Path)
        parser.add_argument(role + "_sha")
    print(json.dumps(compare_prefix(**vars(parser.parse_args(argv))), sort_keys=True))


def exercise_counts(stock):
    accepted = sum(case.get("mutation") != "original" and case.get("door", {}).get("native") is True
                   and diagnosed(case) for case in stock["rows"])
    withheld = {row["sha256"] for row in stock.get("withheld", ())}
    types = sum(row["clean"] and row["subscripted_type"] and (not withheld or row["sha256"] not in withheld)
                for row in stock["scope_trees"])
    return accepted, types


def diagnosed(case):
    door = case.get("door", {})
    return door.get("observed") is True and door["count"] > 0


def exercise(stock, floors, active, remaining, pre_sha, stock_sha):
    counts = exercise_counts(stock)
    decision = exercise_decision(counts, floors, active, remaining)
    return dict(preregistration_sha256=pre_sha, stock_sha256=stock_sha, counts=list(counts),
                floors=list(floors), decision=decision, next_project_count=active + 1 if decision == "extend" else None)


@contextmanager
def patch_lock(run):
    with (run / "patched.lock").open("a+b") as file:
        try:
            fcntl.flock(file, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError as exc:
            raise ValueError("a patched reading is already running") from exc
        assert_patch_unspent(run)
        yield


def withheld_totals(stock):
    if "census" in stock:
        census = stock["census"]
        return {"files": census["files"], "cases": census["cases"]} if census["files"] else None
    record = stock.get("withheld")
    if record is not None:
        return {"files": len(record), "cases": sum(row["cases"] for row in record)}
    return None


def patched_read(args, prereg, pre_sha, stock, source, artifacts):
    with patch_lock(args.run):
        bodies = args.run / "patched-batches"
        if bodies.exists() and not args.previous_fault:
            raise ValueError("name the fault from the no-letter attempt before retry")
        bodies.mkdir(exist_ok=True)
        applicable = [c for c in source["cases"] if "unavailable" not in c]
        patched = []
        proof = census_module(prereg)
        decode = proof.observations if proof is not None else observations
        for i, case_batch in enumerate(chunks(applicable)):
            # Persist stdout before interpreting it. A truncated nonempty
            # reply may contain a patched letter and spends this attempt.
            path = bodies / f"{i:04d}.json"
            request = batch_request(case_batch)
            with path.open("wb") as out:
                subprocess.run([artifacts["patched_exe"]], input=request, stdout=out,
                               stderr=subprocess.PIPE, check=True, timeout=2400)
                out.flush()
                os.fsync(out.fileno())
            patched.extend(decode(path.read_bytes(), case_batch))
        raw = iter(patched)
        rows = []
        for case, old in zip(source["cases"], stock["rows"], strict=True):
            if "unavailable" in old:
                rows.append(old)
                continue
            native = {"accepted": old["door"]["native"]}
            if "native_error" in old:
                native["error"] = old["native_error"]
            if "native_problem" in old:
                native["problem"] = old["native_problem"]
            rows.append(attach_grade(case, next(raw), native))
        scoped = [case for case, row in zip(source["scope"], stock["scope_trees"], strict=True) if row["clean"]]
        patched_trees = trees(artifacts["node"], artifacts["patched_blob"], prereg["patched"]["raw_sha256"], scoped)
        record = dict(schema_version=1, mode=prereg["mode"], preregistration_sha256=pre_sha, stock_sha256=args.stock_sha,
                      sources_sha256=stock["sources_sha256"], exercise_sha256=args.exercise_sha,
                      previous_fault=args.previous_fault, rows=rows, scope_trees=patched_trees)
        withheld = withheld_totals(stock)
        if withheld is not None:
            record["withheld"] = withheld
        return emit(args.run / "patched-ledger.json", record)


def verify_filed_ledger(run, filed, pre_sha):
    if filed is None or not filed.is_file():
        raise ValueError("the patched ledger digest has not been filed")
    approval = parsed(filed.read_bytes())
    if (not isinstance(approval, dict) or set(approval) != {"preregistration_sha256", "patched_ledger_sha256"}
            or approval["preregistration_sha256"] != pre_sha):
        raise ValueError("filed patched digest has the wrong population")
    seal = approval["patched_ledger_sha256"]
    return read_sealed_json(run / "patched-ledger.json", seal), seal


def grade_later(stock, ledger, sources, rehearsal=False):
    withheld = withheld_totals(stock)
    if (("withheld" in ledger) != (withheld is not None)
            or json_bytes(ledger.get("withheld")) != json_bytes(withheld)):
        raise ValueError("patched ledger changed the withheld population")
    problem = None
    try:
        loss_classes(stock["native_controls"])
    except ValueError as error:
        if not rehearsal:
            raise
        problem = str(error)
    lost, accepted_exercise_misses, tree_misses = [], [], []
    rows = ledger["rows"]
    def identity(case):
        return [case[key] for key in ("project", "origin", "source_path", "path", "mutation")]
    for old, new in zip(stock["rows"], rows, strict=True):
        if (identity(old) != identity(new) or old.get("sha256") != new.get("sha256")
                or old.get("unavailable") != new.get("unavailable")):
            raise ValueError("patched case population or source differs")
        if "unavailable" in old:
            continue
        a, b = old["door"], new["door"]
        if (a["native"] != b["native"] or old.get("native_error") != new.get("native_error")
                or old.get("native_problem") != new.get("native_problem")):
            raise ValueError("patched ledger changed native truth")
        if old["mutation"] == "original" or not diagnosed(old):
            continue
        if a["native"] is True and (b["observed"] is not True or diagnosed(new)):
            accepted_exercise_misses.append(identity(old))
        if a["native"] is False and not diagnosed(new):
            mark = old.get("loss_repair")
            item = dict(case=identity(old), sha256=old["sha256"], diagnostic=old["native_error"],
                        exception=mark["control"] if mark is not None else None)
            if mark is not None:
                item["repaired_source_base64"] = mark["repaired_source_base64"]
            lost.append(item)
    clean = [(case, old) for case, old in zip(sources["scope"], stock["scope_trees"], strict=True) if old["clean"]]
    for (case, old), new in zip(clean, ledger["scope_trees"], strict=True):
        if old["sha256"] != new["sha256"] or old["sha256"] != case["sha256"]:
            raise ValueError("patched tree source differs")
        if not new["clean"] or old["tree_sha256"] != new["tree_sha256"]:
            tree_misses.append({k: case[k] for k in ("project", "path", "sha256")})
    stats = dict(tally(rows, ["python"]))["python"]
    passed = (problem is None and check_state(stats) == "proven" and not accepted_exercise_misses and not tree_misses
              and all(item["exception"] for item in lost))
    report = dict(passed=passed, counts=stats, lost=lost, accepted_exercise_misses=accepted_exercise_misses,
                  tree_misses=tree_misses, diagnostic_match_problem=problem)
    if withheld is not None:
        report["withheld"] = withheld
    return report


def parse_args():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("phase", choices=("stock", "exercise", "patched", "count"))
    for key in ("run", "prereg", "pins", "reserve"):
        p.add_argument("--" + key, required=True, type=Path)
    p.add_argument("--prereg-sha", required=True)
    p.add_argument("--projects", required=True, type=int, choices=range(1, 6))
    for key in ("repo", "repos", "controls", "artifacts", "filed", "diagnostics", "withheld"):
        p.add_argument("--" + key, type=Path)
    p.add_argument("--counter", type=Path, help="reviewed F264-R7 counter directory")
    p.add_argument("--disposition-sha", help="filed F270 stock disposition digest")
    p.add_argument("--stock-sha")
    p.add_argument("--exercise-sha")
    p.add_argument("--previous-fault")
    p.add_argument("--previous-stock-sha")
    p.add_argument("--previous-exercise-sha")
    args = p.parse_args()
    required = {
        "stock": ("repo", "repos", "artifacts"),
        "exercise": ("stock_sha",),
        "patched": ("repo", "artifacts", "stock_sha", "exercise_sha"),
        "count": ("stock_sha", "exercise_sha", "filed"),
    }
    for name in required[args.phase]:
        if getattr(args, name) is None:
            p.error(f"{args.phase} requires --{name.replace('_', '-')}")
    if args.controls is None:
        args.controls = CONTROLS
    return args


def project_prefix(run, prereg, pre_sha, initial, tail, active, prior_stock_sha, prior_exercise_sha,
                   *, current_stock_sha=None, current_exercise_sha=None):
    if str(run.resolve()) != prereg["run_directory"]:
        raise ValueError("the run directory differs from the preregistration")
    proof = census_module(prereg)
    proving = proof is not None
    if prereg.get("originals") == "all" and not proving:
        if prior_stock_sha is not None or prior_exercise_sha is not None:
            raise ValueError("a census has no earlier prefix")
        if active != len(initial) or tail:
            raise ValueError("wrong project count for the fixed census")
        return initial
    projects = (initial + tail)[:active]
    if not len(initial) <= active == len(projects) <= 5:
        raise ValueError("wrong project count for the admitted reserve")
    if proving and active == len(initial) and (prior_stock_sha is not None or prior_exercise_sha is not None):
        raise ValueError("initial F270 pool cannot bind an earlier exercise")
    if active > len(initial):
        previous = active - 1
        stock, source = read_stock(run, previous, pre_sha, prior_stock_sha,
                                   proving_prereg=prereg if proving else None)
        path = run / f"stock-{previous}" / "exercise.json"
        remaining = len(initial) + len(tail) - previous
        if proving:
            disposition = proof.read_disposition(run, previous, prereg, pre_sha, stock, source)
            expected = proof.verify_exercise(path, prior_exercise_sha, stock, source, disposition,
                                             prereg["exercise"], previous, remaining, pre_sha, prior_stock_sha)
        else:
            prior = read_sealed_json(path, prior_exercise_sha)
            expected = exercise(stock, prereg["exercise"], previous, remaining, pre_sha, prior_stock_sha)
            if prior != expected:
                raise ValueError("reserve may add only the next project after a short exercise")
        if stock["projects"] != projects[:-1] or expected["next_project_count"] != active:
            raise ValueError("reserve may add only the next project after a short exercise")
    if proving and current_exercise_sha is not None:
        # The active exercise may admit a scoped read. It never authorizes
        # another prefix, which still requires an attested extend above.
        stock, source = read_stock(run, active, pre_sha, current_stock_sha, proving_prereg=prereg)
        if stock["projects"] != projects:
            raise ValueError("wrong stock project population")
        disposition = proof.read_disposition(run, active, prereg, pre_sha, stock, source)
        proof.verify_exercise(run / f"stock-{active}" / "exercise.json", current_exercise_sha,
                              stock, source, disposition, prereg["exercise"], active,
                              len(initial) + len(tail) - active, pre_sha, current_stock_sha)
    return projects


def main():
    args = parse_args()
    pre_sha = args.prereg_sha
    prereg = load_prereg(args.prereg, pre_sha, args.diagnostics, withheld_path=args.withheld)
    initial, tail = admitted_projects(prereg, args.pins, args.reserve)
    proof = census_module(prereg)
    proving = proof is not None
    current_seals = {}
    if proving and args.phase in ("patched", "count"):
        current_seals = dict(current_stock_sha=args.stock_sha, current_exercise_sha=args.exercise_sha)
    projects = project_prefix(args.run, prereg, pre_sha, initial, tail, args.projects,
                              args.previous_stock_sha, args.previous_exercise_sha, **current_seals)
    if args.phase in ("patched", "count") and prereg["mode"] == "extension-rehearsal":
        raise ValueError("extension rehearsal has no patched phase")
    if args.phase == "stock":
        artifacts = {k: Path(v) for k, v in parsed(args.artifacts.read_bytes()).items()}
        verify_oracles(prereg, artifacts)
        verify_doors(prereg, args.repo, artifacts)
        print(stock_read(args, prereg, pre_sha, projects, artifacts))
        return
    census_seed = prereg["seed"] if prereg["originals"] == "all" else None
    stock, source = read_stock(args.run, args.projects, pre_sha, args.stock_sha, census_seed=census_seed,
                               withheld_digests=prereg.get("withheld"), proving_prereg=prereg if proving else None)
    if stock["projects"] != projects:
        raise ValueError("wrong stock project population")
    floors = prereg["exercise"]
    remaining = len(initial) + len(tail) - args.projects
    exercise_path = args.run / f"stock-{args.projects}" / "exercise.json"
    if proving:
        disposition = proof.read_disposition(args.run, args.projects, prereg, pre_sha, stock, source)
        if args.phase == "exercise":
            if args.counter is None or args.artifacts is None:
                raise ValueError("F270 exercise requires its pinned counter and oracle artifacts")
            if args.disposition_sha != stock["disposition_sha256"]:
                raise ValueError("file the F270 stock disposition before exercise")
            if exercise_path.exists() or (exercise_path.parent / "counter.json").exists():
                raise ValueError("the stock exercise for this pool already exists")
            artifacts = {k: Path(v) for k, v in parsed(args.artifacts.read_bytes()).items()}
            verify_oracles(prereg, artifacts)
            forms, counter_sha = proof.counter_counts(args.counter, exercise_path.parent, artifacts["native"],
                                                      artifacts["node"], source, stock, disposition)
            decision = proof.exercise(stock, source, forms, counter_sha, floors, args.projects, remaining,
                                      pre_sha, args.stock_sha)
        else:
            decision = proof.verify_exercise(exercise_path, args.exercise_sha, stock, source, disposition,
                                             floors, args.projects, remaining, pre_sha, args.stock_sha)
    else:
        decision = exercise(stock, floors, args.projects, remaining, pre_sha, args.stock_sha)
    if args.phase == "exercise":
        print(json.dumps({**decision, "exercise_sha256": emit(exercise_path, decision)}))
        return
    if decision["decision"] != "pass":
        raise ValueError("short stock exercise refuses a patched reading")
    if not proving:
        attested = read_sealed_json(exercise_path, args.exercise_sha)
        if attested != decision:
            raise ValueError("filed stock exercise differs")
    if args.phase == "patched":
        assert_patch_unspent(args.run)
        artifacts = {k: Path(v) for k, v in parsed(args.artifacts.read_bytes()).items()}
        verify_oracles(prereg, artifacts)
        verify_doors(prereg, args.repo, artifacts)
        print(patched_read(args, prereg, pre_sha, stock, source, artifacts))
        return
    ledger, ledger_sha = verify_filed_ledger(args.run, args.filed, pre_sha)
    if (ledger["mode"] != prereg["mode"] or ledger["preregistration_sha256"] != pre_sha
            or ledger["stock_sha256"] != args.stock_sha
            or ledger["sources_sha256"] != stock["sources_sha256"] or ledger["exercise_sha256"] != args.exercise_sha):
        raise ValueError("filed patched ledger does not bind the admitted exercise")
    report = grade_later(stock, ledger, source, rehearsal=prereg["mode"] != "later")
    if proving:
        disposition = proof.read_disposition(args.run, args.projects, prereg, pre_sha, stock, source)
        report["census"] = proof.reporting(stock, source, disposition, report["tree_misses"])
        report.update(coverage=decision["coverage"], not_exercised=decision["not_exercised"])
        if report["passed"]:
            report["verdict"] = decision["coverage"]
    emit(args.run / "grade.json", report)
    full = json_bytes(ledger["rows"])
    with (args.run / "cases.json").open("xb") as file:
        file.write(full)
    binding = {key: ledger[key] for key in ("mode", "preregistration_sha256", "stock_sha256",
                                           "sources_sha256", "exercise_sha256")}
    binding["patched_ledger_sha256"] = ledger_sha
    emit(args.run / "population.json", binding)
    with (args.run / "count-receipt.json").open("xb") as file:
        file.write(compact_receipt({"python": ledger["rows"]}, digest(full), binding, withheld=report.get("withheld")))
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    if sys.argv[1:2] == ["compare-prefix"]:
        prefix_command(sys.argv[2:])
    else:
        main()
