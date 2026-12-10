# LX-74b CUE fields holdout instrument

These are the public sources the independent operator used for the
LX-74b holdout. They keep the operator's bytes and layout. The two
sibling directories must stay side by side, because the product
grader in `f122-a2-product-public/campaign.py` imports the native
continuation from `../f122-a2-public/t71-continuation`. The two
relative links in `f122-a2-public/t71-continuation/seed/` are part
of the instrument.

- `f122-a2-public/` holds the native capture, lexer, spans, floors
  and seed sources of the first preflight.
- `f122-a2-public/t71-retention/` is the T73 retention correction.
  Its `native_preflight.py` keeps, for each selected slot, the
  formatter exit, a bounded diagnostic class and the diagnostic
  digest and size. `T71-RETENTION.diff` is its exact diff from the
  first preflight. `test_retention.py` is the synthetic control.
- `f122-a2-public/t71-continuation/` is the T71 native continuation
  and the corrected near-miss verifier.
- `f122-a2-product-public/` holds the one-shot SDK adapter, the
  product grader and the build binding.

`f122-a2-product-public/product_adapter.go` is `package main` inside
this module, so `go build ./...` and `go vet ./...` compile it against
the current `pkg/lang` and `pkg/lang/cue`. The holdout built it from
LAND-170, as its README says, and its bytes are pinned by digest. A
later API change that breaks its compile must move it out of the build
without editing it, not rewrite it.

`instrument-sources.sha256` binds every tracked source to the
operator's public handoff. The pinned CUE v0.16.1 executable and the
native language server client are not tracked.
`runtime-artifacts.sha256` pins them. The synthetic smoke and floor
receipts stay out of the tree. The holdout reading records their
digests.

Run the public controls from a scratch copy of this directory, with
CPython 3.13 and `-B`. `test_preflight.py` also exercises the pinned
formatter when it is placed at `f122-a2-runtime/cue-v0.16.1` beside
the two source directories.

```sh
(cd f122-a2-public && python3.13 -B test_preflight.py)
(cd f122-a2-public/t71-retention && python3.13 -B test_retention.py)
(cd f122-a2-public/t71-continuation && python3.13 -B test_t71_continuation.py)
(cd f122-a2-product-public && python3.13 -B -m unittest discover -s . -p test_campaign.py -v)
```

Held inputs, receipts, request and result streams and private cases
stay in independent custody.
