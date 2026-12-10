# F113 LX-70b operator instrument, public preparation

This directory contains no held subject. It is an ignored public scratch
instrument pending Go controls and independent review. Do not use it on an H1
subject until the exact LX-70b candidate lands and the operator is released.
The current staged candidate binding is
`e809e46576f4e790125b8089b9061dfbfcf846ed` on HK-13
`05278ed19813b50dc51171db0eb6644ae9def7d7`. The old staged candidate
`eb0c56f036afa4f9ae43088b98d291e8d36efb08` remains only in the sealed
public Go control receipts. Both candidate patches have identical LX-70b
content; the new tree adds the seven HK-13 paths alone (stable patch ID
`52a7c95ab7bc03ad503a2268af9e6890e87aea93`).

## Fixed inputs

- F113-R5 pins: gopass v1.17.5 `f03c0d2fb69a28746c8ccb2199e9403e3753adc9`
  and sqlc v1.31.1 `a95e91d70ad9e1181253c333a1cfdd75ae4b95a5`.
  Only a failed pin or no provider permits ko v0.19.1
  `e388f65a1f036f19703b8aff13e1aa5521bc6988`.
- Provider: `pins.json` round4 rule. `pin_provider.py` inspects Git tree
  metadata only. It counts distinct package directories beneath each
  top-level directory, including the top-level directory, excluding
  `testdata`, `vendor`, dot/underscore names, nested modules and symlinks.
  Maximum count wins, lexical first on ties.
- Oracle: the five F113/Y5 platforms, tests loaded, file/provider package
  pairs graded only when the type checker loads them error-free. The exact
  name predicate is copied in `native_census_test.go` from the development
  oracle: `obj != nil && obj.Pkg() == imported.Types && obj.Parent() ==
  obj.Pkg().Scope()`. Blank imports have an empty name set.
- F111-R4: apply `f111-serial-overlay.apply.diff` only to the oracle test
  build. It differs from the reviewed `f111-serial-overlay.diff` only by
  removing the descriptive suffix in the `+++` path header;
  compile under `-race`. No production typed-loader change. Use the subject's
  pinned Go toolchain, cgo off, `GOWORK=off`, readonly/offline module mode after
  one module download, and serialized platform arms.
- T57-R3: build test adapters outside any checkout or with `-buildvcs=false`;
  record the actual GOWORK value and exact product/archive/tree/binary hashes.

## Required order after separate release

1. Fetch only the registered H1 pins. Verify each tag peels to its fixed
   commit. Use the fallback only on the specified pin/provider failure.
   Run `pin_provider.py` on the checked Git objects. It writes one exclusive,
   mode-0600 **pin/provider-only** JSON record. Commit that JSON in an
   isolated operator Git repository and seal its commit ID and SHA-256 before
   any product read. Do not put a subject root path in the committed JSON.
   Capture the selector's private stderr as fallback-cause evidence. A tag
   peeling to a different commit stops; it is not a fallback condition.
   After the single module download, verify each checkout still has the
   registered peeled commit at HEAD and a clean tracked index/worktree.
   Repeat both checks immediately before the product read. Stop on drift.
   Use `git -C <checkout> rev-parse HEAD` against the registered commit and
   require empty `git -C <checkout> status --porcelain --untracked-files=no`.
2. For each adapter build, use an independent isolated archive of exact
   `e809e46576f4e790125b8089b9061dfbfcf846ed`; verify archive commit,
   tree and SHA-256. For the oracle build, copy
   `development_oracle_reference.go` to
   `internal/fusion/lx70b_type_oracle_test.go` and `native_census_test.go`
   beside it. Overlay `typedload.go` with the exact F111 test-only diff.
   Build the oracle test binary with `go test -c -race -p=2 -buildvcs=false`.
   Save a build stamp with candidate commit, binary SHA-256, `race: true`,
   `f111_serial_overlay: true`, `buildvcs: false`, and `gowork: "off"`;
   `run_native.py` rejects any missing field.
   Check both lane Go ledgers and active invocations first. Do not start during
   a PAUSE-GO. Source the lane environment in each shell.
3. After one module download per subject, run the native-only census over
   Darwin arm64/amd64, Linux arm64/amd64 and Windows amd64, serially, with
   tests loaded. The census uses `loadTypedPackages` and stores per-variant
   native name sets before any product run. Receipt files are private mode
   0600. Report per-subject gradeable importing-pair counts, no raw names.
   `run_native.py` writes an exclusive manifest binding the exact ten arm
   receipt SHA-256 values, registration SHA-256 and oracle build-stamp SHA-256.
   Freeze its SHA-256 with the native preflight reading. Neither product nor
   grader may accept a missing or changed receipt.
   If pooled native supply is below 300, report an inconclusive preflight and
   stop before the product.
4. Build the exact product capture test with the two reviewed visibility
   diffs, `product_capture_test.go`, `-race`, `-p=2`, and `-buildvcs=false`.
   The test calls `needsRead` once per subject. `Needs` itself only forwards
   that same report, so the test obtains both public exposure and the exact
   import-decision denominator from one computation. The raw pair logic is
   copied from the development count, including its bounded-failure
   supplement. Test-only observer pairs and rows are kept separate from
   withheld public exposure. Create a one-shot marker before invocation.
   Save a product build stamp with candidate commit, binary SHA-256,
   `race: true`, `buildvcs: false`, and `gowork: "off"` before invoking
   `run_product.py`; the one-shot marker seals its binary, registration and
   frozen native manifest. The runner rehashes all ten native receipts before
   writing that marker or opening the product.
   Preserve the sole private product receipt and actual exit. No retry.
5. `grade.py` joins only admitted (`qualified` or `side-effect`) product
   file/package pairs to the frozen native variants. Every usable arm and
   variant must have the same name set. Unloaded or refused pairs never count
   as agreements. It checks product package totals, withholds published
   names under an unproven verdict, requires published rows to equal observed
   rows under an ordinary verdict, writes private cases for divergences,
   and emits only aggregate counts. Zero differences over at least 300
   distinct graded admitted pairs reads PASS. Below 300 reads INCONCLUSIVE;
   one difference reads MISS. Report raw/admitted shares per subject, with no
   admission floor. Relay no per-file names or paths.

## Controls before H1 access

`python3.13 -m unittest discover -s . -p test_public_controls.py` passes
the metadata selector's positive/tie/null cases and the grader's positive,
blank, refused, unresolved, changed-name, missing-truth and withheld-public
controls, including one-byte native receipt mutation and omitted published
row. Focused public Go controls ran on isolated exact staged `eb0c56f` with
the F111 overlay, `-race -p=1 -buildvcs=false`, and two synthetic fixtures.
The holdout build still requires the exact landed candidate and separate
release. Compile against an isolated exact candidate and run against
`fixtures/positive` and `fixtures/refused`, covering named, blank, dot,
shadowed-alias and unresolved-provider imports. Verify the native census
records only loaded pairs and the product raw denominator includes the
unresolved pair. Check F111 overlay application and `-race` exits before
declaring this instrument ready for the holdout.

## Source lineage

The development count oracle and F111 overlay came from the reviewed
`god-LX-70b-count-proof.tar.gz`; the product visibility diffs came from the
reviewed `god-LX-70b-r1-proof.tar.gz`. The existing development product test
requires `registered-receipts` from `needsRead`, so it is deliberately not
used as a native-only preflight or one-shot holdout driver.
