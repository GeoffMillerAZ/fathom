LP2-135 verdict: MISS

# LP2-135: marks on Helm reads that the defaults turn off

## Result

Missed on one clause, for the second time. The share of claimed unmarked pairs
that change the render is under 0.80. The bar stays as set. No pair that changes
the render is claimed only by marked links. The two LP2-46e coverage clauses
hold.

| Charts that render | Share that changes | Pairs | Coverage | Unknown only |
|---|---:|---:|---:|---:|
| The first six | 0.714 | 1172 of 1641 | 1.000 | 0.037 |
| The two added | 0.581 | 182 of 313 | 1.000 | 0.101 |
| All eight | 0.693 | 1354 of 1954 | 1.000 | 0.046 |
| Bar | at least 0.80 | | at least 0.95 | at most 0.20 |

The first reading had 0.641 on the first six (1172 of 1829).

## What changed since the first reading

A `range` over a default that is empty now turns its body off, and a `range` over
a default that is not empty turns its `else` off. This removed 188 unmarked
pairs that change nothing, 179 of them in traefik and 9 in ingress-nginx. In
traefik it also lifted what had kept each read of `templates/deployment.yaml`
unmarked.

A named template that is called only behind a guard needed no new rule. The call
is already walked as off.

A second rule was tried and dropped. It let `tpl` of a default without template
text leave other reads marked. The record was equal with and without it.

## Pairs that change nothing, by cause

A pair is claimed through the leaf itself or through a key above it. A read is
undecided when each of its live sites sits under a condition that the defaults
do not settle. An unread pair has no live site, but a body that was not followed
may reach its key.

| Cause | First six | Two added | All |
|---|---:|---:|---:|
| A key above the leaf, read where the defaults leave it on | 235 | 0 | 235 |
| The leaf itself, under an undecided condition | 105 | 88 | 193 |
| The leaf itself, read where the defaults leave it on | 91 | 23 | 114 |
| A key above the leaf, under an undecided condition | 38 | 9 | 47 |
| A key above the leaf, unread | 0 | 7 | 7 |
| The leaf itself, unread | 0 | 4 | 4 |
| All | 469 | 131 | 600 |

The largest cause is not a guard. A template reads a map in a condition or a
helper, such as `if .Values.metrics.prometheus`, and the link claims every leaf
below it. That read is on, so no mark can remove the pair. traefik holds 233 of
these 235. Without traefik the share of all charts would be 0.815. It stays in
the sample.

An undecided condition here is one that uses a variable, a template's output or
a function outside the list of the row. Evaluating those is outside what the
row allows.

## Charts

| Chart | Set | Native | Unmarked pairs | Changing | Marked pairs |
|---|---|---:|---:|---:|---:|
| podinfo | first | 98 | 106 | 90 | 133 |
| metrics-server | first | 117 | 124 | 115 | 80 |
| ingress-nginx | first | 342 | 361 | 334 | 360 |
| traefik | first | 250 | 572 | 228 | 788 |
| prometheus-node-exporter | first | 104 | 116 | 104 | 120 |
| cert-manager | first | 306 | 362 | 301 | 62 |
| coredns | added | 104 | 204 | 96 | 0 |
| fluent-bit | added | 98 | 109 | 86 | 117 |
| external-dns | added | | | | |

The first six are development data. `external-dns` and `coredns` were chosen
before any run of this round. `helm template` refuses `external-dns` under its
defaults, so it has no pair. `fluent-bit` was chosen in its place before any run
on it. The totals of `coredns` were read once before the `range` rule was
written. The rule came from the traefik list, and no pair of an added chart was
read to shape it. The causes above were counted on all charts after the rule was
fixed.

## Method

`calibration/oracles/lang-library/lp2-135` renders each chart in
`subjects.json` with `helm` v4.3.0 under the defaults and again with one declared
leaf changed to a value of the same type. A pair is a leaf and a template file.
It is claimed when the file links the leaf or a key above it. cert-manager needs
`helm dependency build` first, or `helm template` refuses the chart. Its one
dependency is off by default. The five LP2-46e charts rendered the same pairs as
in `lp2-46e/record.json`, so this record holds only their counts. A full run
takes under two minutes on one process.

The counts by cause came from a temporary trace of the conditions above each
read. The trace is not in the tree.

## What the tests hold

`TestHelmGuardMarksAgreeWithRender` fails on any extra or wrong mark on a
hand-written chart. On the pinned charts it fails on a changing pair that only
marked links claim, on the two coverage clauses, and below a floor of 0.68 for
the share. The floor is not the bar.

The oracle changes one leaf only. A mark that two changes together would show to
be wrong is not found. A user's own values can turn a marked read on.

A condition on a value that a `set`, `unset` or `merge` call may change is not
decided. Where the target of such a call cannot be followed to a path, no
condition of the chart is decided.
