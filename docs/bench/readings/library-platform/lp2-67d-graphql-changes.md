# LP2-67d: GraphQL schema changes against graphql-js

Date: 2026-12-23. Test: `TestGraphQLChangesAgreeWithGraphQLJS`. Verdict: the bar is met.

## Oracle

`findBreakingChanges` and `findDangerousChanges` of graphql-js 16.14.2, run by
`calibration/oracles/lang-library/lp2-67d/oracle.mjs`. A change is keyed by kind, type, field, argument and member.
The member is an enum value, a union member, an interface or a directive location. Each pair must give the same list
of breaking and dangerous keys from both sides, with nothing missing and nothing extra. Safe changes have no native
counterpart and are not graded.

## Subjects

Consecutive first-parent revisions of one schema file, ending at the pinned commit in `subjects.tsv`.

| Subject | File | Revisions | Native breaking changes |
|---|---|---|---|
| octokit/graphql-schema | `schema.graphql` | 200 | 109 |
| artsy/metaphysics | `_schemaV2.graphql` | 250 | 264 |
| saleor/saleor | `saleor/graphql/schema.graphql` | 250 | 160 |

The first run read 80 octokit revisions. It gave no disagreement, but metaphysics held 264 of 430 breaking changes,
over the half the bar allows. The octokit history was lengthened to 200 and nothing else was picked.

Hand-written pairs under `pkg/lang/view/testdata/graphqldiff` cover the rules the histories do not reach. Their
native answers are in `native.json`. They always run.

To replay, from the repository root, with `TOOLS` a folder that holds `node_modules/graphql` 16.14.2 and a new folder
`CORPUS`, both absolute:

```
node calibration/oracles/lang-library/lp2-67d/oracle.mjs -tools TOOLS \
    -subjects calibration/oracles/lang-library/lp2-67d/subjects.tsv -corpus CORPUS
FATHOM_LP2_67D_CORPUS=CORPUS go test ./pkg/lang/view -run '^TestGraphQLChangesAgreeWithGraphQLJS$'
```

## Result

| Measure | Bar | Read |
|---|---|---|
| Revision pairs | | 697 |
| Pairs that do not build alone | | 2 |
| Pairs that build alone and read unknown | 0 | 0 |
| Pairs with a change | 100 | 584 |
| Native breaking changes | 200 | 533 |
| Kinds of breaking change | 6 | 10 |
| Native dangerous changes | 20 | 1240 |
| Largest share of breaking changes from one schema | 0.50 | 0.495 |
| Pairs that differ | 0 | 0 |

## What the histories found

- The pinned grammar rejects every escape in a string. The reader masks valid escapes before the parse and reads
  values from the unmasked bytes.
- Two octokit revisions write two fields of one type twice. graphql-js accepts them. A field repeated with the same
  type, arguments and default is read once. A repeat that differs makes the file unknown.

## Not proven

- The share of the largest schema is just under the limit.
- Removed directive arguments, repeatable flags, directive locations and default changes are covered by hand-written
  pairs only or by very few history changes.
- The pinned grammar does not read `DIRECTIVE_DEFINITION` as a directive location. Such a file reads unknown.
- Descriptions, applied directives, deprecations and the schema's root operation types are not compared.
- A changed type of a directive argument reads unknown, because graphql-js has no rule for it.
- The history pairs run only when `FATHOM_LP2_67D_CORPUS` is set.
