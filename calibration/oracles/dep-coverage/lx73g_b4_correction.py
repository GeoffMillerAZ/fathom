#!/usr/bin/env python3
"""LX-73g B4 grader correction for never-selected marked files (F138-R3).

Campaign A4 graded B4 once with the frozen grader kept beside this file as
lx73g_a4_grade_asrun.py (SHA-256 AS_RUN_GRADER_SHA256). That grader counts
unexpected_marked = marked - bound, where the bound holds only files some
native arm selects. A file excluded from every arm by its own target name can
never enter the bound, and note rule N3 counts such files apart.

The corrected rule is unexpected_marked = marked - (bound | never_selected).
A file is never selected when every arm excludes it through the native build
with no package error in that arm. A file absent from a listing for a package
error goes to the package-error count and stays unexpected. A never-selected
marked file is exempt only when every unknown it carries comes from a
membership site of G1. It is reported as its own N3 count and never as
passing. The move floor, zero other moves and attribution are unchanged: the
corrected reading reuses the as-run grader's own counts for them.

The A4 verdict stays B4 FAIL as graded (F138-R2). The corrected result is a
development re-reading on spent subjects, shown beside the as-run grade.

Operator use, over the retained A4 custody only, with no product or native
run: LX73G_A4_NATIVE_PUBLIC=<public instrument> python3 -B
lx73g_b4_correction.py <private root> <output>. The private root must hold
the custody's grader as grade_a4.py, byte-identical to the frozen as-run
copy. The output holds pooled counts only (F138-R4): per-subject rows are
summed and reconciled in memory and never written.

The four bound helpers below re-implement the A4 public preflight's rules,
which have not landed here, so their equivalence with it is unchecked. On
the operator path the frozen grader imports the real preflight, and only
target_name and BUILD reach the correction, through membership_unknown. The
tests hand these helpers to the frozen grader as a stand-in preflight, so
the controls run against that stand-in bound.
"""
from collections import Counter
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import sys

AS_RUN_GRADER_SHA256 = '2c0f38127714245e29b0f1f3499cdd74c2aabcc51076cfbb628d70844e2f683c'
FROZEN = Path(__file__).resolve().with_name('lx73g_a4_grade_asrun.py')
B4_FLOOR = 100

# The next five definitions repeat the A4 public preflight's bound rules
# (unchecked against it; see the module docstring).
TARGETS = set('aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos 386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm'.split())
BUILD = re.compile(rb'^//(?:go:build\b|[ \t]*\+build\b)')


def own_header_constraint(raw):
    """Only exclude an unmistakable leading line-comment constraint; ambiguity stays in bound."""
    block = False
    for line in raw.splitlines():
        text = line.strip()
        if text.startswith(b'package '):
            return False
        if block:
            if b'*/' in text:
                block = False
            continue
        if text.startswith(b'/*'):
            block = b'*/' not in text
            continue
        if BUILD.match(text):
            return True
        if text and not text.startswith(b'//'):
            return False
    return False


def target_name(name):
    base = Path(name).name
    if not base.endswith('.go') or base.startswith(('.', '_')):
        return False
    stem = base.split('.', 1)[0].removesuffix('_test')
    return '_' in stem and stem.rsplit('_', 1)[1] in TARGETS


def owning_module(name, modules):
    for parent in Path(name).parents:
        key = str(parent)
        if key in modules:
            return key
    return None


def sibling_evidence(name, siblings, selected, header, modules):
    owner = owning_module(name, modules)
    return any(s != name and owning_module(s, modules) == owner and
               (s not in selected or s in header or target_name(s)) for s in siblings)


# Native arm status of one file.
SELECTED, EXCLUDED, PACKAGE_ERROR = 'selected', 'excluded', 'package-error'
NO_GO = 'build constraints exclude all Go files'


class _EveryFile:
    """The errored set of an arm whose package listing failed: holds every file."""

    def __contains__(self, name):
        return True


EVERY_FILE = _EveryFile()


def stream(text):
    decoder, at, out = json.JSONDecoder(), 0, []
    text = text.strip()
    while at < len(text):
        value, end = decoder.raw_decode(text, at)
        out.append(value)
        at = end
        while at < len(text) and text[at].isspace():
            at += 1
    return out


def listing_errors(rows, root):
    """Files an arm's package listings report invalid or under a package error.

    Go's own "build constraints exclude all Go files" record is the native
    build excluding a directory, not a package error. A package listing that
    exited non-zero cannot show a clean exclusion, so every file of that arm
    then reads as a package error (fail closed).
    """
    root = Path(root).resolve()
    errored = set()
    for row in rows:
        args = row.get('args') or []
        if not args or args[0] != '-deps':
            continue
        if row.get('exit') != 0:
            return EVERY_FILE
        for package in stream(row.get('stdout', '')):
            directory = package.get('Dir')
            if not directory:
                continue
            try:
                rel = Path(directory).resolve().relative_to(root).as_posix()
            except ValueError:
                continue
            err = (package.get('Error') or {}).get('Err', '')
            names = package.get('InvalidGoFiles', [])
            if err and NO_GO not in err:
                names = names + package.get('IgnoredGoFiles', [])
            errored |= {(Path(rel) / base).as_posix() for base in names}
    return errored


def arm_status(name, selected, gaps, errored):
    if name in selected:
        return SELECTED
    if gaps.get(name) == 'native-build-excluded' and name not in errored:
        return EXCLUDED
    return PACKAGE_ERROR


def membership_unknown(name, unknown, source_of):
    """Whether one product unknown comes from a G1 membership site.

    Own target name: raw empty at line 0. Own constraint line: raw empty at a
    line holding //go:build or +build. Sibling: raw a sibling in the same
    directory at line 0 with a target name or a constraint comment, and no
    import of "C" (G1 lists a sibling's import of "C" as an other site).
    Everything else is an other site.
    """
    if unknown.get('code') != 'unsupported-construct':
        return False
    raw, line = unknown.get('raw', ''), unknown.get('line', 0)
    if raw == '':
        if line == 0:
            return target_name(name)
        lines = source_of(name).splitlines()
        return 0 < line <= len(lines) and bool(BUILD.match(lines[line - 1].strip()))
    if line != 0 or raw == name or Path(raw).parent != Path(name).parent:
        return False
    base = Path(raw).name
    if not base.endswith('.go') or base.startswith(('.', '_')):
        return False
    src = source_of(raw)
    if imports_c(src):
        return False
    return target_name(raw) or any(BUILD.match(text.strip()) for text in src.splitlines())


def imports_c(src):
    """A direct scan of the import block for "C", with comments stripped."""
    text = re.sub(rb'//[^\n]*|/\*.*?\*/', b'', src, flags=re.S)
    for block in re.findall(rb'(?m)^\s*import\s*\((.*?)\)', text, flags=re.S):
        if re.search(rb'(?m)^\s*(?:[\w.]+\s+)?"C"\s*$', block):
            return True
    return bool(re.search(rb'(?m)^\s*import\s+(?:[\w.]+\s+)?"C"\s*$', text))


def as_run_unexpected(marked, bound):
    """The as-run rule, as lx73g_a4_grade_asrun.py computes it."""
    return set(marked) - set(bound)


def selected_in_some_arm(arms):
    """Never selected needs every arm to exclude: one selecting arm keeps the file unexpected."""
    return any(s == SELECTED for s in arms)


def split_outside(marked, bound, statuses, records, source_of):
    """Classify the marked files outside the bound under the corrected rule.

    statuses maps each such file to its status in every arm. records maps a
    path to its product record. Returns the corrected sets; never_selected is
    the exempt N3 count, every other set stays in unexpected.
    """
    outside = set(marked) - set(bound)
    never, package_error, other_site = set(), set(), set()
    for name in outside:
        arms = statuses[name]
        if not arms:
            raise ValueError('a marked file has no native arm status')
        if any(s == PACKAGE_ERROR for s in arms):
            package_error.add(name)
            continue
        if selected_in_some_arm(arms):
            continue
        unknowns = records[name].get('unknowns') or []
        if unknowns and all(membership_unknown(name, u, source_of) for u in unknowns):
            never.add(name)
        else:
            other_site.add(name)
    return {'unexpected': outside - never, 'never_selected': never,
            'package_error': package_error, 'never_selected_other_site': other_site}


def b4_holds(moves, other_changes, unexpected):
    """The B4 conjunction both graders apply; only the unexpected count differs."""
    return moves >= B4_FLOOR and other_changes == 0 and unexpected == 0


def sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def load_as_run(private_root):
    """Import the custody's grader after checking it is the frozen as-run bytes."""
    path = Path(private_root) / 'grade_a4.py'
    if sha(path) != AS_RUN_GRADER_SHA256 or path.read_bytes() != FROZEN.read_bytes():
        raise ValueError('custody grader is not the frozen as-run grader')
    spec = importlib.util.spec_from_file_location('lx73g_a4_grade_asrun_custody', path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def arm_inputs(grader, sub, arm):
    """One arm's selected set, raw gaps and package-error files, digest-bound."""
    root = Path(sub['root'])
    artifact = json.loads(Path(sub['captures'][arm]['path']).read_bytes())
    receipt = json.loads(Path(sub['captures'][arm]['receipt_path']).read_bytes())
    arm_dir = root / '.git/lx73g-native' / arm
    if sha(arm_dir / 'truth.json') != receipt['inputs']['truth'] or sha(arm_dir / 'raw.json') != receipt['inputs']['raw']:
        raise ValueError('native raw bytes differ from frozen adapter input')
    truth = json.loads((arm_dir / 'truth.json').read_bytes())
    rows = json.loads((arm_dir / 'raw.json').read_bytes())
    return set(artifact['selected']), truth['gaps'], listing_errors(rows, root)


def regrade(private_root):
    """Grade once with the frozen as-run grader, then apply the correction."""
    grader = load_as_run(private_root)
    root = Path(private_root)
    config = json.loads((root / 'arm.json').read_bytes())
    product = [json.loads(line) for line in (root / 'product.ndjson').read_bytes().splitlines()]
    as_run, private = grader.analyze(config, product)
    manifest = json.loads((root / 'manifest.json').read_bytes())
    by_id = {s['id']: s for s in manifest['subjects']}
    outside = {row['subject']: set(row['unexpected_marked']) for row in private if 'unexpected_marked' in row}
    totals = Counter()
    for result in product:
        ident = result['id']
        sub = by_id[ident]
        names = set(outside.get(ident, ()))
        statuses = {name: [] for name in names}
        for arm in grader.ARMS:
            selected, gaps, errored = arm_inputs(grader, sub, arm)
            for name in names:
                statuses[name].append(arm_status(name, selected, gaps, errored))
        records = {f['path']: f for f in result['files']}
        source_of = lambda name, r=Path(sub['root']): grader.source(r, name)
        split = split_outside(names, set(), statuses, records, source_of)
        totals['as_run_unexpected_marked'] += len(names)
        totals.update({key: len(value) for key, value in split.items()})
    pooled = as_run['pooled']
    if totals['as_run_unexpected_marked'] != pooled['unexpected_marked']:
        raise ValueError('as-run unexpected count differs from its cases')
    return {
        'as_run': {'b4_pass': as_run['b4_pass'], 'b4_moves': pooled['b4_moves'],
                   'b4_other_changes': pooled['b4_other_changes'],
                   'unexpected_marked': pooled['unexpected_marked'],
                   'grader_sha256': AS_RUN_GRADER_SHA256},
        'corrected': {'b4_moves': pooled['b4_moves'], 'b4_other_changes': pooled['b4_other_changes'],
                      'unexpected_marked': totals['unexpected'],
                      'never_selected_n3': totals['never_selected'],
                      'package_error': totals['package_error'],
                      'never_selected_other_site': totals['never_selected_other_site'],
                      'b4_predicate_holds': b4_holds(pooled['b4_moves'], pooled['b4_other_changes'], totals['unexpected']),
                      'correction_sha256': sha(__file__),
                      'reading': 'development re-reading on spent subjects, never a pass'},
    }


def main():
    if len(sys.argv) != 3:
        raise SystemExit('use: lx73g_b4_correction.py PRIVATE_ROOT OUTPUT')
    report = regrade(sys.argv[1])
    payload = (json.dumps(report, sort_keys=True, indent=2) + '\n').encode()
    fd = os.open(sys.argv[2], os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'wb') as out:
        out.write(payload)
    print(json.dumps({'as_run_b4_pass': report['as_run']['b4_pass'],
                      'corrected_b4_predicate_holds': report['corrected']['b4_predicate_holds'],
                      'never_selected_n3': report['corrected']['never_selected_n3']}))


if __name__ == '__main__':
    main()
