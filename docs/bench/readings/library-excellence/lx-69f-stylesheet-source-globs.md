# LX-69f · Stylesheet source globs and Go test files

**Reduced-mirror comparison passed.** The app-kit mirror has 256 files,
with 249 proven and 7 declared by `needs -check -written`. The original
mirror had 317 files and 68 declared. The agentic-kit mirror and all its
check counts are identical. The app-kit keep manifest loses exactly the
61 paths of the preregistered removal count. The vendor drift guard
matches both reduced mirrors against their original upstream pins.
F105b reads the manifest and pin control on the reduced mirror with
stock closure and prune. The full sync bootstrap failure is HK-17.

## Keep reasons

The keep-list script distinguishes an active stylesheet source
declaration from an ordinary mention. A stylesheet source glob keeps
each matched production Go source. An ordinary glob or deliberate test
reason can still keep a Go test file. The stock shell fixture exercises
both naming files, new production and test inputs, an ordinary glob, a
comment, and an independently retained test. The 61 removals also remove
derived kept-test package reasons from 73 retained files. Each of those
files still has a consumer or kit-command build reason.

## Native file selection and generated CSS

Pinned Go listed the same production package and file sets in both
trees on Darwin arm64 and amd64, Linux arm64 and amd64, and Windows
amd64, each with cgo on and off. The compiled and embedded input set
has no authored use of the eleven removed utility classes. The two
`!hidden` spellings are Go boolean expressions. The stylesheet drops
only the eleven utility rules in the [adoption record](../../../app-kit.md#stylesheet-sources-in-the-reduced-mirror)
and five declarations from the generated root theme rule. The standalone
token theme is byte-identical.

The Darwin stock stylesheet invocation hits the documented signature
error on the pinned Tailwind executable. The documented fallback
uses the same command and a re-signed scratch copy of the verified
binary. Its executable text matched the pinned file, the baseline
reproduced the committed stylesheet byte for byte, and the product
output matched the earlier removal trial byte for byte.

## Test-source inventory

The consumer gate previously compiled these kit test files through its
mirror vet step. Kit test execution belongs to the kit's own gate. The table
counts source declarations removed from the consumer mirror.

| App-kit UI package | Test files | Test functions | Examples |
|---|---:|---:|---:|
| `appearance` | 1 | 5 | 1 |
| `callout` | 3 | 14 | 0 |
| `card` | 1 | 11 | 0 |
| `chrome` | 4 | 25 | 1 |
| `code` | 1 | 12 | 0 |
| `dashboard` | 5 | 20 | 1 |
| `docs` | 3 | 17 | 0 |
| `form` | 7 | 31 | 1 |
| `hitl` | 5 | 37 | 0 |
| `kanban` | 1 | 19 | 0 |
| `live` | 1 | 11 | 1 |
| `overlay` | 1 | 8 | 0 |
| `palette` | 2 | 14 | 0 |
| `stat` | 1 | 13 | 0 |
| `table` | 4 | 39 | 0 |
| `topology` | 1 | 12 | 0 |
| `viz` | 19 | 191 | 1 |
| `vizframe` | 1 | 23 | 0 |
| **Total** | **61** | **502** | **6** |
