"""Count standard package paths printed by the pinned Go across shipped ports."""
from collections import defaultdict
from hashlib import sha256
import json
import os
from pathlib import Path
import subprocess
import sys

stage, binary, output = map(Path, sys.argv[1:])
pin = json.loads((stage / 'calibration/oracles/dep-coverage/cov_go_pins.json').read_text())
assert sha256(binary.read_bytes()).hexdigest() == pin['go_sha256']
inventory_file = stage / 'pkg/lang/deps/internal/goruntime/packages.txt'
portable = set(inventory_file.read_text().splitlines())
assert len(portable) == len(inventory_file.read_text().splitlines())
base = {k:v for k,v in os.environ.items() if not k.startswith(('GO', 'CGO_'))}
base.update({k:os.environ[k] for k in ('GOPATH','GOCACHE','GOMODCACHE','GOTMPDIR') if k in os.environ})
base.update(GOENV='off', GO111MODULE='off', GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off',
            GOSUMDB='off', GOTELEMETRY='off', GOEXPERIMENT='', GOMAXPROCS='4', GOFLAGS='-p=2',
            CGO_ENABLED='0')

def go(*args, **overrides):
    return subprocess.check_output([str(binary), *args], cwd=output, env=base|overrides, text=True, timeout=90)

def is_public(name):
    return name != 'builtin' and not {'internal', 'vendor'}.intersection(name.split('/'))

version = go('version').split()[2]
assert version == pin['go_version']
ports = json.loads(go('tool', 'dist', 'list', '-json'))
names = [p['GOOS']+'/'+p['GOARCH'] for p in ports]
assert names and len(set(names)) == len(names)
observed = defaultdict(list)
receipts = {}
for p in ports:
    key = p['GOOS']+'/'+p['GOARCH']
    for cgo in (('0', '1') if p['CgoSupported'] else ('0',)):
        context = key+'/cgo'+cgo
        listed = go('list', 'std', GOOS=p['GOOS'], GOARCH=p['GOARCH'], CGO_ENABLED=cgo).splitlines()
        assert listed and len(listed) == len(set(listed)), context
        data = ('\n'.join(listed)+'\n').encode()
        receipts[context] = {'listed': len(listed), 'sha256': sha256(data).hexdigest()}
        for package in listed:
            observed[package].append(context)
        if cgo == '0':
            assert portable <= set(listed), context
missing = {package:sorted(contexts) for package, contexts in sorted(observed.items()) if package not in portable}
public_missing = [package for package in missing if is_public(package)]
summary = {'go_version': version, 'go_sha256':pin['go_sha256'], 'ports':len(ports),
           'cgo_supported_ports':sum(p['CgoSupported'] for p in ports), 'probes':len(receipts),
           'portable':len(portable), 'observed_union':len(observed), 'missing':len(missing),
           'public_missing':public_missing, 'listings':dict(sorted(receipts.items())),
           'missing_contexts':missing}
summary_data = (json.dumps(summary,sort_keys=True,indent=2)+'\n').encode()
(output/'all-port-inventory.json').write_bytes(summary_data)
(output/'all-missing-packages.txt').write_text('\n'.join(missing)+'\n')
(output/'public-missing-packages.txt').write_text('\n'.join(public_missing)+'\n')
print(f'{len(ports)} ports, {len(receipts)} listings, {len(observed)} distinct paths, {len(portable)} portable, {len(missing)} missing')
print(f'{len(public_missing)} public paths: '+', '.join(public_missing))
print(f'Aggregate SHA-256 {sha256(summary_data).hexdigest()}')
