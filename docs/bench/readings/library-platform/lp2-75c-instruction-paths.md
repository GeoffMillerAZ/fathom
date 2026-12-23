# LP2-75c: paths an instruction file names

## Rule, stated before the second draw

The first draw failed the bar. The last two points of this rule were added after it, so the second draw leaves out every position the first one took.

- Files: `AGENTS.md`, `CLAUDE.md`, `GEMINI.md` at any depth, `.cursor/rules/*.mdc` at any depth and `.github/copilot-instructions.md`.
- Link: every CommonMark link or image destination without a URL scheme, a leading `//` or an empty path.
- Import: `@` at the start of text or after a space or `(`. Out of the tree it must start with `./`, `../`, `/` or `~`, or end in a lower case extension.
- Code span: no space, and a file name in the tree or a slash. Out of the tree a slash span also needs one of: a leading `./`, `../`, `/` or `~`, a trailing slash, a pattern character, a lower case extension or a first folder in the tree. It must hold none of `()=,;|&"'\:` unless it is a pattern or absolute. A first part shaped like a domain name is not a path.
- An import out of the tree with no `./`, `../`, `/` or `~` must also have a slash or end like a text file (`.md`, `.mdc`, `.mdx`, `.txt`, `.json`, `.yaml`, `.yml`, `.toml`).
- A code span reads missing only when it ends in a lower case extension or a slash, and the folder that would hold it is in the tree from the file's folder or the root. Otherwise it reads unknown: `no-extension` or `folder-not-found`.
- Draw: order the missing mentions by the SHA-256 of the draw number, repository, file and mention index. Take the first 100.
- Label: a mention counts as meant when the writer named a file or folder of a repository tree, whether it is stale, planned or generated. A branch, a route, a MIME type, a package or module name, an identifier or a path in another system does not count.

## Corpus

`calibration/oracles/lang-library/lp2-75c/pins.json`: the repositories of the LP2-75a and LP2-75b pin lists that hold an instruction file. A repository with two names that differ only in case, or with 60,000 entries or more, is left out. 179 repositories, 1,076 instruction files read, 1 more is a link to nothing and reads unknown.

Graded by `oracle.py` in the same folder against commonmark.js 0.31.2 and `git ls-tree`.

## Result

| Measure | Bar | Read |
|---|---|---|
| files | 100 | 1,076 |
| repositories | 40 | 179 |
| native mentions | 1,000 | 35,343 |
| missing | 60 | 1,303 |
| mentions or statuses that differ from the native reading | 0 | 0 |
| drawn missing mentions meant as a path in the tree | 0.90 | 0.93 |

- Forms: 33,853 code spans, 1,360 links, 130 imports.
- Statuses: 17,914 present, 1,303 missing, 1,365 pattern, 1,356 outside, 13,405 unknown.
- Most unknown mentions are bare file names that are only elsewhere in the tree. About 3,300 are spans the first rule read as missing.
- Line numbers differ from the oracle for 219 mentions. commonmark.js keeps no inline positions, so the oracle counts line breaks and loses those inside a code span. The first cases inspected were right in `agent-config`.
- Output SHA-256 over all repositories: `17bd20f00ea698c74bef9469f4d2571d3f5b38dbd759c9d8d408c59a3d4479dd`.

## Hand label

One labeller, the author of the reader.

First draw, first rule: 88 of 100, under the bar. 4,613 mentions read missing. The 12 others were paths inside a package or storage system of a product, a path in another project, module specifiers and a decorator name. Their positions are numbers 29, 32, 40, 44, 54, 57, 77, 78, 81, 90, 96 and 97 of `first-draw.json`.

Second draw, rule above: 93 of 100 were meant as a path in the tree. 32 of the 100 come from one repository, and many are a folder name alone. The 7 others are branch prefixes, a model name prefix, a storage prefix and a package subpath:

- `smith-horn/skillsmith` `CLAUDE.md:139`
- `handsontable/handsontable` `codemod/CLAUDE.md:885`
- `5hirish/duct` `AGENTS.md:132`
- `5hirish/duct` `AGENTS.md:132`
- `handsontable/handsontable` `visual-tests/AGENTS.md:426`
- `steve02081504/fount` `src/public/parts/serviceGenerators/AI/AGENTS.md:63`
- `druxt/druxt.js` `AGENTS.md:288`

The corpus is the same for both draws, so the second share is not a reading on unseen repositories. A trailing slash alone still takes a branch prefix such as `fix/` for a folder.

## Departures from the row

- A slash span that is not in the tree needs one more sign of being a path. The row asks for a slash alone.
- A bare file name that is only elsewhere in the tree reads unknown, not missing.
- A span or import that is not in the tree can read unknown or be left out, as the rule says.
