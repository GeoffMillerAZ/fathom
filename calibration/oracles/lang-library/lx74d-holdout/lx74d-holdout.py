"""LX-74d holdout entry point (rulings T106 R4 to R9, F204 R4 and R5, F207).

Stages, each run by the independent operator from a clean checkout:

  freeze  ROWS SELECTION       format-only freeze of operator subject rows (F207-R3 b)
  screen  ROWS NODE ORACLE     one candidate's supply under T149-R3 (T149-R5 c); writes nothing
  native  SELECTION NODE ORACLE OUT --seed N
                               first check, seeding, second check, sealed plan (no product)
  native  ... --reproduce      the committed stop rule, for the reproduction control only
  product OUT NODE ORACLE --plan-sha256 HEX --candidate BIN --baseline BIN --binary-receipt FILE
                               B2, B3, B6 and B8 on the sealed plan
  b1      OUT --go GO --checkout DIR
                               B1 by its Go test, then the verdict

Every stage first checks the digest of every file it loads against
holdout-sources.sha256 and prints that manifest's SHA-256 as its first line
(F204-R4 g). Exit codes: 0 held, 1 FAIL (a bar failed, T106-R6 a), 2 refused
(a digest, a binding or an input), 3 inconclusive (a second-check floor short,
T106-R6 c), 4 instrument stop (no verdict, F207-R2 c and R3 d; and a first
check short, a subject's supply or a pooled floor, T149-R5 b).

Line numbers cited as `EV:n`, `P:n`, `COUNT:n` and `FREEZE:n` are those of
lx74d-evidence.py, lx74d_predict.py, lx74d-count.py and lx74d-freeze.py as
the manifest binds them. Those files are called, never edited.
"""
import argparse
import base64
import collections
import hashlib
import importlib.util
import json
import os
import random
import re
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
MANIFEST = HERE / "holdout-sources.sha256"
ADAPTER_PATH = "calibration/oracles/lang-library/lx74d-holdout/_adapter/delta.go"
B1_TEST = "TestLX74dPathWitnessDevelopmentReplay"

# T106-R4 a to h, in OUTCOMES order (EV:36-38). Labels i and j are never seeded.
HOLDOUT_LABELS = ("changed:level", "changed:body", "changed:both", "added", "removed", "unknown-occurrence",
                  "unknown-identity-ancestor", "unknown-identity-section")
J_LABELS = ("added", "removed", "changed:body", "unknown-occurrence")   # T106-R4 j
K_CAP = 200          # T106-R4 k: one file revision counts for at most 200 endpoints
K_FLOOR = 1000       # T106-R4 k: min(1,000, 8,271 // 5), count record lines 297-298
I_FLOOR = J_FLOOR = 30
# T149-R3, replacing the share of T106-R5: each subject's own supply, counted natively.
SUPPLY_K = 334       # a: usable repeat endpoints, one file revision counting for at most K_CAP
SUPPLY_I = 10        # b: natural file revisions with a path-tier clean pair
SUPPLY_J = 10        # c: natural statements, counted as floor j counts them
# B6 native baseline (T154-R3): the classes counted on a development or spent subject,
# each with the product shown to withhold the file whole. The LX-74c census counted
# in K8 on development, count record lines 121-123 ("K8 container 114 and setext 14
# before, container 114 and setext 8 after, no new cause"). The T140-R7 census of the
# three spent subjects counted container 29 and 31 and
# setext-after-unrecognized-front-matter 3 and 3, before and after. A class outside
# this list fails B6, with the class named.
B6_NATIVE_CAUSES = ("container", "setext", "setext-after-unrecognized-front-matter")
DIGEST = re.compile(r"^[0-9a-f]{64}$")
COMMIT = re.compile(r"^[0-9a-f]{40}$")
VIEW_FINGERPRINT = re.compile(r"^v1:sha256:[a-f0-9]{64}$")   # pkg/lang/view/delta.go:144

EV = P = COUNT = None


class Refused(Exception):
    """Exit 2: an input, a digest or a binding does not hold."""


class InstrumentStop(Exception):
    """Exit 4: the instrument cannot give a verdict."""


# --- F204-R4 g: the file digest manifest, checked before anything is loaded -------

def manifest_entries():
    out = []
    for line in MANIFEST.read_text().splitlines():
        digest, name = line.split("  ", 1)
        out.append((digest, name))
    return out


def verify_manifest(oracle=None, checkout=None):
    """Refuse on any digest mismatch; return the manifest's own SHA-256.

    A plain entry is relative to this directory, `oracle:` to the LX-74a oracle
    directory (checked when the stage takes one), `checkout:` to the candidate
    checkout of the b1 stage."""
    bad = []
    for digest, name in manifest_entries():
        if name.startswith("oracle:"):
            if oracle is None:
                continue
            path = Path(oracle) / name[len("oracle:"):]
        elif name.startswith("checkout:"):
            if checkout is None:
                continue
            path = Path(checkout) / name[len("checkout:"):]
        else:
            path = HERE / name
        try:
            got = hashlib.sha256(path.read_bytes()).hexdigest()
        except OSError:
            got = "missing"
        if got != digest:
            bad.append(f"{name}: {got}")
    if bad:
        raise Refused("file digest mismatch: " + "; ".join(bad))
    return hashlib.sha256(MANIFEST.read_bytes()).hexdigest()


def manifest_digest_of(name):
    return dict((n, d) for d, n in manifest_entries())[name]


def load():
    """Import the committed modules, unchanged (as P:13-15 loads the counter)."""
    global EV, P, COUNT
    if EV is None:
        sys.path.insert(0, str(HERE))
        spec = importlib.util.spec_from_file_location("lx74d_evidence", HERE / "lx74d-evidence.py")
        EV = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(EV)
        P, COUNT = EV.P, EV.COUNT
    return EV


def load_freeze():
    spec = importlib.util.spec_from_file_location("lx74d_freeze", HERE / "lx74d-freeze.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def write_new(path, data):
    with open(path, "x") as f:
        f.write(data)


def dump(obj):
    return json.dumps(obj, sort_keys=True, indent=1) + "\n"


# --- F207-R3 b: the format-only freeze -----------------------------------------

def freeze(rows):
    """Freeze subject rows {name, root, pin} as FREEZE:51-57 freezes its fixed pins.

    No subject is named here: the rows are the operator's input."""
    FREEZE = load_freeze()
    names = [row["name"] for row in rows]
    if not rows or len(set(names)) != len(names):
        raise Refused("expected one or more subject rows with distinct names")
    selection = []
    for row in rows:
        root, pin = Path(row["root"]).resolve(), row["pin"]
        # FREEZE:53, the pin must name the peeled commit.
        if FREEZE.git(root, "rev-parse", f"{pin}^{{commit}}").decode().strip() != pin:
            raise Refused("a pin does not name its peeled commit")
        # FREEZE:54, the first-parent walk, and FREEZE:55, its window of 1 to 200 commits.
        commits = FREEZE.git(root, "log", "--first-parent", "-n", "200", "--format=%H", pin, "--", "*.md").decode().splitlines()
        if not commits or len(commits) > 200 or len(set(commits)) != len(commits):
            raise Refused(f"wanted 1-200 distinct markdown commits, got {len(commits)}")
        # FREEZE:56, each commit's modified Markdown files by the committed `changed`.
        files = [r for c in commits for _, rs in [FREEZE.changed(root, c)] for r in rs]
        selection.append({"name": row["name"], "root": str(root), "pin": pin, "commits": commits, "files": files})
    return {"selection": selection, "revisions": sum(len(s["files"]) for s in selection)}   # FREEZE:63


def selection_digest(selection):
    """SHA-256 of the selection without its local clone roots (count record line 20)."""
    bare = dict(selection, selection=[{k: v for k, v in s.items() if k != "root"} for s in selection["selection"]])
    return sha256((json.dumps(bare, sort_keys=True, indent=2) + "\n").encode())


# --- the native stage: history, first check, seeding, second check, plan ---------

class Cached:
    """The two verified blobs of one revision, for COUNT.grade_revision."""

    def __init__(self, site, raw):
        self.by_oid = {site["before"]: raw[0], site["after"]: raw[1]}

    def blob(self, oid):
        return self.by_oid[oid]


def read_history(selection, node):
    """Natural revisions with their native labels and N1, and the seeding pool.

    Restates EV:724-732 with the product call at EV:730 replaced by the native
    half of Run.case: EV:216 (snapshot; P.apply_edits with no edits is the
    identity, P:65-66), EV:217 (P.predict) and EV:270 (EV.labels). The S14
    clause EV:271-272 needs an authored drop and does not apply."""
    sites, pool_docs = [], []
    for subject in selection["selection"]:                                           # EV:724
        blobs = COUNT.Stream(["git", "-C", subject["root"], "cat-file", "--batch"])  # EV:725
        try:                                                                         # EV:726
            for site in subject["files"]:                                            # EV:727
                raw = [blobs.blob(site[k]) for k in ("before", "after")]             # EV:728
                sides = [COUNT.snapshot(node, site["path"], x) for x in raw]         # EV:216
                predicted = P.predict(site["path"], sides)                           # EV:217
                found = EV.labels(sides, predicted)                                  # EV:270
                # N1 by the committed counter, COUNT:152-163 (n1_all, n1_usable).
                grade = COUNT.grade_revision(node, Cached(site, raw), dict(site, subject=subject["name"]))
                if sides[1]["present"] and sides[1]["pathUsable"] and EV.repeated_members(sides[1]):   # EV:731
                    pool_docs.append((subject["name"], site["path"], site["after"], raw[1], sides[1]))  # EV:732
                sites.append({"subject": subject["name"], "commit": site["commit"], "path": site["path"],
                              "before": site["before"], "after": site["after"], "labels": sorted(found),
                              "n1_all": grade["n1_all"], "n1_usable": grade["n1_usable"], "info": site_info(grade),
                              "_grade": grade})
        finally:                                                                     # EV:733
            blobs.close()                                                            # EV:734
    return sites, pool_docs


# F210-R3: the informational measures of T106-R4 and T106-R8, from the unchanged
# counter (COUNT:152-243), carried through the plan, the evidence and the verdict.
# No floor reads them.
INFO_FIELDS = ("n3_one_ancestor", "n3_depth", "n3_multiple_or_none", "n3_changed_carried_body", "path_entries",
               "n1_excluded", "n1_excluded_container", "unusable_side_members", "b7_answered", "b7_endpoints")


def site_info(grade):
    """One natural revision's informational counts, read off COUNT.grade_revision."""
    n3 = grade["n3a"]
    return {"n3_one_ancestor": n3.get("one-ancestor", 0), "n3_depth": n3.get("depth", 0),   # N3 split, COUNT:171-176
            "n3_multiple_or_none": n3.get("multiple-or-none", 0),
            "n3_changed_carried_body": grade["n3b"],                                       # N3, COUNT:178-181
            "path_entries": grade["path_entries"],                                         # N3 denominator, COUNT:166
            "n1_excluded": grade["n1_excluded"],                                           # repeat endpoints on unusable sides, COUNT:163
            # T149-R5 a: those whose cause key, COUNT:224-228, includes `container`.
            "n1_excluded_container": sum(n for key, n in grade["n1_excluded_causes"].items() if "container" in key.split("+")),
            "unusable_side_members": grade["path"].get("unusable-side-members:endpoints", 0),   # COUNT:115-116
            "b7_answered": grade["path_answered"],                                         # B7 numerator (N6), COUNT:220-223
            "b7_endpoints": sum(v for k, v in grade["base"].items() if k.endswith(":endpoints"))}   # B7 denominator: native section endpoints


def informational(sites, subjects):
    """Pooled and per-subject sums. A row that lacks a field is refused."""
    def total(rows):
        out = dict.fromkeys(INFO_FIELDS, 0)
        for row in rows:
            info = row.get("info")
            if not isinstance(info, dict) or any(not isinstance(info.get(k), int) for k in INFO_FIELDS):
                raise Refused("a natural revision lacks an informational field")
            for k in INFO_FIELDS:
                out[k] += info[k]
        return out
    return {"pooled": total(sites), "subjects": {name: total([s for s in sites if s["subject"] == name]) for name in subjects},
            "floor": "none"}


def public_site(site):
    return {k: v for k, v in site.items() if not k.startswith("_")}


def natural_counts(sites):
    """The native counter that replaces the unread `natural` of EV:736."""
    nat = collections.Counter()
    for site in sites:
        nat.update(site["labels"])
    return nat


def supply_figures(rows):
    """One subject's or the pool's figures from native rows: floors i, j, k (T106-R4) and the container share.

    The native stage and the screen both call this (T149-R5 c)."""
    i = sum("clean-pair" in s["labels"] for s in rows)
    j = sum(label in s["labels"] for s in rows for label in J_LABELS)
    k = sum(min(s["n1_usable"], K_CAP) for s in rows)
    every = sum(s["n1_all"] for s in rows)
    container = sum(s["info"]["n1_excluded_container"] for s in rows)
    return {"revisions": len(rows), "i_clean_pair_revisions": i, "j_natural_statements": j,
            "j_by_label": {label: sum(label in s["labels"] for s in rows) for label in J_LABELS},
            "k_usable_endpoints_capped": k, "n1_usable": sum(s["n1_usable"] for s in rows), "n1_all": every,
            # T149-R5 a: reported, read by no decision.
            "n1_excluded": sum(s["info"]["n1_excluded"] for s in rows), "n1_excluded_container": container,
            "container_share": [container, every]}


def supply_held(figures):
    """T149-R3 a to c for one subject."""
    return {"a": figures["k_usable_endpoints_capped"] >= SUPPLY_K, "b": figures["i_clean_pair_revisions"] >= SUPPLY_I,
            "c": figures["j_natural_statements"] >= SUPPLY_J}


def first_check(sites, subjects):
    """T106-R6 b as T149-R10 amends it: floors i, j and k pooled, and T149-R3 a to c for each subject."""
    pooled = supply_figures(sites)
    per = {name: supply_figures([s for s in sites if s["subject"] == name]) for name in subjects}
    held = {"i": pooled["i_clean_pair_revisions"] >= I_FLOOR,
            "j": pooled["j_natural_statements"] >= J_FLOOR,
            "k": pooled["k_usable_endpoints_capped"] >= K_FLOOR}
    supply = {name: supply_held(figures) for name, figures in per.items()}
    return {"floors": {"i": I_FLOOR, "j": J_FLOOR, "k": K_FLOOR},
            "supply_floors": {"a": SUPPLY_K, "b": SUPPLY_I, "c": SUPPLY_J},
            "pooled": pooled, "subjects": per, "held": held, "supply": supply,
            "holds": all(held.values()) and all(all(v.values()) for v in supply.values())}


def pool_order(pool_docs):
    """EV:737 verbatim: the pool deduplicated and sorted."""
    return sorted({(d[0], d[1], d[2]): d for d in pool_docs}.values(), key=lambda d: (d[0], d[1], d[2]))


def seed_rng(seed, label):
    return random.Random(f"{seed}:{label}")                                           # EV:743


def seed_cases(node, unique_docs, nat, seed, mode, labels_order):
    """The per-label seeding loop, EV:740-760, with only its stop rule changed.

    holdout: a label draws at most FLOOR - nat[label] seeds, none when that is
    zero or less, fewer only when the committed bound of 40 * FLOOR tries is
    reached (T106-R7 c, F204-R4 c). `order and` is the empty-pool stop guard
    (F207-R3 e): EV:748 would divide by zero.
    reproduce: the committed stop rule EV:747 with the ledger read as native
    labels: natural plus the labels every accepted seed carries, which is what
    EV:757 adds to `seed:graded` through EV:273-274 (F204-R5 b)."""
    FLOOR = EV.FLOOR
    drawn, carry, seeding, cases = collections.Counter(), collections.Counter(), {}, []
    for label in labels_order:                                                       # EV:740
        if label in EV.NOT_SEEDED or EV.SEEDERS.get(label) is None:                  # EV:741
            continue                                                                 # EV:742
        rng = seed_rng(seed, label)                                                  # EV:743
        order = list(unique_docs)                                                    # EV:744
        rng.shuffle(order)                                                           # EV:745
        tries = 0                                                                    # EV:746
        while keep_seeding(mode, label, order, nat, drawn, carry, tries, FLOOR):     # EV:747, the stop rule
            subject, path, oid, raw, side = order[tries % len(order)]                # EV:748
            tries += 1                                                               # EV:749
            pair = EV.SEEDERS[label](rng, raw, side)                                 # EV:750
            if pair is None or pair[0] == pair[1]:                                   # EV:751
                continue                                                             # EV:752
            probe = [COUNT.snapshot(node, path, x) for x in pair]                    # EV:753
            found = EV.labels(probe, P.predict(path, probe))
            if label not in found:                                                   # EV:754
                continue                                                             # EV:755
            ident = {"subject": subject, "seed_for": label, "base_blob": oid, "try": tries}   # EV:756
            # EV:757 (run.case) becomes a plan entry; EV:759-760 keep identity, path, digests and bytes.
            drawn[label] += 1
            carry.update(found)
            cases.append({"identity": ident, "path": path, "sha256": [sha256(x) for x in pair],
                          "source": [base64.b64encode(x).decode() for x in pair], "labels": sorted(found)})
        seeding[label] = {"quota": max(0, FLOOR - nat[label]), "drawn": drawn[label], "tries": tries}
    return cases, seeding


def keep_seeding(mode, label, order, nat, drawn, carry, tries, FLOOR):
    if mode == "holdout":
        return bool(order) and drawn[label] < FLOOR - nat[label] and tries < 40 * FLOOR
    if mode == "reproduce":
        return nat[label] + carry[label] < FLOOR and tries < 40 * FLOOR
    raise ValueError(mode)


def seed_line(case):
    """One seeds.jsonl line in the format of EV:759-760."""
    return json.dumps({"identity": case["identity"], "path": case["path"], "sha256": case["sha256"],
                       "source": case["source"]}, separators=(",", ":")) + "\n"


def userinfo_line(seed, unique_docs):
    """EV:761-770 verbatim, reproduce mode only: the B5 userinfo seed."""
    rng = random.Random(f"{seed}:userinfo-entry")                                     # EV:762
    for subject, path, oid, raw, side in unique_docs:                                # EV:763
        pair = EV.g_userinfo_entry(rng, raw, side)                                   # EV:764
        if pair:                                                                     # EV:765
            return json.dumps({"identity": {"seed_for": "B5-userinfo-entry", "base_blob": oid}, "path": path,   # EV:767
                               "sha256": [hashlib.sha256(x).hexdigest() for x in pair],                      # EV:768
                               "source": [base64.b64encode(x).decode() for x in pair]}, separators=(",", ":")) + "\n"   # EV:769
    return ""


def second_check(natural, seeded, empty_pool):
    """T106-R6 c: the native witness counts a to h over natural and seeded
    revisions. A label a seed carries besides its own counts here only."""
    counts = {}
    for label in HOLDOUT_LABELS:
        n = sum(label in s["labels"] for s in natural)
        m = sum(label in s["labels"] for s in seeded)
        counts[label] = {"natural": n, "seeded": m, "total": n + m}
    held = {label: c["total"] >= EV.FLOOR for label, c in counts.items()}
    return {"floor": EV.FLOOR, "counts": counts, "held": held, "empty_pool": empty_pool,
            "holds": all(held.values()) and not empty_pool}


def native_stage(a, manifest_sha):
    load()
    selection = json.loads(a.selection.read_bytes())
    a.out.mkdir(mode=0o700)
    node = COUNT.Stream([str(a.node), str(HERE / "lx74d-native.cjs"), str(a.oracle)])
    try:
        sites, pool_docs = read_history(selection, node)
        subjects = [s["name"] for s in selection["selection"]]
        first = first_check(sites, subjects)
        first["selection_sha256"] = selection_digest(selection)
        info = informational(sites, subjects)
        unique_docs = pool_order(pool_docs)
        nat = natural_counts(sites)
        if a.reproduce:
            cases, seeding = seed_cases(node, unique_docs, nat, a.seed, "reproduce", EV.OUTCOMES + EV.SHAPES)
            text = "".join(seed_line(c) for c in cases) + userinfo_line(a.seed, unique_docs)
            write_new(a.out / "seeds.jsonl", text)
            write_new(a.out / "reproduce.json", dump({"mode": "reproduce", "seed": a.seed, "first_check": first,
                                                      "informational": info,
                                                      "natural": dict(sorted(nat.items())), "seeding": seeding,
                                                      "seeds_sha256": sha256(text.encode())}))
            print(json.dumps({"mode": "reproduce", "seeds_sha256": sha256(text.encode())}, sort_keys=True))
            return 0
        write_new(a.out / "first-check.json", dump(dict(first, informational=info)))
        if not first["holds"]:
            # T149-R5 b: a short first check is an instrument stop, after its receipt is written.
            print(json.dumps({"first_check": first["held"], "supply": first["supply"], "result": "stop"}, sort_keys=True))
            return 4
        empty_pool = not unique_docs and any(EV.FLOOR - nat[label] > 0 for label in HOLDOUT_LABELS)
        cases, seeding = seed_cases(node, unique_docs, nat, a.seed, "holdout", HOLDOUT_LABELS)
    finally:
        node.close()
    natural = [public_site(s) for s in sites]
    seeded = [dict(c["identity"], drawn_for=c["identity"]["seed_for"], path=c["path"], sha256=c["sha256"],
                   source=c["source"], labels=c["labels"]) for c in cases]
    for s in seeded:
        del s["seed_for"]
    second = second_check(natural, seeded, empty_pool)
    plan = {"mode": "holdout", "seed": a.seed, "manifest_sha256": manifest_sha,
            "selection_sha256": first["selection_sha256"],
            "subjects": [{"name": s["name"], "root": s["root"], "pin": s["pin"]} for s in selection["selection"]],
            "first_check": first, "informational": info, "natural": natural, "seeded": seeded, "seeding": seeding,
            "second_check": second, "ready": first["holds"] and second["holds"]}
    text = dump(plan)
    digest = sha256(text.encode())
    write_new(a.out / "plan.json", text)
    write_new(a.out / "plan.sha256", digest + "\n")
    # The separate ready receipt is a reading aid. The product stage never reads it.
    write_new(a.out / "second-check.json", dump({"plan_sha256": digest, "ready": second["holds"], "second_check": second}))
    print(json.dumps({"plan_sha256": digest, "first_check": first["held"], "second_check": second["held"],
                      "empty_pool": empty_pool, "ready": plan["ready"]}, sort_keys=True))
    return 0 if plan["ready"] else 3


def screen_stage(a):
    """T149-R5 c: freeze one candidate and print its supply under T149-R3, by the native stage's own functions.

    No seed, no file, no plan, no product binary. It prints the three figures and
    held or short, and never the row's name, root or pin."""
    rows = json.loads(a.rows.read_bytes())["subjects"]
    if len(rows) != 1:
        raise Refused("the screen takes exactly one subject row")
    selection = freeze(rows)
    load()
    node = COUNT.Stream([str(a.node), str(HERE / "lx74d-native.cjs"), str(a.oracle)])
    try:
        sites, _ = read_history(selection, node)
    finally:
        node.close()
    figures = supply_figures(sites)
    held = supply_held(figures)
    print(json.dumps({"a_usable_endpoints_capped": figures["k_usable_endpoints_capped"],
                      "b_clean_pair_revisions": figures["i_clean_pair_revisions"],
                      "c_natural_statements": figures["j_natural_statements"],
                      "supply": "held" if all(held.values()) else "short"}, sort_keys=True))
    return 0


# --- the product stage ------------------------------------------------------------

def bind_plan(out, plan_sha256, manifest_sha):
    """Refuse unless the plan is the one whose digest the operator holds, made by
    this instrument, in holdout mode, with both decisions sealed in it as held."""
    if not DIGEST.match(plan_sha256 or ""):
        raise Refused("--plan-sha256 must be 64 lowercase hex digits")
    try:
        text = (out / "plan.json").read_bytes()
    except OSError:
        raise Refused("no plan: the native stage wrote none")
    if sha256(text) != plan_sha256:
        raise Refused("the plan does not match the digest given")
    plan = json.loads(text)
    if plan.get("mode") != "holdout":
        raise Refused("the plan is not a holdout plan")
    if plan.get("manifest_sha256") != manifest_sha:
        raise Refused("the plan was made under another manifest")
    if (out / "once").exists():
        raise Refused("this plan was already run")
    return plan


def confirm_checks(plan):
    """F207-R2 b: both decisions and their counts come from the bound plan, and
    are recomputed from its rows here. A separate receipt authorizes nothing."""
    natural, seeded = plan["natural"], plan["seeded"]
    names = [s["name"] for s in plan["subjects"]]
    if "informational" not in plan or informational(natural, names) != plan["informational"]:
        raise Refused("the plan's informational measures are missing or do not sum from its rows")
    first = first_check(natural, names)
    sealed = plan["first_check"]
    if (first["pooled"] != sealed["pooled"] or first["held"] != sealed["held"] or first["subjects"] != sealed["subjects"]
            or first["supply"] != sealed["supply"] or not sealed["holds"] or not first["holds"]):
        raise Refused("the first check does not hold on the plan's own rows")
    second = second_check(natural, seeded, plan["second_check"]["empty_pool"])
    if second != plan["second_check"] or not second["holds"]:
        raise Refused("the second check does not hold on the plan's own rows")
    if plan.get("ready") is not True:
        raise Refused("the plan is not ready")
    for case in seeded:
        if [sha256(base64.b64decode(x)) for x in case["source"]] != case["sha256"]:
            raise Refused("a seeded source does not match its recorded digest")


def check_binary_receipt(receipt_path, candidate, baseline):
    """F207-R3 g: both adapter binaries bound by digest to source commit, path
    and build command, built with the version stamp off. Refuse a binary that
    differs from the receipt."""
    try:
        receipt_bytes = Path(receipt_path).read_bytes()
        receipt = json.loads(receipt_bytes)
    except (OSError, ValueError):
        raise Refused("no readable binary receipt")
    adapter = manifest_digest_of("_adapter/delta.go")
    for role, binary in (("candidate", candidate), ("baseline", baseline)):
        row = receipt.get(role) or {}
        if not COMMIT.match(row.get("source_commit") or ""):
            raise Refused(f"{role}: the receipt names no source commit")
        if row.get("path") != ADAPTER_PATH or row.get("adapter_sha256") != adapter:
            raise Refused(f"{role}: the receipt does not bind the committed adapter source")
        if "-buildvcs=false" not in (row.get("build_command") or "").split():
            raise Refused(f"{role}: the build command does not turn the version stamp off")
        try:
            got = sha256(Path(binary).read_bytes())
        except OSError:
            got = "missing"
        if got != row.get("sha256"):
            raise Refused(f"{role}: the binary differs from the receipt")
    return sha256(receipt_bytes), receipt


def witness_check(plan, node_path, oracle):
    """F207-R2 c: before the object that opens the adapters is built, recompute
    the native labels of every plan case. A difference is an instrument stop."""
    roots = {s["name"]: s["root"] for s in plan["subjects"]}
    node = COUNT.Stream([str(node_path), str(HERE / "lx74d-native.cjs"), str(oracle)])
    drift = 0
    try:
        for name in roots:
            blobs = COUNT.Stream(["git", "-C", roots[name], "cat-file", "--batch"])
            try:
                for site in (s for s in plan["natural"] if s["subject"] == name):
                    raw = [blobs.blob(site[k]) for k in ("before", "after")]
                    sides = [COUNT.snapshot(node, site["path"], x) for x in raw]
                    drift += sorted(EV.labels(sides, P.predict(site["path"], sides))) != site["labels"]
            finally:
                blobs.close()
        for case in plan["seeded"]:
            pair = [base64.b64decode(x) for x in case["source"]]
            sides = [COUNT.snapshot(node, case["path"], x) for x in pair]
            drift += sorted(EV.labels(sides, P.predict(case["path"], sides))) != case["labels"]
    finally:
        node.close()
    if drift:
        raise InstrumentStop(f"witness drift before the adapters open: {drift} plan cases read other native labels")


def native_census(plan, out, node_path, oracle):
    """B6 native baseline: the LX-74c census over the plan's natural revisions.
    Its K8 classes are read from its output, not its exit code."""
    selection = {"selection": [{"name": s["name"], "root": s["root"],
                                "files": [{"path": x["path"], "before": x["before"], "after": x["after"]}
                                          for x in plan["natural"] if x["subject"] == s["name"]]}
                               for s in plan["subjects"]]}
    write_new(out / "census-selection.json", dump(selection))
    census = HERE.parent / "lx74c-holdout" / "census.py"
    subprocess.run([sys.executable, str(census), str(node_path), str(oracle), str(out / "census-selection.json"),
                    str(out / "census-native.json")], stdout=subprocess.DEVNULL)
    try:
        census = json.loads((out / "census-native.json").read_bytes())
        pooled, per_subject = census["pooled"], census["per_subject"]
    except (OSError, ValueError, KeyError, TypeError):
        raise InstrumentStop("the native census wrote no readable output")
    return census_verdict(pooled, per_subject)


def k8_counts(stats):
    """The native sides by K8 class and side, as counts."""
    return dict(sorted((key, n) for key, n in stats.items() if key.startswith("K8:") and n))


def census_verdict(pooled, per_subject=None):
    """T154-R5 d: the evidence holds the K8 counts for each subject and pooled; the printed line
    reads the pooled counts alone."""
    k8 = k8_counts(pooled)
    classes = sorted({key.split(":", 2)[2] for key in k8})
    outside = [c for c in classes if c not in B6_NATIVE_CAUSES]
    return {"k8": k8, "k8_by_subject": {name: k8_counts(stats) for name, stats in sorted((per_subject or {}).items())},
            "classes": classes, "allowed": list(B6_NATIVE_CAUSES), "outside": outside,
            "verdict": "fail" if outside else "held"}


def view_occurrence_exact(symbol, src):
    """pkg/lang/view/delta_markdown.go:51-70 (deltaReadMarkdownOccurrence), its `exact`."""
    node = symbol.get("node")
    if symbol.get("kind") != "DocChunk" or node is None or symbol.get("fingerprint_withheld") or \
            not VIEW_FINGERPRINT.match(symbol.get("signature_fingerprint") or ""):
        return False
    start, end = node.get("start_byte", 0), node.get("end_byte", 0)
    if start < 0 or end <= start or end > len(src) or (start > 0 and src[start - 1] != 0x0A) or \
            (end < len(src) and src[end] != 0x0A):
        return False
    first, _, body = src[start:end].partition(b"\n")
    if not symbol.get("body_fingerprint"):
        return view_empty_body(src, end - len(body), end)
    return bool(VIEW_FINGERPRINT.match(symbol["body_fingerprint"]))


def view_empty_body(src, start, end):
    """pkg/lang/view/delta_markdown.go:79-92 (deltaMarkdownEmptyBody)."""
    for i in range(start, end):
        c = src[i]
        if c in (0x20, 0x09, 0x0A):
            continue
        if c == 0x0D and i + 1 != len(src) and src[i + 1] == 0x0A:
            continue
        return False
    return True


def view_side_usable(result, src):
    """pkg/lang/view/delta_markdown.go:40-49 (deltaMarkdownSideUsable), the view's own usability test."""
    admitted = False
    for symbol in (result or {}).get("symbols") or []:
        if symbol.get("kind") == "DocChunk" and symbol.get("fingerprint_withheld") == "no-exact-node":
            return False
        admitted = admitted or view_occurrence_exact(symbol, src)
    return admitted


def withheld_whole(document, results):
    """The document shape of pkg/lang/view/delta_markdown.go:28-31: no entries and one
    symbol residual, `no-fingerprint`, over every symbol on both sides."""
    counts = [len((r or {}).get("symbols") or []) for r in results]
    symbol = [r for r in document.get("residuals") or [] if r["record"] == "symbol"]
    return not document.get("entries") and symbol == [{"record": "symbol", "reason": "no-fingerprint",
                                                         "before": counts[0], "after": counts[1]}]


def census_case(raw, sides, document, results):
    """F207-R2 a, T60-R9: the native-accepted sides of one file the view withholds whole."""
    accepted = [i for i in (0, 1) if sides[i]["present"] and sides[i]["usable"]]
    hits = [i for i in accepted if not view_side_usable(results[i], raw[i])]
    present = [i for i in (0, 1) if sides[i]["present"]]
    if not hits and present and accepted == present and withheld_whole(document, results):
        hits = present
    return hits


class Tap:
    """Keeps the candidate's last answer so B6 can read the door results of every case."""

    def __init__(self, adapter):
        self.adapter, self.last = adapter, None

    def ask(self, *args, **kw):
        self.last = self.adapter.ask(*args, **kw)
        return self.last

    def close(self):
        self.adapter.close()


def product_stage(a, manifest_sha):
    load()
    plan = bind_plan(a.out, a.plan_sha256, manifest_sha)
    confirm_checks(plan)
    receipt_sha, receipt = check_binary_receipt(a.binary_receipt, a.candidate, a.baseline)
    witness_check(plan, a.node, a.oracle)
    b6_native = native_census(plan, a.out, a.node, a.oracle)
    try:
        write_new(a.out / "once", a.plan_sha256 + "\n")
    except FileExistsError:
        raise Refused("this plan was already run")
    roots = {s["name"]: s["root"] for s in plan["subjects"]}
    run = EV.Run(a)                                                                  # opens both adapters (EV:201)
    run.cand = Tap(run.cand)
    run.b1 = (a.out / "b1-witness.jsonl").open("x")                                  # EV:721
    drift, census = 0, {"files": 0, "sides": 0, "cases": []}

    def grade(cls, ident, path, raw, labels):
        nonlocal drift
        sides, predicted, found, ok = run.case(cls, ident, path, raw)
        drift += sorted(found) != labels
        doc_bytes, _, results = run.cand.last
        hits = census_case(raw, sides, json.loads(doc_bytes), results)
        if hits:
            census["files"] += 1
            census["sides"] += len(hits)
            census["cases"].append(dict(ident, sides=hits))

    try:
        for name in roots:                                                           # EV:724, by plan oid
            blobs = COUNT.Stream(["git", "-C", roots[name], "cat-file", "--batch"])  # EV:725
            try:
                for site in (s for s in plan["natural"] if s["subject"] == name):
                    raw = [blobs.blob(site[k]) for k in ("before", "after")]         # EV:728
                    ident = {"subject": name, "commit": site["commit"], "path": site["path"]}   # EV:729
                    grade("history", ident, site["path"], raw, site["labels"])       # EV:730
            finally:
                blobs.close()
        for case in plan["seeded"]:                                                  # EV:757, on plan bytes
            ident = {"subject": case["subject"], "seed_for": case["drawn_for"], "base_blob": case["base_blob"],
                     "try": case["try"]}
            grade("seed", ident, case["path"], [base64.b64decode(x) for x in case["source"]], case["labels"])
        run.b1.close()                                                               # EV:798
        again = EV.Adapter(a.candidate)                                              # EV:836, B8
        b8_diff = sum(hashlib.sha256(again.ask(path, raw, author)[0]).hexdigest() != d   # EV:837
                      for (path, raw, author), d in zip(run.requests, run.digests))  # EV:838
        again.close()                                                                # EV:839
    finally:
        run.close()                                                                  # EV:841
    ledger = {}
    for label in ("clean-pair",) + HOLDOUT_LABELS:                                   # EV:842-850, a to h and i
        row = run.ledger[label]
        ledger[label] = {"natural": row["history:graded"], "seeded": row["seed:graded"],
                         "disagreed": row["history:disagreed"] + row["seed:disagreed"]}
    b6 = {"product": dict(census, verdict="fail" if census["files"] else "held"), "native": b6_native}
    b6["verdict"] = "fail" if "fail" in (b6["product"]["verdict"], b6_native["verdict"]) else "held"
    failed = sorted({r["bar"].split("-")[0] for r in run.receipts} | ({"B8"} if b8_diff else set())
                    | ({"B6"} if b6["verdict"] == "fail" else set()))
    if failed:
        verdict = "FAIL"
    elif drift:
        verdict = "STOP"          # F207-R2 c: drift after the adapters opened, no bar failed; the subject is spent
    else:
        verdict = "HELD"          # B1 follows in the b1 stage
    evidence = {"plan_sha256": a.plan_sha256, "manifest_sha256": manifest_sha, "binary_receipt_sha256": receipt_sha,
                "informational": plan["informational"],
                "binaries": {role: receipt[role] for role in ("candidate", "baseline")},
                "summary": dict(sorted(run.summary.items())), "ledger": ledger,
                "b8": {"requests": len(run.requests), "byte_differences": b8_diff}, "b6": b6,
                "receipts": len(run.receipts), "witness_drift_after_open": drift,
                "failed_bars": failed, "verdict": verdict}
    with (a.out / "receipts.jsonl").open("x") as f:                                  # EV:854-856
        for r in run.receipts:
            f.write(json.dumps(r, sort_keys=True) + "\n")
    write_new(a.out / "evidence.json", json.dumps(evidence, sort_keys=True, indent=2) + "\n")
    print(json.dumps({"verdict": verdict, "failed_bars": failed, "receipts": len(run.receipts),
                      "b8": evidence["b8"], "b6": b6["verdict"], "b6_native_k8_pooled": b6_native["k8"],
                      "witness_drift_after_open": drift}, sort_keys=True))
    return {"FAIL": 1, "STOP": 4, "HELD": 0}[verdict]


# --- the b1 stage -----------------------------------------------------------------

B1_OFFERED = re.compile(r"LX-74d B1 path replay offered: (\d+) endpoints on (\d+) sides\n")
B1_PASS = re.compile(r"LX-74d B1 path replay: (\d+) endpoints across (\d+) usable sides, zero mismatches\n")
B1_FAIL = re.compile(r"LX-74d B1 path replay: (\d+) mismatches across (\d+) endpoints and (\d+) usable sides\n")


def read_b1(log, sides, endpoints):
    """F207-R3 d and F210-R2 b to d. The offered counts are checked first, on
    both outcomes, against the sides and endpoints the evidence recorded: a
    difference, a skip, or a missing or damaged count line is an instrument
    stop. Offered and admitted are different fields: an unusable side stays
    offered and is a mismatch. With coverage established, any mismatch FAILs B1."""
    if f"--- SKIP: {B1_TEST}" in log:
        return {"verdict": "STOP", "why": "the B1 test skipped"}
    offered = B1_OFFERED.findall(log)
    if len(offered) != 1:
        return {"verdict": "STOP", "why": "no single offered count line"}
    got = {"offered_endpoints": int(offered[0][0]), "offered_sides": int(offered[0][1])}
    if got != {"offered_endpoints": endpoints, "offered_sides": sides}:
        return dict(got, verdict="STOP", why="offered counts differ from the evidence",
                    expected={"offered_endpoints": endpoints, "offered_sides": sides})
    passed, failed = B1_PASS.findall(log), B1_FAIL.findall(log)
    named_pass, named_fail = f"--- PASS: {B1_TEST}" in log, f"--- FAIL: {B1_TEST}" in log
    if named_fail and not named_pass and len(failed) == 1 and not passed and int(failed[0][0]) > 0:
        return dict(got, verdict="FAIL", mismatches=int(failed[0][0]), admitted_endpoints=int(failed[0][1]),
                    admitted_sides=int(failed[0][2]))
    if named_pass and not named_fail and len(passed) == 1 and not failed:
        admitted = {"admitted_endpoints": int(passed[0][0]), "admitted_sides": int(passed[0][1])}
        if (admitted["admitted_endpoints"], admitted["admitted_sides"]) != (endpoints, sides):
            return dict(got, **admitted, verdict="STOP", why="a named pass admitted less than it was offered")
        return dict(got, **admitted, verdict="HELD", mismatches=0)
    return dict(got, verdict="STOP", why="no single outcome count line")


def offered_witness(path):
    """The sides and expected endpoints the B1 input offers, counted before the replay call.
    F211-R2: an input that is missing, unreadable or damaged offers nothing countable and
    returns None, read by the caller on the same path as a count that differs."""
    sides = endpoints = 0
    try:
        with open(path, "rb") as f:
            for line in f:
                expected = json.loads(line)["expected"]
                if not isinstance(expected, list):
                    return None
                sides += 1
                endpoints += len(expected)
    except (OSError, ValueError, KeyError, TypeError):
        return None
    return sides, endpoints


def final_verdict(evidence, b1):
    """F210-R2 e: a B1 stop hides nothing. A FAIL of B2, B3, B6 or B8 stands beside it.
    No informational measure is read here (F210-R3 c)."""
    failed = list(evidence["failed_bars"]) + (["B1"] if b1["verdict"] == "FAIL" else [])
    stops = (["witness-drift-after-open"] if evidence["verdict"] == "STOP" else []) + \
            (["B1"] if b1["verdict"] == "STOP" else [])
    verdict = "FAIL" if failed else "STOP" if stops else "PASS"
    return {"verdict": verdict, "failed_bars": failed, "instrument_stops": stops, "subject_spent": True}


def b1_stage(a, manifest_sha):
    evidence = json.loads((a.out / "evidence.json").read_bytes())
    if not isinstance(evidence.get("informational"), dict) or \
            any(k not in evidence["informational"].get("pooled", {}) for k in INFO_FIELDS):
        raise Refused("the evidence lacks an informational field")
    head = subprocess.check_output(["git", "-C", str(a.checkout), "rev-parse", "HEAD"]).decode().strip()
    if head != evidence["binaries"]["candidate"]["source_commit"]:
        raise Refused("the checkout is not the candidate's source commit")
    s = evidence["summary"]
    sides = s.get("history:B1-sides", 0) + s.get("seed:B1-sides", 0)
    endpoints = s.get("history:B1-endpoints", 0) + s.get("seed:B1-endpoints", 0)
    witness = (a.out / "b1-witness.jsonl").resolve()
    # F210-R2 a: what the replay is offered, recorded before the replay call. This runs
    # after the product stage opened and closed the adapters (evidence.json exists only
    # then), so a stop here is the second branch of F207-R2 c: the subject is spent and
    # every other bar keeps its result (F211-R2).
    offered = offered_witness(witness)
    if offered is None:
        b1 = {"verdict": "STOP", "why": "the B1 input is missing, unreadable or damaged"}
    elif offered != (sides, endpoints):
        b1 = {"verdict": "STOP", "why": "the B1 input does not hold what the evidence recorded",
              "offered_sides": offered[0], "offered_endpoints": offered[1]}
    else:
        env = dict(os.environ, LX74D_PATH_WITNESS_INPUT=str(witness))
        done = subprocess.run([str(a.go), "test", "-count=1", "-v", "-run", f"^{B1_TEST}$", "./pkg/lang/view"],
                              cwd=a.checkout, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        log = done.stdout.decode(errors="replace")
        write_new(a.out / "b1-test.log", log)
        b1 = read_b1(log, sides, endpoints)
    result = dict(final_verdict(evidence, b1), plan_sha256=evidence["plan_sha256"], manifest_sha256=manifest_sha,
                  checkout_head=head, offered={"sides": sides, "endpoints": endpoints}, b1=b1,
                  product=evidence["verdict"], informational=evidence["informational"])
    write_new(a.out / "verdict.json", json.dumps(result, sort_keys=True, indent=2) + "\n")
    print(json.dumps({k: result[k] for k in ("verdict", "failed_bars", "instrument_stops", "b1")}, sort_keys=True))
    return {"PASS": 0, "FAIL": 1, "STOP": 4}[result["verdict"]]


# --- command line -----------------------------------------------------------------

def parser():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="stage", required=True)
    f = sub.add_parser("freeze")
    f.add_argument("rows", type=Path, help='JSON {"subjects": [{"name", "root", "pin"}, ...]}')
    f.add_argument("selection", type=Path, help="new file")
    c = sub.add_parser("screen")
    c.add_argument("rows", type=Path, help='JSON {"subjects": [{"name", "root", "pin"}]}, one row')
    c.add_argument("node", type=Path)
    c.add_argument("oracle", type=Path)
    n = sub.add_parser("native")
    n.add_argument("selection", type=Path)
    n.add_argument("node", type=Path)
    n.add_argument("oracle", type=Path)
    n.add_argument("out", type=Path, help="new private directory")
    n.add_argument("--seed", type=int, required=True)
    n.add_argument("--reproduce", action="store_true", help="the committed stop rule (control b only); writes no plan")
    p = sub.add_parser("product")
    p.add_argument("out", type=Path, help="the directory the native stage wrote")
    p.add_argument("node", type=Path)
    p.add_argument("oracle", type=Path)
    p.add_argument("--plan-sha256", required=True)
    p.add_argument("--candidate", type=Path, required=True)
    p.add_argument("--baseline", type=Path, required=True)
    p.add_argument("--binary-receipt", type=Path, required=True)
    b = sub.add_parser("b1")
    b.add_argument("out", type=Path)
    b.add_argument("--go", type=Path, required=True)
    b.add_argument("--checkout", type=Path, required=True)
    return ap


def main(argv=None):
    a = parser().parse_args(argv)
    try:
        manifest_sha = verify_manifest(oracle=getattr(a, "oracle", None), checkout=getattr(a, "checkout", None))
        print(f"manifest-sha256 {manifest_sha}", flush=True)
        if a.stage == "freeze":
            out = freeze(json.loads(a.rows.read_bytes())["subjects"])
            write_new(a.selection, json.dumps(out, sort_keys=True, indent=2) + "\n")
            print(json.dumps({"revisions": out["revisions"], "files": [len(s["files"]) for s in out["selection"]],
                              "selection_sha256": selection_digest(out)}, sort_keys=True))
            return 0
        if a.stage == "screen":
            return screen_stage(a)
        if a.stage == "native":
            return native_stage(a, manifest_sha)
        if a.stage == "product":
            return product_stage(a, manifest_sha)
        return b1_stage(a, manifest_sha)
    except Refused as e:
        print(f"refused: {e}", file=sys.stderr)
        return 2
    except InstrumentStop as e:
        print(f"instrument stop: {e}", file=sys.stderr)
        return 4
    except Exception:
        # An unforeseen error gives no verdict: it must never read as a FAIL (exit 1).
        import traceback
        traceback.print_exc()
        print("instrument stop: unforeseen error", file=sys.stderr)
        return 4


if __name__ == "__main__":
    os.umask(0o077)
    raise SystemExit(main())
