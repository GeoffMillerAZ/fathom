"""Count the fixed LX-40 and LX-40d populations without changing the graders."""

import argparse
from collections import Counter
import json
from pathlib import Path


def counts(files):
    result = Counter({
        'm3_shared': 0,
        'closure_complete_nonempty': 0,
        'tree_complete_nonempty': 0,
        'tree_complete_empty': 0,
    })
    for row in files:
        if not row['has_truth']:
            continue
        nonempty = row['lib_items'] > 0 or row['native_items'] > 0
        result['m3_shared'] += row['file_complete'] and row['lib_items'] > len(row['lib_only'])
        result['closure_complete_nonempty'] += row['closure_complete'] and nonempty
        result['tree_complete_nonempty'] += row['tree_complete'] and nonempty
        result['tree_complete_empty'] += row['tree_complete'] and not nonempty
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('work', type=Path)
    parser.add_argument('--f191-census', type=Path)
    args = parser.parse_args()
    withheld = set()
    if args.f191_census:
        census = json.loads(args.f191_census.read_text())
        qualifying_modules = {path for group in census['matching_sets'] for path in group['go_mods']}
        withheld = {file for row in census['modules']
                    if row['subject'] == 'prometheus' and row['go_mod'] in qualifying_modules
                    for file in row['with_truth']}
        if len(withheld) != 13:
            raise ValueError('expected 13 F191 truth rows')
    manifest = json.loads((args.work / 'manifest.json').read_text())
    populations = {'by_subject': {}, 'by_language': {}}
    for entry in manifest:
        name, language = entry['name'], entry['lang']
        rows = json.loads((args.work / 'compare' / f'{name}.json').read_text())['files']
        per_subject = counts(rows)
        populations['by_subject'][name] = per_subject
        by_language = populations['by_language'].setdefault(language, Counter())
        by_language.update(per_subject)
        if withheld and language == 'go':
            kept = (row for row in rows if name != 'prometheus' or row['path'] not in withheld)
            populations.setdefault('go_without_f191', Counter()).update(counts(kept))
    print(json.dumps(populations, indent=2, sort_keys=True))


if __name__ == '__main__':
    main()
