# LH-5. Recorded parse errors and level claims

At `f915d8db7988e9438bf103b0107ac500d1fa10af` the support projection
reports 307 proven levels from 116 distinct dialect readings. The
[§14.2 parser threshold](../../../design/language-breadth.md#142-when-the-target-is-not-reachable)
requires a second check. The screen uses the sum of the subject file
counts as its denominator, as in `langbench.ExplainGap`. A file with
one or more parser errors counts once. The screen requires agreement
between the reported pooled and per-subject error counts.

| Pooled rate | Readings | Reported levels |
|---|---:|---:|
| At or below 5% | 37 | 109 |
| Above 5% | 9 | 26 |
| No pooled count | 70 | 172 |

Do not count any of these historical claims as a fresh pass. The nine
above the threshold need a review of the exact source set, grammar,
measurement method and governing decisions. Until then hold these
readings out of positive calibration examples. The last column is the
minimum reduction needed on that exact population with no new errors.

| Dialect | Files with errors | Files graded | Reduction needed |
|---|---:|---:|---:|
| bicep | 61 | 1,150 | 4 |
| c | 340 | 1,392 | 271 |
| cpp | 151 | 222 | 140 |
| css | 120 | 212 | 110 |
| jenkinsfile | 3 | 37 | 2 |
| luau | 135 | 553 | 108 |
| meson | 157 | 1,633 | 76 |
| powershell | 133 | 496 | 109 |
| sql | 6 | 31 | 5 |

The Bicep discrepancy is reproducible with the native tools alone.
`indexbench lang-next -near-miss -json` gives 0.05304, while
`indexbench lang-gap -id bicep` prints L3 of L3 and an L1 miss.
The two subjects contribute 8 of 768 and 53 of 382. A retry must
include both. The current lock identifies the installed grammar.
It cannot by itself identify the grammar used in that reading.

The pooled results for GLSL, Gradle and TypeScript meet the threshold
but each has an individual subject above it. Keep those subjects in
future comparisons. Missing counts need separate treatment. For
example, 57 missing readings are for document or native readers. Eight
use tags alone or together with a document reader, and five have no
matching shipped reader ID. Do not assume a parser applies to all 70.

## Reproduce

Follow the [inventory](lh-1.md) instructions. From the same clean revision
run the following with the harness and the private snapshot label.

```sh
python3 -BWerror -m unittest discover -s "$h" -p test_reading_health.py
python3 -B "$h/reading_health.py" "$label"
```

This diagnostic checks the snapshot, file digests, dialect identities,
subject counts and pooled arithmetic. It has no power to change a
reading, a plan row or a shipped level. The eight missing tag counts
and nine flagged readings remain open for native measurement.
