"""Self-test of census.py (F2: the native step and the report refuse partial native output) and of the
frozen-population grading in join.py and census.py (F3): `python3 -m unittest test_census` from this
directory. No test runs a native tool or the reader: the children are synthetic."""

import contextlib
import gzip
import hashlib
import io
import json
import os
import random
import stat
import sys
import tempfile
import unittest

import census
import join

SRC = {"a.py": 'def f():\n    """d"""\n', "b.py": "def g():\n    pass\n"}


def digest(paths):
    """The selection digest, computed here so the fixture does not depend on census.py."""
    h = hashlib.sha256()
    for p in paths:
        h.update(p.encode() + b"\0")
    return h.hexdigest()


def record(path, decls=None, error=""):
    if decls is None:
        decls = [{"kind": "function", "name": "f" if path == "a.py" else "g", "line": 1, "col": 1, "end_line": 2,
                  "lead_line": 1, "lead_col": 1, "doc_line": 2 if path == "a.py" else 0,
                  "doc_end_line": 2 if path == "a.py" else 0}]
    return json.dumps({"tool": "cpython-ast", "version": "3", "path": path, "error": error, "decls": decls})


class Pool:
    """One python subject x/y selecting a.py and b.py, with a fake native tool."""

    def __init__(self, tmp):
        self.root = os.path.join(tmp, "root")
        self.out = os.path.join(tmp, "out")
        os.makedirs(self.root)
        os.makedirs(self.out)
        for p, t in SRC.items():
            with open(os.path.join(self.root, p), "w") as f:
                f.write(t)
        self.paths = sorted(SRC)
        self.pools = {"subjects": [{"dialect": "python", "name": "x/y", "commit": "c", "suffixes": [".py"],
                                    "prefixes": [], "selectionSHA256": digest(self.paths)}]}
        self.roots = {"x/y": self.root}
        with open(os.path.join(self.out, "x__y.files"), "w") as f:
            f.write("".join(p + "\n" for p in self.paths))
        self.tool = os.path.join(tmp, "fake-native")
        self.tools = {"python": self.tool}
        self.dest = os.path.join(self.out, "x__y.native.jsonl")

    def child(self, body):
        """The fake native tool: a python program whose body writes to stdout and exits."""
        with open(self.tool, "w") as f:
            f.write("#!%s\nimport sys\n%s\n" % (sys.executable, body))
        os.chmod(self.tool, os.stat(self.tool).st_mode | stat.S_IEXEC)

    def native(self):
        with contextlib.redirect_stderr(io.StringIO()):
            return census.cmd_native(self.pools, self.roots, self.tools, self.out, set())

    def report(self):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(io.StringIO()):
            code = census.cmd_report(self.pools, self.roots, self.out, "1")
        return code, (json.loads(buf.getvalue()) if code == 0 else None)

    def write_native(self, *lines):
        with open(self.dest, "w") as f:
            f.write("".join(l + "\n" for l in lines))


def emit(*lines, code=0, tail=""):
    return "sys.stdout.write(%r)\nsys.stdout.flush()\nsys.exit(%d)" % ("".join(l + "\n" for l in lines) + tail, code)


class NativeStepTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.p = Pool(self.tmp.name)

    def tearDown(self):
        self.tmp.cleanup()

    def test_complete_output_passes_and_scores_every_file(self):
        self.p.child(emit(record("a.py"), record("b.py")))
        self.assertEqual(self.p.native(), 0)
        code, rep = self.p.report()
        self.assertEqual(code, 0)
        self.assertEqual((rep["dialects"]["python"]["files"], rep["dialects"]["python"]["would_bind"]), (2, 1))

    def test_child_nonzero_exit_fails(self):
        # the foreman's control: a child exits 7 after writing one of two records
        self.p.child(emit(record("a.py"), code=7))
        self.assertEqual(self.p.native(), 1)
        self.assertFalse(os.path.exists(self.p.dest))
        self.assertFalse(os.path.exists(self.p.dest + ".part"))
        self.assertEqual(self.p.report()[0], 1)

    def test_child_nonzero_exit_with_complete_output_fails(self):
        self.p.child(emit(record("a.py"), record("b.py"), code=3))
        self.assertEqual(self.p.native(), 1)
        self.assertFalse(os.path.exists(self.p.dest))

    def test_failed_prefix_write(self):
        # the child writes a prefix (one record, then half of the next) and fails, or exits 0 after it
        for code in (7, 0):
            with self.subTest(code=code):
                self.p.child(emit(record("a.py"), code=code, tail=record("b.py")[:20]))
                self.assertEqual(self.p.native(), 1)
                self.assertFalse(os.path.exists(self.p.dest))

    def test_output_that_cannot_be_written_fails(self):
        self.p.child(emit(record("a.py"), record("b.py")))
        os.makedirs(self.p.dest + ".part")  # the parent cannot open its output file
        self.assertEqual(self.p.native(), 1)
        self.assertFalse(os.path.exists(self.p.dest))

    def test_stale_output_is_removed_when_a_rerun_fails(self):
        self.p.write_native(record("a.py"), record("b.py"))
        self.p.child(emit(code=9))
        self.assertEqual(self.p.native(), 1)
        self.assertFalse(os.path.exists(self.p.dest))

    def test_silent_missing_record(self):
        self.p.child(emit(record("a.py")))  # exit 0, b.py never reported
        self.assertEqual(self.p.native(), 1)
        self.assertFalse(os.path.exists(self.p.dest))
        self.p.write_native(record("a.py"))
        self.assertEqual(self.p.report()[0], 1)

    def test_duplicate_record(self):
        self.p.child(emit(record("a.py"), record("a.py"), record("b.py")))
        self.assertEqual(self.p.native(), 1)
        self.p.write_native(record("a.py"), record("a.py"), record("b.py"))
        self.assertEqual(self.p.report()[0], 1)

    def test_unselected_record(self):
        self.p.write_native(record("a.py"), record("b.py"), record("c.py"))
        self.assertEqual(self.p.report()[0], 1)

    def test_record_without_decls_refuses(self):
        # K396: a record that parses but has no decls list refuses, never a traceback
        bad = json.loads(record("b.py"))
        del bad["decls"]
        self.p.child(emit(record("a.py"), json.dumps(bad)))
        self.assertEqual(self.p.native(), 1)
        self.p.write_native(record("a.py"), json.dumps(bad))
        self.assertEqual(self.p.report()[0], 1)
        bad["decls"] = {"kind": "function"}
        self.p.write_native(record("a.py"), json.dumps(bad))
        self.assertEqual(self.p.report()[0], 1)

    def test_report_digests_each_draw(self):
        # K411: a draw is published as its rng key, its size and the SHA-256 of its rows in canonical JSON;
        # the rows stay in the local report
        inst = [("s", "p%d.c" % n, n, 1, "d%d" % n, "field", n, n, 0, 0) for n in range(40)]
        rows, entry = census.draw("7", "c", "sh", list(reversed(inst)))
        canon = json.dumps(rows, sort_keys=True, ensure_ascii=False, separators=(",", ":")).encode()
        self.assertEqual(entry, {"rng": "7:c:sh", "of": 40, "drawn": 30, "sha256": hashlib.sha256(canon).hexdigest()})
        self.assertEqual(rows, [dict(zip(census.DRAW_FIELDS, p)) for p in random.Random("7:c:sh").sample(sorted(inst), 30)])
        self.assertEqual(census.draw("7", "c", "sh", inst), (rows, entry))  # the order of the instances is moot
        self.assertNotEqual(census.draw("8", "c", "sh", inst)[1]["sha256"], entry["sha256"])
        self.assertEqual(census.draw("7", "c", "sh", inst[:3])[1]["drawn"], 3)
        self.p.write_native(record("a.py"), record("b.py"))
        code, rep = self.p.report()
        self.assertEqual((code, rep["dialects"]["python"]["draw_digests"]), (0, {}))

    def test_selection_list_must_match_the_pin(self):
        self.p.write_native(record("a.py"))
        with open(os.path.join(self.p.out, "x__y.files"), "w") as f:
            f.write("a.py\n")  # a shorter list than the pinned selection
        self.assertEqual(self.p.report()[0], 1)


def row(line, label, kind="function", name=None, raw=None, col=1):
    name = name or "f%d" % line
    raw = raw or label
    return [line, col, line, kind, name, label[0], label[1], raw[0], raw[1], "agree" if label[0] else "agree-none"]


def sym(line, span=(0, 0), kind="PythonFunc", name=None):
    name = name or "f%d" % line
    return {"key": "m." + name, "name": name, "kind": kind, "line": line, "doc_line": span[0],
            "doc_end_line": span[1]}


def subject_files(subject, nfiles=10, per=7, native_error=False):
    """nfiles files of per positives (doc on the line below a def at line 10k) and one 0-label row each."""
    files = []
    for n in range(nfiles):
        rows = [row(10 * k + 1, (10 * k + 2, 10 * k + 2)) for k in range(per)] + [row(500, (0, 0))]
        files.append({"subject": subject, "path": "p%d.py" % n, "native_error": native_error, "decls": rows})
    return files


# The dialect fathom-lang extract names on a read result, by suffix: a read result always names one (FIX 3).
SUFFIX_DIALECT = {".py": "python", ".rs": "rust", ".c": "c", ".h": "c", ".cpp": "cpp", ".hpp": "cpp",
                  ".js": "javascript", ".ts": "typescript", ".java": "java", ".cs": "csharp"}


def dialect_of(path):
    return SUFFIX_DIALECT[path[path.rindex("."):]]


def perfect(files):
    """Reader records that bind every row as labelled."""
    return {(f["subject"], f["path"]): {"path": f["path"], "error": "", "result": {
        "dialect": dialect_of(f["path"]), "skipped": "", "incomplete": False,
        "symbols": [sym(r[0], (r[5], r[6])) for r in f["decls"]]}} for f in files}


def accounted(tc, g):
    """Every positive is bound, a shortfall, inconclusive, or explained by a wrong binding (K394)."""
    for m in (g["all"], g["clean"]):
        tc.assertEqual(m["bound"] + m["shortfall"] + m["inconclusive"] + m["wrong_positive"], m["would_bind"])


def c_files(subject, n=1):
    files = subject_files(subject, nfiles=n)
    for f in files:
        f["path"] = f["path"].replace(".py", ".h")
        for r in f["decls"]:
            r[3] = "function"
    return files


def routed(files, dialect, kind):
    got = perfect(files)
    for v in got.values():
        v["result"]["dialect"] = dialect
        for s in v["result"]["symbols"]:
            s["kind"] = kind
    return got


class GradeTest(unittest.TestCase):
    def setUp(self):
        self.files = subject_files("s1") + subject_files("s2") + subject_files("s3")  # 3 x 70 positives

    def test_perfect_reader_is_proven(self):
        g = join.grade("python", self.files, perfect(self.files))
        self.assertEqual((g["all"]["would_bind"], g["all"]["bound"], g["verdict"]), (210, 210, "PROVEN"))

    def test_selected_binding_disappears(self):
        # F3 control: one bound symbol vanishes from the reader output. The denominator is frozen, so the
        # score drops and the verdict is PARTIAL; joining from the reader would have kept 209/209 PROVEN.
        got = perfect(self.files)
        syms = got[("s2", "p3.py")]["result"]["symbols"]
        got[("s2", "p3.py")]["result"]["symbols"] = [s for s in syms if s["line"] != 21]
        g = join.grade("python", self.files, got)["all"]
        self.assertEqual((g["would_bind"], g["bound"], g["shortfall"], g["verdict"]), (210, 209, 1, "PARTIAL"))
        self.assertEqual(g["shortfall_shapes"], {"missing-symbol:function:?": 1})

    def test_binding_left_at_zero_is_a_shortfall(self):
        got = perfect(self.files)
        got[("s1", "p0.py")]["result"]["symbols"][0].update(doc_line=0, doc_end_line=0)
        g = join.grade("python", self.files, got)["all"]
        self.assertEqual((g["bound"], g["shortfall"], g["verdict"]), (209, 1, "PARTIAL"))
        self.assertEqual(list(g["shortfall_shapes"]), ["unbound:function:?"])

    def test_missing_reader_file_is_a_shortfall(self):
        got = perfect(self.files)
        del got[("s3", "p9.py")]
        g = join.grade("python", self.files, got)["all"]
        self.assertEqual((g["would_bind"], g["bound"], g["shortfall"], g["files_missing"], g["verdict"]),
                         (210, 203, 7, 1, "PARTIAL"))
        self.assertEqual(g["unread_none"], 1)

    def test_whole_subject_missing_still_counts(self):
        got = {k: v for k, v in perfect(self.files).items() if k[0] != "s1"}
        g = join.grade("python", self.files, got)["all"]
        self.assertEqual((g["would_bind"], g["bound"], g["shortfall"], g["verdict"]), (210, 140, 70, "PARTIAL"))

    def test_read_error_is_a_shortfall(self):
        got = perfect(self.files)
        got[("s1", "p1.py")] = {"path": "p1.py", "error": "read failed", "result": None}
        g = join.grade("python", self.files, got)["all"]
        self.assertEqual((g["shortfall"], g["files_read_error"]), (7, 1))
        self.assertTrue(all(k.startswith("read-error:") for k in g["shortfall_shapes"]))

    def test_typed_skip_is_inconclusive(self):
        got = perfect(self.files)
        got[("s2", "p0.py")]["result"].update(skipped="oversize", symbols=[])
        g = join.grade("python", self.files, got)["all"]
        self.assertEqual((g["would_bind"], g["bound"], g["shortfall"], g["inconclusive"], g["verdict"]),
                         (210, 203, 0, 7, "PARTIAL"))
        self.assertEqual(g["inconclusive_reasons"], {"oversize": 7})

    def test_inconclusive_below_the_bar_is_unmeasured(self):
        got = perfect(self.files)
        for n in range(2):
            got[("s1", "p%d.py" % n)]["result"].update(skipped="busy", symbols=[])
        g = join.grade("python", self.files, got)["all"]
        self.assertEqual((g["would_bind"], g["inconclusive"], g["verdict"]), (210, 14, "UNMEASURED"))
        got = perfect(self.files)
        for n in range(10):
            got[("s1", "p%d.py" % n)]["result"].update(skipped="busy", symbols=[])
        files = self.files + subject_files("s4")
        got.update(perfect(subject_files("s4")))
        g = join.grade("python", files, got)["all"]  # 210 conclusive, but only s2, s3, s4
        self.assertEqual(g["verdict"], "PARTIAL")

    def test_wrong_binding_fails(self):
        got = perfect(self.files)
        got[("s1", "p0.py")]["result"]["symbols"][0].update(doc_line=1, doc_end_line=1)
        g = join.grade("python", self.files, got)
        self.assertEqual((g["all"]["bound"], g["all"]["shortfall"], len(g["all"]["wrong"]), g["verdict"]),
                         (209, 0, 1, "FAIL"))
        got = perfect(self.files)
        got[("s1", "p0.py")]["result"]["symbols"][-1].update(doc_line=499, doc_end_line=499)  # a 0 label
        self.assertEqual(join.grade("python", self.files, got)["verdict"], "FAIL")

    def test_never_binding_kind_and_outside_scope(self):
        got = perfect(self.files)
        got[("s1", "p0.py")]["result"]["symbols"].append(sym(600, (0, 0), kind="PythonVar", name="x"))
        got[("s1", "p0.py")]["result"]["symbols"].append(sym(601, (602, 602), kind="PythonMethodish", name="y"))
        g = join.grade("python", self.files, got)["all"]
        self.assertEqual((g["never_binds_joined"], g["outside_scope"], g["outside_scope_nonzero"], g["verdict"]),
                         (1, {"PythonMethodish": 1}, 1, "PROVEN"))
        got[("s1", "p0.py")]["result"]["symbols"][-2].update(doc_line=599, doc_end_line=599)
        self.assertEqual(join.grade("python", self.files, got)["verdict"], "FAIL")

    def test_ambiguous_component_is_listed_and_graded_by_label(self):
        files = [{"subject": "s", "path": "a.c", "native_error": False,
                  "decls": [row(5, (3, 4), kind="function", name="f", col=5),
                            row(5, (0, 0), kind="function", name="f", col=20)]}]
        got = {("s", "a.c"): {"path": "a.c", "error": "", "result": {"dialect": dialect_of("a.c"), "skipped": "", "incomplete": False, "symbols": [
            sym(5, (3, 4), kind="CFunc", name="f")]}}}
        g = join.grade("c", files, got)["all"]
        self.assertEqual((g["bound"], g["shortfall"], len(g["wrong"]), len(g["ambiguous"])), (1, 0, 0, 1))

    def test_routed_header_joins_with_the_routed_dialect(self):
        # K392: a c-pool header the reader routes to cpp joins with the cpp kinds and is disclosed
        files = c_files("s1")
        got = routed(files, "cpp", "CppFunc")
        g = join.grade("c", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["bound"], m["shortfall"], m["files_routed"], m["routed_would_bind"]),
                         (7, 0, {"cpp": 1}, {"cpp": 7}))
        got[("s1", "p0.h")]["result"]["symbols"][0].update(doc_line=0, doc_end_line=0)
        m = join.grade("c", files, got)["all"]
        self.assertEqual(m["shortfall_shapes"], {"unbound:function:?:routed-cpp": 1})
        # unrouted, the same cpp kinds would join nothing: the c kinds do not admit CppFunc
        got = routed(files, "c", "CppFunc")
        m = join.grade("c", files, got)["all"]
        self.assertEqual((m["bound"], m["files_routed"]), (0, {}))

    def test_header_routed_outside_the_kind_table(self):
        files = c_files("s1")
        got = routed(files, "objective-c", "ObjCFunc")
        g = join.grade("c", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["bound"], m["shortfall"], m["files_routed"], m["outside_scope"]),
                         (0, 7, {"objective-c": 1}, {"ObjCFunc": 8}))
        self.assertEqual(m["shortfall_shapes"], {"missing-symbol:function:?:routed-objective-c": 7})

    def test_routed_header_reports_routed_positives_and_shortfalls(self):
        files = c_files("s1", n=2)
        got = routed(files, "cpp", "CppFunc")
        got[("s1", "p0.h")]["result"]["symbols"][0].update(doc_line=0, doc_end_line=0)
        g = join.grade("c", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["would_bind"], m["routed_would_bind"], m["routed_bound"], m["routed_shortfall"]),
                         (14, {"cpp": 14}, {"cpp": 13}, {"cpp": 1}))

    def test_cpp_header_routed_to_c(self):
        files = c_files("s1")
        for f in files:
            for r in f["decls"]:
                r[3] = "function"
        g = join.grade("cpp", files, routed(files, "c", "CFunc"))
        accounted(self, g)
        self.assertEqual((g["all"]["bound"], g["all"]["files_routed"]), (7, {"c": 1}))

    def test_route_exception_is_limited_to_c_and_cpp_headers(self):
        # Q5: a .c source, a .hpp header, a header routed to a dialect outside c, cpp and objective-c, or a
        # file of another pool read as another dialect, is rejected: every positive is a misrouted shortfall
        cases = (("c", ".c", "cpp", "CppFunc"), ("cpp", ".hpp", "c", "CFunc"), ("c", ".h", "rust", "RustFn"),
                 ("python", ".py", "rust", "RustFn"))
        for pool, ext, rd, kind in cases:
            with self.subTest(pool=pool, ext=ext, rd=rd):
                files = c_files("s1")
                for f in files:
                    f["path"] = f["path"].replace(".h", ext)
                g = join.grade(pool, files, routed(files, rd, kind))
                accounted(self, g)
                m = g["all"]
                self.assertEqual((m["bound"], m["shortfall"], m["files_routed"], m["files_misrouted"]),
                                 (0, 7, {}, {rd: 1}))
                self.assertEqual(m["shortfall_shapes"], {"misrouted:function:?:misrouted-%s" % rd: 7})

    def test_misroute_never_credits_with_the_pool_kinds(self):
        # FIX 3 F1: a non-header c record with exact c-kind spans whose declared dialect is javascript. The
        # route is rejected, so its positives are named shortfalls: the pool dialect's kinds never credit it.
        files = c_files("s1", n=2)
        for f in files:
            f["path"] = f["path"].replace(".h", ".c")
        got = routed(files, "c", "CFunc")
        g = join.grade("c", files, got)
        self.assertEqual((g["all"]["bound"], g["all"]["shortfall"]), (14, 0))  # control: the route is c
        for rec in got.values():
            rec["result"]["dialect"] = "javascript"
        g = join.grade("c", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["would_bind"], m["bound"], m["shortfall"], m["files_misrouted"], m["misrouted_would_bind"]),
                         (14, 0, 14, {"javascript": 2}, {"javascript": 14}))
        self.assertEqual(m["shortfall_shapes"], {"misrouted:function:?:misrouted-javascript": 14})
        self.assertNotEqual(g["verdict"], "PROVEN")
        # a wrong-span symbol on a rejected route is not adjudicated either: the file is not graded
        got[("s1", "p0.c")]["result"]["symbols"][0].update(doc_line=99, doc_end_line=99)
        self.assertEqual(join.grade("c", files, got)["all"]["wrong"], [])

    def test_read_result_without_a_dialect_is_refused(self):
        # FIX 3 review: a read result with an empty or absent dialect names no route; graded with the pool
        # dialect's kinds it would credit every positive, so it is refused. A skip or error may leave it empty.
        files = c_files("s1")
        for mark in ("", None):
            with self.subTest(dialect=mark):
                got = routed(files, "c", "CFunc")
                for rec in got.values():
                    if mark is None:
                        rec["result"].pop("dialect")
                    else:
                        rec["result"]["dialect"] = mark
                with self.assertRaises(join.Malformed):
                    join.grade("c", files, got)
        got = routed(files, "", "CFunc")
        got[("s1", "p0.h")]["result"].update(skipped="oversize", symbols=[])
        self.assertEqual(join.grade("c", files, got)["all"]["inconclusive"], 7)

    def test_ambiguous_positive_without_its_label_is_a_shortfall(self):
        # K394: two positives share line and name; the one symbol carries the other's label (not wrong), so
        # the first positive is neither bound nor explained by a wrong binding
        files = [{"subject": "s", "path": "a.c", "native_error": False,
                  "decls": [row(5, (3, 4), kind="function", name="f", col=5),
                            row(5, (2, 2), kind="function", name="f", col=20)]}]
        got = {("s", "a.c"): {"path": "a.c", "error": "", "result": {"dialect": dialect_of("a.c"), "skipped": "", "incomplete": False, "symbols": [
            sym(5, (2, 2), kind="CFunc", name="f")]}}}
        g = join.grade("c", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["bound"], m["shortfall"], len(m["wrong"]), m["wrong_positive"]), (1, 1, 0, 0))
        self.assertEqual(m["shortfall_shapes"], {"ambiguous-unbound:function:multi-line-run:?:nested": 1})
        # a candidate whose span is no label of its rows is a wrong binding, and explains the positive
        got[("s", "a.c")]["result"]["symbols"][0].update(doc_line=1, doc_end_line=1)
        g = join.grade("c", files, got)
        accounted(self, g)
        self.assertEqual((g["all"]["shortfall"], g["all"]["wrong_positive"], g["verdict"]), (0, 2, "FAIL"))

    def test_one_symbol_credits_one_positive(self):
        # foreman FIX 2 control 1: a second native declaration with the same line, name, kind and label and
        # another column. The one emitted symbol credits one positive; the other is a shortfall (it was
        # PROVEN 211/211 when each positive was checked alone against the same candidates)
        files = [dict(f, decls=[list(r) for r in f["decls"]]) for f in self.files]
        got = perfect(files)
        p0 = files[20]
        p0["decls"].insert(1, row(1, (2, 2), name="f1", col=9))
        g = join.grade("python", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["would_bind"], m["bound"], m["shortfall"], len(m["wrong"]), len(m["ambiguous"]),
                          g["verdict"]), (211, 210, 1, 0, 1, "PARTIAL"))
        self.assertEqual(m["shortfall_shapes"], {"ambiguous-unbound:function:?:nested": 1})
        self.assertEqual((m["ambiguous_positives"], m["ambiguous_bound"]), (2, 1))
        self.assertEqual(m["ambiguous"][0]["pairs"], [[0, 0]])

    def test_equal_labels_with_distinct_occurrences_both_bind(self):
        files = [dict(f, decls=[list(r) for r in f["decls"]]) for f in self.files]
        files[20]["decls"].insert(1, row(1, (2, 2), name="f1", col=9))
        got = perfect(files)  # one symbol per row: two distinct occurrences at line 1
        self.assertEqual(len([s for s in got[("s3", "p0.py")]["result"]["symbols"] if s["line"] == 1]), 2)
        g = join.grade("python", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["would_bind"], m["bound"], m["shortfall"], len(m["ambiguous"]), g["verdict"]),
                         (211, 211, 0, 1, "PROVEN"))
        self.assertEqual(m["ambiguous"][0]["pairs"], [[0, 0], [1, 1]])

    def test_pairing_reassigns_a_shared_occurrence(self):
        # rows A (VariableDeclaration) and B (FunctionDeclaration) share line, name and label. JSFunc admits
        # both, JSConst only A. A greedy pass gives A the JSFunc symbol and leaves B; the pairing binds both.
        files = [{"subject": "s", "path": "a.js", "native_error": False,
                  "decls": [row(5, (3, 4), kind="VariableDeclaration", name="f"),
                            row(5, (3, 4), kind="FunctionDeclaration", name="f")]}]
        got = {("s", "a.js"): {"path": "a.js", "error": "", "result": {"dialect": dialect_of("a.js"), "skipped": "", "incomplete": False,
                                                                          "symbols": [
            sym(5, (3, 4), kind="JSFunc", name="f"), sym(5, (3, 4), kind="JSConst", name="f")]}}}
        g = join.grade("javascript", files, got)
        accounted(self, g)
        self.assertEqual((g["all"]["bound"], g["all"]["shortfall"]), (2, 0))

    def test_one_label_cannot_clear_two_spans(self):
        # K412 (P3): rows A (label 2-2) and B (label 0) share line, name and kind and differ in column. The
        # reader gives both its symbols 2-2. A's label once cleared both spans, so the binding read PROVEN;
        # one occurrence is B's, and B's label is 0, so it is a wrong binding
        files = [dict(f, decls=[list(r) for r in f["decls"]]) for f in self.files]
        files[20]["decls"].insert(1, row(1, (0, 0), name="f1", col=9))
        got = perfect(files)
        for s in got[("s3", "p0.py")]["result"]["symbols"]:
            if s["line"] == 1:
                s.update(doc_line=2, doc_end_line=2)
        g = join.grade("python", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["would_bind"], m["bound"], m["shortfall"], len(m["wrong"]), g["verdict"]),
                         (210, 210, 0, 1, "FAIL"))
        self.assertEqual(m["wrong"][0]["label"], [0, 0])
        # control: the same rows with one 2-2 symbol (B emitted at 0, or not at all) is not wrong
        for keep in ((0, 0), None):
            with self.subTest(b=keep):
                got = perfect(files)
                syms = got[("s3", "p0.py")]["result"]["symbols"]
                b = [s for s in syms if s["line"] == 1][1]
                if keep is None:
                    syms.remove(b)
                g = join.grade("python", files, got)
                accounted(self, g)
                self.assertEqual((g["all"]["bound"], len(g["all"]["wrong"]), g["verdict"]), (210, 0, "PROVEN"))

    def test_duplicate_symbol_with_its_label_is_not_wrong(self):
        # K412 (P5): a reader that emits a second symbol with the correct span for a single row still binds
        got = perfect(self.files)
        got[("s1", "p0.py")]["result"]["symbols"].append(sym(1, (2, 2)))
        g = join.grade("python", self.files, got)
        accounted(self, g)
        self.assertEqual((g["all"]["bound"], len(g["all"]["wrong"]), g["verdict"]), (210, 0, "PROVEN"))

    def test_surplus_symbol_with_another_rows_label_is_wrong(self):
        # K412: rows A (3-4) and B (2-2) share line and name; the reader gives two symbols A's span. One of
        # them is B's occurrence carrying A's label: a wrong binding that explains B. With one symbol only
        # (test_ambiguous_positive_without_its_label_is_a_shortfall) B is a shortfall, not wrong.
        files = [{"subject": "s", "path": "a.c", "native_error": False,
                  "decls": [row(5, (3, 4), kind="function", name="f", col=5),
                            row(5, (2, 2), kind="function", name="f", col=20)]}]
        got = {("s", "a.c"): {"path": "a.c", "error": "", "result": {"dialect": dialect_of("a.c"), "skipped": "", "incomplete": False, "symbols": [
            sym(5, (3, 4), kind="CFunc", name="f"), sym(5, (3, 4), kind="CFunc", name="f")]}}}
        g = join.grade("c", files, got)
        accounted(self, g)
        m = g["all"]
        self.assertEqual((m["bound"], m["shortfall"], m["wrong_positive"], len(m["wrong"]), g["verdict"]),
                         (1, 0, 1, 1, "FAIL"))
        self.assertEqual(m["wrong"][0]["label"], [2, 2])

    def test_wrong_binding_does_not_depend_on_symbol_order(self):
        # K412: rows A (2-2, a JS variable) and B (3-3, a function) share line, name; symbol x (2-2, JSConst)
        # joins A only, symbol y (2-2, JSFunc) joins both. Whichever symbol A takes, y is B's occurrence
        # with A's label, in either symbol order
        files = [{"subject": "s", "path": "a.js", "native_error": False,
                  "decls": [row(5, (2, 2), kind="VariableDeclaration", name="f"),
                            row(5, (3, 3), kind="FunctionDeclaration", name="f")]}]
        x, y = sym(5, (2, 2), kind="JSConst", name="f"), sym(5, (2, 2), kind="JSFunc", name="f")
        for order in ((x, y), (y, x)):
            with self.subTest(first=order[0]["kind"]):
                got = {("s", "a.js"): {"path": "a.js", "error": "", "result": {
                    "dialect": dialect_of("a.js"), "skipped": "", "incomplete": False, "symbols": [dict(o) for o in order]}}}
                g = join.grade("javascript", files, got)
                accounted(self, g)
                self.assertEqual((g["all"]["bound"], len(g["all"]["wrong"]), g["verdict"]), (1, 1, "FAIL"))

    def test_float_fields_refuse(self):
        # foreman FIX 2 control 2: integer-valued floats for the reader line and doc lines read PROVEN under
        # Python equality; the grader refuses the records before any adjudication
        for field in ("line", "doc_line", "doc_end_line"):
            with self.subTest(field=field):
                got = perfect(self.files)
                for v in got.values():
                    for s in v["result"]["symbols"]:
                        s[field] = float(s[field])
                with self.assertRaises(join.Malformed):
                    join.grade("python", self.files, got)

    def test_malformed_reader_records_refuse(self):
        def bad(mutate):
            got = perfect(self.files)
            mutate(got[("s2", "p4.py")])
            return got

        def setsym(k, v):
            return lambda r: r["result"]["symbols"][0].__setitem__(k, v)

        def delsym(k):
            return lambda r: r["result"]["symbols"][0].pop(k)
        cases = {
            "bool doc_line": setsym("doc_line", True),
            "bool line": setsym("line", True),
            "string line": setsym("line", "11"),
            "no line": delsym("line"),
            "zero line": setsym("line", 0),
            "doc_end_line absent": delsym("doc_end_line"),
            "doc_line absent": delsym("doc_line"),
            "half zero": setsym("doc_end_line", 0),
            "reversed": setsym("doc_line", 30),
            "negative": lambda r: r["result"]["symbols"][0].update(doc_line=-1, doc_end_line=-1),
            "no kind": delsym("kind"),
            "int name": setsym("name", 3),
            "symbols not a list": lambda r: r["result"].__setitem__("symbols", {}),
            "symbol not a record": lambda r: r["result"]["symbols"].append([11, 12]),
            "incomplete not bool": lambda r: r["result"].__setitem__("incomplete", 0),
            "skipped not str": lambda r: r["result"].__setitem__("skipped", 1),
            "dialect not str": lambda r: r["result"].__setitem__("dialect", None),
            "no result": lambda r: r.pop("result"),
            "error not str": lambda r: r.__setitem__("error", 1),
        }
        for name, mutate in cases.items():
            with self.subTest(case=name):
                with self.assertRaises(join.Malformed):
                    join.grade("python", self.files, bad(mutate))

    def test_absent_zero_pairs_where_the_contract_permits(self):
        # doc_line and doc_end_line are omitempty: both absent is 0, 0; so is an explicit 0, 0 pair. A
        # skipped file may carry a null symbol list, and a read error a null result.
        got = perfect(self.files)
        s = got[("s1", "p0.py")]["result"]["symbols"][-1]
        del s["doc_line"], s["doc_end_line"]
        got[("s2", "p0.py")]["result"].update(skipped="oversize", symbols=None)
        got[("s3", "p0.py")] = {"path": "p0.py", "error": "read failed", "result": None}
        g = join.grade("python", self.files, got)
        self.assertEqual((g["all"]["bound"], g["all"]["inconclusive"], g["all"]["shortfall"]), (196, 7, 7))

    def test_malformed_population_rows_refuse(self):
        # K414: the raw span is a doc span as well, and a column is at least 1
        for i, v in ((0, 1.0), (5, True), (6, "2"), (4, 7), (7, -5), (8, -5), (7, 0), (7, 30), (1, 0)):
            with self.subTest(col=i, v=v):
                files = [dict(f, decls=[list(r) for r in f["decls"]]) for f in self.files]
                files[3]["decls"][2][i] = v
                with self.assertRaises(join.Malformed):
                    join.grade("python", files, perfect(self.files))

    def test_every_grade_accounts_for_every_positive(self):
        got = perfect(self.files)
        got[("s1", "p0.py")]["result"]["symbols"][0].update(doc_line=1, doc_end_line=1)
        del got[("s3", "p9.py")]
        got[("s2", "p0.py")]["result"].update(skipped="oversize", symbols=[])
        g = join.grade("python", self.files, got)
        accounted(self, g)
        self.assertEqual((g["all"]["bound"], g["all"]["shortfall"], g["all"]["inconclusive"],
                          g["all"]["wrong_positive"]), (195, 7, 7, 1))

    def test_c_clean_split(self):
        files = subject_files("s1", native_error=True) + subject_files("s2") + subject_files("s3")
        for f in files:
            for r in f["decls"]:
                r[3] = "function"
        got = routed(files, "c", "CFunc")
        g = join.grade("c", files, got)
        self.assertEqual((g["all"]["verdict"], g["clean"]["would_bind"], g["clean"]["verdict"], g["verdict"]),
                         ("PROVEN", 140, "UNMEASURED", "UNMEASURED"))

    def test_shortfall_shape_features(self):
        r = [7, 5, 6, "method", "m", 3, 5, 3, 5, "agree"]
        src = b"x\nx\n  /** doc\n   */\nx\n@A\n    void m() {}\n"
        self.assertEqual(join.shortfall_shape("unbound", r, src, True),
                         "unbound:method:lead-above-name:multi-line-run:/**:nested:incomplete-read")


TESTDATA = os.path.join(os.path.dirname(os.path.abspath(__file__)), "testdata", "population")


def regzip(path, raw):
    with gzip.GzipFile(path, "wb", mtime=0) as g:
        g.write(raw)


class PopulationTest(unittest.TestCase):
    """F2: the payloads stay in ignored scratch; the committed digests file pins them. The tracked synthetic
    fixture testdata/population (digests.json and python.jsonl.gz) is this class's pool frozen."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.p = Pool(self.tmp.name)
        lam = {"kind": "lambda", "name": "z", "line": 1, "col": 1, "end_line": 1, "lead_line": 1, "lead_col": 1,
               "doc_line": 0, "doc_end_line": 0}
        a = json.loads(record("a.py"))
        a["decls"].append(lam)
        self.p.write_native(json.dumps(a), record("b.py"))
        self.pop = os.path.join(self.tmp.name, "population")
        self.digests = os.path.join(TESTDATA, "digests.json")

    def tearDown(self):
        self.tmp.cleanup()

    def freeze(self, digests=None, new=False):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(io.StringIO()):
            code = census.cmd_freeze(self.p.pools, self.p.roots, self.p.out, self.pop, digests or self.digests, new)
        return code, (json.loads(buf.getvalue()) if code == 0 else None)

    def grade(self, reader, popdir=None, digests=None):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(io.StringIO()):
            code = census.cmd_grade(self.p.pools, digests or self.digests, popdir or self.pop, reader)
        return code, (json.loads(buf.getvalue()) if code == 0 else None)

    def test_freeze_reproduces_the_tracked_fixture(self):
        code, summary = self.freeze()
        self.assertEqual(code, 0)
        with open(self.digests) as f:
            pinned = json.load(f)["population"]
        self.assertEqual(summary, pinned)
        self.assertEqual(pinned["python"]["outside_scope"], {"lambda": 1})
        self.assertEqual((pinned["python"]["files"], pinned["python"]["decls"], pinned["python"]["would_bind"]),
                         (2, 2, 1))
        with gzip.open(os.path.join(self.pop, "python.jsonl.gz")) as f, \
                gzip.open(os.path.join(TESTDATA, "python.jsonl.gz")) as g:
            self.assertEqual(f.read(), g.read())  # the payload bytes; the gzip framing depends on zlib
        with gzip.open(os.path.join(self.pop, "python.jsonl.gz")) as g:
            self.assertEqual(hashlib.sha256(g.read()).hexdigest(), pinned["python"]["sha256"])
        self.assertFalse(os.path.exists(os.path.join(self.pop, "digests.json")))
        hdr, files = census.read_population(self.pop, "python", pinned)
        self.assertEqual([f["path"] for f in files], ["a.py", "b.py"])
        self.assertEqual(files[0]["decls"], [[1, 1, 1, "function", "f", 2, 2, 2, 2, "agree"]])

    def test_freeze_refuses_a_regenerated_payload_that_differs(self):
        a = json.loads(record("a.py"))
        a["decls"][0]["doc_line"] = a["decls"][0]["doc_end_line"] = 0
        self.p.write_native(json.dumps(a), record("b.py"))
        code, _ = self.freeze()
        self.assertEqual(code, 1)
        self.assertFalse(os.path.exists(os.path.join(self.pop, "python.jsonl.gz")))

    def test_freeze_new_writes_digests_once(self):
        d = os.path.join(self.tmp.name, "digests.json")
        self.assertEqual(self.freeze(d, new=True)[0], 0)
        with open(d) as f, open(self.digests) as g:
            self.assertEqual(f.read(), g.read())
        self.assertEqual(self.freeze(d, new=True)[0], 1)  # never overwrites a frozen digest
        self.assertEqual(self.freeze(os.path.join(self.tmp.name, "absent.json"))[0], 1)

    def test_freeze_refuses_partial_native_output(self):
        self.p.write_native(record("a.py"))
        self.assertEqual(self.freeze()[0], 1)

    def test_grade_reads_a_transferred_payload(self):
        reader = os.path.join(self.tmp.name, "reader")
        os.makedirs(reader)
        with open(os.path.join(reader, "x__y.extract.json"), "w") as f:
            json.dump({"files": [{"path": "a.py", "error": "", "result": {"dialect": dialect_of("a.py"), "skipped": "", "symbols": [
                sym(1, (2, 2), name="f")]}}, {"path": "b.py", "error": "", "result": {"dialect": dialect_of("b.py"), "skipped": "", "symbols": [
                    sym(1, name="g")]}}]}, f)
        code, g = self.grade(reader, popdir=TESTDATA)
        self.assertEqual(code, 0)
        self.assertEqual((g["python"]["all"]["bound"], g["python"]["all"]["would_bind"]), (1, 1))

    def test_grade_refuses_a_payload_that_differs(self):
        with gzip.open(os.path.join(TESTDATA, "python.jsonl.gz")) as g:
            raw = g.read()
        os.makedirs(self.pop)
        for name, body in (("label", raw.replace(b'"function","f",2,2', b'"function","f",3,3')),
                           ("trailing", raw + b"\n"), ("truncated", raw[:-1])):
            with self.subTest(case=name):
                self.assertNotEqual(body, raw)
                regzip(os.path.join(self.pop, "python.jsonl.gz"), body)
                self.assertEqual(self.grade(self.tmp.name)[0], 1)
        os.remove(os.path.join(self.pop, "python.jsonl.gz"))
        self.assertEqual(self.grade(self.tmp.name)[0], 1)  # a missing payload refuses, never a traceback
        with open(os.path.join(self.pop, "python.jsonl.gz"), "wb") as f:
            f.write(b"not gzip")
        self.assertEqual(self.grade(self.tmp.name)[0], 1)

    def test_grade_refuses_an_altered_digest(self):
        with open(self.digests) as f:
            d = json.load(f)
        for name, mutate in (("sha", lambda e: e.__setitem__("sha256", "0" * 64)),
                             ("count", lambda e: e.__setitem__("would_bind", 2))):
            with self.subTest(case=name):
                x = json.loads(json.dumps(d))
                mutate(x["population"]["python"])
                alt = os.path.join(self.tmp.name, "alt.json")
                with open(alt, "w") as f:
                    json.dump(x, f)
                self.assertEqual(self.grade(self.tmp.name, popdir=TESTDATA, digests=alt)[0], 1)

    def test_grade_refuses_pools_off_the_frozen_subjects(self):
        # K413: the payload header's subjects (name, commit, selection digest) are the pool's for the dialect
        reader = os.path.join(self.tmp.name, "reader")
        os.makedirs(reader)
        self.assertEqual(self.grade(reader, popdir=TESTDATA)[0], 0)
        for key, v in (("commit", "d"), ("selectionSHA256", "0" * 64), ("name", "x/z")):
            with self.subTest(key=key):
                saved = self.p.pools["subjects"][0][key]
                self.p.pools["subjects"][0][key] = v
                try:
                    self.assertEqual(self.grade(reader, popdir=TESTDATA)[0], 1)
                finally:
                    self.p.pools["subjects"][0][key] = saved
        self.p.pools["subjects"].append(dict(self.p.pools["subjects"][0], name="x/w"))
        self.assertEqual(self.grade(reader, popdir=TESTDATA)[0], 1)

    def test_grade_counts_a_missing_reader_document_against_the_population(self):
        reader = os.path.join(self.tmp.name, "reader")
        os.makedirs(reader)
        code, g = self.grade(reader, popdir=TESTDATA)
        self.assertEqual(code, 0)
        self.assertEqual((g["python"]["all"]["would_bind"], g["python"]["all"]["shortfall"],
                          g["python"]["all"]["files_missing"]), (1, 1, 2))
        with open(os.path.join(reader, "x__y.extract.json"), "w") as f:
            json.dump({"files": [{"path": "a.py", "error": "", "result": {"dialect": dialect_of("a.py"), "skipped": "", "symbols": [
                sym(1, (2, 2), name="f")]}}]}, f)
        code, g = self.grade(reader, popdir=TESTDATA)
        self.assertEqual((g["python"]["all"]["bound"], g["python"]["all"]["shortfall"],
                          g["python"]["all"]["files_missing"]), (1, 0, 1))

    def test_grade_refuses_a_duplicate_reader_record(self):
        reader = os.path.join(self.tmp.name, "reader")
        os.makedirs(reader)
        rec = {"path": "a.py", "error": "", "result": {"dialect": dialect_of("a.py"), "skipped": "", "symbols": []}}
        with open(os.path.join(reader, "x__y.extract.json"), "w") as f:
            json.dump({"files": [rec, rec]}, f)
        self.assertEqual(self.grade(reader, popdir=TESTDATA)[0], 1)

    def test_grade_refuses_a_float_reader_record(self):
        # F3 through the command: an integer-valued float refuses before any verdict
        reader = os.path.join(self.tmp.name, "reader")
        os.makedirs(reader)
        with open(os.path.join(reader, "x__y.extract.json"), "w") as f:
            json.dump({"files": [{"path": "a.py", "error": "", "result": {"dialect": dialect_of("a.py"), "skipped": "", "symbols": [
                dict(sym(1, (2, 2), name="f"), doc_line=2.0)]}}]}, f)
        self.assertEqual(self.grade(reader, popdir=TESTDATA)[0], 1)


class MultiDialectGradeTest(unittest.TestCase):
    """K391: one grade call over a pool of several dialects, one extract document per subject."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        t = self.tmp.name
        self.pop = os.path.join(t, "population")
        self.reader = os.path.join(t, "reader")
        os.makedirs(self.reader)
        self.pools = {"subjects": [
            {"dialect": "python", "name": "p/a", "commit": "c", "suffixes": [".py"], "prefixes": [],
             "selectionSHA256": digest(["a.py"])},
            {"dialect": "rust", "name": "r/b", "commit": "c", "suffixes": [".rs"], "prefixes": [],
             "selectionSHA256": digest(["b.rs"])}]}
        pops = {}
        for d, subj, path, kind in (("python", "p/a", "a.py", "function"), ("rust", "r/b", "b.rs", "function")):
            hdr = {"population": "test", "dialect": d, "kinds": {}, "tools": [], "outside_scope": {}, "subjects": [
                {"name": s["name"], "commit": s["commit"], "selectionSHA256": s["selectionSHA256"], "files": 1}
                for s in self.pools["subjects"] if s["dialect"] == d]}
            pops[d] = (hdr, [{"subject": subj, "path": path, "native_error": False,
                              "decls": [row(3, (1, 2), kind=kind, name="f")]}])
        self.digests = os.path.join(t, "digests.json")
        census.write_digests(self.digests, census.write_population(self.pop, pops))

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, subject, doc):
        with open(os.path.join(self.reader, census.slug(subject) + ".extract.json"), "w") as f:
            f.write(doc if isinstance(doc, str) else json.dumps(doc))

    def grade(self):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(io.StringIO()):
            code = census.cmd_grade(self.pools, self.digests, self.pop, self.reader)
        return code, (json.loads(buf.getvalue()) if code == 0 else None)

    def extract(self, path, kind):
        return {"files": [{"path": path, "error": "", "result": {"dialect": dialect_of(path), "skipped": "", "symbols": [
            {"key": "f", "name": "f", "kind": kind, "line": 3, "doc_line": 1, "doc_end_line": 2}]}}]}

    def test_grades_every_dialect(self):
        self.write("p/a", self.extract("a.py", "PythonFunc"))
        self.write("r/b", self.extract("b.rs", "RustFn"))
        code, g = self.grade()
        self.assertEqual(code, 0)
        self.assertEqual({d: (g[d]["all"]["bound"], g[d]["all"]["would_bind"]) for d in g},
                         {"python": (1, 1), "rust": (1, 1)})

    def test_a_record_outside_its_subjects_selection_still_refuses(self):
        self.write("p/a", self.extract("a.py", "PythonFunc"))
        self.write("r/b", self.extract("a.py", "RustFn"))
        self.assertEqual(self.grade()[0], 1)

    def test_truncated_extract_document_refuses(self):
        # K396: a document that does not parse refuses, never a traceback
        self.write("p/a", json.dumps(self.extract("a.py", "PythonFunc"))[:30])
        self.write("r/b", self.extract("b.rs", "RustFn"))
        self.assertEqual(self.grade()[0], 1)
        self.write("p/a", {"files": [{"error": ""}]})
        self.assertEqual(self.grade()[0], 1)


if __name__ == "__main__":
    unittest.main()
