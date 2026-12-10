# LX-70b A3 widened cohort: public readiness instrument

Status: public synthetic preparation only. No H1 checkout, private receipt,
product read, or Go process was used in preparing this directory. F113-R5–R7,
F118-R1–R6, F121-R5 and F126-R6 govern any later operator campaign.

## Frozen science and cohort

- The original public LX-70b instrument is pinned by
  `lx70b-holdout-public/PUBLIC-SOURCES.sha256` SHA-256
  `10b69a3f03bba5446f57437eef60b6808541f6cf8ffa2e8d6e59f95916890935`.
  `campaign_a3.py` checks every listed byte before acting. The original
  `grade.py` and native Go source are untouched.
- The prior native-only preflight remains 65 gopass plus 4 sqlc gradeable
  pairs. Its registration SHA-256 is
  `7b2b2bf804629ad95a034e540b140b452cb9a3bee5567f9e931059353fa2233e`,
  committed as `a6b595ba8c5e375df7b60a645284530fdc9c864b`;
  its ten-arm manifest SHA-256 is
  `1392f3463160abcf1efcbab833eb49f4f6af9002bcfaa3ec3c051a2d6fc78bbd`.
  These ten arms are rehashed and reused, never rerun.
- `pin_new.py` selects only syft `v1.57.2` and kwok `v0.8.0` under the
  original LX-67 provider predicate. The sole ko fallback applies to one
  failed pin resolution or no-provider result; a tag mismatch is fatal.
  The cause is included in the new private registration and that registration
  is committed before product exposure.
- `native_new.py` runs only the ten new arms. It requires the exact historical
  F111 serialized race oracle binary SHA-256
  `32dd1f20c074c6ef0612bb97b1f07075e7fb74ce9bc07fa0d75419b36787e8fb`
  and the build-stamp hash sealed in the prior native manifest. HK-18 changes
  only the product build. An incomplete new arm has no automatic replay.
- The fixed pooled native floor is 300 gradeable importing pairs. Under 300,
  `preflight` reports inconclusive and `prepare` refuses product. Admission
  per subject is reported without an admission floor. Four subjects share
  one product binary process and one grade invocation.

## Cache proof and custody

`cache-prove` queries the exact subject Go binary from each checkout, for
each of the five platforms, with native GOOS/GOARCH/CGO/GOFLAGS and cache
overrides. It resolves GOMODCACHE, GOCACHE and every GOPATH component and
rejects any resolved path inside any of the four checkouts. The receipt
contains the raw `go env` values, resolved paths, toolchain digests and roots.
`native_new.py` checks the proof before its first arm and rechecks each arm's
effective values immediately before dispatch. It binds proof SHA-256 into
`A3-NEW-NATIVE-PROVENANCE.json` beside its own ten-arm manifest. The
coordinator rehashes that sidecar and both manifests before product.

The old ten arms predate F121-R5. Their exact native receipts and source
attestation remain valid historical evidence, but no cache location proof is
claimed retroactively. Current cache proof covers all four checkouts before
new arms and before product. If the architect requires a retrospective cache
claim for the old arms, this instrument must stop for a ruling rather than
repeat them.

Private custody root and every artifact must be mode 0700/0600. The public
instrument writes no private data until the separate release. `prepare`
binds both committed registration bytes, both full native manifest populations,
the new native/cache sidecar, exact public grader, product source archive,
product overlay, build stamp and binary into `A3-PLAN.json`. `run` rechecks
them, creates one exclusive marker, then starts one product test binary whose
four-subject Go test is the original with only the two-subject guard changed.
`grade` refuses a stale result or a second grade, calls the original pure
two-subject comparison on each partition, and applies the unchanged pooled
300/zero-difference rule once. Private case rows and a conserving issue
ledger stay in custody.

### Native-only release checklist

1. Wait for F126-R6: HK-18 amended head published on main, independent cold
   review, and separate native-only GO. Do not rerun either historical arm.
2. Resolve only the two registered new pins. Select providers through
   `pin_new.py`. Record any sole fallback cause and commit the new
   `registration.json` before native. Keep the old committed registration
   exactly as sealed. Write private `A3-REGISTRATION-COMMITS.json` with
   `old` and `new` objects, each `{repo,commit,blob_path}`; `blob_path` is
   `registration.json`, and the old commit is fixed above.
3. Verify new checked-out HEADs, clean tracked trees, and one module download
   per new subject. Place both roots and subject GOROOT paths in private
   `roots.json`. Set `umask 077`, custody mode 0700, and source the lane
   environment for each shell. Run `campaign_a3.py cache-prove` on all four
   roots. Retain its 0600 proof. No native arm starts if one cache path
   resolves under any checkout.
4. Verify old `native-manifest.json` SHA and every old arm with the original
   `verify_native`; compare the original oracle build-stamp SHA inside that
   manifest and exact binary SHA above. Run `native_new.py` only for the two
   new subjects. It verifies committed metadata and cache proof before an
   arm, checks the Go lane, and freezes ten new arm hashes plus a cache/source
   provenance sidecar. Completed arms are reused only with exact job/receipt
   parity; partial arms stop. Preserve any failure receipt.
5. Run `campaign_a3.py preflight` over both manifests. It reports the four
   per-subject counts and pooled supply. Under 300, stop as INCONCLUSIVE.
   A result of at least 300 permits separate review of the exact landed
   product source archive, four-subject overlay and binary stamp. Only then
   run `prepare`, `run`, `grade` in that order. `prepare` stores an exclusive
   0600 plan; `run` rechecks source, registrations, cache proof and all native
   receipts, then creates the exclusive marker before the sole product
   process. Offline `grade` requires marker binary SHA equal to the plan and
   marker SHA equal to the product exit receipt. Never replay after marker.

The CLI arguments are described by `python3.13 campaign_a3.py <command> -h`
and `python3.13 native_new.py -h`. Those help invocations read no subjects
and invoke no Go. Exact release paths and SHA values must be provided after
the separate cold review; this public preparation supplies no H1 location.

## Release inputs still required

HK-18 must be on public main with an exact commit/tree/source archive and
typedload source digest. A separately reviewed `release.json` must bind those
values and SHA-256 of `product_capture_a3_test.go`; the product stamp must
record the same values, race enabled, `buildvcs=false`, `gowork=off`,
`hk18_on_main=true`, and `f111_serial_overlay=false`. Build provenance must be
independently attested against the exact archive. No synthetic control can
prove the future product binary or the private old oracle binary. The old
oracle build stamp must match the sealed old manifest before a new arm starts.

Public controls:

```sh
python3.13 -m unittest discover -s workspace/tmp/f126-a3-public -p 'test_*.py' -v
```

The controls exercise pooled grading of two individually short partitions,
missing/extra/duplicate subjects, name-set mismatch and issue conservation,
old manifest mutation, fallback cause and tag mismatch, cache paths and
effective per-arm environment, historical F111 oracle binding, and exclusive
marker before a single synthetic process call. They invoke no Go or product.
