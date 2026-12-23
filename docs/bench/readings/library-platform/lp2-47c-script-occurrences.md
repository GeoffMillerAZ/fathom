LP2-47c verdict: PASS

# Authored TypeScript and JavaScript identifier ranges

The oracle is the syntax tree of TypeScript 6.0.3 over the subjects pinned in
`calibration/oracles/deps-tsjs/pins.json`. A file is native-accepted when
`createSourceFile` gives it no parse diagnostic. An occurrence is an
`Identifier` or `PrivateIdentifier` node of nonzero width.

| Measure | TypeScript | JavaScript | Bar |
|---|---:|---:|---:|
| Native-accepted files | 1,223 | 1,508 | at least 1,000 |
| Files read | 1,140 (0.932) | 1,508 (1.000) | at least 0.90 |
| Files read with exactly the native ranges | 1,140 of 1,140 | 1,508 of 1,508 | all |
| Name ranges in those files | 326,801 | 486,124 | |

The comparison covers every name range of a file at once, so it covers every
distinct name in it. The staged input has SHA-256
`4fafaf188caff8c47b784168615e4d97e3d098de917dfecbffec91d3a4ded57d`.

The 83 accepted TypeScript files that are not read are `syntax-error` skips
from grammar recovery. One TypeScript file the compiler refuses is read.
Comment and string match counts have no native grade.

The rules were fitted on these subjects. No held-out repository was graded.
Forms the subjects do not hold are not proven.

The capability table reads JavaScript occurrences as proven and TypeScript
occurrences as partial, for the accepted files that are skipped.

## Reproduce

Install `typescript@6.0.3` into a temporary folder. Check out each subject at
its pin into one folder per subject name, outside this repository.

```sh
node calibration/oracles/lang-library/lp2-47c/native.cjs \
  "$TS_PACKAGE" calibration/oracles/deps-tsjs/pins.json "$CORPUS" > script.jsonl
FATHOM_LP247C_INPUT="$PWD/script.jsonl" \
  go test -race -count=1 -v ./pkg/lang/view -run '^TestScriptOccurrencesAgreeWithCompiler$'
```
