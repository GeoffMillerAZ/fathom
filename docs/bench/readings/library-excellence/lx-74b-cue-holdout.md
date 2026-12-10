# LX-74b CUE field and definition holdout

The independent operator's one product campaign on the two registered subjects passed A1 to A5 and H3 with zero issues, and the architect accepted it under T74. Before that run, the native preflight stopped on three catalog files that the pinned formatter refused. It had kept only aggregate formatter-gap counts, not which inputs were refused or why. So T73 authorized one native-only identification pass. It ran the pinned formatter once over the 392 applicable catalog sources and found exactly three refusals. All three were parse diagnostics (exit 1, `parse/expected-token`, 1,304 bytes in total), so T71-R2 counts them as natural incomplete files. This was an instrument retention flaw, not a product result. The T73 retention correction below now keeps each slot's formatter status. Two shapes were not graded for supply: `bottom-end` with 5 native nodes and `required` with 2, both under the floor of 30. In the A2 list-comma near-miss stratum, 48 of the 50 sites were seeded and 2 were natural.

LX-74b holdout verdict: PASS

The operator's aggregate reading follows, unchanged except for its title. Its SHA-256 is `b3ee187d8c2525f89f729e98267a36db232b301dc0cb51511635c55b22d1b0b2`.

**Verdict: PASS for the published A1–A5 and H3 bars.** The single frozen product grade has zero issues. This is the one authorized T71-R7 campaign on exact LAND-170 `6304a2131145cc9a0406c2ead68f0b97222517dc` (tree `57e6c1899e3ba1b1bcd69bfb81363d1254ed764d`). The 3,168 distinct requests produced 3,168 distinct events in one SDK process, exit 0, with empty stderr. There was one grade and no replay. The empty issue ledger conserves with the grade's empty `issues` map.

## Bars and denominators

The event count reconciles exactly: **3,168 = 852 original slots + 2 × (302 equal pairs + 355 near-miss pairs + 81 supplemental A5 pairs) + 800 A3 edit sides + 40 A4 controls**. The 81 supplemental pairs are counted as requests, without asserting 81 new distinct A5 sites.

| Subject | Frozen original slots | A1 files / fields | A2 equal pairs / near-miss sites | A3 edit sites | A4 package/import files / natural module files | Subject-local A5 shape floors |
|---|---:|---:|---:|---:|---:|---:|
| catalog | 392 | 389 / 26355 | 300 / 265 | 304 | 222 / 0 | 14 |
| dagger | 460 | 454 / 9843 | 2 / 90 | 96 | 447 / 5 | 9 |
| **Pooled** | **852** | **843 / 36,198** | **302 / 355** | **400** | **669 / 5** | **18** |

A1 has zero missing or extra fields, wrong spans, or product-only symbols among 36,198 native fields in 843 field-bearing files. Of 852 frozen slots, 844 were independently eligible; one eligible source had zero fields. A2 passes both sides of all 302 equal pairs and all 355 near-miss sites with zero wrong spans or fingerprints. Equal strata: formatter 2, comment 113, whitespace 113, line-end 37, trailing-comma 37. Near-miss strata: attribute 55, list-comma 50, number 50, operator 50, optional 50, quoted 50, string 50. Every near-miss stratum has at least 50 distinct physical sites and 30 distinct symbols. The T61-R7 short-strata origin split is **attribute 55 natural / 0 seeded** and **list-comma 2 natural / 48 seeded**, from the frozen native witness records; seeded sites are not described as natural. A3 passes 80 distinct sites each for leaf, optional, comment, reindent and insert, with complete fact checks and zero issues.

A4 passes 669 natural package/import files, all five natural module dispositions, and four distinct synthetic cause cohorts of 10 each (incomplete, BOM, CR, experiment). Three natural parse-incomplete catalog sources are counted separately from the 10 synthetic incomplete seeds. Whole-file causes over original frozen slots: **module 5; natural incomplete 3; binary 0; oversize 0; generated 0; BOM 0; CR 0; experiment 0**. Product skip causes: none. No withheld source leaked active evidence or had a wrong cause.

Subject-local A5 floor counts (14 and 9) overlap and do not sum to the pooled 18. The source receipts retain only subject-local qualifying shape floors, so the per-subject population of sub-floor shapes is not asserted here. A5 keeps the pooled native shape population fixed. All 18 shapes with at least 30 native nodes are graded and have zero A1 node or A2 pair mismatches; two smaller shapes are reported as not graded. Shapes may overlap, so their node counts must not be summed into A1.

| Shape | Pooled native nodes | Distinct A2 sites | A1 / A2 mismatches | Disposition |
|---|---:|---:|---:|---|
| attribute | 86 | 66 | 0 / 0 | graded |
| bottom-end | 5 | 0 | 0 / 0 | not graded |
| chain | 2308 | 23 | 0 / 0 | graded |
| comprehension | 1552 | 24 | 0 / 0 | graded |
| embed | 4913 | 29 | 0 / 0 | graded |
| interpolation | 786 | 30 | 0 / 0 | graded |
| let-value | 53 | 10 | 0 / 0 | graded |
| list | 18036 | 501 | 0 / 0 | graded |
| multiline-string | 1163 | 67 | 0 / 0 | graded |
| optional | 819 | 13 | 0 / 0 | graded |
| quoted | 7497 | 29 | 0 / 0 | graded |
| raw-string | 374 | 13 | 0 / 0 | graded |
| required | 2 | 0 | 0 / 0 | not graded |
| under-aliased-label | 51 | 10 | 0 / 0 | graded |
| under-dynamic | 174 | 10 | 0 / 0 | graded |
| under-pattern | 57 | 10 | 0 / 0 | graded |
| value/list | 2958 | 51 | 0 / 0 | graded |
| value/other-expression | 8355 | 101 | 0 / 0 | graded |
| value/scalar | 16690 | 284 | 0 / 0 | graded |
| value/struct | 8195 | 298 | 0 / 0 | graded |

H3 observed native admission is **36,198 / 36,206 = 99.9779%**. The T71 conservative lower bound is **108,594 / 109,913 = 98.8000%**, above 70%. Components: 36,198 admitted fields; three observed fields across 1,304 incomplete bytes; five other withheld fields. Catalog lower bound is 98.3775%; dagger lower bound is 99.9492%. The grader recomputed the exact rational values from hash-bound frozen sources, status and LSP receipts.

## Custody and run

- Public grader `campaign.py` SHA-256 `88bb26d2c473b6ef3f767308a9c8df9abebf5b9c4f4ad8a9bdef5649bf08801f`; public manifest SHA-256 `dcc00120a415ff585c251ad03bf2a4d1f10ba04f9e3f7148f0189fb2c1565b15`.
- Product adapter source SHA-256 `a799776666c326c3ccd3f52a0a7a816260c6de05081d5d20bbb0a9e99f5b5cb0`; exact SDK binary SHA-256 `2534970ab346dadfbb44f36f7414f57248d357ba1dc39cc37c26974224a48c8d`; build binding SHA-256 `99aa351c92ec7e9c8b180b0929c337dbecea81bd0e7a321524d7c00682d20e15`.
- Final native artifact manifest SHA-256 `7cd49dfffc740c67296bf61c8452851edffd9e9e59cbca740a7da899a3f5f32b`; native final receipt SHA-256 `94e507d64d3a19bb41f594e3bdf0436e084e096b016c7e341ce6e52dd8f4c137`. Historical receipts and failed verifier log remain immutable; only a separately bound corrected verifier log was added.
- Product plan SHA-256 `9cc082a15d69eb16642415c103a24fffc08e552816e183ec61807804e7f4a3ac`; request stream SHA-256 `034a36baae6b46639cf3ad6c1e7816c35d5f650afa5151a3ea91f6f4cc39bcc7`; exclusive one-shot marker SHA-256 `57a4fbb1c24b1994d27031b98c2b37a7a26b2314fb2b3d1bdad71f3fdbb65ec1`; run receipt SHA-256 `6f5be977b31a3604a3bae6666c2ad32b07597349a3e9e029b9213356b26a5b20`.
- Product result stream SHA-256 `56df7c53f96139c56a7514334d0ce377f84a1b8212cae7f065e68d3b60261df2`; stderr SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`; frozen grade SHA-256 `716d876a1ce363e001b1cc869b595cfa577ae6ad94a2736c92934c9b52200087`; issue ledger SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` (empty).

The native preparation had a T73 retention flaw: the first pass did not preserve per-source formatter statuses. One separately authorized identification pass classified the three catalog parse refusals; the continuation reused all frozen source and LSP receipts and did not rerun the formatter on frozen originals. An import-path stop and near-miss verifier argv stop occurred before product exposure; their receipts were preserved, the 40 existing A4 seeds were reused, and the verifier was rerun only over hash-checked witnesses. An earlier product adapter failed a pre-arm receipt binding check and was replaced by the cold-reviewed public runner above. None of those stops created the one-shot product marker. The marker was created once for the successful SDK process, followed by this single grade.

All source bytes, case rows, request/result streams and stderr remain in private mode-0700 custody; this reading contains aggregate counts and digests only.

## Spent subjects and the development pool

The spent subjects are `kubevela/catalog` at
`bb2a97c2eef1378c32ff22c94b6f45a99e056fff` and `dagger/dagger` at
tag `v0.2.36` (`ea275a3bafbc5b5c611e0b81bf2dd8a8add72f6b`). Both
primary pins resolved, so the registered fallback was not used and
stays sealed. Under T59-R7 and T74-R3 both subjects join the CUE
development pool, beside the three corpus subjects of
`calibration/corpus.d/cue.yaml` and the kit pin cohort of the
[development reading](lx-74b-cue-fields.md).

## T73 retention correction

The first preflight's `native_preflight.py` ran the pinned formatter
on each applicable file but kept only the aggregate gap count.
`t71-retention/native_preflight.py` adds a per-slot receipt. For each
selected slot it keeps the formatter exit, a bounded diagnostic class
(`accepted`, `parse-candidate`, `input-output`, `resource-limit`,
`unclassified-refusal` or `not-invoked`), the diagnostic's SHA-256
and byte length, and the slot's classification. The receipt is
written once, at mode 0600, under a 0700 parent, and must cover every
selected slot. `T71-RETENTION.diff` is the exact diff from the first
preflight, and it reproduces from the two tracked files.

The synthetic control `test_retention.py` uses four fixtures: one
accepted file, one parse refusal, one input or output refusal and one
empty file. It checks the receipt's mode, coverage, exits, classes and
results. It checks that no diagnostic text or file name reaches the
receipt. It checks that the gap decisions equal the first preflight's,
and that a second write or an open parent is refused. The control
passes on the corrected file. With the first preflight put in its
place, it fails.

## Reproducible instrument

The graded public sources are tracked under
[`lx74b-holdout`](../../../../calibration/oracles/lang-library/lx74b-holdout/README.md),
in the two sibling directories the handoff names. The paths
`workspace/tmp/f122-a2-public/` and `workspace/tmp/f122-a2-product-public/`
in the operator's manifest are
`calibration/oracles/lang-library/lx74b-holdout/f122-a2-public/` and
`.../f122-a2-product-public/` on main. The
[source manifest](../../../../calibration/oracles/lang-library/lx74b-holdout/instrument-sources.sha256)
has SHA-256
`73c203c2768106d384bcbdb60b31f0f2360a6c9c49f02e6d9c95966813702922`
and binds all 51 tracked sources, two of them relative links, to the
operator's public handoff. The
[runtime artifact manifest](../../../../calibration/oracles/lang-library/lx74b-holdout/runtime-artifacts.sha256)
pins the two executables, which are not tracked.

| Untracked artifact | SHA-256 |
| --- | --- |
| `f122-a2-public/runtime/cue-v0.16.1` | `e409bdc550f462421f525b09fcaaffc42a30faadaeee5c3305073dd53bd26af1` |
| `f122-a2-public/runtime/native-lsp` | `f784d761b4702ea81a59c9fad8a3ec4f0a7031e4cfd61e5eca98c011d717c446` |
| `f122-a2-public/public-smoke/wire/lsp.ndjson` | `c2736c95ccc2627aba6d691a1e15ce6edaeaf189bf63c839c188627134c0b6d4` |
| `f122-a2-public/public-smoke/wire/native-capture.json` | `a2b0fd9946516c89414531a26aa349d59bdea2fe5628683748584daba5ad3731` |
| `f122-a2-public/public-floor-smoke-v5/NATIVE-ARTIFACT-SHA256.json` | `cfc760d500a3e0b48119f3644a8a8d6e5fcb74825813cb2f4c17e2979be5fa41` |
| `f122-a2-public/public-floor-smoke-v5/NATIVE-FLOORS.json` | `cbfbc38dc3162e2f50b2070692a7bb58b73c7ae06e971482200888bac2f09d53` |

The four synthetic smoke and floor receipts are kept out of the tree.
The floor receipt records the operator's local scratch paths.

| Operator reading | Tracked copy | SHA-256 |
| --- | --- | --- |
| Holdout aggregate | this reading, title replaced | `b3ee187d8c2525f89f729e98267a36db232b301dc0cb51511635c55b22d1b0b2` |
| Native preflight, T73 addendum and T71 continuation | [unchanged](lx-74b-cue-holdout-preflight.md) | `438467d292ffbcf54e016d1e5b5cccfab2bd5ba8b276f9f888c6ce4cf7278487` |
| Instrument manifest | [unchanged](lx-74b-cue-holdout-instruments.md) | `9c5a867986b34cb484c687896d885f969c64f1ecd13391dfbc0f58bd1d094af6` |
