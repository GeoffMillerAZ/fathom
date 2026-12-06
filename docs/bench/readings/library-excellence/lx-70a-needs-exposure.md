# LX-70a · Need-set exposure by directory

LX-70a verdict: PASS

`fathom-lang needs -check -exposure` accounts for each entry the check
walk already listed. It groups entries by the directory directly
holding them. It includes testdata, dot and underscore directories and
nested modules in that walk. A proven file uses the first step of its
kept chain. A redundant declaration remains proven. Unproven checks
and killed readers return a withheld exposure.

## Pinned mirror comparison

Baseline `dbd7d443b5a54d73fc6da8be405d5a01c4beb2df`. Both binaries read the same tracked-path scratch
copy. Default JSON and diagnostics match byte for byte on both kits.
After removing the opt-in object, the exposure-mode report has the
same values as the default report.

| Kit | Directories | Files | Bytes | Symlinks | Proven | Declared | Unexplained | Declaration reasons |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| app-kit | 55 | 256 | 1,639,779 | 0 | 249 | 7 | 0 | 3 |
| agentic-kit | 44 | 192 | 1,306,003 | 1 | 171 | 21 | 0 | 7 |

| Kit | Proof | Files | Bytes |
|---|---|---:|---:|
| app-kit | `declared` | 7 | 22,019 |
| app-kit | `entry` | 165 | 967,980 |
| app-kit | `import` | 77 | 606,165 |
| app-kit | `written path` | 7 | 43,615 |
| agentic-kit | `declared` | 21 | 139,420 |
| agentic-kit | `entry` | 2 | 13,624 |
| agentic-kit | `import` | 152 | 999,585 |
| agentic-kit | `written path` | 17 | 153,374 |

The shell fixture compares files and symlinks with `git ls-files -s`
and bytes with `wc -c`. It also reconciles proof-class counts with the
check and joins its declared paths to native keep reasons with jq.
The joined class combinations match the exposure's exact declaration
reasons regrouped by class.

## Fixtures

The flag and withheld report fixtures fail on the baseline. Both pass
with the report. All six step kinds in the schema can start a kept
chain. The fixtures cover `import`, `embed`, `tool line`, `linkname`,
`entry` and `written path`. The exposure schema shares that definition.
The SDK fixtures cover a symlink and a dangling symlink, an irregular
file, directories the needs walk skips, a byte-distinct declaration
reason and tie-breaking by kept path. Links do not carry bytes or a
proof class. An irregular file counts as unexplained with zero bytes.

The report ranks directories by bytes, then declared plus unexplained
bytes, then path. Its shortest chain is chosen from the directory's
kept chains. The cookbook prints schema-validated JSON. The scope of
LX-70b is the separate count of qualified names written by consumers.
