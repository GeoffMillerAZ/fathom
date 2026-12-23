# LP2-51b: reachable boundary rules against dependency-cruiser

**Result: the bar is not met.** One clause fails, so LP2-51b is not certified.

## Setup

- Oracle: `calibration/oracles/lang-library/lp2-51b/native.js`, with the versions in its `pins.json`.
- Subjects: the seven pins of `calibration/oracles/deps-tsjs/pins.json`.
- Rules: `calibration/oracles/lang-library/lp2-51b/rules/`, 44 rules with one target each. Targets were picked from file names and were fixed before either tool ran.
- Test: `TestReachableRulesAgreeWithDependencyCruiser`, with `FATHOM_LP2_51B_CORPUS` and `FATHOM_LP2_51B_NATIVE` set. It builds `fathom-lang` and runs `boundaries`, so the command's tree assembly and limits are what is read. It skips otherwise.

## Numbers

| Subject | Native pairs | Violated | Undecided | Not native | Natively clean files | Clean |
|---|---|---|---|---|---|---|
| eslint | 485 | 485 | 0 | 0 | 179 | 46 |
| fp-ts | 753 | 753 | 0 | 0 | 15 | 0 |
| headlessui | 706 | 706 | 0 | 0 | 38 | 0 |
| openlayers | 1698 | 1692 | 6 | 0 | 78 | 77 |
| react-bootstrap | 256 | 256 | 0 | 0 | 29 | 0 |
| rxjs | 1231 | 1231 | 0 | 0 | 31 | 30 |
| webpack | 3962 | 0 | 3962 | 0 | 84 | 0 |
| total | 9091 | 5123 | 3968 | 0 | 454 | 153 |

| Clause | Bar | Read | Verdict |
|---|---|---|---|
| Native pairs in violation | 200 or more | 9091 | met |
| Pairs through two or more steps | 100 or more | 6915 | met |
| Natively clean governed files | 100 or more | 454 | met |
| Every violation is native | all | all | met |
| Every native violation is violated or unverified | all | all | met |
| No clean answer is natively violated | none | none | met |
| Definite share of pairs | 0.50 or more | 0.56 | met |
| Definite share of natively clean files | 0.50 or more | 0.34 | **failed** |

## The failure

Clean files stay undecided because a file on the walk is not vouched.

- In fp-ts, headlessui and react-bootstrap the reader records `unsupported-construct` against `tsconfig.json` on nearly every file walked. Direct rules read the same gap. The reader is outside this row.
- webpack exceeds the graph entry limit of the command. It reads nothing and answers `unverified` for all six rules.

## Changes made after the first run

The rules did not change.

- A file that reaches itself through a cycle is no longer a violation. dependency-cruiser never reports one.
- The oracle sets `detectJSDocImports`, because the reader counts JSDoc import types.
- The pinned dependency-cruiser skips `import()` types in the `@property` tags of a `@typedef`. `native.js` widens that one condition in its scratch install. Without this, 6 openlayers violations read as not native.
- The test first called the library with larger limits than the command. It now runs the command, which moved webpack from violated to undecided.

## Limits

- react-bootstrap's `tsconfig.json` extends a package that is not installed. The oracle reads that subject without it.
- No dependencies are installed in any subject.
- Node was v24.21.0, not the version the TSJS pins name.
