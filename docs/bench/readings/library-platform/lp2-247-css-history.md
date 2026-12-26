LP2-247 verdict: PASS

# LP2-247: `delta` on the history of real style sheets

postcss 8.5.35 judged `fathom-lang delta`. A name is one selector of a rule, a custom property, a keyframes name or
a theme name. It changed when the ordered list of what postcss reads for it differs. The judge is
`calibration/oracles/lang-library/lp2-247/judge.js`. It was debugged on `necolas/normalize.css` and
`animate-css/animate.css`, which are development data. The three projects below were pinned before the first run,
were read once, and nothing was repaired after.

## Projects

All three are MIT. None is on the reserved list and no CSS reading had used one.

| Project | Pinned commit |
|---|---|
| `jdan/98.css` | `b1d7a907371bbe523d6f64e3af97f714fdbd6d6a` |
| `skeletonlabs/skeleton` (`@theme`, `@layer`) | `74aa89538258dfaa5285826695a1eb98e78e43ff` |
| `mantinedev/mantine` | `25622f303f15f04abc2a9a26f1fcb9dcd6e622ec` |

Sample: the newest 100 commits of each, without merges, that modify or rename a `.css` file. Added and deleted files
and `*.min.css` are left out. The plan was 200 each. A timing trial of 3 commits each showed that would pass 20
minutes, so the rule was cut to 100. The reading took 321 seconds with one judge at a time.

## Results

| Project | Commits | Files | Changed names | Listed | Share | Wrong | Silent by the judge | Layout-only files | Entries in them |
|---|---|---|---|---|---|---|---|---|---|
| 98.css | 100 | 155 | 1,005 | 767 | 0.763 | 0 | 0 | 5 | 0 |
| skeleton | 100 | 360 | 9,756 | 9,714 | 0.996 | 0 | 1 | 23 | 0 |
| mantine | 100 | 186 | 726 | 507 | 0.698 | 0 | 0 | 2 | 0 |
| All | 300 | 701 | 11,487 | 10,988 | 0.957 | 0 | 1 | 30 | 0 |

The bar of 0.90 is met over all changed names. Two projects are below it on their own, and skeleton holds most of
the names, so the total says little about a project like the other two.

The one name the judge calls silent is `code` in a skeleton file. It was `@utility code` and became the selector
`code`. The delta document counts it as `kind-changed`, which is an unknown. The judge credits only withheld symbols
and unread files, so it missed that. This was checked by hand after the reading and the judge was not changed.

## Residuals by reason

Symbol counts, the larger side of each file.

| Reason | 98.css | skeleton | mantine |
|---|---|---|---|
| `partial-input` | 252 | 24 | 3,087 |
| `no-fingerprint` | 0 | 1,334 | 0 |
| `unknown-occurrence` | 0 | 189 | 0 |
| `kind-changed` | 0 | 1 | 0 |

- mantine: the grammar does not read `@mixin name {`, which `postcss-preset-mantine` writes. Such a file is unread as
  a whole. 55 of the 58 files that were not compared hold it. The other 3 hold nesting with `&`.
- 98.css: the reader skips the committed build output `build/98.css` as generated, in 10 commits.
- skeleton: 6 files were unread for parse errors that are not inside one block. `no-fingerprint` also counts
  `@utility` and `@custom-variant` names, which have none.

## Replay

`TestCSSDeltaComparesRepeatedSelectors` replays `pkg/lang/testdata/css_delta/replay.json`: hand-written pairs with
the names postcss reads as changed, recorded by `record.js` beside the judge.

## Not covered

- Added and deleted files, minified files, and CSS inside other files.
- A parse error in a selector or at-rule prelude, or outside every block, still leaves the file unread.
- A Tailwind namespace reset (`--color-*: initial`) is not compared. A changed file that holds one reads
  `namespace-reset`.
- `@utility` and `@custom-variant` have no fingerprint.
- Values are kept as written, so `#FFF` and `#fff` differ.
- A digest is unkeyed, so it is no confidentiality control.
