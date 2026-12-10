LX-54e development verdict: PASS

# LX-54e TypeScript exact-node fingerprints

T46 admits non-declaration `.ts`, `.mts` and `.cts`. JavaScript and TSX
belong to LX-54f. This is the development reading. The TypeScript fact
is partial pending independent holdout. LX-54 remains open.

## Registered development populations

The four TypeScript selections are the non-declaration TypeScript
slice of the seven DEP-M1 pins. TypeScript 6.0.3 on Node v24.21.0
supplies the independent parser, AST and authored token streams. The
product uses the existing tree-sitter TypeScript 0.23.2 grammar. The
B7 predecessors were registered before their source was read.

| Subject | Current release and commit | Preceding release and commit |
|---|---|---|
| fp-ts | 2.16.9 `669cd3ed7cb5726024331a7a1cf35125669feb30` | 2.16.5 `a94d4f84d346da271e0450d7341b98e0a5739a0e` |
| RxJS | 7.8.1 `72bc92191ab959e27a969dc4476e14d95416573f` | 7.8.0 `0a4e8bf12b59b80b8012b8e8da044d6b48d865f5` |
| React Bootstrap | v2.10.10 `8b1cb721001cb1a47b068002d1bed12d12b8d88b` | v2.10.9 `7cb1fc06bfe93f98646369bf9270ec1abbf532d3` |
| Headless UI React | @headlessui/react@v2.2.10 `d13526d02a2de92c4ad7b62c15cd980636543fe2` | @headlessui/react@v2.2.9 `589ea90296cca579daa8733597b609266ef47e82` |

The first T46-R2 count and its repeat agree byte for byte. It excludes
native-refused source and counts grammar ERROR/MISSING refusals. Among
native-accepted files, the pinned grammar refuses 39 fp-ts and two RxJS
files. The native reader refuses one RxJS file that the grammar reads
without errors. The incumbent emits five symbols on that file. The
candidate emits zero fingerprint values and zero exact nodes there.
The cohort has no split-keyword member pairs. Synthetic controls cover
the split.

| Subject | Files | Emitted records | Eligible nodes | Bodyless |
|---|---:|---:|---:|---:|
| fp-ts | 204 | 9,283 | 1,914 | 798 |
| RxJS | 585 | 6,589 | 1,243 | 325 |
| React Bootstrap | 17 | 104 | 35 | 0 |
| Headless UI React | 85 | 786 | 435 | 5 |
| **T46 pooled** | **891** | **16,762** | **3,627** | **1,128** |

The start floors were 2,000 eligible, 300 equal changed-span pairs per
applicable B2 region, and 30 shifted B7 pairs. The achieved counts were
3,627, at least 502 in every region, and 179. The eligible share of all
emitted records is 21.64%.

| Native shape | Eligible nodes |
|---|---:|
| Class | 78 |
| Enum | 40 |
| Function | 1,936 |
| Direct function variable | 226 |
| Interface | 523 |
| Method | 292 |
| Type alias | 179 |
| Value variable | 353 |

The bodyless group comprises 1,065 functions and 63 methods, including
interface and abstract signatures and overloads. Their signature and
context values are present. There is no body value.

## Development grades

| Bar | Development outcome |
|---|---|
| B1 | 200 prefix-framing pairs, 2,193 comparisons from 2,000 seeded source pairs and 500 deterministic rereads. No disagreements. Named controls also cover ambiguous ASI, syntax and line-break refusals, exact decorators, class owners, and separate overload nodes. |
| B2 | All 3,626 paired declarations agree in each available region. One RxJS variable loses its printed identity and stays residual. Prettier 3.6.2 formats with the TypeScript parser and each file's filepath. Only parsed comma tokens outside templates receive inserted spaces. |
| B3 | 349 paired declarations agree under seeded signature, body and context edits, including enclosing-body, unaffected sibling, owner and decorator controls. The first run has 23 bodyless comparisons. A separate registered 36-case bodyless group agrees in full. |
| B4 | 50 same-line mutations compare 100 declarations. The untouched declarator keeps its values and exact authored span at its native coordinates. |
| B5 | 320 LF or CRLF offset mutations across the eight shapes agree on all six span fields and all applicable values. Bare CR, U+2028 and U+2029 are refusal controls. |
| B6 | 355 paired declarations agree, including JSDoc and `@ts-` controls. The protected-template comment control changes the expected body value. |
| B7 | 179 shifted exact own-span pairs agree for signature, context and applicable body. Function, interface and type alias meet the shape floor. Class, enum, method, direct function variable and value variable are inconclusive individually. The 27 bodyless B7 pairs agree and are below the subgroup floor. |
| B8 | All 3,627 delivered nodes have identical native byte offsets and UTF-8 line and column coordinates. The raw slice is determined by those endpoints. No missing or extra node in either transport. |
| B9 | 3,627 of 3,627 eligible nodes have exact values and native endpoints, with zero extra nodes and zero legacy symbol changes. Coverage is 100% of eligible definitions against the 95% floor. |

| B2 region | Equal stream and changed span | Equal stream and unchanged span | Changed stream | Absent |
|---|---:|---:|---:|---:|
| Body | 502 | 402 | 1,594 | 1,128 |
| Signature | 1,566 | 441 | 1,619 | 0 |
| Context | 3,185 | 441 | 0 | 0 |

The native stream uses token kinds and exact source text, and preserves
the places where the parser ended a statement without a written
semicolon. Whole templates are protected, including interpolations and
interior comments. Ordinary comments and whitespace do not enter the
values. Equality concerns these authored inputs and carries no claim
about diagnostics or behavior.

The admitted node includes the native export wrapper and leading
decorators where the declaration owns them. Individual variable
declarators use their native spans, even when adjacent on one line.
The native instrument offers variable statements directly under the
program, and statements directly in a namespace module block only when
the statement itself has `export`. An unexported namespace variable is
outside the instrument's eligible population and has no product symbol
or fingerprint. LX-54p is registered to measure that wider inventory.
Context includes the extension, module indicator, file and enclosing
function directive prologues, enclosing class and namespace names and
the declaration's authored decorators and export/default tokens. An
external binding keyword enters its declarator's context. Project
configuration is outside this view. The module bit follows the native
external-module indicator. Internal import aliases and UMD namespace
declarations leave it clear. An exported alias, external import
assignment, or nested `import.meta` sets it.

## Cold-review template controls

A template contributes one protected token to its containing declaration.
A declaration inside an interpolation uses its own parsed stream. An outer
template comment changes the whole token. A bridging comment between
tokens in a nested declaration still withholds that nested fact. Ordinary
bridges outside templates retain the same refusal.

Round 2 replayed both exact cold inputs, nested and enclosing body edits,
an unaffected sibling, whitespace changes, two levels of interpolation,
and both statement bridge controls. Both transports agree across 12 files,
23 exact nodes, two withheld nodes and 36 regional comparisons. The
native recount reproduces the first four-cohort counts and pair labels
byte for byte under the corrected template scope.

The Go-only delta, review symbol comparison and SQL identical-body
query retain their existing admission. TypeScript delta and review stay
unmeasured. TypeScript publishes no body token count. The separately
operated T46-R14 holdout has no development input in this reading.

## T56 development replay

The original 891-file B8 development projection contains zero TypeScript
interface accessor signatures in the native eligible files. It offered
3,627 declarations. Both directions of the replay agree in both CLI
transports. The original development B8 could detect an unexpected
fingerprint where the shape occurred, but its population never exercised
interface accessors. The five reduced getters and a setter keep their
symbols and read `no-exact-node`. The ordinary interface methods,
including names written as `get` and `set`, a class getter, an abstract
method and an overload retain their exact facts. LX-54n records the
withheld shape for a separate population of at least 30 signatures.

## T66 reader and scope repair

The T64 case release contained 17 bar events across seven declarations.
Three block-bodied declarations had spans extending through same-line
comments. Four unexported namespace variables had no product symbol at the
native node. The three declarations' body, signature and context
fingerprints were already correct: all three values remained byte-for-byte
unchanged through the span fix, and spans outside this defect changed zero
times.

The failing-first fixtures exposed the grammar's overextended node end.
The repaired span ends at the last lexical token that is not a comment.
The TypeScript recount covered 5,234 files across the four development
selections and four spent holdout selections. Three admitted function spans
ended after their last noncomment token before repair; zero did afterward.
All three values stayed byte-identical, and spans outside those three did not
change. The original T46 development B1-B9 grades remain as read. Fresh T66 regrades
cover the enlarged B2/B7 populations and the full B8 span census below.

The native scope recount found four unexported namespace variables of shape
`variable` eligible before the instrument restatement and zero eligible
after. None had a product node before or after, consistent with the reader's
scope. The public control verifies unexported namespace variables are refused
while exported namespace and top-level variables remain eligible.

The widened census covers 5,234 files and 33,065 native-eligible declarations after the scope restatement. One incomplete product file contains two declarations, leaving 33,063 declarations in the complete product comparison. The reader has a unique matching symbol for 32,903. The 160 unmatched declarations split into 151 reader omissions (41 interfaces, 21 functions, 2 function variables, 1 type alias and 86 methods), 8 ambiguous function joins, and 1 unresolved method join. The census found no native-over-admission case. The four unexported namespace variables removed by the restatement are separate. The previously accepted T66 R5 span and value proof remains in the [T66 regrade receipt](lx-54e-t66-regrade.json), SHA-256 `c345a6e3eeec72ae626becbf13fb6a60f7e5dd28b590749fafd11e025e663db5`; the cause-only replay below does not recalculate those controls.

The T66 missing-declaration causes were regenerated by the checked-in cause-only classifier and bound to the exact census, native parser, TypeScript runtime, and before/after reader binaries in the [causal receipt](../../../../calibration/oracles/lang-library/lx54e-development/t66-missing-cause-receipt.json). It counts a reader omission only when no product symbol in that file has the native basename. Competing same-basename symbols that prevent a unique line, kind, name and owner match are ambiguous joins. A sole same-basename symbol at the native start with a kind outside the native shape set is native over-admission; other cases remain unresolved. The classifier consumes each joined product symbol once and publishes aggregate cause counts only. Span and fingerprint-value controls are cited above from the previously accepted proof.

| Native shape | Reader omission | Ambiguous join | Native over-admission | Unresolved | Total missing |
|---|---:|---:|---:|---:|---:|
| Interface | 41 | 0 | 0 | 0 | 41 |
| Function | 21 | 8 | 0 | 0 | 29 |
| Function variable | 2 | 0 | 0 | 0 | 2 |
| Type alias | 1 | 0 | 0 | 0 | 1 |
| Method | 86 | 0 | 0 | 1 | 87 |
| **Total** | **151** | **8** | **0** | **1** | **160** |

One method therefore remains explicitly unresolved; the other 159 causes are reproducibly classified. The receipt keeps the one incomplete product file and its two declarations separate from exact joins.

The fresh T46 regrade uses the pinned TypeScript parser and the repaired reader on the authorized enlarged pool. B2 starts from 32,903 symbols admitted by the existing reader. It forms 32,902 exact pairs after one identity residual. The repaired product grades 28,032 pairs with zero regional disagreements; 4,870 pairs in transformed files with grammar ERROR/MISSING are withheld under T46-R3. The prior campaigns recorded 28,038 native offers and 28,029 product outcomes, including nine incomplete outcomes. Those holdout verdicts remain failed. Fresh B7 grades all 179 development shifted pairs with zero disagreements; neither holdout supplied predecessor pairs. The full native endpoint regrade finds three bad spans before and zero after, with no changed values and no span changes outside the measured defect. B8's historical 28,039 offers and 28,030 outcomes, and the two failed holdout verdicts, remain as read.

The fresh T50 regrade covers all development B2 and B7 pairs: 18,224 B2 pairs and 5,673 shifted B7 pairs, with zero disagreements. B8 has 1,987 nodes, including all 1,687 spent holdout declarations, and zero issues. The accepted JavaScript holdout's 1,687 B2 outcomes remain unchanged because the repaired reader is byte-identical to its previous output across all 543 files of both spent subjects. T46's historical holdout FAILs and T50's accepted PASS remain unchanged.
interface accessor withholding from T56 remains in force. LX-54e stays
partial until the third TypeScript holdout runs after this delivery reaches
main.
