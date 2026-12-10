"""Collect GOD native truth or rehearse grading in a fresh, private directory."""
import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess

import cov_go

STAGES = ('freeze', 'prefill', 'native', 'observe', 'aggregate', 'publish')
HERE = Path(__file__).resolve().parent
PROXY = 'https://proxy.golang.org'


def module_error(exit_code, stderr):
    if cov_go.instrument_fault(exit_code, stderr):
        raise ValueError('native preflight instrument fault\n' + stderr.rstrip())
    if re.search(r'^go: (?:errors parsing go.mod:|error loading go.mod:|go.mod requires go )', stderr, re.M):
        return 'manifest'
    if 'missing go.sum entry' in stderr:
        return 'missing-checksum'
    if 'malformed go.sum:' in stderr:
        return 'malformed-checksum'
    if 'checksum mismatch' in stderr or 'verifying go.mod:' in stderr:
        return 'checksum'
    if re.search(r'/@v/|module lookup disabled', stderr):
        return 'download'
    return 'package-list'


def prefill_listing(moddir, pattern, cgo, cache, *, checkout):
    """Load one Go package pattern online, and retain its offline listing."""
    args = ['-deps', '-test', '-json', pattern]
    env = cov_go.native_environment(cgo, cache)
    env['GOPROXY'] = PROXY
    cov_go.check_cache_locations(checkout, moddir, env)
    cache.mkdir(exist_ok=True)
    proc = subprocess.run(['go', 'list', *args], cwd=moddir, env=env, stdout=subprocess.DEVNULL,
                          stderr=subprocess.PIPE, timeout=900)
    if proc.returncode:
        record = {'args': args, 'stdout': '', 'stderr': proc.stderr.decode(errors='replace'),
                  'exit': proc.returncode, 'phase': 'prefill'}
        return cov_go.PackageListing(None, record)
    raw = []
    try:
        packages = cov_go.native(moddir, args, cgo, raw, cache, strict=True,
                                 allow_package_errors=False)
    except cov_go.NativeFailure:
        if not raw[-1]['exit']:
            raise
        packages = None
    return cov_go.PackageListing(packages, raw[-1])


def prefill(root, modules, contexts, cache, *, dry_run=False):
    """Load wildcard and explicit packages in their owning modules."""
    exclusions = {}
    listings = {cgo: {} for cgo in contexts}
    for mod, files in modules.items():
        moddir = root / Path(mod).parent
        wildcard = {}
        for cgo in contexts:
            listing = prefill_listing(moddir, './...', cgo, cache, checkout=root)
            if listing.packages is None:
                exclusions[mod] = module_error(listing.raw['exit'], listing.raw['stderr'])
                break
            wildcard[cgo] = listing
        if mod in exclusions:
            continue

        for cgo, listing in wildcard.items():
            explicit = {}
            for directory in cov_go.omitted_directories(root, mod, files, listing.packages):
                path = './' + (root / directory).relative_to(moddir).as_posix()
                named = prefill_listing(moddir, path, cgo, cache, checkout=root)
                if named.packages is None:
                    module_error(named.raw['exit'], named.raw['stderr'])
                if not dry_run:
                    explicit[directory] = named
            if not dry_run:
                listings[cgo][mod] = cov_go.ModuleListing(listing, explicit)
    return exclusions, listings


def exclusion_receipt(tracked_count, modules, exclusions):
    classes = {}
    for mod, reason in exclusions.items():
        row = classes.setdefault(reason, {'modules': 0, 'go_files': 0})
        row['modules'] += 1
        row['go_files'] += len(modules[mod])
    excluded_files = sum(row['go_files'] for row in classes.values())
    return {'tracked_go_files': tracked_count, 'excluded': classes,
            'inconclusive': excluded_files * 10 > tracked_count}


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


def run(root, pools, action, *, truth_only=False, preflight_only=False, inject=None):
    stages = STAGES
    if preflight_only:
        stages = ('freeze', 'prefill', 'publish')
    elif truth_only:
        stages = ('freeze', 'prefill', 'native', 'publish')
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
                        if (stage == 'prefill' and preflight_only) or (stage == 'native' and truth_only):
                            value = result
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
        self.module_listings = {}
        self.selections = {}
        self.exclusion_receipts = {}

    def directory(self, pool):
        return self.args.output / ('private-' + pool)

    def freeze(self, pool):
        executable = shutil.which('go')
        if executable is None:
            raise ValueError('native executable unavailable')
        go = Path(executable)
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
            locations = ('primary',) if self.args.truth_only or self.args.preflight_only else ('primary', 'relocated')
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
        receipts = []
        checksum_counts = Counter(active_checksum_files=0, outside_build_checksum_files=0)
        for pin in self.pins[pool]:
            subject = self.directory(pool) / pin['subject']
            root = subject / 'primary'
            tracked, selected, before = cov_go.freeze(root, pin)
            modules = cov_go.module_files(tracked, selected)
            checksums = {name for name, _, _ in cov_go.tree_entries(root, pin['commit'])
                         if Path(name).name in ('go.sum', 'go.work.sum')}
            active = checksums & {Path(mod).with_name('go.sum').as_posix() for mod in modules}
            checksum_counts.update(active_checksum_files=len(active),
                                   outside_build_checksum_files=len(checksums - active))
            contexts = [context['CGO_ENABLED'] for context in self.native_pin['contexts']]
            exclusions, listings = prefill(root, modules, contexts, subject / 'modules',
                                           dry_run=self.args.preflight_only)
            if cov_go.freeze(root, pin)[2] != before:
                raise ValueError('module preflight changed tracked inputs')
            key = (pool, pin['subject'])
            self.module_listings[key] = listings
            removed = {name for mod in exclusions for name in modules[mod]}
            self.selections[key] = [name for name in selected if name not in removed]
            receipts.append(exclusion_receipt(len(selected), modules, exclusions))
            if not self.args.preflight_only:
                write(subject / 'grading-selection.json', self.selections[key])
                write(subject / 'module-exclusions.json', [
                    {'manifest': mod, 'class': reason, 'go_files': len(modules[mod])}
                    for mod, reason in sorted(exclusions.items())
                ])
        self.exclusion_receipts[pool] = receipts
        write(self.args.output / 'prefill-manifests.json', dict(checksum_counts))
        if self.args.preflight_only:
            status = 'pass'
            if any(r['inconclusive'] for r in receipts):
                status = 'inconclusive'
            elif any(r['excluded'] for r in receipts):
                status = 'excluded-modules'
            return {'status': status, 'module_exclusions': receipts}

    def native(self, pool):
        total = 0
        explicit = {context['CGO_ENABLED']: Counter(selected=0, native_truth=0)
                    for context in self.native_pin['contexts']}
        for pin in self.pins[pool]:
            subject = self.directory(pool) / pin['subject']
            root = subject / 'primary'
            tracked, _, before = cov_go.freeze(root, pin)
            key = (pool, pin['subject'])
            selected = self.selections[key]
            listings = self.module_listings.pop(key)
            receipts = []
            for context in self.native_pin['contexts']:
                cgo = context['CGO_ENABLED']
                try:
                    result = cov_go.capture(root, selected, cgo, tracked, import_identity=True,
                                            cache=subject / 'modules', module_listings=listings[cgo])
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
                truth_files = {row['Path'] for row in result['truth']}
                explicit[cgo].update(selected=len(result['explicit']),
                                     native_truth=len(truth_files.intersection(result['explicit'])))
                if cgo == '0':
                    total += len(truth_files)
                if self.args.compare_legacy:
                    legacy = cov_go.capture(root, selected, cgo, tracked,
                                            cache=subject / 'modules', module_listings=listings[cgo])
                    compared, differing = overlap(legacy, result)
                    write(subject / f'overlap-cgo{cgo}.json', {'compared': compared, 'different': differing})
            if cov_go.freeze(root, pin)[2] != before:
                raise ValueError('native capture changed tracked inputs')
            write(subject / 'receipt.json', {'inputs': before, 'captures': receipts})
        return {'status': 'collected', 'files_with_native_truth': total,
                'explicit': {cgo: dict(counts) for cgo, counts in explicit.items()},
                'module_exclusions': self.exclusion_receipts[pool]}

    def observe(self, pool):
        env = cov_go.environment('1')
        directory = self.directory(pool)
        env.update(FATHOM_GOD_WORKER='1', FATHOM_GOD_MODULE_EXCLUSIONS='1', FATHOM_COV_GO_ROOT=str(directory))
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
        expected = sum(len(self.selections[pool, pin['subject']]) for pin in self.pins[pool])
        score = packet['Primary']
        if score['Files'] != expected:
            raise ValueError('grader denominator differs from preregistration')
        explicit_fields = ('selected', 'native_truth', 'complete', 'graded_complete',
                           'complete_without_truth', 'missing', 'wrong', 'external_as_local',
                           'ungraded_bindings')
        explicit = {
            str(cgo): {field: sum(row['Explicit'][cgo][field] for row in packet['Subjects'])
                       for field in explicit_fields}
            for cgo in range(len(self.native_pin['contexts']))
        }
        return {**{key: score[key] for key in fields},
                'CompleteContextDisagreements': packet['CompleteContextDisagreements'],
                'explicit': explicit,
                'module_exclusions': self.exclusion_receipts[pool]}

    def action(self, pool, stage):
        return getattr(self, stage)(pool)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('pool', choices=('development', 'holdout', 'rehearsal', 'custody'))
    parser.add_argument('sources', type=Path)
    parser.add_argument('output', type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--truth-only', action='store_true')
    mode.add_argument('--preflight-only', action='store_true',
                      help='report module exclusion counts without preserving native truth or running the reader')
    parser.add_argument('--pins', type=Path, help='rehearsal or custody candidate pins')
    parser.add_argument('--worker', type=Path, help='dependency race test binary for reader measurement')
    parser.add_argument('--compare-legacy', action='store_true', help='preserve a private COV-M3 overlap audit')
    args = parser.parse_args()
    args.sources = args.sources.resolve()
    args.output = args.output.resolve()
    args.worker_cwd = HERE.parents[2] / 'pkg' / 'lang' / 'deps'
    if args.preflight_only and (args.worker or args.compare_legacy):
        parser.error('preflight does not use the reader or compare native truth')
    collect_only = args.truth_only or args.preflight_only
    if not collect_only and args.worker is None:
        parser.error('measurement needs the dependency test binary')
    if args.worker:
        args.worker = args.worker.resolve()
    native_pin = json.loads((HERE / 'cov_go_pins.json').read_text())
    if (args.pool in ('rehearsal', 'custody')) != bool(args.pins):
        parser.error('rehearsal and custody require separate pins')
    if args.pool == 'custody' and (not collect_only or args.compare_legacy):
        parser.error('custody is restricted to truth-only collection')
    if args.pool == 'holdout' and (not collect_only or args.compare_legacy):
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
    os.umask(0o077)
    args.output.mkdir()
    return 0 if run(args.output, (args.pool,), campaign.action, truth_only=args.truth_only,
                    preflight_only=args.preflight_only) else 1


if __name__ == '__main__':
    raise SystemExit(main())
