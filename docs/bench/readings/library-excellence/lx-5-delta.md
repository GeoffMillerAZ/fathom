LX-5a verdict: MISS

F26 stops the line-based delta trial after five rounds. LX-5a remains open for a rebuild on
LX-54 exact syntax node fingerprints. The document-scope alternative is superseded by LX-42's
file-level view.

The fifth trial reproduced the pinned 200-commit Go history over 1,027 revisions. The grader
counted 4,836 entries, 5,470 hunk-intersecting occurrences credited to entries and 3,311 to
residuals. The registered stream digest is
`1482c5f194a04a64769fc4277ad916a46bdd1d35379b1df4ce64737bdb160962`.
This reports the trial's line-based instrument outcomes.

The independent Go control edits a blank import on the same line as a function. Native Go AST
returns identical bytes for the function node on both sides. Delta reports that function changed,
and the line-based grader credits it. A second control reads a C++ file and a C file distinctly,
then delta classifies both as C and emits a changed C identity. These are exact-claim failures even
though the pinned history count stream reproduces.

The rebuild uses the exact dialect, kind, name, known owner and occurrence index. An identity
present only on one side of a same-dialect comparison is added or removed. A matched identity
changes when its two fingerprints differ. A missing needed fingerprint contributes a counted
residual. A dialect mismatch emits only a counted document residual. The grader will compare
against native node spans on the same pinned history in both directions. LX-5b's measured candidate work
follows LX-43.
