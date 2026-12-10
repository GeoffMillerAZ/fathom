# LX-54d Python delta holdout

LX-54d holdout verdict: PASS

The 2026-12-06 independent campaign ran once on exact product
commit `e6f4967820c5defef53fa924993827fe2c2abd08` with a clean
embedded VCS stamp. The grader exited 1 and recorded 16,541
issues with one private case per issue. The Python delta capability is proven
after the T65 reconciliation and T66 regrade. The [native development replay](lx-54d-python-delta.md)
and this independent holdout both pass.

## Native preflight and held comparison

The spent subjects are `celery/celery` at release `v5.7.0`
(`6fcdbf904d410749ad7676d8ff6b1b25d6e19675`) and
`paramiko/paramiko` at tag `5.1.0`
(`0e9ccb91e0f9a68f2587233d523ad7fe46e730fe`). The fallback
was unused. The native-only preflight examined the registered
first-parent history at each pin and passed all ten supply flags.
The fixed seed 54 produced 20 targets in each of four edit modes.

| Bar | Observed aggregate | Counted disagreements |
| --- | --- | --- |
| B1 entry truth | 2,404 changed, 1,944 added and 231 removed in the native history. Changed by shape was 79 assignments, 934 classes, 158 functions and 1,233 methods. | 213 missing entries. |
| B2 regions | 368 historical and 204 seeded context-only changes against a floor of 30. | Zero wrong-region issues. The missing entries leave entry coverage incomplete. |
| B3 population | 180,946 admitted native side occurrences, zero withheld, 1,181 non-refused historical revisions and 80 seed pairs graded. | 11,640 missing admitted spans. |
| B4 repeats | Expected 5,210 before and 5,378 after repeat residual occurrences. The product observed 4,403 before and 4,525 after. | 24 revision-level residual mismatches. |
| B8 coverage | The grader checked equal pairs and the native occurrence partition. | 4,589 invalid equal pairs and 75 partition mismatches. |
| H4 exclusions | Zero native refusals, refused sides and product entries on excluded revisions. Zero predicted skips and skip mismatches. | Refusal-rate ceiling met. |

The five issue classes sum to 16,541. The false-entry, wrong-kind,
wrong-span and wrong-region classes each recorded zero.

The T60 diagnosis reproduced all five totals in 36 revisions across
10 files. A valid backslash continuation before a string withheld all
fingerprints on affected file sides. The delta view then withheld the
entire comparison under its unusable-side rule. Separately, the native
witness omitted module assignments inside control flow that the view
counts as repeat occurrences. Those assignments count only toward
repeat detection. The earlier T47 fingerprint PASS and this delta
FAIL stand.

## Custody

| Evidence | SHA-256 |
| --- | --- |
| Product grader executable | `2ba93beb658a80836bcc145c8e4b9183943b172d3596f990cd5822c924022cb9` |
| Graded instrument aggregate | `8e45f87917aa37ff5ebfb9ca8d35ec2534c5e6babd96395be4a2e6f26195cc63` |
| Pinned grammar adapter executable | `7f9a0f32307e9027f7db8875d39b6db08c7041e0c27cf4edd4ed1fd03102f8a7` |
| CPython 3.13.16 executable | `c2d16fe8332897836229aff307d1d9cb32432d405fa889f342ffe1830b1608c5` |
| Seeded plan receipt | `2a6e9b7f08bf935657f18f9f20ac987b42a213a4fd0d876108657c007c79b63d` |
| Frozen native plan | `698dd2e3069097c049bfa9de0070ce45cc3d723c13391d8aeef9e67b7c8f3032` |
| Frozen witnesses | `abc1c95d4e2c43147755d847ffb1746dc688518638600b9fcd49b1d92ebb7ced` |
| Native floor-only receipt | `51829884f1a6dfd8f1a8db43e9e14fd63476ec07a30b71e837c342c30e7ae319` |
| Aggregate grader stdout | `f55a5bf86accc5ef9a7b5a1e04d5dad503fcfc6852cf260c12398c0e249549fc` |
| Private case file | `9922377f3b7cc633320d6aa7bd7c2f24841dd2ccde709954441a5923c2a16a04` |

The held record contains aggregate observations. The source stream,
witnesses and case details are kept in independent custody.

## T65 second campaign and census reconciliation

The second combined Python campaign ran once on `7f7624834`. Every
registered fingerprint and delta bar recorded zero issues. The fingerprint
census remains recorded as failed closed at 496 of 513 events. T65's
single reconciliation found exactly 17 required zero-byte sources without
events, matching the 17 missing source keys; there were no extra or
duplicate events. The delta census was complete at 2,800 of 2,800 events.
F121 accepted both sets of bars as PASS after this census reconciliation.
The first campaign's failed-closed census remains in its dated section above; it was held without a verdict until the T65 reconciliation.

## Reproducible instrument

The graded source is committed at `fef757a5e16241af1954577aee0c38c97591d862`. The [source
manifest](../../../../calibration/oracles/lang-library/lx54d-holdout/instrument-sources.sha256) has SHA-256
`f31bfa3f892dc7ad3e0ddbcdcd021dcf670d690a003be05a952ea45f799633df` and binds all 15
tracked sources to the public operator inventory.

| Relayed receipt | SHA-256 |
| --- | --- |
| Native preflight | `66480b5341327e22b219fd2987df1c0bdd4ba4261936b9eee7394ef51e1b5fe9` |
| Holdout aggregate | `b26b7490c5d3eaf8464ce125cc5a865613f98635891aba12aedd2df36b74bc77` |
