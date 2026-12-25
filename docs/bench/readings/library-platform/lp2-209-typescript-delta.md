# LP2-209 TypeScript delta entries against the TypeScript compiler

LP2-209 verdict: PASS

Read 2026-12-25, so `delta` and `review` compare TypeScript. The judge is TypeScript 5.9.3, its parser and
scanner. The grader is `calibration/oracles/lang-library/lp2-209`. This reading does not claim the
fingerprint cells of LX-54e.

## Subjects

| Project | Pin |
|---|---|
| honojs/hono | `d07b2c1272493a79f569091d250fee24a36b576d` |
| colinhacks/zod | `43ef1883df72bf73116cd49c5f9e5be057a6ced1` |
| radix-ui/primitives | `d9241dba1db13b9d58176b1adc3522c208a25a3a` |

## Fingerprint values

Every `.ts` and `.tsx` file at the pin. Tokens are compared without modifiers, decorators and the last
terminator, which are context. The grader step `groups` joins equal signature and body values over the
three printed results.

| Project | Files | Values | Judged | Token edits seen | Parameter edits seen |
|---|---:|---:|---:|---:|---:|
| hono | 388 | 3,755 | 3,747 | 494 of 494 | 8 of 8 |
| zod | 518 | 5,153 | 5,144 | 506 of 506 | 61 of 61 |
| primitives | 364 | 4,160 | 4,159 | 498 of 498 | 20 of 20 |
| **Total** | **1,270** | **13,068** | **13,050** | **1,498 of 1,498** | **89 of 89** |

The 13,050 judged values make 10,883 distinct signature and body pairs, and 0 pairs have different
tokens, within a file or across files and projects. The 18 values not judged are in no pair. A token edit changes one name, number, string or operator of a
sampled declaration. A parameter edit adds a type parameter or a parameter to a generic function or method,
and counts as seen only when the signature value changes. 14 of the 89 are in `.tsx` files. The sample is
seeded by the path. From `packages/zod/src/v3/types.ts` on, zod files were capped at 10 edits of each kind,
because one `delta` of that file takes seconds.

## Delta entries

The sample is the newest 35 non-merge commits below each pin that touch a `.ts` or `.tsx` file. Each changed
file is compared with its first parent, without rename detection.

| Project | Commits | Files | Entries | Wrong | Changed declarations | Listed |
|---|---:|---:|---:|---:|---:|---:|
| hono | 35 | 186 | 461 | 0 | 411 | 406 |
| zod | 35 | 135 | 389 | 0 | 447 | 371 |
| primitives | 35 | 237 | 475 | 0 | 395 | 376 |
| **Total** | **105** | **558** | **1,325** | **0** | **1,253** | **1,153 (0.920)** |

Marks: at least 5,000 values with no collision, 500 token edits, 40 parameter changes, 100 commits, no wrong
entry and at least 0.90 of changed declarations listed.

## How the grader decides

A declaration is a function, class, method, property, interface, type alias, enum, enum member, namespace or
variable. It is changed when the other side has none with its kind, name, owner names, modifiers and tokens.
An entry is wrong when the compiler has no declaration at its range, or finds it equal on both sides.

## Limits

- zod alone lists 0.830. The pinned grammar reports syntax errors in files the compiler accepts, and such a
  file reads `syntax-errors` as a whole.
- Not counted: locals of functions, members of object literals and type literals, and anonymous declarations.
- A name bound by a pattern has no value, so it reads unknown.
- The value check joins no declaration across commits, and no holdout was drawn.
- The first run of the commit grader found 2 wrong entries, members of a type alias rewritten as an
  interface. The context value now keeps owner names without their node kind, and all runs above follow that.
