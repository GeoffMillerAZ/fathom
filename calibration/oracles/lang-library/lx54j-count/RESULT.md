# LX-54j count result (r3 fix round; r2 2026-12-12T03:50:15Z)

Order: POOL.md (reproduced 1,017/1,377 at 2026-12-12T03:44:59Z), DENOMINATORS.md sha256 ad071fb9a271fc73a3f65b97d548dafe417562c972bef564d20cc08d21a28fd2 (unchanged), controls 2026-12-12T03:47:02Z PASSED, classification start 2026-12-12T03:47:02Z.

## Table A: prereg formatter input, Prettier on original bytes (run/orig/, wins)
| pool | denom | changed | jsx-text | jsx-structure | jsx-expression | non-jsx | mixed | unmapped | unchanged | unknown | unknown: absent |
|---|---|---|---|---|---|---|---|---|---|---|---|
| react-bootstrap .tsx | 488 | 244 | 0 | 0 | 7 | 209 | 28 | 0 | 244 | 0 | 0 |
| headlessui .tsx | 889 | 773 | 0 | 0 | 1 | 638 | 134 | 0 | 114 | 2 | 2 |
| T50-R11 1,377 | 1377 | 1017 | 0 | 0 | 8 | 847 | 162 | 0 | 358 | 2 | 2 |
| redash-jsx | 557 | 248 | 16 | 0 | 27 | 118 | 87 | 0 | 309 | 0 | 0 |
| redash-tsx | 402 | 107 | 4 | 0 | 6 | 77 | 20 | 0 | 295 | 0 | 0 |
| grommet-js+jsx | 1495 | 889 | 0 | 0 | 258 | 488 | 143 | 0 | 606 | 0 | 0 |
| grommet-tsx | 330 | 221 | 0 | 0 | 33 | 167 | 21 | 0 | 109 | 0 | 0 |
| excalidraw-tsx | 1026 | 5 | 1 | 0 | 1 | 2 | 1 | 0 | 1020 | 1 | 1 |

react-bootstrap .tsx mixed: {'jsx-expression+non-jsx': 28} unknown: {}
headlessui .tsx mixed: {'jsx-expression+non-jsx': 93, 'jsx-expression+jsx-text+non-jsx': 28, 'jsx-text+non-jsx': 13} unknown: {'absent': 2}
T50-R11 1,377 mixed: {'jsx-expression+non-jsx': 121, 'jsx-expression+jsx-text+non-jsx': 28, 'jsx-text+non-jsx': 13} unknown: {'absent': 2}
redash-jsx mixed: {'jsx-expression+non-jsx': 28, 'jsx-expression+jsx-structure+jsx-text': 27, 'jsx-expression+jsx-structure+jsx-text+non-jsx': 12, 'jsx-expression+jsx-text': 8, 'jsx-text+non-jsx': 8, 'jsx-expression+jsx-text+non-jsx': 4} unknown: {}
redash-tsx mixed: {'jsx-expression+non-jsx': 6, 'jsx-expression+jsx-structure+jsx-text': 5, 'jsx-text+non-jsx': 3, 'jsx-expression+jsx-structure+jsx-text+non-jsx': 3, 'jsx-expression+jsx-text': 2, 'jsx-expression+jsx-text+non-jsx': 1} unknown: {}
grommet-js+jsx mixed: {'jsx-expression+non-jsx': 143} unknown: {}
grommet-tsx mixed: {'jsx-expression+non-jsx': 21} unknown: {}
excalidraw-tsx mixed: {'jsx-expression+non-jsx': 1} unknown: {'absent': 1}
react-bootstrap verdicts identical to reproduction: False
headlessui verdicts identical to reproduction: False
1377 by shape: [(('class', 'jsx-expression'), 2), (('class', 'non-jsx'), 3), (('enum', 'non-jsx'), 1), (('function', 'jsx-expression'), 1), (('function', 'mixed'), 132), (('function', 'non-jsx'), 258), (('function-variable', 'mixed'), 1), (('function-variable', 'non-jsx'), 3), (('interface', 'non-jsx'), 107), (('method', 'jsx-expression'), 2), (('method', 'non-jsx'), 3), (('type', 'non-jsx'), 232), (('variable', 'jsx-expression'), 3), (('variable', 'mixed'), 29), (('variable', 'non-jsx'), 240)]

## Table B: ESCALATE-30 comma-expanded input (run/)
| pool | denom | changed | jsx-text | jsx-structure | jsx-expression | non-jsx | mixed | unmapped | unchanged | unknown | unknown: absent |
|---|---|---|---|---|---|---|---|---|---|---|---|
| react-bootstrap .tsx | 488 | 244 | 0 | 0 | 7 | 209 | 28 | 0 | 244 | 0 | 0 |
| headlessui .tsx | 889 | 773 | 0 | 0 | 1 | 638 | 134 | 0 | 114 | 2 | 2 |
| T50-R11 1,377 | 1377 | 1017 | 0 | 0 | 8 | 847 | 162 | 0 | 358 | 2 | 2 |
| redash-jsx | 557 | 248 | 16 | 0 | 27 | 118 | 87 | 0 | 309 | 0 | 0 |
| redash-tsx | 402 | 107 | 4 | 0 | 6 | 77 | 20 | 0 | 295 | 0 | 0 |
| grommet-js+jsx | 1495 | 889 | 0 | 0 | 258 | 488 | 143 | 0 | 606 | 0 | 0 |
| grommet-tsx | 330 | 221 | 0 | 0 | 33 | 167 | 21 | 0 | 109 | 0 | 0 |
| excalidraw-tsx | 1026 | 5 | 1 | 0 | 1 | 2 | 1 | 0 | 1020 | 1 | 1 |

react-bootstrap .tsx mixed: {'jsx-expression+non-jsx': 28} unknown: {}
headlessui .tsx mixed: {'jsx-expression+non-jsx': 93, 'jsx-expression+jsx-text+non-jsx': 28, 'jsx-text+non-jsx': 13} unknown: {'absent': 2}
T50-R11 1,377 mixed: {'jsx-expression+non-jsx': 121, 'jsx-expression+jsx-text+non-jsx': 28, 'jsx-text+non-jsx': 13} unknown: {'absent': 2}
redash-jsx mixed: {'jsx-expression+non-jsx': 28, 'jsx-expression+jsx-structure+jsx-text': 27, 'jsx-expression+jsx-structure+jsx-text+non-jsx': 12, 'jsx-expression+jsx-text': 8, 'jsx-text+non-jsx': 8, 'jsx-expression+jsx-text+non-jsx': 4} unknown: {}
redash-tsx mixed: {'jsx-expression+non-jsx': 6, 'jsx-expression+jsx-structure+jsx-text': 5, 'jsx-text+non-jsx': 3, 'jsx-expression+jsx-structure+jsx-text+non-jsx': 3, 'jsx-expression+jsx-text': 2, 'jsx-expression+jsx-text+non-jsx': 1} unknown: {}
grommet-js+jsx mixed: {'jsx-expression+non-jsx': 143} unknown: {}
grommet-tsx mixed: {'jsx-expression+non-jsx': 21} unknown: {}
excalidraw-tsx mixed: {'jsx-expression+non-jsx': 1} unknown: {'absent': 1}
react-bootstrap verdicts identical to reproduction: True
headlessui verdicts identical to reproduction: True
1377 by shape: [(('class', 'jsx-expression'), 2), (('class', 'non-jsx'), 3), (('enum', 'non-jsx'), 1), (('function', 'jsx-expression'), 1), (('function', 'mixed'), 132), (('function', 'non-jsx'), 258), (('function-variable', 'mixed'), 1), (('function-variable', 'non-jsx'), 3), (('interface', 'non-jsx'), 107), (('method', 'jsx-expression'), 2), (('method', 'non-jsx'), 3), (('type', 'non-jsx'), 232), (('variable', 'jsx-expression'), 3), (('variable', 'mixed'), 29), (('variable', 'non-jsx'), 240)]

Tables A and B are identical in every column. Prettier(original) == Prettier(expanded) for every file of all seven groups (run/fmtdiff.jsonl: 0 of 1,691 differ). Per-body records differ only in splitting unchanged into equal-changed-span vs equal-unchanged-span (span text vs expanded text). Changed-stream sets and classes are identical.

## unknown: absent
An absent body is a native-ready entry whose native body region is null in both the original and the formatted tree: an interface method signature (SyntaxKind 174 MethodSignature), which never has a body. It is not a body the formatter removed. The 3 cases: headlessui switch.tsx StateDefinition.setSwitch, focus-sentinel.tsx FocusSentinelProps.onFocus (both signature changed-stream, so they have changed tokens, but none in a body), excalidraw Dialog.tsx DialogProps.onCloseRequest (signature unchanged). None has a body token, so none can change body stream and none is in the 1,017. T50-R11's tsx body row is 1,017 changed-stream + 224 equal-changed + 134 equal-unchanged + 2 absent = 1,377, so 1,017 excludes them. Reported here as unknown with sub-reason absent.

## Controls and final tool (fix round, J1/J2)
Final tool tools/lx54j.cjs sha256 62370ddbfdcff55240e14b20666b8c1d2f06c0471729682f26d7fc0ea59dfadd (native.cjs 8718c6f6...). run/controls.log: 26 of 26 PASS on that hash, TypeScript 6.0.3, Prettier 3.6.2; 3 controls run in LX54J_INPUT=original mode (Table A). Mutation check (run/controls-mutant-*.log), each mutant FAILS:
- m1 (inserted tokens ignored): FAIL insert-parens.tsx, insert-comma.tsx, insert-parens-original.tsx.
- m2 (braces and `...` read as expression): FAIL spread-dots-only, attribute-braces-only. Prettier 3.6.2 makes no brace- or spread-only change on any form probed, so these two controls pair two real TS 6.0.3 trees through the count's bodyTokens + classify path, not Prettier output.
- m3 (jsx-expression+non-jsx collapsed to non-jsx): FAIL mixed-expr-nonjsx.tsx, mixed-expr-nonjsx-original.tsx.
run/ and run/orig/ regenerated on the final hash (regen/, regen/compare.log): all 16 files byte-equal to the ones the tables above are read from.

## Latent deviation (J4)
A whitespace-only JsxText that is the single child of an element (`<div> </div>`, `<div>\n</div>`) yields no text atom in the archive's native.cjs token stream, against T50-R11's byte-gap rule. Occurrences: 0 in the original and 0 in the formatted text of all 1,691 files across the seven groups (run/j4-whitespace-single-child.log), so no figure moves. A control asserts the current behavior (known-limit, 2 cases plus a contrast), so a change is visible.

## Sensitivity of each reading (critic's measurements, J3)
- Expression braces and `...` read as structure rather than expression: 0 bodies move.
- Innermost vs outermost JSX node for a token's region: 0 on the 1,377, at most about 31 redash bodies.
- Parens Prettier inserts around multi-line JSX read as non-jsx: at most 13 bodies.
- Grommet JavaScript assignment shapes included: 1 body.

## Changed-run token kinds, 1,377 (diagnostic)
3688 non-jsx | statement-end => SemicolonToken
1458 non-jsx | StringLiteral => StringLiteral
407 non-jsx | - => CommaToken
191 jsx-expression | StringLiteral => StringLiteral
143 jsx-expression | statement-end => SemicolonToken
84 jsx-text | jsx-text => jsx-text
46 non-jsx | StringLiteral statement-end => StringLiteral SemicolonToken
17 non-jsx | StringLiteral => StringLiteral CommaToken
13 non-jsx | - => OpenParenToken
9 non-jsx | - => CloseParenToken
9 non-jsx | StringLiteral => -
8 non-jsx | StringLiteral statement-end => StringLiteral BarToken StringLiteral SemicolonTok...
6 jsx-expression | - => OpenParenToken
6 jsx-expression | - => CloseParenToken
