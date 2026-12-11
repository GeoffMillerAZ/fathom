# LX-53b N-C r1 T92 reading

**STOP on cost.** Six TSX pools exceed the 10% N-C3 ceiling at 13.51% to 16.05%. The line stays in place. No LX-53b v1 build or recount is authorized. The previously reviewed count remains the accepted reading; this addendum carries T92-R2 through R4 with the T92/V-C5 records delivery.

## Count facts (T92-R2)

- All 86 lost-name memberships are in flagged files. The 203 flagged memberships exactly equal the grounding's 203, with both set differences empty.
- 203 of 9,382 memberships are flagged (2.16%), below the 5% file line.
- Flagged files contain 106,323 lines that answer `found` and zero that answer `none`.
- The other 18 TypeScript-family pools read 6.14% to 9.57%. Dockerfile cost is 5.71%.
- 42 of 43 Dockerfile files contain an unfit node. The exact 43-original N-C4 list, including its repository golden and the public Docker Python pin, is [dockerfile-originals.json](dockerfile-originals.json), SHA-256 `78523899cade1f445de93d88d6817b9391580a123f2d97c9d4547eb93f393214`; it is selected from frozen LX-3 r3 manifest SHA-256 `07842956bda44bf3afa39c9cdd8cbaa79d6221a46bf5ab662777efd8208443c4`.

## Cost correction (T92-R3)

N-C3 timed a separate extra TypeScript error-query run and divided its CPU by whole-read CPU, so the standalone query share was measured. On the pre-LX-3a baseline `aad3518c1f2c6a27833525ff31057328ef4e7c0a`, the reader already runs one error query per `.ts`, `.mts` and `.cts` file before fingerprint extraction (`internal/extractor/tsfingerprint.go:97`). The count did not measure the incremental cost of sharing that result in proposed version 2; that cost remains unmeasured. LX-3a’s separate pass was not included in the row price.

## Run-order effect (T92-R4)

Two TSX pools each have 216 members, one flagged membership and 1,064 lines; their query times were 42.79 ms and 43.31 ms. Whole-read times were 447.03 ms and 307.46 ms, so the measured shares were 9.57% and 14.09%. The first pool is the aggregate's second pool, consistent with a first-load cost inside its whole read. No cost share from this count is claimed more precisely than that, and 9.57% is not a pass.

## F167-R5 skip reconciliation

The `LX-54/T66/kysely` generated catalog file with the frozen source SHA `6d0ad16a0b63fa6dad2d24055e886cead1567c3117e23b139bc21035ce05f63d` has N-C count zero. It is not among the 203 flagged memberships and, because all 86 lost-name memberships are in that flagged set, it holds none of the 86. The direct V-C5 replay has no module symbol for this file; it is the one file without a full-file module span in the aggregate. The current reader skips it as `generated` before parsing; the T92 and V-C5 counts queried the frozen source tree directly.

## Bound records

- Original reviewed count: `tools-a-LX-53b-NC-r1.md`, SHA-256 `9f671bea45b7c43e8cfd3f8886532e9361768af2cdf4f6c3101c447c18b282f4`.
- Original aggregate: `tools-a-LX-53b-NC-r1.json`, SHA-256 `8fcfeda2753cc2df3ea9fb5324d4bad6290f5d6024ca09f633156aed8bf27195`.
- The T92 count instrument and V-C5 replay instrument are included byte-for-byte in this records delivery. The per-membership receipts remain in lane custody by their recorded digests; no raw TypeScript-family membership rows are included. The H4 instrument is a separate delivery.
