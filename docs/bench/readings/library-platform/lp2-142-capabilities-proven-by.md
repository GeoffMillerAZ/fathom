LP2-142 verdict: PASS

# LP2-142: capability cells proven by committed readings

TestCapabilitiesProvenByCommittedReadings pins these states and fails when a
cited reading or test is gone. No new corpus was run.

## States

| Dialect | `span` | `at`, `window` | `delta` | `occurrences` |
| --- | --- | --- | --- | --- |
| cue | proven | proven | partial | proven |
| markdown | proven | proven | proven, unchanged | unmeasured, unchanged |
| html | proven | proven | unmeasured | unmeasured |

No other cell moved, compared over every dialect of `fathom-lang capabilities`
before and after.

## Proof

| Cell | Committed reading | Count |
| --- | --- | ---: |
| CUE `span` | `docs/bench/readings/lang/cue.json` | 22020 of 22020 |
| Markdown `span` | `docs/bench/readings/library-excellence/lx-74a-markdown-sections.md` | 11144 of 11144 |
| HTML `span` | `docs/bench/readings/lang/html.json` | 353 of 353 |
| CUE `occurrences` | `docs/bench/readings/library-platform/lp2-106-cue-occurrences.md` | 30 of 30 |
| CUE `delta` | `docs/bench/readings/library-platform/lp2-105-cue-delta.md` | 82 entries, 38 edits |

## Also changed

HTML symbols now take byte fingerprints, because HTML is L3 with `span` proven
and no structural fingerprint.
