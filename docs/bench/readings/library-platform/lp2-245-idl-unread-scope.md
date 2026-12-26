LP2-245 verdict: PASS

# LP2-245: an unread IDL part hides only its own entity

Read 2026-12-25 with the harness, oracles, commit rule, change table, subjects and pins of LP2-72b, unchanged:
protoc 29.3 and oasdiff v1.46.0, 1540 cases, one at a time, all graded. Report SHA-256:
02630a68cc12a731aeea78e74d62df84815deec15dcd909e3a3753658860c4f2. This restores what the LP2-72b repair lost.
LP2-72b stays closed below its bar.

## Before and after

| | protobuf before | protobuf after | OpenAPI before | OpenAPI after | Condition of this row |
|---|---|---|---|---|---|
| native changes | 3513 | 3513 | 3079 | 3079 | |
| delta change rows | 5848 | 5874 | 308 | 4278 | |
| rows that disagree | 2 | 0 | 0 | 0 | 0 |
| native changes absent with no unknown | 0 | 0 | 0 | 0 | 0 |
| unknown share | 0.012 (41) | 0.008 (28) | 0.916 (2821) | 0.148 (456) | OpenAPI at most 0.169 |
| equal commits with a row | 0 | 0 | 0 | 0 | 0 |

## A first run on this row did not pass

With only the scope of the marker and the type name rule changed, the run had 2 wrong OpenAPI rows and 48 absent
changes. The file-wide marker had hidden both. They were repaired and every case was read again. The table shows
that second run, so it is not a first reading of these subjects.

- A `type` written beside `$ref` was dropped from the field type, so removing it gave no row (48 absent).
- A renamed path parameter read as one operation removed and one added (2 wrong). OpenAPI reads such paths as one.

## What is still unknown

- OpenAPI: 56 `oversize` rows and 422 `type-unread` rows. `idl-unread` rows now name one entity each, 13809 on the
  old side and 13873 on the new side.
- protobuf: `type-name-unresolved` rows, since the harness reads one file without its imports. 12 and 11
  `idl-unread` rows, 2 `oversize` rows.
- A section such as `components.schemas` that was not read whole gives an unknown row for itself. A schema that
  neither side lists under it is not named.

## Left out

The same files as LP2-72b.
