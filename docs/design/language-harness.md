# Language and tool coverage harness

A repository workflow under ADR-121 LV-D1, D9, D10 and D15. No scheduler,
provider, tool invocation or persistence enters the library. I54 and I62
reserve support for measured evidence. See the [baseline](../assessments/2027-01-01-language-harness.md)
and [work order](../plans/language-harness.md).

## Pass 1. Count what users can rely on

Keep the existing support projection, dialect registry, cohort tables, fact
and view matrix and per-tool readings. Join by explicit identifiers. Preserve
unknown joins and absent tables. Never multiply language facts by every
version or infer a fact from a level. Track cross-cutting surfaces outside
the fourteen facts separately. Reuse cell-next for band work and the existing
graders where applicable. A copied cell list would lose late registrations.

## Pass 2. Choose the smallest reliable worker

Prefer native replay. Keep a private, single-writer journal for assignment,
attempt, base, scope, evidence, review, reconciliation and resource use.
Isolate concurrent checkouts with bounded leases. A conflict, expired lease,
missing proof, stale review or ambiguous provider identity holds acceptance.
Start with one lane. Increase only when verified throughput improves with
no regression, saturation or quota breach. Use Kit policy and receipts before
any provider call. Subscription and API permissions are distinct. No fallback
between them. An unavailable selector or effort blocks its route.

## Pass 3. Challenge integration

A green command with zero matching tests, a review of superseded bytes,
an omitted dialect, a failed judge and an interrupted publication must all
fail to advance the verified count. Recheck the combined tree before push.
Do not infer independence from a second conversation on the same model.
Compare enrolled and unseen cases separately. Reopen on any false support
claim or disagreement with a native oracle.

## Decision models

None applies to proof. The deterministic default is native evidence with
provider none. Optional workers can propose changes only. Compare first-pass
rate, accepted cells per hour and per token, rejects and regressions within
each class before changing routing.
