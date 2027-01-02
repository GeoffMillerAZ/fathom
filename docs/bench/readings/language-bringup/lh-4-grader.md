# LH-4. What makes a cell grade conclusive?

## Reproduction at 108bdd74a

A ten-cell calibration from the first two bands gave eight partial states,
one unmeasured state and one unresolved state. The last was TypeScript
`span`. Its `range_counts` reading supplies the state, but the grader
looked in the table only for citations under the level directory. Of
39 entries without an explicit state, 16 outside that directory had
both a measured proof and a named test. This is a gap in replay.
Recovering a test does not add a new capability.

## Acceptance

Reuse the generator and byte comparison from
`TestCapabilitiesTableMatchesEvidence`. A stale table, invalid input or
conflicting state stops a reading-based grade before it can launch a test.
A proven entry still needs its named tests. The sole comparison that
can stand alone is a typed span reading under the level directory.
For that case the report names the oracle comparison. A citation to
another document never substitutes for a run.

`lang-loop -cell` selects the primary reading from the evidence entry,
including a historical baseline when that is the citation. It refuses
write and replay modes. The measurement must cover the same clean
checkouts on both sides of the run. Compare raw subject counts, their
sum, tool identities and the complete stage log. A merged tool list
cannot prove that a tool ran on each subject. Until the evidence names a
smaller set for a specific subject, require every cited tool that ran.
A recorded absence of a ctags parser is allowed only when the queue
does not require ctags and another oracle ran.

A changed denominator means the samples cannot be compared. A decline
in matched end lines on the same sample is a miss even when a rounded
metric or overall grade hides it. The ordinary language loop retains
its existing regression rule.

## Controls

`TestGradeCellMeasuredState` checks valid, partial, stale, missing and
mismatched readings. `TestGradeCellLevelScope` invokes both command
handlers with a substituted measurement. The original grader accepted
99 of 100 spans, a smaller denominator, the wrong checkout, no oracle,
a skip beyond the summary limit and a legacy summary with no fresh
fact evidence. These controls exercise the comparison contract.
They do not establish new language results. The Dockerfile corpus
remains a separate dependency when the fixture test runs alone.
