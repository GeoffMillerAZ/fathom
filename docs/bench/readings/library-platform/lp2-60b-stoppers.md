LP2-60b verdict: PASS

# LP2-60b: what stops reverse closures in TypeScript, JavaScript and Python

Data files pass the bar. In Python `file/md` names no tree file at 1,933 of 1,933 sites. In TypeScript
`file/json` does so at 386 of 386 and `file/yaml` at 398 of 398. JavaScript has no class with 100 sites.

**Closing a passing class completes nothing.** The complete share with any one of them closed is TypeScript 0/69,
JavaScript 0/56 and Python 0/22. It stays 0 with every `file/` class closed at once. Each pair then still has at
least 8 (TypeScript), 6 (JavaScript) or 5 (Python) other blocking classes.

The class the follow-up row is for: **Python `file/md`**, the first ranked class that passes. The rule from the
source alone: a file named `*.md` is not an importer in Python when no line of it starts a `>>>` doctest prompt.

## What was read

- Pairs: the pairs of `calibration/oracles/lang-library/lx43-review/pool.tsv` whose diff names a `.py`, `.pyi` or
  JavaScript or TypeScript file, 148 pairs of 10 repositories (`fetch.sh`). All 148 were read, so there is no
  pair sample. The eligible pairs are TypeScript 69, JavaScript 56 and Python 22, as in LX-43b.
- Walk: for each seed, the reverse closure over the load arcs that `stoppers -reverse` walks, at the code of this
  change. The collector (`TestReverseCensusStoppersCollect`) calls the closure itself and counts the may stops,
  which is the census's `tree_complete`. It does not run the verb, which ranks files and not classes.
- Class: `dialect:code` for a source stop. `file/<kind>` for JSON, YAML, Markdown and every file with no
  dependency reader.
- Site: one repository, path and stop line, or line 0 for a `file/` class. It is read at the first NEW commit in
  pool order that holds it.
- Rank, fixed before any grade: pairs blocked, then seed verdicts blocked, then distinct files, then name. Every
  class in the first three rows of a language blocks all its pairs, so the later keys chose the top three.
- Draw: the 100 smallest `sha256("lp2-60b\tLANGUAGE\tCLASS\tREPO\tPATH\tLINE")` per class, or every site when a
  class has fewer (`draw.py`).
- Grade: `in` names a tree file, `out` names none, `open` is undecided and counts against the class. Every site of
  the top three classes was graded, not only the drawn ones (`grade.py`, `grade_tsjs.js`, `grade_py.py`).

## Ranking

Verdicts are seed closures. Every row blocks every eligible pair of its language.

| language | rank | class | verdicts | files | sites |
| --- | --- | --- | --- | --- | --- |
| TypeScript | 1 | typescript:unresolved-alias | 180 | 1,710 | 3,111 |
| TypeScript | 2 | file/yaml | 180 | 398 | 398 |
| TypeScript | 3 | file/json | 180 | 386 | 386 |
| TypeScript | 4 | file/md | 180 | 223 | 223 |
| JavaScript | 1 | file/md | 1,195 | 36 | 36 |
| JavaScript | 2 | file/yaml | 1,195 | 32 | 32 |
| JavaScript | 3 | html:unmeasured-reader | 1,195 | 25 | 25 |
| JavaScript | 4 | file/json | 1,195 | 23 | 23 |
| JavaScript | 5 | javascript:dynamic-import | 1,195 | 12 | 14 |
| Python | 1 | file/md | 88 | 1,933 | 1,933 |
| Python | 2 | file/no-extension | 88 | 1,752 | 1,752 |
| Python | 3 | python:dynamic-import | 88 | 484 | 960 |
| Python | 4 | python:missing-config | 88 | 242 | 530 |

## Grades

| language | class | drawn: out / in / open | share out | all sites: out / in / open | bar |
| --- | --- | --- | --- | --- | --- |
| TypeScript | typescript:unresolved-alias | 58 / 4 / 38 | 0.58 | 1,968 / 157 / 986 | no |
| TypeScript | file/yaml | 100 / 0 / 0 | 1.00 | 398 / 0 / 0 | **yes** |
| TypeScript | file/json | 100 / 0 / 0 | 1.00 | 386 / 0 / 0 | **yes** |
| JavaScript | file/md | 36 / 0 / 0 | 1.00 | 36 / 0 / 0 | under 100 |
| JavaScript | file/yaml | 32 / 0 / 0 | 1.00 | 32 / 0 / 0 | under 100 |
| JavaScript | html:unmeasured-reader | 0 / 0 / 25 | 0.00 | 0 / 0 / 25 | no |
| Python | file/md | 100 / 0 / 0 | 1.00 | 1,933 / 0 / 0 | **yes** |
| Python | file/no-extension | 100 / 0 / 0 | 1.00 | 1,752 / 0 / 0 | **yes** |
| Python | python:dynamic-import | 0 / 0 / 100 | 0.00 | 0 / 0 / 960 | no |

No graded site of a passing class names a tree file, so the rule of each has nothing to keep out in this pool.

## Why the other classes miss

- `typescript:unresolved-alias`: 944 of the 986 open sites name a package the tree itself declares, which the
  compiler does not resolve to a file in this install. Its entry points at output that a build would write. 42
  other bare names do not resolve. 157 sites name a tree file.
- `python:dynamic-import`: 858 sites compute the name, 88 import a loader module and 14 have no import or call on
  the line. Python's import system decides none of them. A loader import such as `import importlib` is graded
  open, because the line does not say what gets loaded through it.
- `html:unmeasured-reader`: neither native tool reads an HTML file. The class has too few sites to pass anyway.

## How a data file was asked

- JSON: the Node and TypeScript loaders parse it as data, so no import comes out of it. This is a property of the
  loader, applied by suffix, and not a per-site measurement.
- TypeScript and JavaScript, other kinds: Node compiles an unknown extension as CommonJS. The text was compiled
  and never run. A file that does not compile gives no import. A file that compiles was searched for one.
- Python: no finder loads these suffixes. The text was still compiled, and its `>>>` examples were read with
  `doctest`, which is a loader that takes imports from text. No file here gave an import.

## Limits

- Includes that are not imports are out of scope. A documentation tool can pull a tree file into a Markdown page,
  and `package.json` and `tsconfig.json` name tree files as configuration. Closing a class removes the file as an
  importer only. Configuration must still be read.
- A bundler or a custom loader can give YAML or Markdown an import. No bundler configuration was run.
- One install per repository, at the commit below. A site at another commit was graded with that install.
- The Python projects themselves were not installed. The tree root, `src/` and the script folder are on the path.
- The open shares of the source classes belong to this install. A built workspace would decide more of
  `typescript:unresolved-alias`.

## Inputs and reproduction

Permissive projects only. Packages were installed with scripts off and Python wheels only.

| repository | license | install commit |
| --- | --- | --- |
| axios/axios | MIT | cdcfd214c169a1acba8e267ab8e77ff4dfec3105 |
| curl/curl | curl (MIT style) | b2696ac37ac70990c3ce826c244e65dc343a14a6 |
| expressjs/express | MIT | 8d09bfe6d88983da5c3e12cfdd54782c4dc675db |
| fastapi/fastapi | MIT | 864b569cf8453654fc3bc2c64108c0f644e2918c |
| pallets/flask | BSD-3-Clause | da6d075dfde71b2e2a64f39b29ba957d5ffb00b0 |
| lodash/lodash | MIT | dec55b7a3b382da075e2eac90089b4cd00a26cbb |
| nestjs/nest | MIT | 5de10dfb5d46057d9fde73b8f62e58783db0addb |
| prometheus/prometheus | Apache-2.0 | 109f9409ed8df64561bd01870ad16165f036558b |
| typeorm/typeorm | MIT | d93402e57523b8e2f7373f052b2e7872ce87012b |
| colinhacks/zod | MIT | f3c9ec03ba7a28ae72d25cc295f38674bee0f559 |

Tools: Node 24.21.0, TypeScript 5.9.3, Python 3.13.16, uv 0.12.21, git 2.98.0. Installs: `npm ci` (axios,
lodash, nest, `prometheus/web/ui`), `npm install` (express), the pnpm version each `package.json` pins (typeorm,
zod), and `uv pip install --only-binary=:all:` of the declared requirements (curl, fastapi, flask).

```
W=<work folder outside the repository>
C=calibration/oracles/lang-library/lp2-60b
mkdir -p $W/repos $W/probe $W/out
sh $C/fetch.sh $PWD/calibration/oracles/lang-library/lx43-review/pool.tsv $W
FATHOM_LP260B_REPOS=$W/repos FATHOM_LP260B_PAIRS=$W/qualify.tsv FATHOM_LP260B_OUT=$W/out \
  go test -count=1 -timeout 20m -run ReverseCensusStoppersCollect ./cmd/fathom-lang
python3 -I $C/draw.py $W/qualify.tsv $W/out $W/res
# install into $W/env/<repo> and $W/venv/<repo>, and TypeScript into $W/tsdir
python3 -I $C/grade.py $W $W/res
```

A second draw and a second grading from an empty case folder wrote the same bytes. The collector ran once.
The site and grade files are not committed. The steps above write them again, and `grades.tsv` marks the drawn sites.

| file | sha256 |
| --- | --- |
| qualify.tsv | fd1a1e8e0241e7b4d015ed79353effd25d1ca6870dea63737ede6db870973179 |
| sites.tsv | 402f9522f4cd4b974371fef4f7ade67d26c6e5fb5b4fc89b56273f4fe8b59202 |
| grades.tsv | f9ef4c4e6053477f9906612c9a26ef1af7e2a00653c72177a10b97ca237a742e |
