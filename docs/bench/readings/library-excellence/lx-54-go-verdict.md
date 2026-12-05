LX-54a verdict: PASS

# LX-54a Go exact-node fingerprints

T38 scopes this completion to the Go exact-node fingerprint. LX-54
remains the open breadth closer. The
[original development reading](lx-54-fingerprints.md) records passing
B1, B3–B6, B8 and B9, and the original B2 and B7 misses. That reading
is historical. The separately registered replays supply the later
B2 and B7 results, and the second T35 holdout passed independently
under F83.

| Evidence | Result |
| --- | --- |
| [B2 development reformat](lx-54-b2.md) | 17,099/17,099 reformatted symbol spans across 1,391 files retained equal values. Minimum 300. |
| [B7 development position](lx-54-b7.md) | 1,308/1,308 equal-byte pairs at different positions retained equal values. Minimum 30. |
| [T35 second Go holdout](lx-54-go-holdout2.md) | B2 11,118/11,118, B3 1,000/1,000, B5 616/616 and B6 300/300. All four bars passed. |
| [First holdout](lx-54-go-holdout.md) | Historical B2 FAIL, B3 and B5 PASS, B6 INCONCLUSIVE. T35 kept that reading as run. |

The [Go capability evidence](lx-1-evidence.json) already records this
admission. Other dialects need their own readings. LX-54b's
[context and file-delta reading](lx-54-context.md) proves the
authored-context follow-up across 1,027 Go file revisions.
