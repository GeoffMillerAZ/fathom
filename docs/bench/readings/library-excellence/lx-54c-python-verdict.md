LX-54c verdict: PASS

# LX-54c Python exact-node fingerprints

T47 proves exact-node body, signature and authored context fingerprints
for Python functions, methods, classes and direct module assignments.
The [T43/T43a development reading](lx-54c-python-fingerprints.md)
records the original bars, including 51,368 equal-stream changed spans
in B2, 1,606 shifted pairs in B7 and measured eligibility of
51,495 of 73,449 emitted symbols. LX-54 remains the open breadth row.

## Independent T45 holdout

The operator ran one reader campaign on exact ACK-151 commit
`03cc52b10c8ec0630203ee37b69e6fe2ec8b59a8`. The two fixed subjects
contributed 1,795 regular tracked Python files. Native admitted 1,793
files and witnessed 77,770 eligible nodes. Two original syntax refusals
and one B3 transformed syntax refusal were counted. Ruff refusals and
identity residuals were both zero. The campaign exclusion bound was
855 of 78,510 eligible symbols (1.089%), under the 2% limit.

| Bar | Functions | Methods | Classes | Assignments | Total |
| --- | ---: | ---: | ---: | ---: | ---: |
| B2 equal native streams, changed spans | 8,436 | 49,034 | 13,793 | 4,020 | 75,283 |
| B3 matched edits | 80 | 80 | 80 | 80 | 320 |
| B5 matched shifts | 55 | 55 | 55 | 55 | 220 |
| B6 matched comment edits | 80 | 80 | 80 | 80 | 320 |
| B8 native exact spans | 8,602 | 50,486 | 14,639 | 4,043 | 77,770 |

B2 also graded 2,487 changed-stream pairs. All 233,310 regional
comparisons agreed, including 230,815 equal and 2,495 unequal expected
comparisons. B3 agreed on 640 equal and 320 unequal comparisons. B5
agreed on all 660 equal comparisons and B6 on all 960. B8 matched all
77,770 exact product spans with zero missing and zero extra. All five
bars and every applicable shape floor passed.

The first native-only dry invocation used the transferred r1 harness.
The operator quarantined that receipt. The native-only r2 invocation
reused the original sealed pins, tools and seed and passed with zero
stdout and stderr. The one reader campaign used the ACKed r2 instrument
and this exact dry receipt. Each phase exited zero. The native emit
accounting for each bar matched the sealed dry. The operator retains held identities
and raw evidence.

| Evidence | SHA-256 |
| --- | --- |
| Foreman aggregate | `48a1f354da5066b2be3ce07520ecc0eed48584f3a91922f6361425a9fb650910` |
| Aggregate receipt | `9486d275a5c91be6139a3b208eb379dfc70118dbdad9524d985a1574d5f8061b` |
| Sealed pin manifest | `8fe7828ee5a3d4ff508c3bd9b5a57e8f9f726350a84eef9c1f2d2d88cc294815` |
| Native r2 instrument | `6050c7ceb250ccb44cec026964b1dc36b3289d4a2871f939fba9b98c64b50809` |
| Native-only r2 dry receipt | `deb04700c99a132f9446292e8744fdcae1ee4ae9ed3868153720027f4c409fe4` |
| Tracked grader source | `7cb59a99970eb81b9b30142365e4ec2eafc5f2d5bbd823cc2dfc055f318fc1a9` |
| Grader binary | `181019bae908aa5a4a28ee9faba022c1d49a12a6316b23fc0ecc6c8ea9b33c7b` |
| B2 native emit receipt | `9f1dbd2e12c4d62c274b7001d84f4f4b3ee178d39c5b4899f4ad49145427fcd7` |
| B3 native emit receipt | `544171b4a3704cd3d0b4b6834184585e863131c94c0c78a1bd5e72369a6a91b8` |
| B5 native emit receipt | `1eda84515885ddabc3aca16139650f822e479417a7bc6e24230fe203781c185d` |
| B6 native emit receipt | `c0f23656b315f6ce5029d4c40f6aa1964a358a4fd41cfc8ec7c7e13e7b633f07` |
| B8 native emit receipt | `c07ec40b3e7089d21d4f72420e0a0d400b5b5b0c8b4fdd3a19c5f34dbffbe39e` |

The [capability evidence](lx-1-evidence.json) records this admission.
Python delta passed the T65 second holdout after its census reconciliation. Review remains capped at unmeasured under T44-R2 because no Python review comparison reading exists.

## T65 second Python holdout and census reconciliation

The combined second campaign on `7f7624834` recorded zero issues on every
fingerprint and delta bar. Its fingerprint census failed closed at 496 of
513 source events, while the delta census recorded all 2,800 of 2,800
events. T65 reconciled the missing set against the frozen native zero-byte
set: 17 missing events and 17 zero-byte sources, identical by key, with no
extra or duplicate event. The first failed-closed receipt remains beside
the reconciliation. F121 accepted the fingerprint and delta campaign as
PASS. The Python continuation limitation is resolved for the fingerprint
fact after the T60 repair and this holdout.

T65-R6's public Python census hook emits an event for a zero-byte tracked
source with no declarations. Its synthetic Git preflight control passes.
The corrected hook instrument digest is `953c19c5f8b34d5a55f1d5003610e5f3368036b9a70e5e74af5e16c3ba21943d`. The public synthetic Git preflight control passes.

## 2026-12-06 T60 continuation repair and seven-pin regrade

The T59 Python delta holdout exposed a gap in this fact. Before a string, the
pinned tree-sitter grammar's external scanner consumes a valid explicit
line continuation while emitting the string token. The grammar acceptance
query reports no error, and the fingerprint query has no continuation
capture at the backslash. The file-wide authored-token scan used to stop
at that raw byte and withhold all facts. The repair recognizes a raw
backslash followed by a physical line ending only outside captured tokens.
A backslash inside a string remains authored text, and a backslash inside
a comment remains trivia. Before a number or name the existing captured
continuation takes the same path as before.

The development regrade keeps the three T43 pins and adds both spent T45
fingerprint subjects and both spent T59 delta subjects. Each row below uses
all regular tracked Python files at its peeled commit for fingerprint
eligibility. The delta and whole-file census also use the first-parent
history registered by LX-54d and the 80 seeded context edits. The B7
movement check compares each pin with its registered preceding stable
release.

| Subject | Release | Peeled commit |
| --- | --- | --- |
| Django | 5.2.9 | `c14b756185c88f7f2eb745ff061f3c221fea9de7` |
| FastAPI | 0.119.1 | `864b569cf8453654fc3bc2c64108c0f644e2918c` |
| Flask | 3.1.3 | `22d924701a6ae2e4cd01e9a15bbaf3946094af65` |
| Celery | v5.7.0 | `6fcdbf904d410749ad7676d8ff6b1b25d6e19675` |
| Paramiko | 5.1.0 | `0e9ccb91e0f9a68f2587233d523ad7fe46e730fe` |
| SQLAlchemy | rel_2_1_10 | `9de1418ad98e401c64806a0c206d08846b8a2a88` |
| Twisted | twisted-26.10.0 | `6d7dfb0645e44ba158a51e7e2882425f992af1d3` |

### Fingerprint bars

| Bar | Assignments | Classes | Functions | Methods | Result |
| --- | ---: | ---: | ---: | ---: | --- |
| B1 Exact repeat reads | 125 | 125 | 125 | 125 | 500 matched, zero disagreements |
| B2 Native region comparisons | 9,491 | 27,712 | 18,247 | 87,709 | 143,159 matched, zero disagreements |
| B3 Seeded edits | 80 | 80 | 80 | 80 | 320 matched, zero disagreements |
| B4 Assignments on shared lines | 100 | 0 | 0 | 0 | 100 matched, zero disagreements |
| B5 Position-only shifts | 55 | 55 | 55 | 55 | 220 matched, zero disagreements |
| B6 Comment edits | 80 | 80 | 80 | 80 | 320 matched, zero disagreements |
| B7 Exact spans shifted by history | 1,011 | 3,039 | 3,107 | 15,520 | 22,677 matched, zero disagreements |
| B8 Exact native spans | 9,491 | 27,712 | 18,247 | 87,709 | 143,159 matched, zero disagreements |

B2 includes 134,045 pairs with equal native regions and changed
own-span bytes, and 9,114 pairs with a changed native
region. All three regions are checked in both directions. The native
exclusion bound is 752 of
143,911 (0.523%).
B9 reports 143,160 admitted of
198,988 emitted symbols over
6,396 pinned files. One grammar-accepted Django
file that CPython refuses contributes one unchanged product fact outside
B8 under T43a-R5. Residual reasons on
those inputs are `field` 48,167, `shared-spec` 191, `no-exact-node` 7,470.

### Whole-file withholding and compatibility

The census combines pin blobs and history sides and deduplicates
the same subject, path and blob. It keeps native acceptance of
the grammar and CPython separate from fact eligibility.

| Subject | Both parsers accept | Whole withhold before | Whole withhold after | Previously admitted | Values changed |
| --- | ---: | ---: | ---: | ---: | ---: |
| celery | 1,053 | 87 | 43 | 63,065 | 0 |
| django | 3,302 | 635 | 635 | 75,689 | 0 |
| fastapi | 1,562 | 110 | 110 | 12,071 | 0 |
| flask | 680 | 14 | 14 | 29,334 | 0 |
| paramiko | 688 | 0 | 0 | 27,340 | 0 |
| sqlalchemy | 1,282 | 64 | 64 | 136,793 | 0 |
| twisted | 2,106 | 87 | 87 | 128,132 | 0 |
| Total | 10,673 | 997 | 953 | 472,424 | 0 |

| Whole-file cause | Before | After |
| --- | ---: | ---: |
| T43-R5/no-eligible-written-shape | 953 | 953 |
| T60/continued-string admission loss | 44 | 0 |

The repair adds 6,095 known symbol occurrences
over the combined census. All previously admitted signature, body and
context values remain byte-identical. The independent T47 verdict stands.
The second Python holdout grades fingerprint bars and delta bars together.

The native fingerprint preflight receipt SHA-256 is `c21858c103064c1000e0094a303e2b165549a5944f82692145249b4916de47c6`.
The whole-file census aggregate SHA-256 is `865e458bb9650f60e732df72595c79773e55929181b87b65b5c974df6c77c5d6`.
