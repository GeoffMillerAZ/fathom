# LP2-66a needed files for TypeScript and JavaScript

LP2-66a verdict: PASS

## Method

- Subjects: the seven pins of `calibration/oracles/deps-tsjs/pins.json`, checked out by its `prepare.py`.
- Targets: every file of each checkout under the pinned prefixes and suffixes.
- Oracle: `calibration/oracles/lang-library/lp2-66a/list.cjs`. It builds one program per complete target with TypeScript 6.0.3 (tarball and `typescript.js` digests match the pins). It lists the program's tree files. It adds the `tsconfig.json` or `jsconfig.json` with its `extends` chain and the `package.json` in scope of each listed file.
- Compiler options: the target's nearest config, with `types: []`, `noLib` and `allowJs`. An unconfigured target uses Node16. No dependencies are installed.
- Node: v24.21.0, not the pinned v26.12.0.
- Run: `FATHOM_LP266A=DIR go test ./pkg/depgraph/compose -run '^TestNeededFilesAgreeWithCompilerListing$' -v`

## Result

| Subject | Language | Targets | Complete | With a source file | Equal | Differ |
|---|---|---|---|---|---|---|
| fp-ts | TypeScript | 204 | 0 | 0 | 0 | 0 |
| rxjs | TypeScript | 586 | 34 | 12 | 34 | 0 |
| react-bootstrap | TypeScript | 233 | 0 | 0 | 0 | 0 |
| headlessui | TypeScript | 201 | 0 | 0 | 0 | 0 |
| eslint | JavaScript | 389 | 46 | 13 | 46 | 0 |
| openlayers | JavaScript | 373 | 84 | 33 | 84 | 0 |
| webpack | JavaScript | 746 | 0 | 0 | 0 | 0 |
| TypeScript | | 1224 | 34 | 12 | 34 | 0 |
| JavaScript | | 1508 | 130 | 46 | 130 | 0 |
| All | | 2732 | 164 | 58 | 164 | 0 |

Complete sets with no compiler listing: 0. The test fails on any.

Complete share: 164 of 2732 targets (6.0%). TypeScript 2.8%, JavaScript 8.6%.

| Bar | Wanted | Read |
|---|---|---|
| Complete targets | 100 from 2 subjects | 164 from 3 |
| With a source file | 50 | 58 |
| TypeScript, then with a source file | 30 and 10 | 34 and 12 |
| JavaScript, then with a source file | 30 and 10 | 130 and 46 |
| Missing or extra files | none | none |

## Limits

- All TypeScript complete targets come from one subject.
- Four subjects have no complete target. The causes were not tallied.
- Unproven sets are not graded.
- The test without `FATHOM_LP266A` grades only the hand-written fixture in `pkg/depgraph/compose/testdata/needed`.
- Python is not claimed.
