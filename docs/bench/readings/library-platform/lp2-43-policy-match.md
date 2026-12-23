# LP2-43 policy match targets

LP2-43 verdict: UNMEASURED

Neither kyverno nor gator is installed where this was written, and no recorded
resolution from either engine exists. No corpus is pinned and no agreement
figure was computed.

The declarations are proven only by hand-written cases in
`internal/extractor/matchfacts_test.go`.

To grade: pin a public corpus at fixed commits, record each engine's own
resolution, and compare it with the `match.*` facts. A target under
`match.computed` reads unknown.
