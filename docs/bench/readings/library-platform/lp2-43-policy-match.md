# LP2-43 policy match targets

LP2-43 verdict: PASS

Every Kyverno rule and Gatekeeper constraint with no `match.computed` agrees
with its engine on the kinds, namespaces and names matched. A computed one
reads unknown and is not graded.

| | Gatekeeper | Kyverno |
|---|---|---|
| policy documents | 95 | 853 |
| rules or constraints | 95 | 951 |
| graded | 91 | 301 |
| agree | 91 (1.000) | 301 (1.000) |
| computed (unknown) | 4 (4.2%) | 650 (68.3%) |

Computed reasons, one rule may have several. Gatekeeper: exclude 3,
unrestricted 1. Kyverno: autogen 458, condition 235, alternatives 61, selector
42, exclude 30, wildcard 16, subject 2.

What the pass rests on:

- Graded rules that write namespaces: Gatekeeper 6, Kyverno 2. Names: Kyverno 9.
  Kinds and resources carry most of the proof.
- 24 Kyverno rules match nothing here and agree vacuously. Each targets a
  subresource, or only DELETE or UPDATE. A subresource request cannot be asked
  offline.

## Engines and corpus

- Gatekeeper v3.24.0, `pkg/mutation/match.Matches` on each `spec.match`.
- Kyverno CLI v1.19.2 (v1.20.0 no longer runs `kyverno.io` policies).
- open-policy-agent/gatekeeper-library `ed70ef090927582c0814f568587f55d1ab2a1a53`.
- kyverno/policies `4422f7115d3a5284dd94bbdabcdcc2a75b73a7ce` (release-1.18) and
  `825e0e376350176a741a346699a35e54505a9c9e` (main). Identical documents count
  once. Dot folders hold test fragments and are skipped. No sampling.

The full run took 8 minutes with 3 processes.

## Method

The grader is `calibration/oracles/lang-library/lp2-43`. The objects are every
kind the corpus names, each also in a group no policy names, one kind never
named, the groups and versions the graded policy writes, two namespaces and two
names, plus the namespaces and names its facts write. Objects are CREATE
requests with no labels.

The CLI reports only rules that judged a resource, so each Kyverno policy is
graded as a probe: the same `match` with a body that always denies. A cleanup
policy and the other CEL kinds are probed as their validating counterpart.

Gatekeeper's `namespaces` does not restrict cluster-scoped objects, and the
facts are read the same way here.

The grader was corrected while the first grade ran: batches that hold one object
a resource and name, one report a resource for namespaced policies, and objects
no cluster could hold (a dot in a kind name, a namespace on a built-in
cluster-scoped kind). A later review changed the extractor for a namespaced
policy with an empty `any` or `all`. The full grade was run again with the same
counts.

## Not proven

- A `Namespaced*` CEL policy. The CLI (v1.19.2 and v1.20.0) applies a
  `NamespacedValidatingPolicy` of one namespace to resources of another, so it
  disagrees with the facts, which bound it to its namespace. The corpus holds
  none, and `TestKyvernoNamespacedMatchFacts` pins the bound.
- A namespaced `Policy` is proven on a hand-written fixture only.

`TestMatchTargetsAgreeWithEngines` replays recorded answers on the fixtures
offline.
