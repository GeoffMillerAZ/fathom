"""GOD-0 controls. No held inputs are needed by these tests."""
import contextlib
import hashlib
import io
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import cov_go
import cov_go_test
import god_run


class NativeIdentity(unittest.TestCase):
    def test_standard_package_and_overlap(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            selected = cov_go_test.NativeControl().fixture(root)
            legacy = cov_go.capture(root, selected, '0')
            extended = cov_go.capture(root, selected, '0', import_identity=True)
            imports = {e['Raw']: e for row in extended['truth'] for e in row['Edges']
                       if e['Kind'] == 'import'}
            self.assertEqual(imports['fmt']['NativeImport'], {'package': 'fmt', 'standard': True})
            self.assertEqual(imports['example.com/covcontrol/lib']['NativeImport'], {
                'package': 'example.com/covcontrol/lib', 'standard': False,
                'module': 'example.com/covcontrol', 'version': '',
            })
            self.assertEqual(god_run.overlap(legacy, extended), (len(legacy['truth']), []))
            next(e for row in extended['truth'] for e in row['Edges'] if e['Raw'] == 'fmt')['To'] = 'go:strings'
            self.assertEqual(god_run.overlap(legacy, extended), (len(legacy['truth']), ['app/b.go']))

    def test_same_import_identity_uses_the_files_module_root(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            files = {
                'go.mod': 'module example.org/same\n\ngo 1.26\n',
                'a.go': 'package app\nimport _ "example.org/same/lib"\n',
                'lib/a.go': 'package lib\n',
                'nested/go.mod': 'module example.org/same\n\ngo 1.26\n',
                'nested/lib/a.go': 'package lib\n',
            }
            for name, data in files.items():
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(data)
            selected = sorted(name for name in files if name.endswith('.go'))
            current = cov_go.capture(root, selected, '0', import_identity=True)
            legacy = cov_go.capture(root, selected, '0')
            import_target = lambda result: next(
                edge['To'] for row in result['truth'] if row['Path'] == 'a.go'
                for edge in row['Edges'] if edge['Kind'] == 'import')
            self.assertEqual(import_target(current), 'lib')
            self.assertEqual(import_target(legacy), 'nested/lib')
            self.assertEqual(god_run.overlap(legacy, current), (3, ['a.go']))


class CacheManifest(unittest.TestCase):
    def test_checksum_manifest_does_not_invent_payload_pins(self):
        sums = god_run.parse_sums(['example.org/Foo v1.2.3/go.mod h1:' + 'a'*43 + '=\n'])
        self.assertEqual(set(sums['example.org/Foo', 'v1.2.3']), {'go.mod'})
        self.assertEqual(god_run.escape('example.org/Foo'), 'example.org/!foo')
        self.assertEqual(god_run.mod_checksum(b'module x\n'), 'h1:bKYNTh+vo5+F34HHOy4dca0+SoibMve/ocX8Qhd4v5Y=')

    def test_refuses_conflicting_or_unsafe_manifest(self):
        valid = 'example.org/pkg v1.0.0/go.mod h1:' + 'a'*43 + '=\n'
        with self.assertRaises(ValueError):
            god_run.parse_sums([valid, valid.replace('a'*43, 'b'*43)])
        with self.assertRaises(ValueError):
            god_run.parse_sums([valid.replace('example.org/pkg', 'example.org/../../pkg')])


class PrefillManifestScope(unittest.TestCase):
    def campaign(self, root, *, malformed_active=False):
        source = root / 'sources' / 'fixture'
        source.mkdir(parents=True)
        sum_line = 'example.org/library v1.2.3/go.mod h1:' + 'a' * 43 + '=\n'
        files = {
            'go.mod': 'module example.org/fixture\n\ngo 1.27\n',
            'go.sum': 'malformed active checksum\n' if malformed_active else sum_line,
            'root.go': 'package fixture\n',
            'nested/go.mod': 'module example.org/fixture/nested\n\ngo 1.27\n',
            'nested/go.sum': sum_line.replace('v1.2.3', 'v1.2.4'),
            'nested/child.go': 'package nested\n',
            'testdata/example/go.sum': 'malformed inactive checksum\n',
            'go.work.sum': 'workspace checksums are inactive with GOWORK off\n',
        }
        for name, content in files.items():
            path = source / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content)
        cov_go.git(source, 'init', '-q')
        cov_go.git(source, 'add', '-A')
        cov_go.git(source, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org',
                   'commit', '-qm', 'freeze development fixture')
        pin = {'subject': 'fixture', 'files': 2,
               'commit': cov_go.git(source, 'rev-parse', 'HEAD').decode().strip(),
               'selection_sha256': hashlib.sha256(b'nested/child.go\0root.go\0').hexdigest()}
        here = root / 'instrument'
        here.mkdir()
        god_run.write(here / 'cov_go_pins.json', {'subjects': [pin]})
        output = root / 'campaign'
        return source, here, output, ['god_run.py', 'development', str(root / 'sources'),
                                      str(output), '--truth-only']

    def test_inactive_tracked_checksum_is_counted_without_being_parsed(self):
        with tempfile.TemporaryDirectory() as tmp:
            source, here, output, args = self.campaign(Path(tmp))

            # Exercise the real prefill stage on a copy of the committed fixture.
            # The cache fetcher is stubbed so the fixture stays offline.
            def run_prefill(_output, pools, action, *, truth_only):
                self.assertEqual(pools, ('development',))
                self.assertTrue(truth_only)
                checkout = output / 'private-development' / 'fixture' / 'primary'
                shutil.copytree(source, checkout)
                action('development', 'prefill')
                return True

            with (patch.object(god_run, 'HERE', here), patch.object(sys, 'argv', args),
                  patch.object(god_run, 'run', side_effect=run_prefill),
                  patch.object(god_run, 'prefill') as download):
                self.assertEqual(god_run.main(), 0)
            download.assert_called_once()
            self.assertEqual(set(download.call_args.args[2]), {
                ('example.org/library', 'v1.2.3'), ('example.org/library', 'v1.2.4'),
            })
            receipt = (output / 'prefill-manifests.json').read_text()
            self.assertEqual(json.loads(receipt), {
                'active_checksum_files': 2, 'outside_build_checksum_files': 2,
            })
            self.assertNotIn('testdata', receipt)
            self.assertNotIn('fixture', receipt)

    def test_malformed_active_checksum_refuses_before_campaign_output(self):
        with tempfile.TemporaryDirectory() as tmp:
            _, here, output, args = self.campaign(Path(tmp), malformed_active=True)
            stderr = io.StringIO()
            with (patch.object(god_run, 'HERE', here), patch.object(sys, 'argv', args),
                  patch.object(god_run, 'run') as run, contextlib.redirect_stderr(stderr),
                  self.assertRaises(SystemExit) as error):
                god_run.main()
            self.assertEqual(error.exception.code, 2)
            run.assert_not_called()
            self.assertFalse(output.exists())
            self.assertEqual(stderr.getvalue().splitlines()[-1],
                             'god_run.py: error: module-cache checksum manifests failed preflight')
            self.assertNotIn('malformed active checksum', stderr.getvalue())


class Stages(unittest.TestCase):
    def run_control(self, root, inject=None, truth_only=False):
        def stage(pool, name):
            if name == 'native':
                return 9
            if name == 'aggregate':
                return {'files': 10, 'complete': 0}
            return None

        with contextlib.redirect_stdout(io.StringIO()) as captured:
            ok = god_run.run(root, ('development', 'rehearsal'), stage,
                             truth_only=truth_only, inject=inject)
        self.assertEqual(captured.getvalue(), '')
        return ok

    def test_each_failure_isolates_pool_and_blocks_its_publish(self):
        for name in god_run.STAGES:
            with self.subTest(stage=name), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                self.assertFalse(self.run_control(root, inject=('development', name)))
                self.assertFalse((root / 'development.json').exists())
                self.assertEqual(json.loads((root / 'rehearsal.json').read_text()),
                                 {'files': 10, 'complete': 0})
                events = [json.loads(line) for line in (root / 'journal.jsonl').read_text().splitlines()]
                failed = [e for e in events if e['pool'] == 'development']
                self.assertEqual(failed[-1], {'pool': 'development', 'stage': name, 'state': 'failed'})
                self.assertIn({'pool': 'rehearsal', 'stage': 'publish', 'state': 'done'}, events)

    def test_truth_only_skips_reader_and_releases_two_fields(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertTrue(self.run_control(root, truth_only=True))
            self.assertEqual(json.loads((root / 'development.json').read_text()),
                             {'status': 'collected', 'files_with_native_truth': 9})
            journal = (root / 'journal.jsonl').read_text()
            self.assertNotIn('observe', journal)
            self.assertNotIn('aggregate', journal)

    def test_real_stage_failure_keeps_path_private(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            detail = str(root / 'synthetic-subject' / 'package.go')

            def stage(pool, name):
                if pool == 'holdout' and name == 'freeze':
                    raise ValueError('cannot open ' + detail)
                if name == 'native':
                    return 9
                return None

            stdout, stderr = io.StringIO(), io.StringIO()
            with contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
                ok = god_run.run(root, ('holdout', 'development'), stage, truth_only=True)
            self.assertFalse(ok)
            self.assertEqual(stdout.getvalue() + stderr.getvalue(), '')
            public = sorted(p.name for p in root.iterdir() if p.is_file())
            self.assertEqual(public, ['development.json', 'journal.jsonl'])
            journal = [json.loads(line) for line in (root / 'journal.jsonl').read_text().splitlines()]
            self.assertEqual([row for row in journal if row['pool'] == 'holdout'], [
                {'pool': 'holdout', 'stage': 'freeze', 'state': 'started'},
                {'pool': 'holdout', 'stage': 'freeze', 'state': 'failed'},
            ])
            self.assertIn(detail, (root / 'private-holdout' / 'failure.txt').read_text())

    def test_git_failure_diagnostic_is_captured(self):
        with tempfile.TemporaryDirectory() as tmp:
            missing = Path(tmp) / 'private-synthetic-subject'
            with self.assertRaises(subprocess.CalledProcessError) as err:
                cov_go.git(missing, 'rev-parse', 'HEAD')
            self.assertIn(str(missing).encode(), err.exception.stderr or b'')


class RehearsalCustody(unittest.TestCase):
    def campaign(self, root, subject, *, receipt=True):
        base = {'subject': 'public-control', 'commit': 'a' * 40, 'files': 10,
                'selection_sha256': 'b' * 64}
        here = root / 'calibration' / 'oracles' / 'dep-coverage'
        here.mkdir(parents=True)
        god_run.write(here / 'cov_go_pins.json', {'subjects': [base]})
        record = root / 'docs/bench/readings/dependency-edges/god-0-holdout-pins.md'
        record.parent.mkdir(parents=True)
        record.write_text('Synthetic custody proof for the development corpus.\n')
        if receipt:
            god_run.write(here / 'god_rehearsal_custody.json', {
                'custody_sha256': hashlib.sha256(record.read_bytes()).hexdigest(),
                'origins': {base['subject']: 'https://github.com/example/public-control'},
            })
        pins = root / 'rehearsal.json'
        god_run.write(pins, {'subjects': [base | subject]})
        args = ['god_run.py', 'rehearsal', str(root / 'sources'), str(root / 'output'),
                '--truth-only', '--pins', str(pins)]
        return here, args

    def test_approved_rehearsal_does_not_need_sealed_pins(self):
        with tempfile.TemporaryDirectory() as tmp:
            here, args = self.campaign(Path(tmp), {})
            with (patch.object(god_run, 'HERE', here), patch.object(sys, 'argv', args),
                  patch.object(god_run.Campaign, 'prepare_prefill', return_value={}) as prepare,
                  patch.object(god_run, 'run', return_value=True) as run):
                self.assertEqual(god_run.main(), 0)
                prepare.assert_called_once_with('rehearsal')
                run.assert_called_once()

    def test_unattested_subject_and_changed_revision_refuse_before_collection(self):
        unapproved = ({'subject': 'synthetic-held', 'commit': 'e' * 40}, {'commit': 'e' * 40})
        for subject in unapproved:
            with self.subTest(subject=subject), tempfile.TemporaryDirectory() as tmp:
                here, args = self.campaign(Path(tmp), subject)
                stderr = io.StringIO()
                with patch.object(god_run, 'HERE', here), patch.object(sys, 'argv', args):
                    with patch.object(god_run, 'run', return_value=True) as run:
                        with contextlib.redirect_stderr(stderr), self.assertRaises(SystemExit) as err:
                            god_run.main()
                        self.assertEqual(err.exception.code, 2)
                        run.assert_not_called()
                self.assertIn('rehearsal custody is unverified', stderr.getvalue())
                self.assertNotIn('synthetic-held', stderr.getvalue())
                self.assertNotIn('e' * 40, stderr.getvalue())

    def test_missing_custody_refuses_even_a_development_pin(self):
        with tempfile.TemporaryDirectory() as tmp:
            here, args = self.campaign(Path(tmp), {}, receipt=False)
            with patch.object(god_run, 'HERE', here), patch.object(sys, 'argv', args):
                with patch.object(god_run, 'run', return_value=True) as run:
                    with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as err:
                        god_run.main()
                    self.assertEqual(err.exception.code, 2)
                    run.assert_not_called()

    def test_checkout_origin_must_match_the_attested_repository(self):
        expected = 'https://github.com/example/public-control'
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp)
            subprocess.run(['git', '-C', str(source), 'init', '-q'], check=True)
            subprocess.run(['git', '-C', str(source), 'remote', 'add', 'origin', expected + '.git'], check=True)
            god_run.verify_rehearsal_origin(source, expected)
            subprocess.run(['git', '-C', str(source), 'remote', 'set-url', 'origin',
                            'https://github.com/example/synthetic-held.git'], check=True)
            with self.assertRaisesRegex(ValueError, '^rehearsal checkout origin differs from custody receipt$'):
                god_run.verify_rehearsal_origin(source, expected)

    def test_candidate_manifest_errors_are_fixed_public_cli_errors(self):
        for pool in ('rehearsal', 'custody'):
            for case in ('absent', 'directory', 'bad-json', 'bad-utf8', 'bad-shape', 'bad-field'):
                with self.subTest(pool=pool, case=case), tempfile.TemporaryDirectory() as tmp:
                    root = Path(tmp)
                    pins = root / 'synthetic-private-pins.json'
                    if case == 'directory':
                        pins.mkdir()
                    elif case == 'bad-json':
                        pins.write_text('{synthetic-private-bytes')
                    elif case == 'bad-utf8':
                        pins.write_bytes(b'\xffsynthetic-private-bytes')
                    elif case == 'bad-shape':
                        pins.write_text('{"subjects": "synthetic-private-bytes"}')
                    elif case == 'bad-field':
                        pins.write_text('{"subjects": [{"subject": ["synthetic-private-bytes"]}]}')
                    output = root / 'output'
                    result = subprocess.run(
                        [sys.executable, '-B', str(Path(god_run.__file__).resolve()), pool, str(root),
                         str(output), '--truth-only', '--pins', str(pins)],
                        capture_output=True, text=True)
                    self.assertEqual(result.stdout, '')
                    self.assertNotIn(str(root), result.stderr)
                    self.assertNotIn('synthetic-private-bytes', result.stderr)
                    self.assertNotIn('Traceback', result.stderr)
                    self.assertEqual(result.returncode, 2)
                    self.assertEqual(result.stderr.splitlines()[-1],
                                     'god_run.py: error: candidate pins are invalid or unreadable')
                    self.assertFalse(output.exists())

    def test_origin_refuses_multiple_urls_and_effective_rewrite(self):
        expected = 'https://github.com/example/public-control'
        other = 'https://github.com/example/synthetic-private-remote'
        for case in ('multiple', 'rewrite'):
            with self.subTest(case=case), tempfile.TemporaryDirectory() as tmp:
                source = Path(tmp)

                def git(*args):
                    return subprocess.check_output(['git', '-C', str(source), *args], text=True).strip()

                git('init', '-q')
                git('remote', 'add', 'origin', other if case == 'multiple' else expected)
                if case == 'multiple':
                    git('config', '--add', 'remote.origin.url', expected)
                else:
                    git('config', f'url.{other}.insteadOf', expected)
                self.assertEqual(git('config', '--get', 'remote.origin.url'), expected)
                self.assertEqual(git('ls-remote', '--get-url', 'origin'), other)
                with self.assertRaisesRegex(ValueError, '^rehearsal checkout origin differs from custody receipt$'):
                    god_run.verify_rehearsal_origin(source, expected)

                output = source / 'output'
                output.mkdir()

                def stage(pool, name):
                    if name == 'freeze':
                        god_run.verify_rehearsal_origin(source, expected)
                    return 0

                stdout, stderr = io.StringIO(), io.StringIO()
                with contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
                    self.assertFalse(god_run.run(output, ('rehearsal',), stage, truth_only=True))
                self.assertEqual(stdout.getvalue() + stderr.getvalue(), '')
                self.assertEqual(sorted(path.name for path in output.iterdir() if path.is_file()), ['journal.jsonl'])
                self.assertEqual([json.loads(line) for line in (output / 'journal.jsonl').read_text().splitlines()], [
                    {'pool': 'rehearsal', 'stage': 'freeze', 'state': 'started'},
                    {'pool': 'rehearsal', 'stage': 'freeze', 'state': 'failed'},
                ])


if __name__ == '__main__':
    unittest.main()
