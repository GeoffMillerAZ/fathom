# LX-53b N-C r1 T92 reading

**STOP on cost.** Six TSX pools exceed the 10% N-C3 ceiling at 13.51% to 16.05%. The line stays in place. No LX-53b v1 build or recount is authorized. The previously reviewed count remains the accepted reading; this addendum records T92-R2 through R4 for the next H4 records delivery.

## Count facts (T92-R2)

- All 86 lost-name memberships are in flagged files. The 203 flagged memberships exactly equal the grounding's 203, with both set differences empty.
- 203 of 9,382 memberships are flagged (2.16%), below the 5% file line.
- Flagged files contain 106,323 lines that answer `found` and zero that answer `none`.
- The other 18 TypeScript-family pools read 6.14% to 9.57%. Dockerfile cost is 5.71%.
- 42 of 43 Dockerfile files contain an unfit node.

## Cost correction (T92-R3)

N-C3 incorrectly priced one extra run of the TypeScript error query. On main, the reader already runs that query once per `.ts`, `.mts` and `.cts` file before fingerprint extraction (`internal/extractor/tsfingerprint.go:97`). The note's cost line stays as written, but the count does not establish a cost for a separate query pass. LX-3a's independent pass was not included in the row's price.

## Run-order effect (T92-R4)

Two TSX pools each have 216 members, one flagged membership and 1,064 lines; their query times were 42.79 ms and 43.31 ms. Whole-read times were 447.03 ms and 307.46 ms, so the measured shares were 9.57% and 14.09%. The first pool is the aggregate's second pool, consistent with a first-load cost inside its whole read. No cost share from this count is claimed more precisely than that, and 9.57% is not a pass.

## Bound records

- Original reviewed count: `tools-a-LX-53b-NC-r1.md`, SHA-256 `9f671bea45b7c43e8cfd3f8886532e9361768af2cdf4f6c3101c447c18b282f4`.
- Original aggregate: `tools-a-LX-53b-NC-r1.json`, SHA-256 `8fcfeda2753cc2df3ea9fb5324d4bad6290f5d6024ca09f633156aed8bf27195`.
- Per-membership receipts and the H4 instrument remain in lane custody by digest until LX-53b v2. No raw per-membership rows are included here.
