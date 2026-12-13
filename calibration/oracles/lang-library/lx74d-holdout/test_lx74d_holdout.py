"""F204-R5 and F207 controls for the LX-74d holdout entry point (lx74d-holdout.py).

Each control is shown able to fail against the committed entry point
(lx74d-evidence.py) or a mutation of this one. Native tests need LX74D_NODE and
LX74D_ORACLE and build made-up public Markdown repositories in a temporary
directory. LX74D_ADAPTER and LX74D_BASELINE, builds of _adapter/delta.go from
the candidate and from main before heading paths, add the end-to-end census and
drift controls. LX74D_DEV_SELECTION, the frozen development
selection with its local clone roots, adds controls b, c and e on development
data. No holdout data is read."""
import base64
import collections
import contextlib
import hashlib
import io
import importlib.util
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
SPEC = importlib.util.spec_from_file_location("lx74d_holdout", HERE / "lx74d-holdout.py")
H = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(H)
NODE, ORACLE = os.environ.get("LX74D_NODE"), os.environ.get("LX74D_ORACLE")
ADAPTER, BASELINE = os.environ.get("LX74D_ADAPTER"), os.environ.get("LX74D_BASELINE")
DEV = os.environ.get("LX74D_DEV_SELECTION")
DEV_SEEDS_SHA256 = "8a174b27b39eea7b6b2e3f2d923b14b7a2bab9e18e6a9eae38c9c0f9cbafedbe"   # count record line 134
SEED = 4242


def git(root, *args):
    return subprocess.check_output(["git", "-C", str(root), "-c", "user.name=t", "-c", "user.email=t@example.test",
                                    "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", *args])


def document(n, level, after, container=False):
    """Twenty parents, each with one `Repeat` member: path-tier groups, made-up text.

    With container, the after side ends with a heading held in a list (T149-R5 a)."""
    lines = [f"# Intro {n}", "", "Text.", ""]
    for k in range(20):
        body = f"Body {k} of {n}" + (" changed" if after and k == 0 else "")
        lines += [f"# Parent {k}", "#" * level + " Repeat", "", body, ""]
    if container and after:
        lines += ["- item", "  ## Listed", ""]
    return ("\n".join(lines)).encode()


def make_repo(root, revisions, level, container=False):
    root.mkdir()
    git(root, "init", "-q", "-b", "main")
    (root / "README.txt").write_text("made-up\n")
    git(root, "add", ".")
    git(root, "commit", "-q", "-m", "root")
    (root / "docs").mkdir()
    for n in range(revisions):
        (root / "docs" / f"d{n}.md").write_bytes(document(n, level, False))
    git(root, "add", ".")
    git(root, "commit", "-q", "-m", "add")
    for n in range(revisions):
        (root / "docs" / f"d{n}.md").write_bytes(document(n, level, True, container))
        git(root, "add", ".")
        git(root, "commit", "-q", "-m", f"edit {n}")
    return git(root, "rev-parse", "HEAD").decode().strip()


def run_main(*argv):
    """The entry point in process, with the umask its __main__ sets."""
    old = os.umask(0o077)
    try:
        return H.main([str(x) for x in argv])
    finally:
        os.umask(old)


class Builds(unittest.TestCase):
    """Made-up repositories, frozen; the first three run through the native stage."""

    @classmethod
    def setUpClass(cls):
        cls.tmp = Path(tempfile.mkdtemp())
        cls.selections, cls.pins = {}, {}
        for name, revisions, level, container in (("ready", 30, 2, False), ("short29", 29, 2, False),
                                                  ("level6", 30, 6, False), ("small", 3, 2, False),
                                                  ("container", 30, 2, True)):
            pin = cls.pins[name] = make_repo(cls.tmp / name, revisions, level, container)
            rows = cls.tmp / f"{name}-rows.json"
            rows.write_text(json.dumps({"subjects": [{"name": "synthetic", "root": str(cls.tmp / name), "pin": pin}]}))
            cls.selections[name] = cls.tmp / f"{name}-selection.json"
            assert run_main("freeze", rows, cls.selections[name]) == 0
        cls.native = {}
        for name in ("ready", "short29", "level6"):
            out = cls.tmp / f"{name}-out"
            cls.native[name] = (run_main("native", cls.selections[name], NODE, ORACLE, out, "--seed", SEED), out)
        sentinel = cls.tmp / "sentinel"
        sentinel.write_text('#!/bin/sh\necho opened >> "$0.opened"\nexit 0\n')
        sentinel.chmod(0o755)
        cls.sentinel = sentinel
        cls.receipt = cls.write_receipt(cls.tmp / "receipt.json", sentinel)

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.tmp)

    @staticmethod
    def write_receipt(path, binary, baseline=None, **change):
        def row(binary):
            out = {"sha256": hashlib.sha256(Path(binary).read_bytes()).hexdigest(), "source_commit": "a" * 40,
                   "path": H.ADAPTER_PATH, "adapter_sha256": H.manifest_digest_of("_adapter/delta.go"),
                   "build_command": f"GOWORK=off go build -buildvcs=false -o adapter {H.ADAPTER_PATH}"}
            out.update(change)
            return out
        path.write_text(json.dumps({"candidate": row(binary), "baseline": row(baseline or binary)}))
        return path

    def setUp(self):
        self.opened().unlink(missing_ok=True)

    def opened(self):
        return Path(str(self.sentinel) + ".opened")

    def copy_out(self, name):
        target = Path(tempfile.mkdtemp(dir=self.tmp)) / "out"
        shutil.copytree(self.native[name][1], target)
        return target

    def product(self, out, digest=None, receipt=None):
        digest = digest or (out / "plan.sha256").read_text().strip()
        return run_main("product", out, NODE, ORACLE, "--plan-sha256", digest, "--candidate", self.sentinel,
                        "--baseline", self.sentinel, "--binary-receipt", receipt or self.receipt)

    def reseal(self, out, plan):
        text = H.dump(plan)
        (out / "plan.json").write_text(text)
        return hashlib.sha256(text.encode()).hexdigest()

    def drifted(self):
        """A ready plan, resealed with one natural case's witness labels changed."""
        out = self.copy_out("ready")
        plan = json.loads((out / "plan.json").read_bytes())
        site = dict(plan["natural"][0])
        site["labels"] = sorted(site["labels"] + ["S05-ancestor-relevelled-equal-text"])
        return out, self.reseal(out, dict(plan, natural=[site] + plan["natural"][1:]))


@unittest.skipUnless(NODE and ORACLE, "set LX74D_NODE and LX74D_ORACLE")
class Synthetic(Builds):
    """Controls a, c, d and f and the F207 refusals on made-up repositories."""

    # -- the native stage on the three builds ------------------------------------

    def test_ready_build_holds_both_checks(self):
        code, out = self.native["ready"]
        plan = json.loads((out / "plan.json").read_bytes())
        self.assertEqual(code, 0)
        self.assertTrue(plan["ready"])
        self.assertEqual(plan["first_check"]["pooled"]["i_clean_pair_revisions"], 30)
        self.assertEqual(plan["first_check"]["pooled"]["k_usable_endpoints_capped"], 30 * 40)

    # -- control a: the product sentinel ------------------------------------------

    def test_a_first_check_refusal_opens_nothing(self):
        code, out = self.native["short29"]
        # T149-R5 b: a short first check is an instrument stop (4), after first-check.json is written.
        self.assertEqual(code, 4)
        self.assertTrue((out / "first-check.json").exists())
        self.assertFalse((out / "plan.json").exists())
        self.assertEqual(self.product(self.copy_out("short29"), digest="0" * 64), 2)
        self.assertFalse(self.opened().exists())

    def test_a_second_check_refusal_opens_nothing(self):
        code, out = self.native["level6"]
        plan = json.loads((out / "plan.json").read_bytes())
        self.assertEqual(code, 3)
        self.assertFalse(plan["ready"])
        self.assertFalse(plan["second_check"]["held"]["changed:level"])
        self.assertEqual(self.product(self.copy_out("level6")), 2)
        self.assertFalse(self.opened().exists())

    def test_a_fails_against_the_committed_entry_point(self):
        """lx74d-evidence.py builds Run (both adapters, EV:201) before any check."""
        out = self.tmp / "committed-a"
        subprocess.run([sys.executable, str(HERE / "lx74d-evidence.py"), str(self.selections["short29"]), NODE, ORACLE,
                        str(self.sentinel), str(self.sentinel), str(out)], stderr=subprocess.DEVNULL)
        self.assertTrue(self.opened().exists())

    def test_a_fails_under_a_mutation_that_skips_the_checks(self):
        original = H.confirm_checks
        H.confirm_checks = lambda plan: None
        try:
            self.product(self.copy_out("level6"))
        finally:
            H.confirm_checks = original
        self.assertTrue(self.opened().exists())

    # -- control c: seed count ---------------------------------------------------

    def assert_seed_count(self, plan):
        nat = H.natural_counts(plan["natural"])
        for label in H.HOLDOUT_LABELS:
            row = plan["seeding"][label]
            quota = max(0, 30 - nat[label])
            self.assertEqual(row["quota"], quota)
            self.assertTrue(row["drawn"] == quota or (row["drawn"] < quota and row["tries"] == 1200), (label, row))
            self.assertEqual(row["drawn"], sum(s["drawn_for"] == label for s in plan["seeded"]))

    def test_c_seed_count_on_both_builds(self):
        for name in ("ready", "level6"):
            self.assert_seed_count(json.loads((self.native[name][1] / "plan.json").read_bytes()))
        level6 = json.loads((self.native["level6"][1] / "plan.json").read_bytes())
        self.assertEqual(level6["seeding"]["changed:level"], {"quota": 30, "drawn": 0, "tries": 1200})

    def test_c_label_order_decides_nothing(self):
        H.load()
        selection = json.loads(self.selections["ready"].read_bytes())
        node = H.COUNT.Stream([NODE, str(HERE / "lx74d-native.cjs"), ORACLE])
        try:
            sites, pool = H.read_history(selection, node)
            docs, nat = H.pool_order(pool), H.natural_counts(sites)
            forward, _ = H.seed_cases(node, docs, nat, SEED, "holdout", H.HOLDOUT_LABELS)
            backward, _ = H.seed_cases(node, docs, nat, SEED, "holdout", tuple(reversed(H.HOLDOUT_LABELS)))
        finally:
            node.close()
        key = lambda cases: sorted(json.dumps(c, sort_keys=True) for c in cases)
        self.assertEqual(key(forward), key(backward))
        self.assertTrue(forward)

    # -- control d: plan binding -------------------------------------------------

    def test_d_one_changed_byte_is_refused(self):
        out = self.copy_out("ready")
        digest = (out / "plan.sha256").read_text().strip()
        text = (out / "plan.json").read_text()
        self.assertIn(f'"seed": {SEED}', text)
        (out / "plan.json").write_text(text.replace(f'"seed": {SEED}', f'"seed": {SEED + 1}'))
        self.assertEqual(self.product(out, digest=digest), 2)
        self.assertFalse(self.opened().exists())
        original = H.bind_plan
        H.bind_plan = lambda out, sha, manifest: json.loads((out / "plan.json").read_bytes())
        try:
            self.product(out, digest=digest)
        finally:
            H.bind_plan = original
        self.assertTrue(self.opened().exists(), "without the digest comparison the sentinel opens")

    def test_d_ready_false_and_a_changed_seed_byte_are_refused(self):
        out = self.copy_out("ready")
        plan = json.loads((out / "plan.json").read_bytes())
        self.assertEqual(self.product(out, digest=self.reseal(out, dict(plan, ready=False))), 2)
        case = dict(plan["seeded"][0])
        raw = bytearray(base64.b64decode(case["source"][1]))
        raw[-2] ^= 1
        case["source"] = [case["source"][0], base64.b64encode(bytes(raw)).decode()]
        self.assertEqual(self.product(out, digest=self.reseal(out, dict(plan, seeded=[case] + plan["seeded"][1:]))), 2)
        self.assertFalse(self.opened().exists())

    # -- F207-R2 b: the separate ready receipt authorizes nothing ------------------

    def test_ready_receipt_edited_to_ready_is_still_refused(self):
        out = self.copy_out("level6")
        receipt = json.loads((out / "second-check.json").read_bytes())
        receipt["ready"] = True
        receipt["second_check"]["holds"] = True
        (out / "second-check.json").write_text(json.dumps(receipt))
        self.assertEqual(self.product(out), 2)
        self.assertFalse(self.opened().exists())

        def from_receipt(plan):   # the mutation: authorization read from the separate receipt
            if not json.loads((out / "second-check.json").read_bytes())["ready"]:
                raise H.Refused("not ready")
        original = H.confirm_checks
        H.confirm_checks = from_receipt
        try:
            self.product(out)
        finally:
            H.confirm_checks = original
        self.assertTrue(self.opened().exists())

    # -- F207-R2 c: witness drift before the adapters open -------------------------

    def test_witness_drift_is_an_instrument_stop(self):
        out, digest = self.drifted()
        self.assertEqual(self.product(out, digest=digest), 4)
        self.assertFalse(self.opened().exists())
        self.assertFalse((out / "once").exists(), "no subject is spent")
        original = H.witness_check
        H.witness_check = lambda plan, node, oracle: None
        try:
            self.product(out, digest=digest)
        finally:
            H.witness_check = original
        self.assertTrue(self.opened().exists())

    # -- F210-R3: the informational measures ------------------------------------

    def test_informational_measures_are_sealed_and_a_missing_field_is_refused(self):
        out = self.copy_out("ready")
        plan = json.loads((out / "plan.json").read_bytes())
        self.assertEqual(plan["informational"]["pooled"]["b7_endpoints"], sum(s["info"]["b7_endpoints"] for s in plan["natural"]))
        site = dict(plan["natural"][0], info={k: v for k, v in plan["natural"][0]["info"].items() if k != "n3_depth"})
        self.assertEqual(self.product(out, digest=self.reseal(out, dict(plan, natural=[site] + plan["natural"][1:]))), 2)
        self.assertEqual(self.product(out, digest=self.reseal(out, {k: v for k, v in plan.items() if k != "informational"})), 2)
        self.assertFalse(self.opened().exists())

    def test_informational_measures_decide_nothing(self):
        for name, ready in (("ready", True), ("level6", False)):
            plan = json.loads((self.native[name][1] / "plan.json").read_bytes())
            natural = [dict(s, info=dict(s["info"], b7_answered=0, n3_depth=s["info"]["n3_depth"] + 7)) for s in plan["natural"]]
            names = [s["name"] for s in plan["subjects"]]
            changed = dict(plan, natural=natural, informational=H.informational(natural, names))
            self.assertNotEqual(changed["informational"], plan["informational"])
            for p in (plan, changed):
                if ready:
                    try:
                        H.confirm_checks(p)
                    except H.Refused as e:
                        self.fail(f"a ready plan was refused: {e}")
                else:
                    with self.assertRaisesRegex(H.Refused, "second check"):
                        H.confirm_checks(p)

    # -- F207-R3 g: the binary receipt -------------------------------------------

    def test_binary_receipt_refuses_a_differing_binary(self):
        other = self.tmp / "other-binary"
        other.write_text("#!/bin/sh\nexit 0\n")
        for receipt in (self.write_receipt(self.tmp / "r1.json", other),
                        self.write_receipt(self.tmp / "r2.json", self.sentinel, build_command="go build -o adapter"),
                        self.write_receipt(self.tmp / "r3.json", self.sentinel, adapter_sha256="0" * 64)):
            self.assertEqual(self.product(self.copy_out("ready"), receipt=receipt), 2)
            self.assertFalse(self.opened().exists())
        original = H.check_binary_receipt
        H.check_binary_receipt = lambda path, cand, base: ("0" * 64, {"candidate": {}, "baseline": {}})
        try:
            self.product(self.copy_out("ready"), receipt=self.tmp / "r1.json")
        finally:
            H.check_binary_receipt = original
        self.assertTrue(self.opened().exists())

    # -- F204-R4 g: the file digest manifest ---------------------------------------

    def test_f_changed_loaded_file_is_refused_before_the_first_check(self):
        copy = self.tmp / "copy" / "lang-library"
        shutil.copytree(HERE, copy / "lx74d-holdout", ignore=shutil.ignore_patterns("__pycache__"))
        shutil.copytree(HERE.parent / "lx74c-holdout", copy / "lx74c-holdout", ignore=shutil.ignore_patterns("__pycache__"))
        predict = copy / "lx74d-holdout" / "lx74d_predict.py"
        predict.write_bytes(predict.read_bytes() + b"\n")
        out = self.tmp / "manifest-out"
        done = subprocess.run([sys.executable, str(copy / "lx74d-holdout" / "lx74d-holdout.py"), "native",
                               str(self.selections["ready"]), NODE, ORACLE, str(out), "--seed", str(SEED)],
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self.assertEqual(done.returncode, 2)
        self.assertIn(b"lx74d_predict.py", done.stderr)
        self.assertFalse(out.exists(), "refused before the first check")


    # -- T149-R5: per-subject supply, the container share, the product-entry binding, the screen ------------

    def test_supply_short_under_a_pooled_hold_is_a_stop(self):
        rows = self.tmp / "two-rows.json"
        rows.write_text(json.dumps({"subjects": [
            {"name": "synthetic", "root": str(self.tmp / "ready"), "pin": self.pins["ready"]},
            {"name": "small", "root": str(self.tmp / "small"), "pin": self.pins["small"]}]}))
        selection, out = self.tmp / "two-selection.json", self.tmp / "two-out"
        self.assertEqual(run_main("freeze", rows, selection), 0)
        self.assertEqual(run_main("native", selection, NODE, ORACLE, out, "--seed", SEED), 4)
        first = json.loads((out / "first-check.json").read_bytes())
        self.assertEqual(first["held"], {"i": True, "j": True, "k": True})
        self.assertEqual(first["supply"], {"small": {"a": False, "b": False, "c": False},
                                           "synthetic": {"a": True, "b": True, "c": True}})
        self.assertEqual(first["subjects"]["small"]["k_usable_endpoints_capped"], 3 * 40)
        self.assertFalse(first["holds"])
        self.assertFalse((out / "plan.json").exists())

    def test_container_share_is_reported_and_decides_nothing(self):
        out = self.tmp / "container-out"
        self.assertEqual(run_main("native", self.selections["container"], NODE, ORACLE, out, "--seed", SEED), 4)
        first = json.loads((out / "first-check.json").read_bytes())
        row = first["subjects"]["synthetic"]
        # Every revision's after side holds a heading in a list: its 40 repeat endpoints are excluded, for container.
        self.assertEqual((row["n1_excluded"], row["n1_excluded_container"]), (30 * 40, 30 * 40))
        self.assertEqual(row["container_share"], [30 * 40, row["n1_all"]])
        ready = json.loads((self.native["ready"][1] / "first-check.json").read_bytes())
        self.assertEqual(ready["pooled"]["n1_excluded_container"], 0)
        self.assertNotIn("admission", ready["held"])

    def test_product_entry_recomputes_each_subject(self):
        for edit in (lambda first: first["subjects"]["synthetic"].update(n1_excluded_container=7),
                     lambda first: first["supply"]["synthetic"].update(a=False)):
            out = self.copy_out("ready")
            plan = json.loads((out / "plan.json").read_bytes())
            edit(plan["first_check"])
            self.assertEqual(self.product(out, digest=self.reseal(out, plan)), 2)
            self.assertFalse(self.opened().exists())

    def screen(self, rows, node=None):
        stdout = io.StringIO()
        before = sorted(p for p in self.tmp.rglob("*"))
        with contextlib.redirect_stdout(stdout):
            code = run_main("screen", rows, node or NODE, ORACLE)
        self.assertEqual(sorted(p for p in self.tmp.rglob("*")), before, "the screen wrote a file")
        return code, stdout.getvalue()

    def screen_rows(self, name, pin=None):
        rows = self.tmp / f"screen-{name}.json"
        rows.write_text(json.dumps({"subjects": [{"name": "candidate-name", "root": str(self.tmp / name),
                                                  "pin": pin or self.pins[name]}]}))
        return rows

    def test_screen_prints_the_native_figures_and_nothing_else(self):
        rows = {name: self.screen_rows(name) for name in ("ready", "small")}
        for name, want in (("ready", "held"), ("small", "short")):
            code, text = self.screen(rows[name])
            self.assertEqual(code, 0)
            lines = text.splitlines()
            self.assertEqual(len(lines), 2)
            self.assertTrue(lines[0].startswith("manifest-sha256 "))
            got = json.loads(lines[1])
            first = json.loads((self.native[name][1] / "first-check.json").read_bytes()) if name == "ready" else None
            if first:
                fig = first["subjects"]["synthetic"]
                self.assertEqual((got["a_usable_endpoints_capped"], got["b_clean_pair_revisions"], got["c_natural_statements"]),
                                 (fig["k_usable_endpoints_capped"], fig["i_clean_pair_revisions"], fig["j_natural_statements"]))
            self.assertEqual(got["supply"], want)
            for secret in ("candidate-name", self.pins[name], str(self.tmp)):
                self.assertNotIn(secret, text)

    def test_screen_refuses_a_bad_freeze_and_stops_on_an_instrument_fault(self):
        # The freeze's own refusal (FREEZE:53): a pin that does not name its peeled commit.
        self.assertEqual(self.screen(self.screen_rows("ready", pin=self.pins["ready"][:12]))[0], 2)
        two = self.tmp / "screen-two.json"
        two.write_text(json.dumps({"subjects": [{"name": "x", "root": str(self.tmp / "ready"), "pin": self.pins["ready"]},
                                                {"name": "y", "root": str(self.tmp / "small"), "pin": self.pins["small"]}]}))
        self.assertEqual(self.screen(two)[0], 2)
        broken = self.tmp / "broken-node"
        broken.write_text("#!/bin/sh\nexit 1\n")
        broken.chmod(0o755)
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(self.screen(self.screen_rows("ready"), node=broken)[0], 4)
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            run_main("screen", self.screen_rows("ready"), NODE, ORACLE, "--seed", SEED)
        self.assertFalse(self.opened().exists())


@unittest.skipUnless(NODE and ORACLE and ADAPTER and BASELINE, "set LX74D_NODE, LX74D_ORACLE, LX74D_ADAPTER and LX74D_BASELINE")
class EndToEnd(Builds):
    """The census and post-open drift through the real adapter, on made-up data."""

    def test_census_fails_when_signatures_are_cleared_on_an_accepted_side(self):
        H.load()
        raw = [document(0, 2, False), document(0, 2, True)]
        node = H.COUNT.Stream([NODE, str(HERE / "lx74d-native.cjs"), ORACLE])
        try:
            sides = [H.COUNT.snapshot(node, "d.md", x) for x in raw]
        finally:
            node.close()
        self.assertTrue(all(s["usable"] for s in sides))
        adapter = H.EV.Adapter(ADAPTER)
        try:
            clean = adapter.ask("d.md", raw, results=True)
            cleared = adapter.ask("d.md", raw, [(0, r["spanStart"], "inexact") for r in sides[0]["sections"]], results=True)
        finally:
            adapter.close()
        self.assertEqual(H.census_case(raw, sides, json.loads(clean[0]), clean[2]), [])
        self.assertEqual(H.census_case(raw, sides, json.loads(cleared[0]), cleared[2]), [0])
        # The development B6 line was native-only, and a native-only census holds on this file:
        # its K8 classes are the native withholds, and neither side has one.
        native_only = H.census_verdict({f"K8:{i}:{c}": 1 for i, s in enumerate(sides) for c in s["withholds"]})
        self.assertEqual(native_only["verdict"], "held")

    def test_product_run_on_made_up_data_and_drift_after_open(self):
        receipt = self.write_receipt(self.tmp / "real.json", ADAPTER, BASELINE)
        out = self.copy_out("ready")
        digest = (out / "plan.sha256").read_text().strip()
        code = run_main("product", out, NODE, ORACLE, "--plan-sha256", digest, "--candidate", ADAPTER,
                        "--baseline", BASELINE, "--binary-receipt", receipt)
        evidence = json.loads((out / "evidence.json").read_bytes())
        self.assertEqual((code, evidence["verdict"], evidence["b6"]["verdict"]), (0, "HELD", "held"), evidence)
        self.assertEqual(run_main("product", out, NODE, ORACLE, "--plan-sha256", digest, "--candidate", ADAPTER,
                                  "--baseline", BASELINE, "--binary-receipt", receipt), 2, "once only")
        out, digest = self.drifted()
        original = H.witness_check
        H.witness_check = lambda plan, node, oracle: None   # the drift reaches past the adapters
        try:
            code = run_main("product", out, NODE, ORACLE, "--plan-sha256", digest, "--candidate", ADAPTER,
                            "--baseline", BASELINE, "--binary-receipt", receipt)
        finally:
            H.witness_check = original
        evidence = json.loads((out / "evidence.json").read_bytes())
        self.assertEqual((code, evidence["verdict"], evidence["witness_drift_after_open"]), (4, "STOP", 1))
        self.assertTrue((out / "once").exists(), "the subject is spent")


class Census(unittest.TestCase):
    """F207-R2 a by the view's own usability test, without Node or the adapter."""

    SRC = b"# A\n## R\nx\n# B\n## R\ny\n"
    SPANS = ((0, 3, True), (4, 10, True), (11, 14, True), (15, 21, True))

    def result(self, cleared=False):
        symbols = []
        for start, end, body in self.SPANS:
            body_text = self.SRC[start:end].partition(b"\n")[2]
            s = {"kind": "DocChunk", "node": {"start_byte": start, "end_byte": end}}
            if not cleared:
                s["signature_fingerprint"] = "v1:sha256:" + "ab" * 32
            if body_text.strip():
                s["body_fingerprint"] = "v1:sha256:" + "cd" * 32
            symbols.append(s)
        return {"symbols": symbols}

    def test_view_usability(self):
        self.assertTrue(H.view_side_usable(self.result(), self.SRC))
        self.assertFalse(H.view_side_usable(self.result(cleared=True), self.SRC))
        withheld = {"symbols": [dict(self.result()["symbols"][0], fingerprint_withheld="no-exact-node")]}
        self.assertFalse(H.view_side_usable(withheld, self.SRC))

    def test_census_counts_an_accepted_side_withheld_whole(self):
        sides = [{"present": True, "usable": True}, {"present": True, "usable": True}]
        doc = {"entries": [], "residuals": [{"record": "symbol", "reason": "no-fingerprint", "before": 4, "after": 4}]}
        self.assertEqual(H.census_case([self.SRC] * 2, sides, doc, [self.result(), self.result()]), [0, 1],
                         "the document shape alone counts when both sides are accepted")
        self.assertEqual(H.census_case([self.SRC] * 2, sides, {"entries": [], "residuals": []},
                                       [self.result(cleared=True), self.result()]), [0])
        sides[0]["usable"] = False
        self.assertEqual(H.census_case([self.SRC] * 2, sides, doc, [self.result(cleared=True), self.result()]), [],
                         "a side the native reader withholds is not counted")

    def test_native_baseline_allowlist(self):
        self.assertEqual(H.census_verdict({"K8:before:container": 114, "K8:after:setext": 8})["verdict"], "held")
        self.assertEqual(H.census_verdict({"K8:before:container": 1, "K8:after:extension": 1})["outside"], ["extension"])
        # T154-R3: the spent subjects' class is held; a class outside the set still fails, named.
        held = H.census_verdict({"K8:before:setext-after-unrecognized-front-matter": 3,
                                 "K8:after:setext-after-unrecognized-front-matter": 3})
        self.assertEqual((held["verdict"], held["outside"]), ("held", []))
        failed = H.census_verdict({"K8:before:setext-after-unrecognized-front-matter": 3, "K8:after:bom": 1})
        self.assertEqual((failed["verdict"], failed["outside"]), ("fail", ["bom"]))

    def test_native_counts_by_subject_and_pooled(self):
        """T154-R5 d: the evidence holds the K8 counts for each subject and pooled, zero counts and other
        keys dropped; the printed line reads `k8`, the pooled counts alone."""
        per_subject = {"two": {"K8:before:container": 2, "K1:revisions": 9},
                       "one": {"K8:after:setext": 1, "K8:after:container": 0}}
        pooled = {"K8:before:container": 2, "K8:after:setext": 1, "K1:revisions": 9}
        verdict = H.census_verdict(pooled, per_subject)
        self.assertEqual(verdict["k8"], {"K8:after:setext": 1, "K8:before:container": 2})
        self.assertEqual(verdict["k8_by_subject"], {"one": {"K8:after:setext": 1}, "two": {"K8:before:container": 2}})
        self.assertEqual(list(verdict["k8_by_subject"]), ["one", "two"])
        self.assertEqual(H.census_verdict(pooled)["k8_by_subject"], {})


# T154-R5 b: a made-up pair of files that open with a block of quoted keys, the changeset form.
QUOTED_KEY_PAIR = (b"---\n'@made-up/core': patch\n---\n\nFix the made-up parser.\n",
                   b"---\n'@made-up/core': minor\n'@made-up/cli': minor\n---\n\nFix the made-up parser and say why.\n")
QUOTED_KEY_CLASS = "setext-after-unrecognized-front-matter"
MAIN_INSTRUMENT = "c154e0d31680a651539924f1c3196f8b8a8261b7"      # T149-R5 as landed (LAND-221)
MAIN_INSTRUMENT_PATH = "calibration/oracles/lang-library/lx74d-holdout/lx74d-holdout.py"
MAIN_INSTRUMENT_SHA256 = "71d3b52501e03c4682d03a48355e074172de2ada0a6b09f716720e94cccff3b1"   # its manifest line


@unittest.skipUnless(NODE and ORACLE and ADAPTER and BASELINE, "set LX74D_NODE, LX74D_ORACLE, LX74D_ADAPTER and LX74D_BASELINE")
class QuotedKeyControl(unittest.TestCase):
    """T154-R5 b, run with the T150 candidate (LX74D_ADAPTER) and baseline (LX74D_BASELINE) in a granted slot.

    The census reader of B6 writes the class on both sides and the native half of B6 holds; on the allowed
    set of main it fails. The predicted document grades the candidate's with no issue, the candidate's
    holds no entry and only the withheld-whole residual, and its bytes equal the baseline's. The same
    grading of a document that holds an entry records a B2 failure: that half proves the grader."""

    PATH = ".changeset/made-up-quoted-keys.md"

    @classmethod
    def setUpClass(cls):
        H.load()
        cls.tmp = Path(tempfile.mkdtemp())
        root = cls.tmp / "repo"
        root.mkdir()
        git(root, "init", "-q", "-b", "main")
        oids = [subprocess.run(["git", "-C", str(root), "hash-object", "-w", "--stdin"], input=raw,
                               capture_output=True, check=True).stdout.decode().strip() for raw in QUOTED_KEY_PAIR]
        selection = cls.tmp / "selection.json"
        selection.write_text(json.dumps({"selection": [{"name": "made-up", "root": str(root), "files": [
            {"path": cls.PATH, "before": oids[0], "after": oids[1]}]}]}))
        out = cls.tmp / "census-native.json"
        subprocess.run([sys.executable, str(HERE.parent / "lx74c-holdout" / "census.py"), NODE, ORACLE,
                        str(selection), str(out)], stdout=subprocess.DEVNULL, check=True)
        cls.census = json.loads(out.read_bytes())
        node = H.COUNT.Stream([NODE, str(HERE / "lx74d-native.cjs"), ORACLE])
        try:
            cls.sides = H.P.apply_edits([H.COUNT.snapshot(node, cls.PATH, x) for x in QUOTED_KEY_PAIR], ())
        finally:
            node.close()
        candidate, baseline = H.EV.Adapter(ADAPTER), H.EV.Adapter(BASELINE)
        try:
            cls.doc_bytes, _, cls.results = candidate.ask(cls.PATH, list(QUOTED_KEY_PAIR), results=True)
            cls.base_bytes, _ = baseline.ask(cls.PATH, list(QUOTED_KEY_PAIR))
        finally:
            candidate.close()
            baseline.close()
        cls.actual = json.loads(cls.doc_bytes)

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.tmp)

    def test_census_writes_the_class_on_both_sides_and_b6_native_holds(self):
        both = {f"K8:{side}:{QUOTED_KEY_CLASS}": 1 for side in ("before", "after")}
        verdict = H.census_verdict(self.census["pooled"], self.census["per_subject"])
        self.assertEqual(verdict["k8"], both)
        self.assertEqual(verdict["k8_by_subject"], {"made-up": both})
        self.assertEqual((verdict["verdict"], verdict["outside"]), ("held", []))

    def test_b6_native_fails_on_the_instrument_of_main(self):
        """T154-R5 b: the clean public instrument before this change (c154e0d3), its own census_verdict,
        on the same census counts. No product is read."""
        source = subprocess.run(["git", "-C", str(HERE), "show", f"{MAIN_INSTRUMENT}:{MAIN_INSTRUMENT_PATH}"],
                                capture_output=True, check=True).stdout
        self.assertEqual(hashlib.sha256(source).hexdigest(), MAIN_INSTRUMENT_SHA256)
        path = self.tmp / "lx74d-holdout-main.py"
        path.write_bytes(source)
        spec = importlib.util.spec_from_file_location("lx74d_holdout_main", path)
        main = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(main)
        self.assertEqual(main.B6_NATIVE_CAUSES, ("container", "setext"))
        verdict = main.census_verdict(self.census["pooled"])
        self.assertEqual((verdict["verdict"], verdict["outside"]), ("fail", [QUOTED_KEY_CLASS]))

    def test_the_predictor_reads_the_same_class(self):
        self.assertEqual([s["withholds"] for s in self.sides], [[QUOTED_KEY_CLASS], [QUOTED_KEY_CLASS]])
        self.assertFalse(any(s["usable"] for s in self.sides))

    def test_the_candidate_withholds_whole_and_grades_clean(self):
        want = H.P.predict(self.PATH, self.sides)[0]
        self.assertEqual(H.P.grade_document(want, self.actual, self.results, self.sides), [])
        self.assertFalse(self.actual.get("entries"))
        self.assertTrue(H.withheld_whole(self.actual, self.results))
        self.assertEqual([r for r in self.actual["residuals"] if r["record"] == "symbol"],
                         [{"record": "symbol", "reason": "no-fingerprint", "before": 1, "after": 1}])
        self.assertEqual(self.doc_bytes, self.base_bytes, "the candidate's bytes equal the baseline's")

    def test_a_document_with_an_entry_fails_b2(self):
        want = H.P.predict(self.PATH, self.sides)[0]
        symbol = self.results[1]["symbols"][0]
        entry = {"kind": "added", "identity": {"dialect": "markdown", "kind": "DocChunk", "name": symbol["name"],
                                               "owner": "made-up-quoted-keys", "occurrence": 1}, "after": symbol}
        issues = H.P.grade_document(want, dict(self.actual, entries=[entry]), self.results, self.sides)
        self.assertIn("ordered entries or records differ", issues)


class EmptyPool(unittest.TestCase):
    """F207-R3 e: an empty pool stops seeding and the second check reads inconclusive."""

    def test_guard(self):
        H.load()
        nat = {"added": 30}
        cases, seeding = H.seed_cases(None, [], collections.Counter(nat), 1, "holdout", H.HOLDOUT_LABELS)
        self.assertEqual(cases, [])
        self.assertEqual(seeding["removed"], {"quota": 30, "drawn": 0, "tries": 0})
        second = H.second_check([{"labels": ["added"]}] * 30, [], True)
        self.assertFalse(second["holds"])
        # Shown able to fail: the committed stop rule has no guard, and EV:748 divides by zero.
        with self.assertRaises(ZeroDivisionError):
            H.seed_cases(None, [], collections.Counter(nat), 1, "reproduce", H.HOLDOUT_LABELS)


class B1(unittest.TestCase):
    """F210-R2 f: logs of the real replay (made-up inputs: two usable sides; one wrong path;
    one setext side the reader finds unusable), fed to the exact classifier. `go test`
    exits 0 on a skip, so an operator reading its exit code passes a skip."""

    T = "TestLX74dPathWitnessDevelopmentReplay"
    OFFERED = "    delta_markdown_path_internal_test.go:119: LX-74d B1 path replay offered: {} endpoints on {} sides\n"
    GOOD = (f"=== RUN   {T}\n" + OFFERED.format(8, 2) +
            "    delta_markdown_path_internal_test.go:123: LX-74d B1 path replay: 8 endpoints across 2 usable sides, "
            f"zero mismatches\n--- PASS: {T} (0.17s)\nPASS\n")
    MISMATCH = (f"=== RUN   {T}\n" + OFFERED.format(8, 2) +
                "    delta_markdown_path_internal_test.go:121: LX-74d B1 path replay: 1 mismatches across 8 endpoints "
                f"and 2 usable sides\n--- FAIL: {T} (0.17s)\nFAIL\n")
    UNUSABLE = (f"=== RUN   {T}\n" + OFFERED.format(6, 2) +
                "    delta_markdown_path_internal_test.go:121: LX-74d B1 path replay: 1 mismatches across 4 endpoints "
                f"and 1 usable sides\n--- FAIL: {T} (0.16s)\nFAIL\n")
    SKIP = (f"=== RUN   {T}\n    delta_markdown_path_internal_test.go:48: set LX74D_PATH_WITNESS_INPUT for the "
            f"frozen native development replay\n--- SKIP: {T} (0.00s)\nPASS\n")

    def test_full_coverage_pass_holds(self):
        self.assertEqual(H.read_b1(self.GOOD, 2, 8)["verdict"], "HELD")

    def test_1_named_failure_with_short_coverage_is_a_stop(self):
        self.assertEqual(H.read_b1(self.MISMATCH, 2, 9)["verdict"], "STOP")
        self.assertEqual(H.read_b1(self.MISMATCH, 3, 8)["verdict"], "STOP")

    def test_2_named_pass_with_short_coverage_is_a_stop(self):
        self.assertEqual(H.read_b1(self.GOOD, 2, 9)["verdict"], "STOP")
        self.assertEqual(H.read_b1(self.GOOD, 3, 8)["verdict"], "STOP")

    def test_3_skip_is_a_stop(self):
        self.assertEqual(H.read_b1(self.SKIP, 2, 8)["verdict"], "STOP")

    def test_4_damaged_or_missing_count_line_is_a_stop(self):
        offered = self.OFFERED.format(8, 2)
        for log in (self.GOOD.replace(offered, ""),                                         # offered line missing
                    self.GOOD.replace(offered, offered.replace(" on 2 sides", " on 2")),   # offered line damaged
                    self.GOOD.replace("zero mismatches", "zero"),                          # outcome line damaged
                    self.MISMATCH.replace("1 mismatches across 8 endpoints and 2 usable sides\n", ""),   # outcome missing
                    "PASS\nok\n"):
            self.assertEqual(H.read_b1(log, 2, 8)["verdict"], "STOP", log)

    def test_5_real_mismatch_with_full_coverage_fails(self):
        self.assertEqual(H.read_b1(self.MISMATCH, 2, 8)["verdict"], "FAIL")

    def test_6_unusable_side_keeps_offered_counts_and_fails(self):
        out = H.read_b1(self.UNUSABLE, 2, 6)
        self.assertEqual((out["verdict"], out["offered_sides"], out["offered_endpoints"]), ("FAIL", 2, 6))
        self.assertEqual((out["admitted_sides"], out["admitted_endpoints"]), (1, 4))

    def test_a_b1_stop_hides_no_other_failure(self):
        out = H.final_verdict({"failed_bars": ["B2"], "verdict": "FAIL"}, {"verdict": "STOP"})
        self.assertEqual((out["verdict"], out["failed_bars"], out["instrument_stops"]), ("FAIL", ["B2"], ["B1"]))
        out = H.final_verdict({"failed_bars": [], "verdict": "HELD"}, {"verdict": "STOP"})
        self.assertEqual(out["verdict"], "STOP")
        out = H.final_verdict({"failed_bars": [], "verdict": "STOP"}, {"verdict": "FAIL"})
        self.assertEqual((out["verdict"], out["failed_bars"]), ("FAIL", ["B1"]))
        self.assertTrue(out["subject_spent"])


class WitnessInput(unittest.TestCase):
    """F211-R3: a B1 input that is missing, unreadable or damaged, run through the exact
    entry function (`main`, the b1 stage) with the plan gate (`verify_manifest`) and the
    product read (evidence.json written here) stubbed. The final receipt is written, marks
    the subject spent, carries the B1 stop and keeps any other bar's FAIL."""

    GOOD = (b'{"expected": [{"line": 1, "name": "A", "path": ["A"]}, {"line": 2, "name": "R", "path": ["A", "R"]},'
            b' {"line": 4, "name": "B", "path": ["B"]}, {"line": 5, "name": "R", "path": ["B", "R"]}],'
            b' "file": "d.md", "source": "IyBBCiMjIFIKeAojIEIKIyMgUgp5Cg=="}\n')

    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.checkout = self.tmp / "checkout"
        self.checkout.mkdir()
        git(self.checkout, "init", "-q", "-b", "main")
        git(self.checkout, "commit", "-q", "--allow-empty", "-m", "made-up")
        self.head = git(self.checkout, "rev-parse", "HEAD").decode().strip()
        self.marker = self.tmp / "go-called"
        self.go = self.tmp / "go"
        self.go.write_text(f"#!/bin/sh\ntouch '{self.marker}'\nexit 1\n")
        self.go.chmod(0o755)
        self.out = self.tmp / "out"
        self.out.mkdir()
        gate = H.verify_manifest
        H.verify_manifest = lambda **kw: "0" * 64
        self.addCleanup(setattr, H, "verify_manifest", gate)

    def run_b1(self, failed, witness):
        evidence = {"plan_sha256": "1" * 64, "binaries": {"candidate": {"source_commit": self.head}},
                    "informational": {"pooled": dict.fromkeys(H.INFO_FIELDS, 0)},
                    "summary": {"history:B1-sides": 2, "history:B1-endpoints": 8},
                    "failed_bars": failed, "verdict": "FAIL" if failed else "HELD"}
        (self.out / "evidence.json").write_text(json.dumps(evidence))
        path = self.out / "b1-witness.jsonl"
        if witness == "truncated":
            path.write_bytes(self.GOOD + self.GOOD[:57])
        elif witness == "unreadable":
            path.write_bytes(self.GOOD * 2)
            path.chmod(0)
            self.addCleanup(path.chmod, 0o600)
        code = H.main(["b1", str(self.out), "--go", str(self.go), "--checkout", str(self.checkout)])
        receipt = self.out / "verdict.json"
        self.assertTrue(receipt.exists(), f"no final receipt (exit {code})")
        return code, json.loads(receipt.read_bytes())

    def check(self, witness, failed):
        code, r = self.run_b1(failed, witness)
        self.assertFalse(self.marker.exists(), "the replay ran on an input it could not count")
        self.assertEqual((r["b1"]["verdict"], r["instrument_stops"], r["subject_spent"]), ("STOP", ["B1"], True))
        if failed:
            self.assertEqual((code, r["verdict"], r["failed_bars"]), (1, "FAIL", ["B2"]))
        else:
            self.assertEqual((code, r["verdict"], r["failed_bars"]), (4, "STOP", []))

    def test_truncated_witness_with_b2_fail(self):
        self.check("truncated", ["B2"])

    def test_missing_witness_with_b2_fail(self):
        self.check("missing", ["B2"])

    def test_unreadable_witness_with_b2_fail(self):
        self.check("unreadable", ["B2"])

    def test_truncated_witness_with_no_failed_bar(self):
        self.check("truncated", [])

    def test_missing_witness_with_no_failed_bar(self):
        self.check("missing", [])

    def test_unreadable_witness_with_no_failed_bar(self):
        self.check("unreadable", [])


class Informational(unittest.TestCase):
    """F210-R3 a and c without Node: a missing field is refused, and the measures move no decision."""

    def rows(self, **change):
        info = dict.fromkeys(H.INFO_FIELDS, 1)
        info.update(change)
        return [{"subject": "s", "labels": ["clean-pair", "changed:body"], "n1_usable": 40, "n1_all": 40, "info": dict(info)}
                for _ in range(30)]

    def test_container_endpoints_by_cause_key(self):
        grade = {"n3a": {}, "n3b": 0, "path_entries": 0, "n1_excluded": 15, "path": {}, "path_answered": 0, "base": {},
                 "n1_excluded_causes": {"container+setext": 5, "setext": 7, "container": 3}}
        info = H.site_info(grade)
        self.assertEqual((info["n1_excluded"], info["n1_excluded_container"]), (15, 8))
        self.assertEqual(set(info), set(H.INFO_FIELDS))

    def test_missing_field_is_refused(self):
        rows = self.rows()
        del rows[3]["info"]["b7_answered"]
        with self.assertRaises(H.Refused):
            H.informational(rows, ["s"])

    def test_measures_move_no_floor_and_no_verdict(self):
        H.load()
        a, b = self.rows(), self.rows(b7_answered=0, b7_endpoints=10 ** 6, n3_depth=999, unusable_side_members=10 ** 5)
        self.assertNotEqual(H.informational(a, ["s"]), H.informational(b, ["s"]))
        self.assertEqual(H.first_check(a, ["s"]), H.first_check(b, ["s"]))
        self.assertEqual(H.second_check(a, [], False), H.second_check(b, [], False))
        short_a, short_b = a[:29], b[:29]
        self.assertEqual(H.first_check(short_a, ["s"])["holds"], H.first_check(short_b, ["s"])["holds"])
        self.assertFalse(H.first_check(short_b, ["s"])["holds"])
        for product in ("HELD", "FAIL"):
            e = {"failed_bars": [] if product == "HELD" else ["B2"], "verdict": product}
            self.assertEqual(H.final_verdict(dict(e, informational=H.informational(a, ["s"])), {"verdict": "HELD"}),
                             H.final_verdict(dict(e, informational=H.informational(b, ["s"])), {"verdict": "HELD"}))


@unittest.skipUnless(NODE and ORACLE and DEV, "set LX74D_NODE, LX74D_ORACLE and LX74D_DEV_SELECTION")
class Development(unittest.TestCase):
    """Controls b, c and e on the frozen development selection (count record)."""

    @classmethod
    def setUpClass(cls):
        H.load()
        cls.selection = json.loads(Path(DEV).read_bytes())
        cls.node = H.COUNT.Stream([NODE, str(HERE / "lx74d-native.cjs"), ORACLE])
        cls.sites, pool = H.read_history(cls.selection, cls.node)
        cls.docs, cls.nat = H.pool_order(pool), H.natural_counts(cls.sites)

    @classmethod
    def tearDownClass(cls):
        cls.node.close()

    def reproduce(self, mode="reproduce", docs=None):
        cases, seeding = H.seed_cases(self.node, docs or self.docs, self.nat, H.EV.SEED, mode, H.EV.OUTCOMES + H.EV.SHAPES)
        text = "".join(H.seed_line(c) for c in cases) + H.userinfo_line(H.EV.SEED, docs or self.docs)
        return hashlib.sha256(text.encode()).hexdigest(), seeding

    def test_b_reproduces_the_landed_seed_file(self):
        self.assertEqual(H.selection_digest(self.selection),
                         "f071bbc2188bd44602b9a0355694fd7916f78a83809ca2c2459f6bd01b960ae4")   # count record line 21
        digest, seeding = self.reproduce()
        self.assertEqual(digest, DEV_SEEDS_SHA256)
        # Control c shown able to fail: the committed stop rule draws other than its quota.
        nat = self.nat
        off = {label: seeding[label] for label in H.HOLDOUT_LABELS
               if seeding[label]["drawn"] != max(0, 30 - nat[label]) and seeding[label]["tries"] < 1200}
        self.assertTrue(off, "the committed rule lets carried labels cut later quotas")

    def test_b_mutations_change_the_digest(self):
        original = H.seed_rng
        H.seed_rng = lambda seed, label: original(seed, label + ":mutant")
        try:
            self.assertNotEqual(self.reproduce()[0], DEV_SEEDS_SHA256)
        finally:
            H.seed_rng = original
        unsorted = list({(d[0], d[1], d[2]): d for d in reversed(self.docs)}.values())
        self.assertNotEqual(self.reproduce(docs=unsorted)[0], DEV_SEEDS_SHA256)
        self.assertNotEqual(self.reproduce(mode="holdout")[0], DEV_SEEDS_SHA256)

    def test_c_seed_count_on_development(self):
        forward, seeding = H.seed_cases(self.node, self.docs, self.nat, 7474, "holdout", H.HOLDOUT_LABELS)
        backward, _ = H.seed_cases(self.node, self.docs, self.nat, 7474, "holdout", tuple(reversed(H.HOLDOUT_LABELS)))
        for label in H.HOLDOUT_LABELS:
            quota = max(0, 30 - self.nat[label])
            row = seeding[label]
            self.assertTrue(row["drawn"] == quota or (row["drawn"] < quota and row["tries"] == 1200), (label, row))
        key = lambda cases: sorted(json.dumps(c, sort_keys=True) for c in cases)
        self.assertEqual(key(forward), key(backward))

    # Count record lines 231-261 (natural column) and 288-298.
    NATURAL = {"S01-repeat-two-parents": 85, "S02-repeat-one-parent": 13, "S03-level-skip": 35,
               "S04-ancestor-retitled-name-tier-sibling": 2, "S07-subtree-moved": 5,
               "S08-unique-before-repeated-after": 11, "S09-top-level-beside-nested": 8,
               "S15-added-name-under-other-path": 41, "S16-unusable-side": 5, "S17-no-repeat-control": 2338,
               "added": 42, "changed:body": 32, "clean-pair": 85, "removed": 7, "unknown-occurrence": 13,
               "unusable-side-members": 5}
    SUBJECTS = {"book": (746, 0, 0, (0, 0, 0, 0), 0, 0), "community": (357, 13, 3, (0, 1, 2, 0), 97, 97),
                "docusaurus": (380, 38, 43, (34, 4, 5, 0), 24500, 6958), "kit": (490, 28, 43, (7, 2, 21, 13), 1190, 1190),
                "reference": (466, 6, 5, (1, 0, 4, 0), 26, 26)}

    def test_e_first_check_equals_the_record(self):
        labelled = {label for s in self.sites for label in s["labels"]}
        for label in sorted(set(H.EV.OUTCOMES + H.EV.SHAPES)):
            self.assertEqual(self.nat[label], self.NATURAL.get(label, 0), label)
        self.assertLessEqual(labelled, set(self.NATURAL))
        first = H.first_check(self.sites, list(self.SUBJECTS))
        pooled = first["pooled"]
        self.assertEqual((pooled["revisions"], pooled["i_clean_pair_revisions"], pooled["j_natural_statements"],
                          pooled["k_usable_endpoints_capped"], pooled["n1_usable"], pooled["n1_all"]),
                         (2439, 85, 94, 8271, 25813, 25853))
        # T149-R5 b: the pooled floors hold, and each subject's supply (T149-R3) is its own; book holds no repeat
        # endpoint, so the development pool stops (T149-R6 b).
        self.assertEqual(first["held"], {"i": True, "j": True, "k": True})
        self.assertEqual(first["supply"], {"book": {"a": False, "b": False, "c": False},
                                           "community": {"a": False, "b": True, "c": False},
                                           "docusaurus": {"a": True, "b": True, "c": True},
                                           "kit": {"a": True, "b": True, "c": True},
                                           "reference": {"a": False, "b": False, "c": False}})
        self.assertFalse(first["holds"])
        self.assertEqual((pooled["n1_excluded"], pooled["container_share"][1]), (40, 25853))
        for name, (revs, i, j, parts, usable, capped) in self.SUBJECTS.items():
            row = first["subjects"][name]
            self.assertEqual((row["revisions"], row["i_clean_pair_revisions"], row["j_natural_statements"],
                              tuple(row["j_by_label"][k] for k in H.J_LABELS), row["n1_usable"],
                              row["k_usable_endpoints_capped"]), (revs, i, j, parts, usable, capped), name)

    def test_informational_development_figures(self):
        info = H.informational(self.sites, list(self.SUBJECTS))["pooled"]
        # Stated in the count record: N3 408 = 401 + 2 + 5 (lines 76-80), 1,449 path-tier rows (line 81),
        # 40 repeat endpoints on setext sides (lines 61-62), B7 as N6 76,352 of 80,378 (lines 72-73, 108).
        self.assertEqual((info["n3_one_ancestor"], info["n3_depth"], info["n3_multiple_or_none"]), (401, 2, 5))
        self.assertEqual((info["path_entries"], info["n1_excluded"]), (1449, 40))
        self.assertEqual((info["b7_answered"], info["b7_endpoints"]), (76352, 80378))
        # No figure stated in the record; these are the unchanged counter's FIX 1 aggregate values.
        self.assertEqual((info["n3_changed_carried_body"], info["unusable_side_members"]), (0, 4423))

    def test_e_mutations_fail_it(self):
        # Floor k without the cap of 200 a revision reads 25,813, not 8,271.
        self.assertEqual(sum(s["n1_usable"] for s in self.sites), 25813)
        # Floor i counted in clean pairs, not in file revisions (T106-R2), is not 85.
        pairs = sum(s["_grade"]["path"].get("clean-pair-no-entry:endpoints", 0) // 2 for s in self.sites)
        self.assertNotEqual(pairs, 85)
        # The other clean-pair counter, COUNT:149, counted by revision agrees on development:
        # it decides nothing here, and is no mutation that shows this control can fail.
        self.assertEqual(sum(s["_grade"]["path"].get("clean-pair-no-entry:endpoints", 0) > 0 for s in self.sites), 85)

    def test_freeze_reproduces_the_development_histories(self):
        rows = [{"name": s["name"], "root": s["root"], "pin": s["pin"]} for s in self.selection["selection"][:4]]
        frozen = H.freeze(rows)["selection"]
        self.assertEqual(frozen, self.selection["selection"][:4])


if __name__ == "__main__":
    unittest.main()
