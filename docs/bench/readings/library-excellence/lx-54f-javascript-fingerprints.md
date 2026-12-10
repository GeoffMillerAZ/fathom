# LX-54f JavaScript declaration fingerprints

LX-54f development verdict: PASS

T50 scopes this reading to named classes and functions, admitted class
methods, initialized module-level declarators and direct callable assignments
to `Owner.name`, `exports.name` or `module.exports.name` in `.js`, `.cjs` and
`.mjs`. Direct CommonJS value assignments, prototype assignments,
computed binding names, JSX-bearing nodes, `.jsx` and shebang-only
JavaScript read `no-exact-node`. The three public trees contain only
`.js` in this selection. Synthetic controls cover `.cjs`, `.mjs`,
JSX and shebang-only inputs.

The native instrument uses TypeScript 6.0.3, Node 24.21.0 and Prettier
3.6.2. A plain `createSourceFile` provides the external module indicator.
The guarded one-file Program provides diagnostics. The pinned JavaScript
grammar probe supplies refusal checks. The printer expands whitespace
after commas outside protected literals only where native streams stay
equal. Both readers use raw UTF-8 offsets. Statement ends remain in the
token stream, and template literals are opaque. The assignment target
belongs to the signature. The context includes written extension, the
plain module indicator, directive prologues, class owners and applicable
declaration modifiers.

| Development pin | Current commit | Preceding commit |
| --- | --- | --- |
| eslint v10.12.0 | `a438ec39512c3381f4785a1f3058982ce9845970` | `3c0b7c6e1fe2dec778b97a996018126f22d437ae` |
| OpenLayers v10.11.0 | `88fc44564552176b761dbb9531f9977386d041c0` | `a23f25832d9d24ded41a33881d9983ee7df4a94f` |
| webpack v5.111.1 | `5a106753839fd7e1b86138c3a5f6b348341147a7` | `92561183fc7cf44dce57f9d05b4819ba7693c961` |

| Selection | Files | Exact emitted | Native witnessed | Incumbent records | B7 shifts |
| --- | ---: | ---: | ---: | ---: | ---: |
| eslint | 389 | 2,589 | 2,589 | 3,351 | 99 |
| OpenLayers | 373 | 4,446 | 4,446 | 4,840 | 1,975 |
| webpack | 746 | 11,189 | 11,189 | 14,585 | 3,599 |
| **T50 pooled** | **1,508** | **18,224** | **18,224** | **22,776** | **5,673** |

All incumbent records agree after projecting away the new fields. The
capability share is 18,224 eligible records among 22,776 incumbent
records (80.01%). Of the 4,552 records with no exact fact, 1,508 are synthetic modules,
2,005 have no compatible native start, 50 are fields, 67 lack an
initializer, 739 are outside the assignment cut, 182 have an anonymous
or expression class owner, and one has a computed or pattern name.
The 2,005 are 1,993 destructured bindings and 12 computed methods after
reviewing their authored causes. There are no admitted bodyless
declarations in this cohort.

| Bar | Development observation |
| --- | --- |
| B1 | 200 framing controls and 2,000 seeded comparisons agree. 500 independently repeated documents match byte for byte. All seven webpack false-refusal controls admit their 2,333 witnessed declarations. Synthetic controls exercise genuine legacy script comment refusal and literal opacity. |
| B2 | All 18,224 paired declarations agree with the native comparison in each region. The expansion covers 1,341 files and drops none. |
| B3 | All 360 seeded pairs agree. Six context components each change on 30 pairs while body and signature stay equal. The structural draw covers six shapes with 30 per shape, including enclosing bodies and unchanged siblings. |
| B4 | 50 same-line pairs agree on disjoint exact spans, including declarator siblings and adjacent callable and value assignments. |
| B5 | 200 offset shifts agree, with 68 LF, 66 CRLF and 66 UTF-8 cases. The guarded native tree and token stream are equal. |
| B6 | 300 comment edits agree, with 102 ordinary, 102 JSDoc and 96 ts-directive cases. Template content edits in B1 exercise the changed-body direction. |
| B7 | 5,673 same-path release pairs shift byte offsets and retain byte-identical own spans. Body, signature and context agree on all pairs. |
| B8 | All six coordinates, authored bytes, canonical name and kind agree in both CLI transports for 300 nodes across 209 files. Each of the six applicable shapes contributes 50. |
| B9 | 18,224 of 18,224 witnessed declarations emit the exact facts and zero inadmissible declarations emit them. |

| B2 region | Equal changed span | Equal unchanged span | Changed stream |
| --- | ---: | ---: | ---: |
| Body | 8,092 | 5,528 | 4,604 |
| Signature | 12,474 | 5,528 | 222 |
| Context | 12,696 | 5,528 | 0 |

The real B2 and B7 context must-differ populations are empty. B3 supplies
the changing direction for every admitted context component. T65 accepted the independent T50 holdout; see the [holdout verdict](lx-54f-javascript-verdict.md).
T66 regraded T50 B1-B9 with zero disagreements and checked all five JavaScript
cohorts (2,051 files) for spans past their last noncomment token. The count
was zero before and after. The two spent holdout subjects produced byte-identical
reader output before and after the shared TypeScript span repair. The TSX
census stopped at 1,377 witnessed nodes and 224 equal changed-body spans.
LX-54j owns JSX and TSX. LX-54k owns the deferred CommonJS value slice.
