"""Generate T45 comparison cases or run a reader-free native preflight.

Keep manifests, selected paths and comparison bytes in operator custody.
Only the aggregate receipt is suitable for relay.
"""
import argparse
import ast
from collections import Counter
from dataclasses import dataclass
import hashlib
import json
from pathlib import Path
import random
import re
import subprocess
import sys
import token
import tokenize

from controls import MINIMA_BY_SHAPE, SEED, varied
from native_count import SHAPES, Source, blob_paths, expanded
from pairs import send

BARS = ("B2", "B3", "B5", "B6", "B8")
TOTAL_MINIMA = {"B2": 300, "B3": 300, "B5": 200, "B6": 300, "B8": 300}
MIN_SHAPE = 30
PINNED_DIGESTS = {
    "python": "c2d16fe8332897836229aff307d1d9cb32432d405fa889f342ffe1830b1608c5",
    "ast.py": "7514eb7df98b1b76eab160ca2a83e6e9a9f3219a4659808cd9fd278b524ede1b",
    "tokenize.py": "1369f7f9e57c722d1627333b705aabfaf943c24680920942e773fd4e1776be2e",
    "token.py": "1d2ab814992e6afbd6f1e5323edcddd681f65f7679ad1eb87fe1357a433a5bdf",
    "ruff": "71f417319c8c4d45562034b44a4ff08e5a1b3dddab5b5c42d5df9800e86a6084",
}


@dataclass(frozen=True)
class Input:
    slot: int
    root: Path
    raw_path: bytes
    oid: str

    @property
    def path(self):
        return self.raw_path.decode("utf-8")

    def bytes(self):
        return subprocess.check_output(["git", "-C", self.root, "cat-file", "blob", self.oid])


def digest(data):
    return hashlib.sha256(data).hexdigest()


def verify_tools(ruff):
    paths = {"python": sys.executable, "ast.py": ast.__file__,
             "tokenize.py": tokenize.__file__, "token.py": token.__file__, "ruff": ruff}
    measured = {name: digest(Path(file).read_bytes()) for name, file in paths.items()}
    if sys.version_info[:3] != (3, 13, 16) or measured != PINNED_DIGESTS:
        raise ValueError("tool digest or Python version differs from the T43a pins")
    if subprocess.check_output([ruff, "--version"]).strip() != b"ruff 0.16.8":
        raise ValueError("Ruff version differs from the T43a pin")
    return measured


def get_population(manifest):
    raw = manifest.read_bytes()
    pins = json.loads(raw)
    if not isinstance(pins, dict) or set(pins) != {"subjects"} or not isinstance(pins["subjects"], list) or not pins["subjects"]:
        raise ValueError("manifest must contain a nonempty subjects array")
    seen, population, slots = set(), [], []
    for slot, pin in enumerate(pins["subjects"], 1):
        if not isinstance(pin, dict) or set(pin) != {"root", "commit"} or not all(isinstance(v, str) for v in pin.values()):
            raise ValueError("each subject must contain string root and commit")
        commit = pin["commit"]
        if not re.fullmatch(r"[0-9a-f]{40}", commit) or commit in seen:
            raise ValueError("each subject needs a distinct exact peeled commit")
        seen.add(commit)
        root = (manifest.parent / pin["root"]).resolve(strict=True)
        paths = blob_paths(root, commit)
        if not paths:
            raise ValueError(f"subject slot {slot} has no tracked .py files")
        population.extend(Input(slot, root, path, oid) for path, oid in paths.items())
        slots.append({"slot": slot, "files": len(paths)})
    return digest(raw), population, slots


def native(raw):
    try:
        source = Source(raw)
    except UnicodeError:
        return None, (), "encoding"
    except tokenize.TokenError:
        return None, (), "tokenizer"
    except SyntaxError:
        return None, (), "syntax"
    except ValueError:
        return None, (), "native-source"
    try:
        return source, tuple(source.candidates()), None
    except (IndexError, StopIteration, ValueError):
        return None, (), "native-boundary"


def by_shape(items):
    return Counter(item.shape for item in items)


def original_population(population):
    admissions, refused = {}, {}
    counts = {i.slot: Counter() for i in population}
    for i in population:
        raw = i.bytes()
        try:
            i.path
        except UnicodeDecodeError:
            reason, candidates = "filename-encoding", ()
        else:
            _, candidates, reason = native(raw)
        if reason:
            counts[i.slot]["refused:" + reason] += 1
            # Every eligible function, class or assignment starts a distinct
            # statement. A compound declaration cannot follow a semicolon on
            # the same line. A line admits at most one plus its semicolon
            # count; counting separators even in trivia can only overcount.
            upper = 1 + len(re.findall(br"\r\n|\r|\n|;", raw))
            refused[i] = (reason, upper)
            continue
        shape = by_shape(candidates)
        admissions[i] = shape
        counts[i.slot]["admitted_files"] += 1
        counts[i.slot].update({"eligible:" + key: n for key, n in shape.items()})
    return admissions, counts, refused


def add_bar(bars, bar):
    result = {"bars": {"paired": Counter(), "attainment": Counter()},
              "excluded_inputs": Counter(), "excluded_files": set(),
              "native_changes": Counter(), "rejected_sites": Counter(),
              "identity_residuals": Counter(), "paired_files": set()}
    bars[bar] = result
    return result


def exclude(result, item, reason):
    result["excluded_inputs"][reason] += 1
    result["excluded_files"].add(item)


def compare_b2(item, source, result, emit, ruff):
    copied, before, reason = native(expanded(source))
    if reason:
        exclude(result, item, "native-expanded:" + reason)
        return
    invocation = [ruff, "format", "--isolated", "--target-version", "py313", "--stdin-filename", item.path]
    proc = subprocess.run(invocation, input=copied.src, capture_output=True)
    if proc.returncode < 0:
        raise RuntimeError("Ruff process terminated by a signal")
    if proc.returncode:
        exclude(result, item, "ruff-refused")
        return
    printed, after, reason = native(proc.stdout)
    if reason:
        exclude(result, item, "native-printed:" + reason)
        return
    a, b = ({n.key: n for n in side} for side in (before, after))
    left_only, right_only = a.keys() - b.keys(), b.keys() - a.keys()
    if left_only or right_only:
        exclude(result, item, "native-identity-unpaired")
        result["identity_residuals"].update(before=len(left_only), after=len(right_only))
        return
    selected = [(n, b[n.key]) for n in before if n.key in b]
    for old, new in selected:
        result["bars"]["paired"][old.shape] += 1
        equal = old.regions == new.regions
        if equal and copied.src[old.start:old.end] != printed.src[new.start:new.end]:
            result["bars"]["attainment"][old.shape] += 1
        if not equal:
            result["native_changes"][old.shape] += 1
    result["paired_files"].add(item)
    if emit:
        send("B2", item.path, copied, printed, selected)


def check_whole(population, admissions, ruff, bars, emit):
    results = {bar: add_bar(bars, bar) for bar in ("B2", "B8") if emit in ("none", bar)}
    for item in population:
        if item not in admissions:
            continue
        source, candidates, reason = native(item.bytes())
        if reason:
            raise RuntimeError("immutable admitted blob failed repeated native read")
        if "B2" in results:
            compare_b2(item, source, results["B2"], emit == "B2", ruff)
        if "B8" in results:
            result = results["B8"]
            result["bars"]["attainment"].update(by_shape(candidates))
            result["bars"]["paired"].update(by_shape(candidates))
            result["paired_files"].add(item)
            if emit == "B8":
                send("B8", item.path, source, None, [(n, None) for n in candidates])


def check_mutations(population, admissions, bars, bar, emit):
    rng = random.Random(SEED)
    ordered = list(population)
    rng.shuffle(ordered)
    result = add_bar(bars, bar)
    achieved = result["bars"]["attainment"]
    target = MINIMA_BY_SHAPE[bar]
    for item in ordered:
        if item not in admissions:
            continue
        source, candidates, reason = native(item.bytes())
        if reason:
            raise RuntimeError("immutable admitted blob failed repeated native read")
        selected = list(candidates)
        rng.shuffle(selected)
        pending = []
        used_shapes = set()
        for decl in selected:
            if achieved[decl.shape] == target or decl.shape in used_shapes:
                continue
            content = varied(bar, source, decl, rng)
            if content is None:
                result["rejected_sites"]["no_edit_site:" + decl.shape] += 1
                continue
            transformed, new_candidates, reason = native(content)
            if reason:
                result["rejected_sites"]["native_refused:" + decl.shape] += 1
                exclude(result, item, "native-transformed:" + reason)
                break
            new = next((node for node in new_candidates if node.key == decl.key), None)
            if new is None:
                result["rejected_sites"]["lost_identity:" + decl.shape] += 1
                exclude(result, item, "native-identity-unpaired")
                break
            used_shapes.add(decl.shape)
            pending.append((decl, new, transformed))
        if item in result["excluded_files"]:
            continue
        for decl, new, transformed in pending:
            for region, old in decl.regions.items():
                if old != new.regions[region]:
                    result["native_changes"][decl.shape + ":" + region] += 1
            achieved[decl.shape] += 1
            result["bars"]["paired"][decl.shape] += 1
            result["paired_files"].add(item)
            if emit:
                send(bar, item.path, source, transformed, [(decl, new)])
        if all(achieved[shape] == target for shape in SHAPES):
            break


def aggregate(bars, admissions, refused):
    eligible = sum(sum(counts.values()) for counts in admissions.values())
    unknown = len(refused)
    results = {}
    for bar, r in bars.items():
        got = r["bars"]["attainment"]
        excluded = sum(sum(admissions[i].values()) for i in r["excluded_files"])
        # Original native refusals have no measurable eligible-symbol count.
        # Report that unknown separately rather than treating it as zero.
        ratio = excluded / eligible if eligible else None
        below = [shape for shape in SHAPES if got[shape] < MIN_SHAPE] if bar != "B2" else []
        per_slot = {}
        for i in r["excluded_files"]:
            slot = per_slot.setdefault(str(i.slot), {"files": 0, "eligible": 0})
            slot["files"] += 1
            slot["eligible"] += sum(admissions[i].values())
        results[bar] = {
            "by_shape": {shape: got[shape] for shape in SHAPES},
            "paired_by_shape": r["bars"]["paired"],
            "pooled_floor": TOTAL_MINIMA[bar],
            "meets_pooled_floor": sum(got.values()) >= TOTAL_MINIMA[bar],
            "shapes_below_floor": below,
            "paired_files": len(r["paired_files"]),
            "excluded_inputs": r["excluded_inputs"],
            "excluded_distinct_files": len(r["excluded_files"]),
            "excluded_distinct_files_by_slot": per_slot,
            "eligible_in_known_excluded_files": excluded,
            "known_excluded_eligible_share": ratio,
            "known_excluded_share_above_two_percent": ratio is not None and ratio > 0.02,
            "original_refusal_file_count_with_unknown_eligibility": unknown,
            "identity_residuals": r["identity_residuals"],
            "rejected_control_sites": r["rejected_sites"],
            "native_changes": r["native_changes"],
        }
    excluded_union = set().union(*(r["excluded_files"] for r in bars.values()))
    known_excluded = sum(sum(admissions[i].values()) for i in excluded_union)
    unknown_upper = sum(upper for _, upper in refused.values())
    numerator = known_excluded + unknown_upper
    denominator = eligible + unknown_upper
    campaign = {
        "all_campaign_bars_measured": set(bars) == set(BARS),
        "distinct_excluded_files": len(excluded_union | set(refused)),
        "known_excluded_eligible": known_excluded,
        "unknown_excluded_eligible_upper_bound": unknown_upper,
        "excluded_share_upper_bound": numerator / denominator if denominator else None,
        "upper_bound_numerator": numerator,
        "upper_bound_denominator": denominator,
        "two_percent_rule_proven": (set(bars) == set(BARS) and denominator > 0
                                    and numerator * 100 <= denominator * 2),
    }
    return eligible, results, campaign


def instrument_digest():
    here = Path(__file__).resolve().parent
    names = ("holdout.py", "native_count.py", "controls.py", "pairs.py")
    return digest("".join(digest((here / name).read_bytes()) for name in names).encode())


def preflight_for_emit(path, manifest_sha, tools, instrument):
    receipt = json.loads(path.read_text())
    if (receipt.get("mode") != "native-only-dry" or receipt.get("manifest_sha256") != manifest_sha
            or receipt.get("tools_sha256") != tools or receipt.get("instrument_sha256") != instrument
            or set(receipt.get("bars", ())) != set(BARS)):
        raise ValueError("preflight receipt does not match the sealed campaign")
    campaign = receipt.get("campaign", {})
    numerator = campaign.get("upper_bound_numerator")
    denominator = campaign.get("upper_bound_denominator")
    if (type(numerator) is not int or type(denominator) is not int
            or numerator < 0 or denominator <= 0 or numerator * 100 > denominator * 2
            or campaign.get("two_percent_rule_proven") is not True):
        raise ValueError("campaign-wide two-percent exclusion rule is unproved")
    return receipt


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--manifest", required=True, type=Path)
    cli.add_argument("--ruff", required=True, type=Path)
    cli.add_argument("--receipt", required=True, type=Path)
    cli.add_argument("--emit", choices=BARS, help="emit one bar's native case stream to stdout; omitted is dry")
    cli.add_argument("--preflight", type=Path, help="sealed native-only receipt required with --emit")
    args = cli.parse_args()
    if (args.emit is None) != (args.preflight is None):
        cli.error("--emit and --preflight are required together")
    ruff = args.ruff.resolve(strict=True)
    tools = verify_tools(ruff)
    manifest_sha, population, slots = get_population(args.manifest)
    instrument = instrument_digest()
    preflight = preflight_for_emit(args.preflight, manifest_sha, tools, instrument) if args.emit else None
    admissions, original_counts, refused = original_population(population)
    bars = {}
    if args.emit in (None, "B2", "B8"):
        check_whole(population, admissions, ruff, bars, args.emit or "none")
    for bar in ("B3", "B5", "B6"):
        if args.emit in (None, bar):
            check_mutations(population, admissions, bars, bar, args.emit == bar)
    eligible, results, campaign = aggregate(bars, admissions, refused)
    if preflight:
        if results[args.emit] != preflight["bars"][args.emit]:
            raise RuntimeError("emitted native accounting does not match preflight")
        campaign = preflight["campaign"]
    for slot in slots:
        slot["native_original"] = original_counts[slot["slot"]]
    receipt = {
        "mode": "emit" if args.emit else "native-only-dry",
        "manifest_sha256": manifest_sha,
        "tools_sha256": tools,
        "instrument_sha256": instrument,
        "campaign": campaign,
        "seed": SEED,
        "control_targets_per_shape": {bar: MINIMA_BY_SHAPE[bar] for bar in ("B3", "B5", "B6")},
        "shape_floor": MIN_SHAPE,
        "subjects": slots,
        "known_original_eligible": eligible,
        "bars": results,
    }
    args.receipt.write_text(json.dumps(receipt, indent=2, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
