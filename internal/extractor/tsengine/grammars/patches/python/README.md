# Python annotation comparisons

The lock pins tree-sitter-python v0.25.0 at
`293fdc02038ee2bf0e2e206711b69c90ac0d413f` (MIT). The F234 source patch
`0001-annotated-generic-comparison.patch` has SHA-256
`f3c468586c2a3f9c6feece90525f105c1df2274003fe5032f29d6721ad3b097a`.
It changes upstream `grammar.js` only and preserves attribution.
The builder verifies the archive and commit and checks the MIT licence
of the original and patched sources.

The patch reads a subscripted type in an annotation followed by a
comparison chain, optionally continued by a boolean or conditional
expression. It uses existing tree node and field names. A boolean or
conditional immediately after the type keeps its stock interpretation.
The controls cover assignment, parameter and return annotations and
other positions that use `type`. CPython grouping on newly accepted
forms is outside this reading.

The production build uses tree-sitter core 0.26.11, CLI 0.26.10,
Zig 0.16.0 and wasm-opt 129. Two isolated builds and the public
LAND-220 reproduction gave raw SHA-256
`bd2d4a0015531995277dddd4b42b62768d51cd12b68f81012e461b80d24ee485`
(555,193 bytes) and gzip SHA-256
`5bebd77c564e03f158176b54ce842207535e117e70075b8d8c6029021df5f754`
(126,676 bytes). F244 freezes these identities. Rebasing the patch
requires a new patch and qualification.

The [authored controls](../../../../dialects/python/testdata/python-grammar-syntax-controls.json)
bind the 183 F233 and 36 F231 inputs to their CPython 3.13.17 grades.
The shipped-blob tests check the grades and eight stock tree digests,
compile all nine embedded Python queries, and read the
[identifier control](../../../../dialects/python/testdata/python-grammar-identifiers.py)
clean. `R-a-star` and `X-default-order` record known over-acceptance.
Stock diagnosed each and the patch accepts each whole source that
CPython rejects. `X-plain-star` records the pre-existing divergence.
The generated-grammar test includes one CPython-graded source per code
point for U+212A and U+017F.

Python's published check state is partial under the LX-3v hold.
The [LX-3y level reading](../../../../../../docs/bench/readings/lang/python.json)
uses the patched grammar under F245. The read and span capability
citations use the [dated stock reading](../../../../../../docs/bench/readings/lang/baseline/python-2026-10-10-stock.json)
at `f2b852ab`, measured with raw SHA-256
`ef1216ec19691690d3d237759d5ab8c3521e362423eef44f5e5234f7cb507ffc`.

## Upstream source comparison

The F244 comparison uses the committed parser at the locked upstream tag,
a 0.26.10 regeneration of the same unpatched grammar, and the generated
source whose hash matches the frozen build. Ordered transitions, EOF
actions and written character sets agree across all three. The generator
changes the parser's first comment. With that generator held fixed,
the annotation patch changes the generated parser tables and
`grammar.json`, and adds the existing `generic_type` node to the
comparison operands in `node-types.json`.

`alloc.h`, `parser.h` and `scanner.c` agree byte for byte. The generator
supplies the changed `array.h`. The F241-R5 header control showed that
substituting the stock header in the unpatched 0.26.10 build reproduces
the stock WASM exactly. The filed F244 reading carries the upstream diffs
and the ordered-action receipts.
