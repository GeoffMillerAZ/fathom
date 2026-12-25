# LP2-135: marks on Helm reads that the defaults turn off

## Result

Missed on one clause. No pair that changes the render is claimed only by marked
links. The two LP2-46e coverage clauses hold. The share of claimed unmarked pairs
that change the render is 0.641, against at least 0.80. The bar stays as set.

| Measure | Bar | Read |
|---|---:|---:|
| Claimed unmarked pairs that change | at least 0.80 | 0.641 (1172 of 1829) |
| Changing pairs claimed only by marked links | 0 | 0 |
| Native pairs claimed or unknown | at least 0.95 | 1.000 |
| Native pairs covered only by an unknown | at most 0.20 | 0.037 |

## Method

`calibration/oracles/lang-library/lp2-135` renders each chart in
`subjects.json` with `helm` v4.3.0 under the defaults and again with one declared
leaf changed to a value of the same type. A pair is a leaf and a template file.
It is claimed when the file links the leaf or a key above it. The subjects are
the five LP2-46e charts and cert-manager. cert-manager needs
`helm dependency build` first, or `helm template` refuses the chart. Its one
dependency is off by default. The five LP2-46e charts rendered the same pairs as
in `lp2-46e/record.json`, so this record holds only their counts. A full run takes about two minutes on one process.

## By chart

| Chart | Native | Unmarked pairs | Changing | Marked pairs |
|---|---:|---:|---:|---:|
| podinfo | 98 | 106 | 90 | 133 |
| metrics-server | 117 | 124 | 115 | 80 |
| ingress-nginx | 342 | 370 | 334 | 351 |
| traefik | 250 | 751 | 228 | 609 |
| prometheus-node-exporter | 104 | 116 | 104 | 120 |
| cert-manager | 306 | 362 | 301 | 62 |

## Why the share is below the bar

traefik holds 523 of the 657 unmarked pairs that change nothing. Without it the
share is 0.876. It stays in the sample. A chart there reads a parent key in a
condition, such as a map under `with`. That read is on, and the link claims
every leaf below it. A read in a `define` that is reached by `template`, a
computed `include` or a `tpl` over a default that holds template text also keeps
keys unmarked. The causes were not counted pair by pair.

## What the tests hold

`TestHelmGuardMarksAgreeWithRender` fails on any extra or wrong mark on a
hand-written chart. On the pinned charts it fails on a changing pair that only
marked links claim, on the two coverage clauses, and below a floor of 0.63 for
the share. The floor is not the bar.

The floors of `TestHelmValuesLinksAgreeWithRender` moved from 869 and 1189 of
2756 pairs to 871 and 1191 of 2760. A `with` whose subject is off now records the
subject as read, because a change to it turns the body on.

The oracle changes one leaf only. A mark that two changes together would show to
be wrong is not found. A user's own values can turn a marked read on.

A condition on a value that a `set`, `unset` or `merge` call may change is not
decided. Where the target of such a call cannot be followed to a path, no
condition of the chart is decided.
