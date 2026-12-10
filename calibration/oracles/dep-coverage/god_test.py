"""GOD-0 controls. No held inputs are needed by these tests."""
import contextlib
import hashlib
import os
import socketserver
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
from zipfile import ZipFile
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


class ModuleExclusion(unittest.TestCase):
    def fixture(self, root, fault, good_files=9, nested_good=False):
        source = root / 'sources' / 'fixture'
        dependency = 'example.org/fixture-dependency'
        version = 'v1.0.0'
        proxy = root / 'proxy' / dependency / '@v'
        proxy.mkdir(parents=True)
        dependency_mod = f'module {dependency}\n\ngo 1.27\n'
        if fault != 'download':
            (proxy / f'{version}.mod').write_text(dependency_mod)
            (proxy / f'{version}.info').write_text(json.dumps({'Version': version, 'Time': '2020-01-01T00:00:00Z'}))
            with ZipFile(proxy / f'{version}.zip', 'w') as archive:
                archive.writestr(f'{dependency}@{version}/go.mod', dependency_mod)
                archive.writestr(f'{dependency}@{version}/dependency.go', 'package dependency\n')

        moddir = 'testdata/failing'
        files = {
            'go.mod': 'module example.org/fixture\n\ngo 1.27\n',
            'testdata/go.sum': 'outside a module manifest\n',
            f'{moddir}/go.mod': 'module example.org/fixture/bad\n\ngo 1.27\n\n'
                              f'require {dependency} {version}\n',
            f'{moddir}/failed.go': f'package failing\nimport _ "{dependency}"\n',
        }
        if fault == 'manifest':
            files[f'{moddir}/go.mod'] = 'invented-directive true\n'
        elif fault == 'malformed-checksum':
            files[f'{moddir}/go.sum'] = 'bad checksum record here unexpected\n'
        elif fault == 'missing-checksum':
            files[f'{moddir}/go.sum'] = ''
        elif fault == 'download':
            unknown = 'h1:' + 'A' * 43 + '='
            files[f'{moddir}/go.sum'] = (f'{dependency} {version} {unknown}\n'
                                        f'{dependency} {version}/go.mod {unknown}\n')
        elif fault == 'package-list':
            files[f'{moddir}/go.mod'] = 'module example.org/fixture/bad\n\ngo 1.27\n'
            files[f'{moddir}/failed.go'] = 'invalid package declaration\n'
        good = {'sibling/healthy.go'}
        files['sibling/go.mod'] = 'module example.org/fixture/sibling\n\ngo 1.27\n'
        files['sibling/healthy.go'] = 'package sibling\nimport _ "fmt"\n'
        if nested_good:
            name = f'{moddir}/nested/healthy.go'
            files[f'{moddir}/nested/go.mod'] = 'module example.org/fixture/nested\n\ngo 1.27\n'
            files[name] = 'package nested\n'
            good.add(name)
            good_files -= 1
        for number in range(good_files - 1):
            name = f'kept{number}.go'
            good.add(name)
            files[name] = 'package fixture\n'
        for name, content in files.items():
            path = source / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content)
        if fault == 'healthy-download':
            env = cov_go.environment('0')
            env.update(GOPROXY=(root / 'proxy').as_uri(), GOMODCACHE=str(root / 'fixture-cache'),
                       GOFLAGS='-p=2')
            subprocess.run(['go', 'mod', 'tidy'], cwd=source / moddir, env=env, check=True,
                           capture_output=True, timeout=60)
            good.add(f'{moddir}/failed.go')
        cov_go.git(source, 'init', '-q')
        cov_go.git(source, 'add', '-A')
        cov_go.git(source, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org',
                   'commit', '-qm', 'freeze development sibling fixture')
        selected = sorted(good | {f'{moddir}/failed.go'})
        pin = {'subject': 'fixture', 'files': len(selected),
               'commit': cov_go.git(source, 'rev-parse', 'HEAD').decode().strip(),
               'selection_sha256': hashlib.sha256(''.join(n + '\0' for n in selected).encode()).hexdigest()}
        here = root / 'instrument'
        here.mkdir()
        toolchain = json.loads(Path(cov_go.__file__).with_name('cov_go_pins.json').read_text())
        god_run.write(here / 'cov_go_pins.json', toolchain | {'subjects': [pin]})
        return here, root / 'proxy', sorted(good)

    def call(self, root, here, proxy, output, *options):
        args = ['god_run.py', 'development', str(root / 'sources'), str(output), *options]
        proxy_url = proxy.as_uri() if isinstance(proxy, Path) else proxy
        with (patch.object(god_run, 'HERE', here), patch.object(sys, 'argv', args),
              patch.object(god_run, 'PROXY', proxy_url)):
            return god_run.main()

    def test_native_module_refusals_leave_healthy_sibling_truth(self):
        for fault in ('malformed-checksum', 'manifest', 'missing-checksum', 'download', 'package-list'):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                here, proxy, good = self.fixture(root, fault)
                output = root / 'campaign'
                self.assertEqual(self.call(root, here, proxy, output, '--truth-only'), 0)
                packet = json.loads((output / 'development.json').read_text())
                self.assertEqual(packet['files_with_native_truth'], len(good))
                row, = packet['module_exclusions']
                self.assertEqual(row['excluded'], {fault: {'modules': 1, 'go_files': 1}})
                self.assertEqual(row['tracked_go_files'], len(good) + 1)
                self.assertFalse(row['inconclusive'])
                self.assertEqual(json.loads((output / 'prefill-manifests.json').read_text()),
                                 {'active_checksum_files': int(fault.endswith('checksum') or fault == 'download'),
                                  'outside_build_checksum_files': 1})
                for cgo in (0, 1):
                    payload = output / 'private-development' / 'fixture' / f'truth-cgo{cgo}.json'
                    truth = json.loads(payload.read_text())
                    self.assertEqual([file['Path'] for file in truth['truth']], good)
                    self.assertEqual(truth['gaps'], {})
                self.assertNotIn('testdata', (output / 'development.json').read_text())

    def test_prefill_rejects_cache_in_same_checkout_outside_nested_module(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp).resolve()
            module = root / 'nested'
            module.mkdir()
            cache = root / 'cache'
            with self.assertRaisesRegex(ValueError, 'GOMODCACHE'):
                god_run.prefill_listing(module, './...', '0', cache, checkout=root)
            self.assertFalse(cache.exists())

    def test_healthy_download_is_reused_by_the_offline_native_listing(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            here, proxy, good = self.fixture(root, 'healthy-download')
            output = root / 'campaign'
            self.assertEqual(self.call(root, here, proxy, output, '--truth-only'), 0)
            packet = json.loads((output / 'development.json').read_text())
            row, = packet['module_exclusions']
            self.assertEqual(row['excluded'], {})
            self.assertEqual(packet['files_with_native_truth'], len(good))
            evidence = output / 'private-development' / 'fixture' / 'truth-cgo0.json'
            files = json.loads(evidence.read_text())['truth']
            linked = next(file['Edges'] for file in files if file['Path'] == 'testdata/failing/failed.go')
            imported = next(edge for edge in linked if edge['Kind'] == 'import')
            self.assertEqual(imported['Resolution'], 'external')
            identity = imported['NativeImport']
            self.assertEqual(identity['module'], 'example.org/fixture-dependency')
            self.assertEqual(identity['version'], 'v1.0.0')

    def test_exclusion_respects_the_nested_module_boundary(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            here, proxy, good = self.fixture(root, 'manifest', nested_good=True)
            output = root / 'campaign'
            self.assertEqual(self.call(root, here, proxy, output, '--truth-only'), 0)
            packet = json.loads((output / 'development.json').read_text())
            row, = packet['module_exclusions']
            self.assertEqual(row['excluded'], {'manifest': {'modules': 1, 'go_files': 1}})
            self.assertEqual(packet['files_with_native_truth'], len(good))
            selection = output / 'private-development' / 'fixture' / 'grading-selection.json'
            self.assertEqual(json.loads(selection.read_text()), good)

    def test_reader_grades_only_the_retained_modules(self):
        worker = os.environ.get('FATHOM_F96_TEST_WORKER')
        if not worker:
            self.skipTest('run with the dependency race worker to verify the scoring handoff')
        for fault in ('malformed-checksum', 'manifest', 'missing-checksum', 'download', 'package-list'):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                here, proxy, good = self.fixture(root, fault)
                output = root / 'campaign'
                with patch.object(god_run, 'HERE', here):
                    # The fixture native pins live outside the checkout. The worker
                    # still runs from the repository that built it.
                    launch = god_run.Campaign.observe

                    def observe(campaign, pool):
                        campaign.args.worker_cwd = Path(cov_go.__file__).resolve().parents[3] / 'pkg/lang/deps'
                        launch(campaign, pool)

                    with patch.object(god_run.Campaign, 'observe', observe):
                        self.assertEqual(self.call(root, here, proxy, output, '--worker', worker), 0)
                score = json.loads((output / 'development.json').read_text())
                self.assertEqual(score['Files'], len(good))
                self.assertEqual(score['CompleteWithOracle'], len(good))
                self.assertTrue(all(score[bar] for bar in ('B1', 'B2', 'B3')))
                before = output / 'private-development' / 'fixture' / 'reader-primary.json'
                rows = json.loads(before.read_text())
                self.assertEqual([row['path'] for row in rows], good)

    def test_download_progress_does_not_mask_a_package_listing_error(self):
        detail = 'go: downloading example.org/library v1.0.0\nsource.go:1: expected package'
        self.assertEqual(god_run.module_error(1, detail), 'package-list')

    def test_instrument_fault_does_not_publish_exclusions_or_run_the_reader(self):
        network = b'go: dependency: Get "https://proxy.golang.org/x": dial tcp: connection refused'
        disk = b'go: writing module cache: no space left on device'
        for detail in (network, disk):
            with self.subTest(detail=detail), tempfile.TemporaryDirectory() as temp:
                root = Path(temp)
                here, proxy, _ = self.fixture(root, 'manifest')
                output = root / 'dry'
                invoke = subprocess.run

                def fail_list(args, *others, **kwargs):
                    if args[:2] == ['go', 'list']:
                        return subprocess.CompletedProcess(args, 1, stderr=detail)
                    return invoke(args, *others, **kwargs)

                with patch.object(subprocess, 'run', side_effect=fail_list):
                    self.assertEqual(self.call(root, here, proxy, output, '--preflight-only'), 1)
                self.assertFalse((output / 'development.json').exists())
                journal = (output / 'journal.jsonl').read_text()
                self.assertIn('"stage":"prefill","state":"failed"', journal)
                self.assertNotIn('"stage":"observe"', journal)
                self.assertIn(detail, (output / 'private-development' / 'failure.txt').read_bytes())

    def test_wrong_proxy_protocol_stops_before_publishing(self):
        class PlaintextProxy(socketserver.BaseRequestHandler):
            def handle(self):
                self.request.settimeout(5)
                self.request.recv(65536)
                self.request.sendall(b'HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n')

        with tempfile.TemporaryDirectory() as temp, socketserver.TCPServer(('127.0.0.1', 0), PlaintextProxy) as server:
            root = Path(temp)
            here, _, _ = self.fixture(root, 'download')
            output = root / 'dry'
            proxy = f'https://127.0.0.1:{server.server_address[1]}'
            thread = threading.Thread(target=server.serve_forever)
            thread.start()
            try:
                status = self.call(root, here, proxy, output, '--preflight-only')
            finally:
                server.shutdown()
                thread.join()

            self.assertEqual(status, 1)
            self.assertFalse((output / 'development.json').exists())
            journal = (output / 'journal.jsonl').read_text()
            self.assertIn('"stage":"prefill","state":"failed"', journal)
            self.assertNotIn('"stage":"observe"', journal)
            detail = (output / 'private-development' / 'failure.txt').read_text()
            self.assertIn('http: server gave HTTP response to HTTPS client', detail)

    def test_preflight_only_reports_over_ten_percent_without_native_truth_or_reader(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            here, proxy, _ = self.fixture(root, 'manifest', good_files=2)
            output = root / 'dry'
            self.assertEqual(self.call(root, here, proxy, output, '--preflight-only'), 0)
            packet = json.loads((output / 'development.json').read_text())
            self.assertEqual(packet['status'], 'inconclusive')
            row, = packet['module_exclusions']
            self.assertTrue(row['inconclusive'])
            self.assertEqual(row['excluded'], {'manifest': {'modules': 1, 'go_files': 1}})
            journal = (output / 'journal.jsonl').read_text()
            for stage in ('native', 'observe', 'aggregate'):
                self.assertNotIn(f'"stage":"{stage}"', journal)
            for pattern in ('truth-cgo*.json', 'native-cgo*.json', 'measurement.started'):
                self.assertEqual(list(output.rglob(pattern)), [])


class ExplicitPackages(unittest.TestCase):
    def fixture(self, root, name):
        source = root / 'sources' / 'fixture'
        files = {
            'go.mod': 'module example.org/fixture\n\ngo 1.27\n',
            'sibling/healthy.go': 'package sibling\nimport _ "fmt"\n',
        }
        if name == 'testdata':
            files['testdata/input/regular.go'] = 'package input\nimport _ "example.org/fixture/sibling"\n'
        elif name == 'refused':
            files['testdata/refused/regular.go'] = 'package refused\n'
            files['testdata/refused/regular_test.go'] = 'package refused\nimport _ "fixture-source/missing"\n'
        elif name == 'nested':
            files['testdata/nested/go.mod'] = 'module example.org/fixture/nested\n\ngo 1.27\n'
            files['testdata/nested/ordinary.go'] = 'package nested\nimport _ "fmt"\n'
        elif name == 'underscore':
            files['_example/ordinary.go'] = 'package example\nimport _ "fmt"\n'
        elif name == 'gopath':
            files['testdata/src/client/ordinary.go'] = 'package client\nimport _ "fixture-source/library"\n'
            files['testdata/src/fixture-source/library/ordinary.go'] = 'package library\n'
        for name, contents in files.items():
            target = source / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(contents)
        cov_go.git(source, 'init', '-q')
        cov_go.git(source, 'add', '-A')
        cov_go.git(source, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org',
                   'commit', '-qm', 'freeze explicit package fixture')
        selected = sorted(name for name in files if name.endswith('.go'))
        pin = {'subject': 'fixture', 'files': len(selected),
               'commit': cov_go.git(source, 'rev-parse', 'HEAD').decode().strip(),
               'selection_sha256': hashlib.sha256(''.join(n + '\0' for n in selected).encode()).hexdigest()}
        here = root / 'instrument'
        here.mkdir()
        proxy = root / 'proxy'
        proxy.mkdir()
        toolchain = json.loads(Path(cov_go.__file__).with_name('cov_go_pins.json').read_text())
        god_run.write(here / 'cov_go_pins.json', toolchain | {'subjects': [pin]})
        return here, proxy

    def test_explicit_native_partition_and_healthy_sibling(self):
        cases = {
            'testdata': (1, 1, 'testdata/input/regular.go', None),
            'refused': (2, 0, 'testdata/refused/regular.go', 'native-explicit-package-refused'),
            'nested': (0, 0, 'testdata/nested/ordinary.go', None),
            'underscore': (1, 1, '_example/ordinary.go', None),
            'gopath': (2, 1, 'testdata/src/client/ordinary.go', 'native-explicit-package-refused'),
        }
        for name, (explicit, gained, subject, gap) in cases.items():
            with self.subTest(name=name), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                here, proxy = self.fixture(root, name)
                output = root / 'campaign'
                self.assertEqual(ModuleExclusion().call(root, here, proxy, output, '--truth-only'), 0)
                captured = output / 'private-development' / 'fixture'
                for cgo in ('0', '1'):
                    truth = json.loads((captured / f'truth-cgo{cgo}.json').read_text())
                    members = {row['Path'] for row in truth['truth']}
                    self.assertIn('sibling/healthy.go', members)
                    self.assertEqual(len(truth['explicit']), explicit)
                    self.assertEqual(len(members.intersection(truth['explicit'])), gained)
                    if gap:
                        self.assertEqual(truth['gaps'][subject], gap)
                    else:
                        self.assertIn(subject, members)
                    if name == 'nested':
                        self.assertNotIn(subject, truth['explicit'])

    def test_reader_grades_explicit_truth_or_preserves_refusal(self):
        worker = os.environ.get('FATHOM_F101_TEST_WORKER')
        if not worker:
            self.skipTest('run with the dependency race worker for binding scores')
        observe = god_run.Campaign.observe

        def use_real_worker(campaign, pool):
            campaign.args.worker_cwd = Path(cov_go.__file__).resolve().parents[3] / 'pkg/lang/deps'
            observe(campaign, pool)

        for name in ('testdata', 'refused', 'nested', 'underscore', 'gopath'):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                here, proxy = self.fixture(root, name)
                output = root / 'campaign'
                with patch.object(god_run.Campaign, 'observe', use_real_worker):
                    self.assertEqual(ModuleExclusion().call(root, here, proxy, output, '--worker', worker), 0)
                score = json.loads((output / 'development.json').read_text())
                private = output / 'private-development' / 'fixture'
                rows = {row['path']: row for row in json.loads((private / 'reader-primary.json').read_text())}
                self.assertTrue(rows['sibling/healthy.go']['complete'])
                self.assertIn('sibling/healthy.go', {row['Path'] for row in json.loads((private / 'truth-cgo0.json').read_text())['truth']})
                for cgo in ('0', '1'):
                    explicit = score['explicit'][cgo]
                    self.assertEqual(explicit['missing'], 0)
                    self.assertEqual(explicit['wrong'], 0)
                    self.assertGreaterEqual(score['CompleteWithOracle'],
                                            score['explicit']['0']['graded_complete'] + 1)
                    if name in ('testdata', 'underscore', 'gopath'):
                        self.assertEqual(explicit['graded_complete'], 1)
                    if name == 'refused':
                        self.assertTrue(rows['testdata/refused/regular.go']['complete'])
                        self.assertEqual(explicit['complete_without_truth'], 1)
                        self.assertFalse(score['B1'])
                        self.assertFalse(score['B2'])
                    if name == 'nested':
                        self.assertEqual(explicit['selected'], 0)
                        self.assertEqual(score['CompleteWithOracle'], 2)
                    if name == 'gopath':
                        self.assertFalse(rows['testdata/src/client/ordinary.go']['complete'])

    def test_no_explicit_inputs_in_a_development_subject(self):
        worker = os.environ.get('FATHOM_F101_TEST_WORKER')
        if not worker:
            self.skipTest('run with the dependency race worker for an empty grading scope')
        prefill = god_run.Campaign.prefill
        observe = god_run.Campaign.observe

        def filter_empty(campaign, pool):
            prefill(campaign, pool)
            campaign.selections[pool, 'fixture'] = []
            god_run.write(campaign.directory(pool) / 'fixture' / 'grading-selection.json', [])

        def use_real_worker(campaign, pool):
            campaign.args.worker_cwd = Path(cov_go.__file__).resolve().parents[3] / 'pkg/lang/deps'
            observe(campaign, pool)

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            here, proxy = self.fixture(root, 'nested')
            output = root / 'campaign'
            with (patch.object(god_run.Campaign, 'prefill', filter_empty),
                  patch.object(god_run.Campaign, 'observe', use_real_worker)):
                self.assertEqual(ModuleExclusion().call(root, here, proxy, output, '--worker', worker), 0)
            score = json.loads((output / 'development.json').read_text())
            self.assertEqual(score['Files'], 0)
            self.assertEqual(score['explicit']['0']['selected'], 0)
            self.assertFalse(json.loads((output / 'private-development' / 'fixture' / 'reader-primary.json').read_text()))



class Stages(unittest.TestCase):
    def run_control(self, root, inject=None, truth_only=False):
        def stage(pool, name):
            if name == 'native':
                return {'status': 'collected', 'files_with_native_truth': 9}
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
                  patch.object(god_run, 'run', return_value=True) as run):
                self.assertEqual(god_run.main(), 0)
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
