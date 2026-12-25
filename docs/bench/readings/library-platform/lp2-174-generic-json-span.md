# LP2-174: the lines of a generic JSON key

The generic JSON reader gives each top-level key its first and last line.
The oracle is the node positions of the JSON parse of TypeScript 5.9.3
(`ts.parseJsonText`), from `calibration/oracles/lang-library/lp2-174/positions.cjs`.
`main.go` beside it compares them with `pkg/lang`.

## Subjects

Every `.json` file Git tracks, for the files the reader labels generic-json.
No sampling. `nrwl/nx` had not been read before in this repository.

| Project | Commit | Files with keys | Keys compared | Lines equal | Files not read |
|---|---|---:|---:|---:|---:|
| babel/babel | f4fdeb394192d487b1485ff0f06f075b46390f5f | 10,144 | 38,226 | 38,226 | 1 |
| devcontainers/images | dd1c9cbbc29a4331bd79e3cc25a161bee2c99867 | 66 | 220 | 220 | 3 |
| nrwl/nx | 1678f268224ecefd75e137389f07c4616d14776b | 1,957 | 7,121 | 7,121 | 5 |
| Total | | 12,167 | 45,567 | 45,567 | 9 |

The bar is 2,000 keys in 500 files with every start and end line equal. It is met.
No compared file had a repeated key, a key only one side found, or a parse error
in TypeScript.

## How a line is counted

A node position is an offset. Both sides count a line by its line feeds, as Git does.
TypeScript's own line map also breaks at U+2028 and U+2029, which a JSON string may hold.
With that map (`positions.cjs --compiler-lines`) 45,550 of 45,567 keys are equal:
13 differ in babel/babel and 4 in nrwl/nx.

## Not covered

- The 9 files not read are incomplete reads, not wrong lines. 8 have comments or
  trailing commas under another name (`.vscode/*.json`, `.oxlintrc.json`). 1 is
  an invalid-JSON test fixture.
- A repeated key has no last line, so `at` answers unknown from its first copy on.
- A root that is no object has no keys and reads as incomplete, so `at` answers unknown.
  12 such files (6 in babel/babel, 6 in nrwl/nx) all read that way. They are not in the table.
- A file that starts with a byte order mark is not read, as before.
- Nested keys are not listed.
