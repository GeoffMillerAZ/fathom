#!/usr/bin/env python3
"""LX-6 docspan pool census: native tool output through filter.py, no library run (F52-R3, F52-R4).

  python3 census.py select POOLS.json ROOTS.json OUT             selection lists and digests
  python3 census.py native POOLS.json ROOTS.json TOOLS.json OUT [DIALECT...]   native JSON lines per subject
  python3 census.py report POOLS.json ROOTS.json OUT SEED        the census (JSON on stdout)
  python3 census.py freeze POOLS.json ROOTS.json OUT POPDIR DIGESTS [--new]   the frozen population per dialect
  python3 census.py grade POOLS.json DIGESTS POPDIR READER [ROOTS.json]   grade reader output against it

POOLS.json is pools.json (committed pins). ROOTS.json maps a subject name to its local checkout at the
pinned commit (not committed: local paths). TOOLS.json names the pinned executables:
{python, node, typescript_js, java, javaparser_jar, dotnet, roslyn_dll, rustc, clang}. OUT and POPDIR are
workspace directories. DIGESTS is the committed population/digests.json.

native runs each subject's tool into OUT/<subject>.native.jsonl.part and renames it to .native.jsonl only
when the child exits 0 and its output holds exactly one parseable record per selected path (F2). A child
error, a failed or partial write, a missing, duplicate or unselected record leaves no .native.jsonl and
makes the command exit 1. report and freeze refuse (exit 1) unless the selection list's digest is the
pinned selectionSHA256 and the native file holds exactly one record per selected path.

The report counts, per dialect, the native declarations of the kinds the library emits (join.KINDS), the
ones the F15-R4 filter binds (would-bind), the native tool's own bindings (raw), every native-versus-rule
difference shape, the native kinds outside the symbol scope (counted, never scored), and for each shape
over 10 percent of would-bind a random 30 drawn with random.Random("<SEED>:<dialect>:<shape>") from its
instances sorted by (subject, path, line, col, name), with its rng key, size and draw_digest (the rows stay
local: they name pool paths and declarations). It never runs pkg/lang or fathom-lang.

freeze builds each dialect's population and writes POPDIR/<dialect>.jsonl.gz (gzip, mtime 0) only when
every dialect's digest entry equals DIGESTS: the SHA-256 of the uncompressed population and its aggregates
(files, decls, would-bind, would-bind on clean files, and the header's subjects, tools and native kinds
outside scope). A regenerated population that differs refuses and writes nothing. With --new it writes
DIGESTS instead, and refuses when DIGESTS exists. The payloads hold every selected path and declaration
name and location of the pools, so they stay in ignored scratch (F2); DIGESTS is what is committed.
Line 1 is a header (dialect, the kind mapping, subjects with their pins,
the native kinds outside scope with counts); then one line per selected file, in pool order and byte
order of path, {subject, path, native_error, decls}, each decl
[line, col, lead_line, kind, name, label_line, label_end_line, raw_line, raw_end_line, shape]. The
population is the grading denominator: grading never derives it from reader output (F3, join.grade).

grade reads READER/<subject>.extract.json (`fathom-lang extract -root <checkout> <selected paths>`), checks
each payload in POPDIR against DIGESTS (a missing, unreadable or differing payload, or one whose subjects
are not POOLS.json's pins for the dialect, refuses), and prints
join.grade's metrics and verdicts per dialect. A malformed reader record refuses before any grading.
"""
import collections
import gzip
import hashlib
import io
import json
import os
import random
import subprocess
import sys

import filter as rule
import join
from join import KINDS

HERE = os.path.dirname(os.path.abspath(__file__))


class CensusError(Exception):
    pass


def slug(name):
    return name.replace("/", "__")


def path_digest(paths):
    h = hashlib.sha256()
    for p in paths:
        h.update(p.encode() + b"\0")
    return h.hexdigest()


def selection(root, s):
    out = subprocess.run(["git", "-C", root, "ls-files", "-s", "-z"], capture_output=True, check=True).stdout
    paths = []
    for rec in out.split(b"\0"):
        if not rec:
            continue
        meta, path = rec.split(b"\t", 1)
        mode = meta.split(b" ")[0]
        p = path.decode()
        if mode not in (b"100644", b"100755"):
            continue
        if not any(p.endswith(x) for x in s["suffixes"]):
            continue
        if s["prefixes"] and not any(p.startswith(x) for x in s["prefixes"]):
            continue
        paths.append(p)
    paths.sort(key=lambda p: p.encode())
    return paths, path_digest(paths)


def cmd_select(pools, roots, out):
    os.makedirs(out, exist_ok=True)
    rows = []
    for s in pools["subjects"]:
        root = roots[s["name"]]
        head = subprocess.run(["git", "-C", root, "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip()
        dirty = subprocess.run(["git", "-C", root, "status", "--porcelain", "--untracked-files=no"],
                               capture_output=True, text=True).stdout.strip()
        paths, digest = selection(root, s)
        with open(os.path.join(out, slug(s["name"]) + ".files"), "w") as f:
            f.write("".join(p + "\n" for p in paths))
        ok = head == s["commit"] and not dirty and digest == s.get("selectionSHA256")
        rows.append({"name": s["name"], "dialect": s["dialect"], "files": len(paths), "selectionSHA256": digest,
                     "head_matches_pin": head == s["commit"], "clean": not dirty,
                     "pinned_digest_matches": s.get("selectionSHA256") == digest, "ok": ok})
    json.dump(rows, sys.stdout, indent=1)
    print()
    return 0 if all(r["ok"] for r in rows) else 1


def selected_paths(s, out):
    """The frozen selection of subject s: OUT/<subject>.files, refused unless its digest is the pin."""
    lst = os.path.join(out, slug(s["name"]) + ".files")
    try:
        with open(lst) as f:
            paths = [l[:-1] if l.endswith("\n") else l for l in f]
    except OSError as e:
        raise CensusError("%s: no selection list (%s)" % (s["name"], e))
    if path_digest(paths) != s.get("selectionSHA256"):
        raise CensusError("%s: selection list digest is not the pinned selectionSHA256" % s["name"])
    return paths


def check_records(name, lines, paths):
    """Exactly one parseable native record per selected path, none other (F2). Returns the records in
    selection order."""
    by, want = {}, set(paths)
    for n, line in enumerate(lines, 1):
        try:
            doc = json.loads(line)
            p = doc["path"]
            if not isinstance(p, str) or not isinstance(doc.get("decls"), list):
                raise TypeError("no path or no decls list")
        except (ValueError, KeyError, TypeError) as e:
            raise CensusError("%s: native record %d does not parse (%s)" % (name, n, e))
        if p not in want:
            raise CensusError("%s: native record for unselected path %s" % (name, p))
        if p in by:
            raise CensusError("%s: duplicate native record for %s" % (name, p))
        by[p] = doc
    missing = [p for p in paths if p not in by]
    if missing:
        raise CensusError("%s: %d selected paths have no native record (first %s)" % (name, len(missing), missing[0]))
    return [by[p] for p in paths]


def native_cmd(s, root, tools, lst):
    d = s["dialect"]
    if d == "python":
        return [tools["python"], os.path.join(HERE, "pyast.py"), "-root", root, "-list", lst]
    if d in ("javascript", "typescript"):
        return [tools["node"], os.path.join(HERE, "tsdoc.cjs"), tools["typescript_js"], "-root", root, "-list", lst]
    if d == "java":
        return [tools["java"], "-cp", tools["javaparser_jar"], os.path.join(HERE, "JavaDocDump.java"),
                "-root", root, "-list", lst]
    if d == "csharp":
        return [tools["dotnet"], tools["roslyn_dll"], "-root", root, "-list", lst]
    if d == "rust":
        return [sys.executable, os.path.join(HERE, "rustast.py"), tools["rustc"], "-root", root, "-list", lst]
    flags = [("-I" + os.path.join(root, f[2:])) if f.startswith("-I") else f for f in s.get("flags", [])]
    return [sys.executable, os.path.join(HERE, "clangdoc.py"), tools["clang"], "c" if d == "c" else "c++",
            "-root", root, "-list", lst] + flags


def run_native(name, cmd, dest, paths, env=None):
    """Run one native child into dest.part; rename it to dest only when the child exits 0 and the output
    passes check_records. Any failure (a child error, an output that cannot be written, a partial, missing,
    duplicate or unselected record) leaves neither file and raises CensusError."""
    part = dest + ".part"

    def clear():
        for p in (dest, part):
            if os.path.isfile(p) or os.path.islink(p):
                os.remove(p)
    try:
        clear()
        with open(part, "w") as f:
            code = subprocess.run(cmd, stdout=f, env=env).returncode
        if code != 0:
            raise CensusError("%s: native child exit %d" % (name, code))
        with open(part) as f:
            check_records(name, f.read().splitlines(), paths)
        os.replace(part, dest)
    except (CensusError, OSError) as e:
        try:
            clear()
        except OSError:
            pass
        if isinstance(e, OSError):
            raise CensusError("%s: native output not written (%s)" % (name, e))
        raise


def cmd_native(pools, roots, tools, out, only, build=native_cmd):
    env = dict(os.environ)
    failed = []
    for s in pools["subjects"]:
        d = s["dialect"]
        if only and d not in only:
            continue
        sys.stderr.write("native %s %s\n" % (d, s["name"]))
        try:
            paths = selected_paths(s, out)
            lst = os.path.join(out, slug(s["name"]) + ".files")
            dest = os.path.join(out, slug(s["name"]) + ".native.jsonl")
            run_native(s["name"], build(s, roots[s["name"]], tools, lst), dest, paths, env)
        except CensusError as e:
            sys.stderr.write("  FAILED: %s\n" % e)
            failed.append(s["name"])
    if failed:
        sys.stderr.write("native failed for %d subjects: %s\n" % (len(failed), ", ".join(failed)))
        return 1
    return 0


def admitted(dialect):
    return set().union(*KINDS[dialect].values())


def load(pools, roots, out):
    """Every subject's native records, F2-checked and passed through the filter, in pool order:
    [(subject, [doc, ...])]. Raises CensusError on any missing, duplicate or unparseable record."""
    res = []
    for s in pools["subjects"]:
        paths = selected_paths(s, out)
        nat = os.path.join(out, slug(s["name"]) + ".native.jsonl")
        try:
            with open(nat) as f:
                docs = check_records(s["name"], f.read().splitlines(), paths)
        except OSError as e:
            raise CensusError("%s: no native output (%s)" % (s["name"], e))
        root = roots[s["name"]]
        for doc in docs:
            with open(os.path.join(root, doc["path"]), "rb") as g:
                rule.apply(s["dialect"], g.read(), doc)
        res.append((s, docs))
    return res


def population(pools, loaded):
    """Per dialect: (header, [file record]) built from the filtered native records alone."""
    pops = {}
    for s, docs in loaded:
        d = s["dialect"]
        lib = admitted(d)
        hdr, files = pops.setdefault(d, ({"population": "lx-6 docspan in-scope population v1", "dialect": d,
                                          "kinds": {k: sorted(v) for k, v in sorted(KINDS[d].items())},
                                          "tools": [], "subjects": [], "outside_scope": {}}, []))
        hdr["subjects"].append({"name": s["name"], "commit": s["commit"], "selectionSHA256": s["selectionSHA256"],
                                "files": len(docs)})
        for doc in docs:
            tool = "%s@%s" % (doc["tool"], doc["version"])
            if tool not in hdr["tools"]:
                hdr["tools"].append(tool)
            rows = []
            for x in doc["decls"]:
                if x["kind"] not in lib:
                    hdr["outside_scope"][x["kind"]] = hdr["outside_scope"].get(x["kind"], 0) + 1
                    continue
                rows.append([x["line"], x.get("col") or 0, x["lead_line"], x["kind"], x["name"],
                             x["rule_doc_line"], x["rule_doc_end_line"], x["doc_line"], x["doc_end_line"], x["shape"]])
            rows.sort(key=lambda r: (r[0], r[1], r[3], r[4], r[2:]))
            files.append({"subject": s["name"], "path": doc["path"], "native_error": bool(doc.get("error")),
                          "decls": rows})
    for hdr, _ in pops.values():
        hdr["outside_scope"] = dict(sorted(hdr["outside_scope"].items()))
    return pops


def encode_population(hdr, files):
    def line(o):
        return json.dumps(o, sort_keys=True, ensure_ascii=False, separators=(",", ":")) + "\n"
    return (line(hdr) + "".join(line(f) for f in files)).encode("utf-8")


def summary(hdr, files, raw):
    """The committed digest entry of one population: the SHA-256 of its uncompressed bytes and aggregates
    only (counts, subjects with their pins, tools, native kinds outside scope), never a path or a name."""
    return {"sha256": hashlib.sha256(raw).hexdigest(), "files": len(files),
            "decls": sum(len(f["decls"]) for f in files),
            "would_bind": sum(1 for f in files for r in f["decls"] if r[5] > 0),
            "would_bind_clean": sum(1 for f in files if not f["native_error"] for r in f["decls"] if r[5] > 0),
            "subjects": hdr["subjects"], "tools": hdr["tools"], "outside_scope": hdr["outside_scope"]}


def encode_populations(pops):
    """{dialect: (uncompressed payload, digest entry)}."""
    out = {}
    for d, (hdr, files) in sorted(pops.items()):
        raw = encode_population(hdr, files)
        out[d] = (raw, summary(hdr, files, raw))
    return out


def write_population(popdir, pops):
    """Write the payloads POPDIR/<dialect>.jsonl.gz; returns the digest entries."""
    os.makedirs(popdir, exist_ok=True)
    entries = {}
    for d, (raw, entry) in encode_populations(pops).items():
        entries[d] = entry
        buf = io.BytesIO()
        with gzip.GzipFile(filename="", mode="wb", fileobj=buf, mtime=0, compresslevel=9) as g:
            g.write(raw)
        with open(os.path.join(popdir, d + ".jsonl.gz"), "wb") as f:
            f.write(buf.getvalue())
    return entries


def write_digests(path, entries):
    with open(path, "w") as f:
        json.dump({"note": "per dialect: SHA-256 of the uncompressed <dialect>.jsonl.gz payload (kept in "
                           "ignored scratch) and its aggregates", "population": entries}, f, indent=1,
                  sort_keys=True)
        f.write("\n")


def read_digests(path):
    try:
        with open(path) as f:
            doc = json.load(f)
        entries = doc["population"]
        if not isinstance(entries, dict) or not all(isinstance(e, dict) and isinstance(e.get("sha256"), str)
                                                    for e in entries.values()):
            raise TypeError("population is not a map of digest entries")
    except (OSError, ValueError, KeyError, TypeError) as e:
        raise CensusError("digests %s do not read (%s)" % (path, e))
    return entries


def read_population(popdir, dialect, entries):
    """(header, files) of one frozen payload, refused when it is missing, unreadable, or its bytes or
    aggregates are not the committed digest entry."""
    entry = entries.get(dialect)
    if entry is None:
        raise CensusError("%s: no committed digest" % dialect)
    try:
        with gzip.open(os.path.join(popdir, dialect + ".jsonl.gz"), "rb") as g:
            raw = g.read()
    except (OSError, EOFError) as e:
        raise CensusError("%s: population payload does not read (%s)" % (dialect, e))
    if hashlib.sha256(raw).hexdigest() != entry["sha256"]:
        raise CensusError("%s: population payload is not the committed digest" % dialect)
    lines = raw.decode("utf-8").splitlines()
    hdr, files = json.loads(lines[0]), [json.loads(l) for l in lines[1:]]
    if summary(hdr, files, raw) != entry:
        raise CensusError("%s: population aggregates are not the committed digest entry" % dialect)
    return hdr, files


def cmd_freeze(pools, roots, out, popdir, digests, new=False):
    try:
        pops = population(pools, load(pools, roots, out))
        entries = {d: e for d, (_, e) in encode_populations(pops).items()}
        if new:
            if os.path.exists(digests):
                raise CensusError("%s exists: a frozen digest is never overwritten" % digests)
        else:
            pinned = read_digests(digests)
            if sorted(pinned) != sorted(entries):
                raise CensusError("dialects %s are not the committed %s" % (sorted(entries), sorted(pinned)))
            for d in sorted(entries):
                if entries[d] != pinned[d]:
                    raise CensusError("%s: regenerated population is not the committed digest entry" % d)
    except CensusError as e:
        sys.stderr.write("freeze refused: %s\n" % e)
        return 1
    write_population(popdir, pops)
    if new:
        write_digests(digests, entries)
    json.dump(entries, sys.stdout, indent=1, sort_keys=True)
    print()
    return 0


def draw_digest(rows):
    """The SHA-256 of a draw's rows in canonical JSON (sorted keys, no spaces, UTF-8): what the
    preregistration publishes in place of the rows, which name pool paths and declarations (K411)."""
    return hashlib.sha256(json.dumps(rows, sort_keys=True, ensure_ascii=False, separators=(",", ":"))
                          .encode("utf-8")).hexdigest()


DRAW_FIELDS = ("subject", "path", "line", "col", "name", "kind", "raw_doc_line", "raw_doc_end_line",
               "rule_doc_line", "rule_doc_end_line")


def draw(seed, dialect, shape, instances):
    """A shape's hand-check draw: 30 rows (or all) drawn with random.Random("<seed>:<dialect>:<shape>") from
    the instances sorted, and its digest entry {rng, of, drawn, sha256}."""
    pop = sorted(instances)
    key = "%s:%s:%s" % (seed, dialect, shape)
    rows = [dict(zip(DRAW_FIELDS, p)) for p in random.Random(key).sample(pop, min(30, len(pop)))]
    return rows, {"rng": key, "of": len(pop), "drawn": len(rows), "sha256": draw_digest(rows)}


def cmd_report(pools, roots, out, seed):
    try:
        loaded = load(pools, roots, out)
    except CensusError as e:
        sys.stderr.write("report refused: %s\n" % e)
        return 1
    pops = population(pools, loaded)
    per = {}
    for s, docs in loaded:
        d = s["dialect"]
        agg = per.setdefault(d, {"subjects": [], "files": 0, "native_error_files": 0, "decls": 0,
                                 "decls_library_kinds": 0, "would_bind": 0, "would_bind_clean": 0, "raw_binds": 0, "agree": 0,
                                 "shapes": {}, "instances": {}, "tool": None, "macro_expanded_skipped": 0, "elaborated_tag_skipped": 0})
        sub = {"name": s["name"], "commit": s["commit"], "files": 0, "native_error_files": 0,
               "decls_library_kinds": 0, "would_bind": 0, "would_bind_clean": 0}
        lib = admitted(d)
        for doc in docs:
            agg["tool"] = "%s@%s" % (doc["tool"], doc["version"])
            sub["files"] += 1
            agg["macro_expanded_skipped"] += doc.get("macro_expanded_skipped", 0)
            agg["elaborated_tag_skipped"] += doc.get("elaborated_tag_skipped", 0)
            if doc.get("error"):
                sub["native_error_files"] += 1
            for x in doc["decls"]:
                agg["decls"] += 1
                if x["kind"] not in lib:
                    continue
                sub["decls_library_kinds"] += 1
                wb = x["rule_doc_line"] > 0
                sub["would_bind"] += wb
                sub["would_bind_clean"] += wb and not doc.get("error")
                agg["raw_binds"] += x["doc_line"] != 0
                sh = x["shape"]
                if sh in ("agree", "agree-none"):
                    agg["agree"] += 1
                agg["shapes"][sh] = agg["shapes"].get(sh, 0) + 1
                agg["instances"].setdefault(sh, []).append(
                    (s["name"], doc["path"], x["line"], x.get("col") or 0, x["name"], x["kind"],
                     x["doc_line"], x["doc_end_line"], x["rule_doc_line"], x["rule_doc_end_line"]))
        agg["subjects"].append(sub)
        for k in ("files", "native_error_files", "decls_library_kinds", "would_bind", "would_bind_clean"):
            agg[k] += sub[k]
    report = {"seed": seed, "dialects": {}}
    for d, agg in sorted(per.items()):
        wb = agg["would_bind"]
        subjects = [x for x in agg["subjects"] if x["files"] > 0]
        draws, digests = {}, {}
        for sh, n in sorted(agg["shapes"].items()):
            if sh in ("agree", "agree-none") or not wb or n * 10 <= wb:
                continue
            draws[sh], digests[sh] = draw(seed, d, sh, agg["instances"][sh])
        hdr, files = pops[d]
        report["dialects"][d] = {
            "tool": agg["tool"], "subjects": agg["subjects"], "files": agg["files"],
            "native_error_files": agg["native_error_files"], "decls": agg["decls"],
            "macro_expanded_skipped": agg["macro_expanded_skipped"],
            "elaborated_tag_skipped": agg["elaborated_tag_skipped"],
            "native_kinds_outside_scope": hdr["outside_scope"],
            "population_sha256": hashlib.sha256(encode_population(hdr, files)).hexdigest(),
            "decls_library_kinds": agg["decls_library_kinds"], "would_bind": wb, "raw_binds": agg["raw_binds"],
            "raw_rule_agree": agg["agree"], "shapes": dict(sorted(agg["shapes"].items(), key=lambda kv: -kv[1])),
            "meets_bar": wb >= 200 and len(subjects) >= 3,
            "would_bind_clean": agg["would_bind_clean"],
            "meets_bar_clean": agg["would_bind_clean"] >= 200 and
            sum(1 for x in subjects if x["would_bind_clean"] > 0) >= 3,
            "draws": draws, "draw_digests": digests}
    json.dump(report, sys.stdout, indent=1)
    print()
    return 0


def read_reader(pools, reader, dialect, popfiles):
    """{(subject, path): file record} from READER/<subject>.extract.json, for the subjects of one dialect
    (each subject is one dialect, so each document is read once per grade). A missing document leaves its
    files unread (graded as missing, never dropped); a document that does not parse, a duplicate or an
    unselected path refuses."""
    want = {(f["subject"], f["path"]) for f in popfiles}
    got = {}
    for s in pools["subjects"]:
        if s["dialect"] != dialect:
            continue
        p = os.path.join(reader, slug(s["name"]) + ".extract.json")
        if not os.path.exists(p):
            continue
        try:
            with open(p) as f:
                doc = json.load(f)
            recs = doc.get("files", [])
            if not isinstance(recs, list) or not all(isinstance(r, dict) and isinstance(r.get("path"), str)
                                                     for r in recs):
                raise ValueError("files is not a list of records with a path")
        except (OSError, ValueError, AttributeError) as e:
            raise CensusError("%s: reader document does not parse (%s)" % (s["name"], e))
        for rec in recs:
            try:
                join.check_record(rec)
            except join.Malformed as e:
                raise CensusError("%s: malformed reader record (%s)" % (s["name"], e))
            k = (s["name"], rec["path"])
            if k not in want:
                raise CensusError("%s: reader record for unselected path %s" % k)
            if k in got:
                raise CensusError("%s: duplicate reader record for %s" % k)
            got[k] = rec
    return got


def check_subjects(pools, dialect, hdr):
    """The frozen payload's subjects (name, commit, selection digest, in pool order) are POOLS.json's for
    the dialect (K413)."""
    def key(s):
        return [s.get("name"), s.get("commit"), s.get("selectionSHA256")]
    want = [key(s) for s in pools["subjects"] if s["dialect"] == dialect]
    if [key(s) for s in hdr.get("subjects", [])] != want:
        raise CensusError("%s: population subjects are not the pools' pins" % dialect)


def cmd_grade(pools, digests, popdir, reader, roots=None):
    out = {}
    try:
        entries = read_digests(digests)
        for d in sorted({s["dialect"] for s in pools["subjects"]}):
            hdr, files = read_population(popdir, d, entries)
            check_subjects(pools, d, hdr)
            got = read_reader(pools, reader, d, files)

            def source(subject, path, _roots=roots):
                if not _roots:
                    return None
                with open(os.path.join(_roots[subject], path), "rb") as g:
                    return g.read()
            out[d] = join.grade(d, files, got, source)
    except (CensusError, join.Malformed) as e:
        sys.stderr.write("grade refused: %s\n" % e)
        return 1
    json.dump(out, sys.stdout, indent=1, sort_keys=True)
    print()
    return 0


def main(argv):
    if len(argv) < 5:
        sys.stderr.write(__doc__)
        return 2
    pools = json.load(open(argv[2]))
    if argv[1] == "grade" and len(argv) in (6, 7):
        return cmd_grade(pools, argv[3], argv[4], argv[5], json.load(open(argv[6])) if len(argv) == 7 else None)
    roots = json.load(open(argv[3]))
    if argv[1] == "select":
        return cmd_select(pools, roots, argv[4])
    if argv[1] == "native" and len(argv) >= 6:
        return cmd_native(pools, roots, json.load(open(argv[4])), argv[5], set(argv[6:]))
    if argv[1] == "report" and len(argv) == 6:
        return cmd_report(pools, roots, argv[4], argv[5])
    if argv[1] == "freeze" and (len(argv) == 7 or (len(argv) == 8 and argv[7] == "--new")):
        return cmd_freeze(pools, roots, argv[4], argv[5], argv[6], len(argv) == 8)
    sys.stderr.write(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
