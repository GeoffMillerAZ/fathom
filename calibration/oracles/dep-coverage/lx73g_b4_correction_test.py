"""F138-R3 controls for the LX-73g B4 grader correction. Synthetic fixtures only.

Each control runs twice over the same synthetic custody: once through the
frozen as-run grader (lx73g_a4_grade_asrun.py, its real analyze function) and
once through the correction. That keeps the old behaviour reproducible beside
the corrected one, as F138-R4's side-by-side needs.
"""
import contextlib
import hashlib
import json
import os
from pathlib import Path
import sys
import tempfile
import types
import unittest
from unittest.mock import patch

import lx73g_b4_correction as correction

ARMS = ('darwin-arm64-cgo0', 'linux-amd64-cgo0')
WILDCARD = ['-deps', '-test', '-json', './...']
NO_GO = 'build constraints exclude all Go files in {}'


def sha(data):
    return hashlib.sha256(data).hexdigest()


def write(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    raw = data if isinstance(data, bytes) else json.dumps(data, sort_keys=True).encode()
    path.write_bytes(raw)
    return sha(raw)


def stub_preflight():
    """The bound helpers the frozen grader imports, with a synthetic tracker."""
    module = types.ModuleType('preflight')
    module.ARMS = ARMS
    module.own_header_constraint = correction.own_header_constraint
    module.target_name = correction.target_name
    module.sibling_evidence = correction.sibling_evidence
    module.source = lambda root, name: (Path(root) / name).read_bytes()

    def tracked(root, commit):
        names = sorted(p.relative_to(root).as_posix() for p in Path(root).rglob('*.go')
                       if '.git' not in p.parts)
        return names, {'.'}, 'selection'
    module.tracked = tracked
    module.bounds = lambda manifest: {'b3_floor_possible': True, 'b4_floor_possible': True}
    return module


class File:
    """One synthetic tracked Go file: its source, native arms and product record."""

    def __init__(self, path, source=b'package p\n', arms=None, marked=True, unknowns=None,
                 before='unverified', after='clean', listing=None):
        self.path, self.source, self.marked = path, source, marked
        self.arms = arms or {arm: 'selected' for arm in ARMS}
        self.unknowns = unknowns if unknowns is not None else [{'code': 'unsupported-construct', 'raw': '', 'line': 0}]
        self.before, self.after = before, after
        self.listing = listing or {}

    def record(self):
        return {'path': self.path, 'dialect': 'go', 'measured': True, 'complete': False,
                'complete_kinds': ['embed', 'import'] if self.marked else None,
                'edges': [], 'unknowns': self.unknowns}


def filler():
    """100 marked files in the bound that move, so the move floor holds."""
    return [File(f'pkg/f{i:03}_linux.go',
                 arms={'darwin-arm64-cgo0': 'native-build-excluded', 'linux-amd64-cgo0': 'selected'})
            for i in range(100)]


def custody(tmp, extra):
    """Write a three-subject private root the frozen grader accepts."""
    tmp = Path(tmp)
    private = tmp / 'private'
    subjects = {'s1': filler() + list(extra), 's2': [File('main.go', marked=False, after='unverified')],
                's3': [File('main.go', marked=False, after='unverified')]}
    manifest = {'schema_version': 1, 'subjects': []}
    product = []
    for ident, files in subjects.items():
        root = tmp / ident
        write(root / 'go.mod', b'module example.test/' + ident.encode() + b'\n')
        for f in files:
            write(root / f.path, f.source)
        captures = {}
        for arm in ARMS:
            selected = sorted(f.path for f in files if f.arms[arm] == 'selected')
            gaps = {f.path: f.arms[arm] for f in files if f.arms[arm] != 'selected'}
            rows = []
            for f in files:
                if arm in f.listing:
                    package = dict(f.listing[arm], Dir=str((root / f.path).parent))
                    code = package.pop('exit', 0)
                    rows.append({'args': WILDCARD, 'exit': code, 'stderr': '', 'stdout': json.dumps(package)})
            arm_dir = root / '.git/lx73g-native' / arm
            inputs = {'truth': write(arm_dir / 'truth.json', {'truth': [], 'gaps': gaps, 'explicit': []}),
                      'raw': write(arm_dir / 'raw.json', rows)}
            capture = tmp / 'captures' / ident / f'{arm}.json'
            receipt = tmp / 'captures' / ident / f'{arm}.receipt.json'
            write(capture, {'selected': selected, 'truth': [], 'gaps': {}})
            write(receipt, {'inputs': inputs})
            captures[arm] = {'path': str(capture), 'receipt_path': str(receipt)}
        manifest['subjects'].append({'id': ident, 'commit': '0' * 40, 'root': str(root), 'captures': captures})
        product.append({'id': ident, 'files': [f.record() for f in files],
                        'baseline': [f.before for f in files], 'product': [f.after for f in files]})
    private.mkdir()
    grader = (private / 'grade_a4.py')
    grader.write_bytes(correction.FROZEN.read_bytes())
    config = {'source_revision': '1' * 40,
              'native_manifest_sha256': write(private / 'manifest.json', manifest),
              'native_receipt_sha256': write(private / 'receipt.json', {'b3_floor_possible': True, 'b4_floor_possible': True}),
              'product_sha256': write(private / 'sdk-reader', b'synthetic reader'),
              'grader_sha256': sha(grader.read_bytes())}
    write(private / 'arm.json', config)
    write(private / 'product.ndjson', b''.join(json.dumps(p, sort_keys=True).encode() + b'\n' for p in product))
    return private


@contextlib.contextmanager
def instrument():
    with tempfile.TemporaryDirectory() as tmp, \
            patch.dict(sys.modules, {'preflight': stub_preflight()}), \
            patch.dict(os.environ, {'LX73G_A4_NATIVE_PUBLIC': tmp}), \
            patch.object(sys, 'path', list(sys.path)):
        yield tmp


def grade(extra):
    """Return (as-run report, corrected report) for one synthetic custody."""
    with instrument() as tmp:
        private = custody(tmp, extra)
        return correction.regrade(private)


def excluded_everywhere(path):
    return {arm: 'native-build-excluded' for arm in ARMS}


def no_go_listing(path):
    base = Path(path).name
    return {arm: {'ImportPath': 'example.test/' + Path(path).parent.as_posix(),
                  'Error': {'Err': NO_GO.format(Path(path).parent)}, 'IgnoredGoFiles': [base]}
            for arm in ARMS}


# The four F138-R3 controls (cap-ESCALATE-6), each with a variant that
# isolates its clause. None holds case data.
def control_selected_outside_bound():
    """FAIL: a marked file one arm selects, outside the bound."""
    return File('ctl1/plain.go', arms={'darwin-arm64-cgo0': 'selected', 'linux-amd64-cgo0': 'native-build-excluded'})


def control_selected_in_one_arm():
    """FAIL: own constraint line, selected by one arm, every unknown a membership site.

    Only the every-arm rule fails it: the site check would exempt it.
    """
    return File('ctl1b/plain.go', source=b'//go:build linux\n\npackage p\n',
                arms={'darwin-arm64-cgo0': 'native-build-excluded', 'linux-amd64-cgo0': 'selected'},
                unknowns=[{'code': 'unsupported-construct', 'raw': '', 'line': 1}])


def control_package_error():
    """FAIL: a marked file absent from a listing because of a package error."""
    return File('ctl2/broken_windows.go', arms={arm: 'native-unlisted' for arm in ARMS})


def invalid_listing(path, exit=0):
    base = Path(path).name
    return {arm: {'ImportPath': 'example.test/' + Path(path).parent.as_posix(), 'exit': exit,
                  'Error': {'Err': "expected 'package', found broken"}, 'InvalidGoFiles': [base]}
            for arm in ARMS}


def control_package_error_as_recorded():
    """FAIL: a package error the way the oracle records it.

    cov_go labels an InvalidGoFiles file native-build-excluded, so only the
    listing's Error marks the absence as a package error.
    """
    path = 'ctl2b/bad_windows.go'
    return File(path, arms=excluded_everywhere(path), listing=invalid_listing(path))


def control_failed_listing():
    """FAIL: an arm whose package listing exited non-zero shows no clean exclusion."""
    path = 'ctl2c/only_windows.go'
    listing = no_go_listing(path)
    listing['linux-amd64-cgo0']['exit'] = 1
    return File(path, arms=excluded_everywhere(path), listing=listing)


def control_own_target_name():
    """PASS, counted apart: own target name excludes it from every arm."""
    path = 'ctl3/only_windows.go'
    return File(path, arms=excluded_everywhere(path), listing=no_go_listing(path))


def control_other_site():
    """FAIL: a never-selected marked file carrying an other-site unknown."""
    path = 'ctl4/gen_windows.go'
    return File(path, source=b'package p\n\n//go:generate echo\n', arms=excluded_everywhere(path),
                listing=no_go_listing(path),
                unknowns=[{'code': 'unsupported-construct', 'raw': '', 'line': 0},
                          {'code': 'unsupported-construct', 'raw': '', 'line': 3}])


class Frozen(unittest.TestCase):
    def test_as_run_grader_bytes_are_the_a4_digest(self):
        self.assertEqual(sha(correction.FROZEN.read_bytes()), correction.AS_RUN_GRADER_SHA256)

    def test_as_run_self_controls_still_reject(self):
        with instrument() as tmp:
            private = custody(tmp, [])
            with open(os.devnull, 'w') as sink, contextlib.redirect_stdout(sink):
                correction.load_as_run(private).selftest()

    def test_correction_refuses_a_changed_grader(self):
        with instrument() as tmp:
            private = custody(tmp, [])
            (private / 'grade_a4.py').write_bytes(correction.FROZEN.read_bytes() + b'\n')
            with self.assertRaisesRegex(ValueError, 'frozen as-run'):
                correction.regrade(private)

    def test_clean_fixture_holds_under_both(self):
        report = grade([])
        self.assertTrue(report['as_run']['b4_pass'])
        self.assertTrue(report['corrected']['b4_predicate_holds'])
        self.assertEqual(report['as_run']['b4_moves'], 100)


class Controls(unittest.TestCase):
    """Each control's verdict, as-run and corrected, side by side."""

    def check(self, control, *, as_run, corrected, **counts):
        report = grade([control()])
        self.assertIs(report['as_run']['b4_pass'], as_run)
        self.assertIs(report['corrected']['b4_predicate_holds'], corrected)
        for key, value in counts.items():
            self.assertEqual(report['corrected'][key], value, key)
        self.assertEqual(report['as_run']['b4_other_changes'], 0)
        return report

    def test_1_selected_outside_bound_fails(self):
        self.check(control_selected_outside_bound, as_run=False, corrected=False,
                   unexpected_marked=1, never_selected_n3=0, package_error=0)

    def test_1b_selected_in_one_arm_fails(self):
        self.check(control_selected_in_one_arm, as_run=False, corrected=False,
                   unexpected_marked=1, never_selected_n3=0, package_error=0, never_selected_other_site=0)

    def test_2_package_error_fails_and_is_counted(self):
        self.check(control_package_error, as_run=False, corrected=False,
                   unexpected_marked=1, never_selected_n3=0, package_error=1)

    def test_2b_recorded_package_error_fails_and_is_counted(self):
        self.check(control_package_error_as_recorded, as_run=False, corrected=False,
                   unexpected_marked=1, never_selected_n3=0, package_error=1)

    def test_2c_failed_listing_fails_and_is_counted(self):
        self.check(control_failed_listing, as_run=False, corrected=False,
                   unexpected_marked=1, never_selected_n3=0, package_error=1)

    def test_3_own_target_name_is_counted_apart(self):
        # The one control whose verdict differs: the as-run grader fails it.
        report = self.check(control_own_target_name, as_run=False, corrected=True,
                            unexpected_marked=0, never_selected_n3=1, package_error=0)
        self.assertEqual(report['as_run']['unexpected_marked'], 1)
        self.assertNotIn('pass', report['corrected']['reading'].replace('never a pass', ''))

    def test_4_other_site_unknown_fails(self):
        self.check(control_other_site, as_run=False, corrected=False,
                   unexpected_marked=1, never_selected_n3=0, never_selected_other_site=1)

    def test_floor_and_other_moves_unchanged(self):
        wrong = File('pkg/z_linux.go', arms={'darwin-arm64-cgo0': 'native-build-excluded', 'linux-amd64-cgo0': 'selected'},
                     after='violated')
        report = grade([control_own_target_name(), wrong])
        self.assertEqual(report['as_run']['b4_other_changes'], 1)
        self.assertFalse(report['corrected']['b4_predicate_holds'])
        self.assertEqual(report['corrected']['never_selected_n3'], 1)


class Mutants(unittest.TestCase):
    """Controls 1, 2 and 4 read FAIL under both graders, because the as-run
    rule counts every marked file outside the bound. So each is shown to have
    power against a corrected grader that loosens the one clause it guards."""

    def test_ignoring_package_errors_flips_control_2(self):
        loose = lambda name, selected, gaps, errored: 'selected' if name in selected else 'excluded'
        with patch.object(correction, 'arm_status', loose):
            self.assertTrue(grade([control_package_error()])['corrected']['b4_predicate_holds'])

    def test_ignoring_listing_errors_flips_control_2b(self):
        # Drops only "name not in errored"; control 2's invented gap does not see it.
        shipped = correction.arm_status
        loose = lambda name, selected, gaps, errored: shipped(name, selected, gaps, set())
        with patch.object(correction, 'arm_status', loose):
            self.assertTrue(grade([control_package_error_as_recorded()])['corrected']['b4_predicate_holds'])
            self.assertTrue(grade([control_failed_listing()])['corrected']['b4_predicate_holds'])
            self.assertFalse(grade([control_package_error()])['corrected']['b4_predicate_holds'])

    def test_ignoring_failed_listings_flips_control_2c(self):
        shipped = correction.listing_errors
        def loose(rows, root):
            return shipped([r for r in rows if r.get('exit') == 0], root)
        with patch.object(correction, 'listing_errors', loose):
            self.assertTrue(grade([control_failed_listing()])['corrected']['b4_predicate_holds'])

    def test_skipping_the_site_check_flips_control_4(self):
        with patch.object(correction, 'membership_unknown', lambda *args: True):
            self.assertTrue(grade([control_other_site()])['corrected']['b4_predicate_holds'])

    def test_any_excluding_arm_flips_control_1b(self):
        # "Some arm excludes" in place of "every arm excludes".
        loose = lambda arms: all(s == correction.SELECTED for s in arms)
        with patch.object(correction, 'selected_in_some_arm', loose):
            self.assertTrue(grade([control_selected_in_one_arm()])['corrected']['b4_predicate_holds'])

    def test_exempting_selected_files_flips_control_1(self):
        # Control 1 also carries an other-site unknown, so both clauses must loosen.
        with patch.object(correction, 'selected_in_some_arm', lambda arms: False), \
                patch.object(correction, 'membership_unknown', lambda *args: True):
            self.assertTrue(grade([control_selected_outside_bound()])['corrected']['b4_predicate_holds'])


class Rules(unittest.TestCase):
    def test_listing_errors(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'a').mkdir()
            (root / 'b').mkdir()
            (root / 'c').mkdir()
            rows = [{'args': WILDCARD, 'exit': 0, 'stderr': '', 'stdout': '\n'.join(json.dumps(p) for p in [
                {'Dir': str(root / 'a'), 'Error': {'Err': NO_GO.format('a')}, 'IgnoredGoFiles': ['x_windows.go']},
                {'Dir': str(root / 'b'), 'Error': {'Err': 'found packages p and q'}, 'IgnoredGoFiles': ['y_windows.go']},
                {'Dir': str(root / 'c'), 'InvalidGoFiles': ['z.go'], 'IgnoredGoFiles': ['w_windows.go']},
            ])}]
            self.assertEqual(correction.listing_errors(rows, root), {'b/y_windows.go', 'c/z.go'})
            failed = correction.listing_errors(rows + [dict(rows[0], exit=1)], root)
            self.assertIn('a/x_windows.go', failed)
            self.assertIn('any/other.go', failed)

    def test_arm_status(self):
        gaps = {'x.go': 'native-build-excluded', 'y.go': 'native-unlisted', 'z.go': 'native-build-excluded'}
        self.assertEqual(correction.arm_status('w.go', {'w.go'}, gaps, set()), 'selected')
        self.assertEqual(correction.arm_status('x.go', set(), gaps, set()), 'excluded')
        self.assertEqual(correction.arm_status('y.go', set(), gaps, set()), 'package-error')
        self.assertEqual(correction.arm_status('z.go', set(), gaps, {'z.go'}), 'package-error')

    def test_membership_sites(self):
        sources = {'d/a_linux.go': b'package p\n//go:build linux\n',
                   'd/b.go': b'//go:build linux\n\npackage p\n',
                   'd/c.go': b'package p\n',
                   'd/cgo_linux.go': b'package p\n\nimport "C"\n',
                   'd/own.go': b'package p\n//go:generate x\n//go:build linux\n'}
        of = sources.__getitem__
        u = lambda raw, line: {'code': 'unsupported-construct', 'raw': raw, 'line': line}
        self.assertTrue(correction.membership_unknown('d/a_linux.go', u('', 0), of))
        self.assertFalse(correction.membership_unknown('d/own.go', u('', 0), of))
        self.assertTrue(correction.membership_unknown('d/own.go', u('', 3), of))
        self.assertFalse(correction.membership_unknown('d/own.go', u('', 2), of))
        self.assertTrue(correction.membership_unknown('d/own.go', u('d/b.go', 0), of))
        self.assertTrue(correction.membership_unknown('d/own.go', u('d/a_linux.go', 0), of))
        self.assertFalse(correction.membership_unknown('d/own.go', u('d/c.go', 0), of))
        self.assertFalse(correction.membership_unknown('d/own.go', u('d/cgo_linux.go', 0), of))
        self.assertFalse(correction.membership_unknown('d/own.go', {'code': 'parse-error', 'raw': '', 'line': 0}, of))

    def test_as_run_rule_is_the_frozen_set_difference(self):
        self.assertIn(b'unexpected_marked=len(marked-candidate)', correction.FROZEN.read_bytes())
        self.assertEqual(correction.as_run_unexpected({'a', 'b'}, {'a'}), {'b'})


if __name__ == '__main__':
    unittest.main()
