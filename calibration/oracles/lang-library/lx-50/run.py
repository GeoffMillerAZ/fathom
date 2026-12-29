#!/usr/bin/env python3
"""Read the LP2-46d pinned clean checkouts, run the census, emit JSON.

python3 -I run.py CHECKOUTS CENSUS_BINARY > result.json
The checkout directory names and exact revisions must match subjects.json.
"""
import json
from pathlib import Path
import subprocess
import sys

if len(sys.argv) != 3:
    raise SystemExit(__doc__)
root, binary = (Path(x).resolve() for x in sys.argv[1:])
pins = json.loads((Path(__file__).resolve().parent.parent / 'lp2-46d' / 'subjects.json').read_text())
results = []
for pin in pins:
    checkout = root / pin['subject']
    def git(*args):
        return subprocess.run(['git', '-C', str(checkout), *args], check=True, capture_output=True, text=True).stdout
    if git('rev-parse', 'HEAD').strip() != pin['revision']:
        raise SystemExit('wrong revision: ' + str(checkout))
    if git('status', '--porcelain', '--untracked-files=all', '--ignored').strip():
        raise SystemExit('dirty checkout: ' + str(checkout))
    data = json.loads(subprocess.run([str(binary), str(checkout)], check=True, capture_output=True).stdout)
    results.append({'pin': pin, 'census': data})
json.dump(results, sys.stdout, sort_keys=True, indent=2)
sys.stdout.write('\n')
