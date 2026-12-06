"""Collect GOD native truth or rehearse grading in a fresh, private directory."""
import argparse
import base64
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import urllib.request

import cov_go

STAGES = ('freeze', 'prefill', 'native', 'observe', 'aggregate', 'publish')
HERE = Path(__file__).resolve().parent
MODULE = re.compile(r'[A-Za-z0-9_.~-]+(?:/[A-Za-z0-9_.~-]+)*')
VERSION = re.compile(r'v[0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9.-]+)?(?:\+incompatible)?')
CHECKSUM = re.compile(r'h1:[A-Za-z0-9+/]{43}=')
PROXY = 'https://proxy.golang.org'


def escape(value):
    return re.sub('[A-Z]', lambda match: '!' + match[0].lower(), value)


def parse_sums(texts):
    entries = {}
    for text in texts:
        for line in text.splitlines():
            fields = line.split()
            if not fields:
                continue
            name, raw_version, checksum = fields
            version, _, part = raw_version.partition('/')
            if (not MODULE.fullmatch(name) or any(p in ('.', '..') for p in name.split('/'))
                    or not VERSION.fullmatch(version) or part not in ('', 'go.mod')
                    or not CHECKSUM.fullmatch(checksum)):
                raise ValueError('invalid go.sum entry')
            parts = entries.setdefault((name, version), {})
            part = part or 'zip'
            if parts.setdefault(part, checksum) != checksum:
                raise ValueError('conflicting go.sum entries')
    return entries


def checksum_manifest(source, commit):
    """Validate only the pinned checksum files used by native module capture."""
    entries = {name: (mode, oid) for name, mode, oid in cov_go.tree_entries(source, commit)}
    regular = {name for name, (mode, _) in entries.items() if mode in ('100644', '100755')}
    checksums = {name for name in entries if Path(name).name in ('go.sum', 'go.work.sum')}
    active = checksums & {Path(mod).with_name('go.sum').as_posix()
                          for mod in cov_go.module_manifests(regular)}
    if not active <= regular:
        raise ValueError('a needed checksum manifest is not a regular tracked file')
    sums = parse_sums(cov_go.git(source, 'cat-file', 'blob', entries[name][1]).decode()
                      for name in sorted(active))
    return sums, {'active_checksum_files': len(active),
                  'outside_build_checksum_files': len(checksums - active)}


def mod_checksum(data):
    # go.sum uses Go's dirhash.Hash1 over one file named go.mod.
    inner = hashlib.sha256(data).hexdigest()
    outer = hashlib.sha256((inner + '  go.mod\n').encode()).digest()
    return 'h1:' + base64.b64encode(outer).decode()


def prefill(cache, work, sums, log):
    cache.mkdir()
    work.mkdir()
    (work / 'go.mod').write_text('module example.invalid/god-oracle\n\ngo 1.17\n')
    (work / 'go.sum').write_text(''.join(
        f'{name} {version}{"/go.mod" if part == "go.mod" else ""} {value}\n'
        for (name, version), parts in sorted(sums.items()) for part, value in sorted(parts.items())))
    env = cov_go.environment('0')
    env.update(GOPROXY=PROXY, GOMODCACHE=str(cache), GOVCS='*:off',
               GOTELEMETRY='off', GONOPROXY='none', GOPRIVATE='', GONOSUMDB='')
    for (name, version), parts in sorted(sums.items()):
        dest = cache / 'cache' / 'download' / escape(name) / '@v' / escape(version)
        if 'zip' not in parts:
            # A /go.mod-only checksum authorizes metadata only.
            with urllib.request.urlopen(f'{PROXY}/{escape(name)}/@v/{escape(version)}.mod',
                                        timeout=60) as response:
                data = response.read(16 * 1024 * 1024 + 1)
            if len(data) > 16 * 1024 * 1024 or mod_checksum(data) != parts['go.mod']:
                raise ValueError('module metadata checksum mismatch')
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.with_name(dest.name + '.mod').write_bytes(data)

    payloads = [(name, version, parts) for (name, version), parts in sorted(sums.items()) if 'zip' in parts]
    for offset in range(0, len(payloads), 64):
        batch = payloads[offset:offset + 64]
        proc = subprocess.run(
            ['go', 'mod', 'download', '-json', *(f'{name}@{version}' for name, version, _ in batch)],
            env=env, cwd=work, capture_output=True, timeout=900)
        with log.open('ab') as stream:
            stream.write(proc.stdout)
            stream.write(proc.stderr)
        if proc.returncode:
            raise ValueError('module cache download failed')
        rows = {(r['Path'], r['Version']): r for r in cov_go.stream(proc.stdout)}
        if set(rows) != {(name, version) for name, version, _ in batch}:
            raise ValueError('module cache download inventory differs')
        for name, version, parts in batch:
            row = rows[name, version]
            if (row.get('Error') or row.get('Sum') != parts['zip'] or
                    ('go.mod' in parts and row.get('GoModSum') != parts['go.mod'])):
                raise ValueError('module cache download checksum mismatch')
            if 'go.mod' not in parts:
                # Go fetches this alongside a zip. It has no authority to
                # contribute to offline module selection without its own sum.
                if row.get('GoMod'):
                    Path(row['GoMod']).unlink(missing_ok=True)


def overlap(legacy, extended):
    old = {row['Path']: row['Edges'] for row in legacy['truth']}
    new = {row['Path']: [{k: v for k, v in e.items() if k != 'NativeImport'}
                         for e in row['Edges']] for row in extended['truth']}
    common = old.keys() & new.keys()
    disagreements = sorted(name for name in common
                           if sorted(old[name], key=cov_go.encoded) != sorted(new[name], key=cov_go.encoded))
    return len(common), disagreements


def write(path, value):
    path.write_bytes(cov_go.encoded(value))


def publish(root, pool, value):
    partial = root / (pool + '.pending')
    write(partial, value)
    partial.rename(root / (pool + '.json'))


def validate_subject_pins(subjects):
    if not isinstance(subjects, list) or not subjects:
        raise ValueError('invalid subject list')
    names = set()
    for pin in subjects:
        name = pin['subject']
        if (not re.fullmatch('[a-z0-9][a-z0-9-]*', name) or name in names or
                not re.fullmatch('[a-f0-9]{40}', pin['commit']) or
                type(pin['files']) is not int or pin['files'] < 1 or
                not re.fullmatch('[a-f0-9]{64}', pin['selection_sha256'])):
            raise ValueError('invalid subject pin')
        names.add(name)


def rehearsal_origins(subjects, development):
    receipt = json.loads((HERE / 'god_rehearsal_custody.json').read_text())
    custody = HERE.parents[2] / 'docs/bench/readings/dependency-edges/god-0-holdout-pins.md'
    if hashlib.sha256(custody.read_bytes()).hexdigest() != receipt['custody_sha256']:
        raise ValueError('custody receipt digest differs')
    by_name = {pin['subject']: pin for pin in development}
    approved = {}
    for pin in subjects:
        key = pin['subject']
        expected = by_name[key]
        if any(pin[field] != expected[field] for field in ('commit', 'files', 'selection_sha256')):
            raise ValueError('rehearsal pin differs from the attested cohort')
        approved[key] = receipt['origins'][key]
    return approved


def verify_rehearsal_origin(source, expected):
    git = ['git', '-C', str(source)]
    configured = subprocess.run([*git, 'config', '--null', '--get-all', 'remote.origin.url'],
                                capture_output=True, text=True)
    effective = subprocess.run([*git, 'ls-remote', '--get-url', 'origin'], capture_output=True, text=True)
    urls = configured.stdout.removesuffix('\0').split('\0')
    if (configured.returncode or effective.returncode or len(urls) != 1 or
            urls[0].removesuffix('.git').lower() != expected.lower() or
            effective.stdout.removesuffix('\n').removesuffix('.git').lower() != expected.lower()):
        raise ValueError('rehearsal checkout origin differs from custody receipt')


def run(root, pools, action, *, truth_only=False, inject=None):
    stages = ('freeze', 'prefill', 'native', 'publish') if truth_only else STAGES
    ok = True
    with (root / 'journal.jsonl').open('x') as journal:
        def event(pool, stage, state):
            journal.write(cov_go.encoded({'pool': pool, 'stage': stage, 'state': state}).decode() + '\n')
            journal.flush()
            os.fsync(journal.fileno())

        for pool in pools:
            value = None
            for stage in stages:
                event(pool, stage, 'started')
                try:
                    if inject == (pool, stage):
                        raise ValueError('injected rehearsal failure')
                    if stage == 'publish':
                        publish(root, pool, value)
                    else:
                        result = action(pool, stage)
                        if stage == 'native' and truth_only:
                            value = {'status': 'collected', 'files_with_native_truth': result}
                        if stage == 'aggregate':
                            value = result
                except Exception as err:
                    # Failures and native stderr can carry held source identities.
                    event(pool, stage, 'failed')
                    if inject != (pool, stage):
                        private = root / ('private-' + pool)
                        try:
                            private.mkdir(mode=0o700, exist_ok=True)
                            detail = str(err)
                            if isinstance(err, (subprocess.CalledProcessError, subprocess.TimeoutExpired)):
                                stderr = err.stderr
                                if isinstance(stderr, bytes):
                                    stderr = stderr.decode(errors='replace')
                                if stderr:
                                    detail += '\n' + stderr.rstrip()
                            (private / 'failure.txt').write_text(detail + '\n')
                        except OSError:
                            # A diagnostic write failure cannot unblock publication
                            # or interrupt an independent pool.
                            pass
                    ok = False
                    break
                event(pool, stage, 'done')
    return ok


class Campaign:
    def __init__(self, args, pins, native_pin, rehearsal_origins):
        self.args = args
        self.pins = pins
        self.native_pin = native_pin
        self.rehearsal_origins = rehearsal_origins
        self.sums = {}

    def prepare_prefill(self, pool):
        """Obtain a validated cache manifest for every pin before opening the run."""
        counts = Counter()
        by_subject = {}
        for pin in self.pins[pool]:
            name = pin['subject']
            source = self.args.sources / name
            if pool == 'rehearsal':
                verify_rehearsal_origin(source, self.rehearsal_origins[name])
            sums, receipt = checksum_manifest(source, pin['commit'])
            by_subject[name] = sums
            counts.update(receipt)
        self.sums[pool] = by_subject
        return dict(counts)

    def directory(self, pool):
        return self.args.output / ('private-' + pool)

    def freeze(self, pool):
        go = Path(shutil.which('go'))
        if hashlib.sha256(go.read_bytes()).hexdigest() != self.native_pin['go_sha256']:
            raise ValueError('native executable digest mismatch')
        version = subprocess.check_output(['go', 'version'], env=cov_go.environment('0'),
                                          stderr=subprocess.PIPE)
        if version.decode().split()[2] != self.native_pin['go_version']:
            raise ValueError('native toolchain version mismatch')
        directory = self.directory(pool)
        directory.mkdir()
        write(directory / 'pins.json', {'subjects': self.pins[pool]})
        for pin in self.pins[pool]:
            name = pin['subject']
            source = self.args.sources / name
            if pool == 'rehearsal':
                verify_rehearsal_origin(source, self.rehearsal_origins[name])
            subject = directory / name
            subject.mkdir()
            locations = ('primary',) if self.args.truth_only else ('primary', 'relocated')
            for location in locations:
                dest = subject / location
                subprocess.run(
                    ['git', 'clone', '--quiet', '--no-hardlinks', '--no-checkout',
                     str(source), str(dest)], check=True, capture_output=True)
                subprocess.run(
                    ['git', '-C', str(dest), 'checkout', '--quiet', '--detach', pin['commit']],
                    check=True, capture_output=True)
                cov_go.freeze(dest, pin)

    def prefill(self, pool):
        for pin in self.pins[pool]:
            subject = self.directory(pool) / pin['subject']
            root = subject / 'primary'
            cov_go.freeze(root, pin)
            sums = self.sums[pool][pin['subject']]
            prefill(subject / 'modules', subject / 'prefill', sums, subject / 'prefill.log')

    def native(self, pool):
        total = 0
        for pin in self.pins[pool]:
            subject = self.directory(pool) / pin['subject']
            root = subject / 'primary'
            tracked, selected, before = cov_go.freeze(root, pin)
            receipts = []
            for context in self.native_pin['contexts']:
                cgo = context['CGO_ENABLED']
                try:
                    result = cov_go.capture(root, selected, cgo, tracked, import_identity=True,
                                            cache=subject / 'modules')
                except cov_go.NativeFailure as err:
                    write(subject / f'failed-native-cgo{cgo}.json', err.raw)
                    raise
                raw = result.pop('raw')
                membership = [row['Path'] for row in result['truth']] + list(result['gaps'])
                if sorted(membership) != selected:
                    raise ValueError('native evidence is not a selection partition')
                write(subject / f'native-cgo{cgo}.json', raw)
                write(subject / f'truth-cgo{cgo}.json', result)
                receipts.append({'cgo': cgo, 'raw_sha256': cov_go.digest(raw),
                                 'truth_sha256': cov_go.digest(result)})
                if cgo == '0':
                    total += len(result['truth'])
                if self.args.compare_legacy:
                    legacy = cov_go.capture(root, selected, cgo, tracked, cache=subject / 'modules')
                    if any(item['exit'] for item in legacy['raw']):
                        raise ValueError('legacy comparison command exited nonzero')
                    compared, differing = overlap(legacy, result)
                    write(subject / f'overlap-cgo{cgo}.json', {'compared': compared, 'different': differing})
            if cov_go.freeze(root, pin)[2] != before:
                raise ValueError('native capture changed tracked inputs')
            write(subject / 'receipt.json', {'inputs': before, 'captures': receipts})
        return total

    def observe(self, pool):
        env = cov_go.environment('1')
        directory = self.directory(pool)
        env.update(FATHOM_GOD_WORKER='1', FATHOM_COV_GO_ROOT=str(directory))
        with (directory / 'worker.log').open('wb') as log:
            subprocess.run([str(self.args.worker), '-test.run=^TestCOVGoAdmission$',
                            '-test.timeout=30m'], cwd=self.args.worker_cwd,
                           env=env, stdout=log, stderr=subprocess.STDOUT, check=True)

    def aggregate(self, pool):
        packet = json.loads((self.directory(pool) / 'aggregate.json').read_text())
        # An explicit field set is the only output allowed across the pool boundary.
        fields = ('Files', 'OracleFiles', 'Complete', 'CompleteWithOracle', 'CompleteWithoutOracle',
                  'Expected', 'CompleteEdges', 'Missing', 'Wrong', 'Extra', 'B2Inconclusive',
                  'ExternalAsLocal', 'RejectedInputs', 'RejectedOracleFiles',
                  'B4Extra', 'B4ComparableEdges', 'Edges', 'Unknowns', 'UnknownByCode',
                  'Evidence', 'B1', 'B2', 'B3')
        expected = sum(pin['files'] for pin in self.pins[pool])
        score = packet['Primary']
        if score['Files'] != expected:
            raise ValueError('grader denominator differs from preregistration')
        return {**{key: score[key] for key in fields},
                'CompleteContextDisagreements': packet['CompleteContextDisagreements']}

    def action(self, pool, stage):
        return getattr(self, stage)(pool)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('pool', choices=('development', 'holdout', 'rehearsal', 'custody'))
    parser.add_argument('sources', type=Path)
    parser.add_argument('output', type=Path)
    parser.add_argument('--truth-only', action='store_true')
    parser.add_argument('--pins', type=Path, help='rehearsal or custody candidate pins')
    parser.add_argument('--worker', type=Path, help='dependency race test binary for reader measurement')
    parser.add_argument('--compare-legacy', action='store_true', help='preserve a private COV-M3 overlap audit')
    args = parser.parse_args()
    args.sources = args.sources.resolve()
    args.output = args.output.resolve()
    args.worker_cwd = HERE.parents[2] / 'pkg' / 'lang' / 'deps'
    if not args.truth_only and args.worker is None:
        parser.error('measurement needs the dependency test binary')
    if args.worker:
        args.worker = args.worker.resolve()
    native_pin = json.loads((HERE / 'cov_go_pins.json').read_text())
    if (args.pool in ('rehearsal', 'custody')) != bool(args.pins):
        parser.error('rehearsal and custody require separate pins')
    if args.pool == 'custody' and (not args.truth_only or args.compare_legacy):
        parser.error('custody is restricted to truth-only collection')
    if args.pool == 'holdout' and (not args.truth_only or args.compare_legacy):
        parser.error('GOD-0 holdout is restricted to truth-only collection')
    try:
        if args.pins:
            subjects = json.loads(args.pins.read_text())['subjects']
        elif args.pool == 'holdout':
            subjects = json.loads((HERE / 'god_holdout_pins.json').read_text())['subjects']
        else:
            subjects = native_pin['subjects']
        validate_subject_pins(subjects)
    except (KeyError, OSError, TypeError, ValueError):
        parser.error('candidate pins are invalid or unreadable' if args.pins else 'invalid subject pins')
    approved = {}
    if args.pool == 'holdout':
        sizes = [pin['files'] for pin in subjects]
        if (len(sizes) not in (2, 3) or min(sizes) < 100 or sum(sizes) < 300 or
                (len(sizes) == 3 and sum(sizes[:2]) >= 300)):
            parser.error('invalid Go holdout population')
        if ({pin['commit'] for pin in subjects} &
                {pin['commit'] for pin in native_pin['subjects']}):
            parser.error('holdout and development pins overlap')
    if args.pool == 'rehearsal':
        try:
            approved = rehearsal_origins(subjects, native_pin['subjects'])
        except (KeyError, OSError, TypeError, ValueError):
            parser.error('rehearsal custody is unverified')
    campaign = Campaign(args, {args.pool: subjects}, native_pin, approved)
    try:
        manifest_counts = campaign.prepare_prefill(args.pool)
    except (KeyError, OSError, TypeError, ValueError, subprocess.CalledProcessError):
        parser.error('module-cache checksum manifests failed preflight')
    os.umask(0o077)
    args.output.mkdir()
    write(args.output / 'prefill-manifests.json', manifest_counts)
    return 0 if run(args.output, (args.pool,), campaign.action, truth_only=args.truth_only) else 1


if __name__ == '__main__':
    raise SystemExit(main())
