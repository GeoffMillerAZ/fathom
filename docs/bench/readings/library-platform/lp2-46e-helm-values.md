# LP2-46e: Helm templates to the values keys they read

The bar was missed: 0.315 of claimed pairs change the render under the defaults and 0.431 under either defaults, against at least 0.80.

## Verdict

MISS. The family lands as experimental and every resolved link is `candidate`.
Coverage and the share covered only by an unknown meet the bar. The share of
claimed pairs that change the render does not, under either reading.

## Ruled 2026-12-24

The row closes on the two coverage clauses: 1.000 of native pairs claimed or
unknown, against at least 0.95, and 0.046 covered only by an unknown, against at
most 0.20. The render clause moved to LP2-135. Its miss stands as recorded here.
A link means that the template writes this read, not that a change renders
differently. Every link stays `candidate`.

## Question

Does `fathom-lang links -family helm-values` agree with `helm template` when one
declared leaf of `values.yaml` changes at a time?

## Method

`calibration/oracles/lang-library/lp2-46e` renders each chart in
`subjects.json` with `helm` v4.3.0 at its pinned revision. It overrides one
leaf with a value of the same type and records which template files under
`templates/` render differently. Null leaves and leaves whose change fails the
render are counted and left out. Files that differ between two default renders
are left out. A pair is claimed when the file links the leaf or a key above it.
An unknown site is an `include`, a `tpl`, a `template`, a computed `index` or an
unread file. `key-not-declared` links do not count. All five charts render with
their defaults. The five were chosen before the first run.

The second reading was defined after the first attempt and before it was run. A
claimed pair is right when the leaf changes the render under the defaults, or
under the defaults with every boolean leaf named `enabled` set to true. The
podinfo and traefik charts do not render with all of them true, so their second
reading equals their first.

## Both attempts

| Measure | Bar | First attempt | With `include` followed |
|---|---:|---:|---:|
| Native pairs claimed or unknown | at least 0.95 | 1.000 | 1.000 |
| Native pairs covered only by an unknown | at most 0.20 | 0.415 | 0.046 |
| Claimed pairs that change, defaults | at least 0.80 | 0.416 | 0.315 |
| Claimed pairs that change, either defaults | at least 0.80 | not run | 0.431 |

The first attempt treated every `include` as unknown. Following a literal name
into its `define` moved 336 native pairs from unknown to claimed. It also added
1475 claimed pairs, and most of them change nothing.

## Result by chart

| Chart | Leaves | Null | Fail | Native | Claimed | Unknown only | Claimed pairs | Changing | Changing, either |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| podinfo | 190 | 26 | 16 | 98 | 90 | 8 | 239 | 90 | 90 |
| metrics-server | 116 | 5 | 0 | 117 | 115 | 2 | 204 | 115 | 177 |
| ingress-nginx | 345 | 0 | 2 | 342 | 333 | 9 | 719 | 333 | 483 |
| traefik | 677 | 175 | 38 | 250 | 227 | 23 | 1358 | 227 | 227 |
| prometheus-node-exporter | 196 | 6 | 11 | 104 | 104 | 0 | 236 | 104 | 212 |
| Total | 1524 | 212 | 67 | 911 | 869 | 42 | 2756 | 869 | 1189 |

No native pair is missed. The largest chart holds 342 of 911 pairs.

## Why the share fails

A template that a value turns off reads keys that change nothing. A static read
cannot see this. The second reading recovers part of it. The rest was not
classified pair by pair, so its causes are not proven.

A variable that a branch or a loop can leave with two values is unknown after
it. Before that change the reader claimed two more pairs, both on ingress-nginx.

## What the tests hold

`TestHelmValuesLinksAgreeWithRender` runs the reader and grades what it claims
now against what `helm template` rendered. On a hand-written chart it fails on
any extra or missed pair. On the pinned charts it asserts the two coverage bars
and the sample rules. It holds the share of claimed pairs that change the render
only as a regression floor for LP2-135. It fetches those charts, or reads them
from `FATHOM_LP46E_CORPUS`, and skips that part with `-short` or when the fetch
fails.

The oracle changes one leaf only. A read that needs two changes to show is
counted as wrong.
