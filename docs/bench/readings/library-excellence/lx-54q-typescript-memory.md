# LX-54q TypeScript grammar-memory count

LX-54q verdict: CEILING

This is the test-only count accepted under T84 and closed as a ceiling under T86. It authorizes no product limit change. Across 9,382 TypeScript/TSX/JavaScript development memberships and 1,114 spent TypeScript memberships, one file reaches the 64 MiB grammar-memory limit: 830,435 bytes with 3,255 native declarations. At 128, 256 and 512 MiB it reads complete in 1.5–2.0 seconds, with all 3,255 native name-and-line pairs matching.

At the 64 MiB cap, the accepted probe peaked at 1,081 pages (67.56 MiB). T84-R2 gives a labelled estimate from three measured points: about 59 bytes of grammar memory per source byte above a base near 21 MiB. On that estimate, a dense TypeScript file stops fitting near 767,000 bytes, and a 2 MiB file would need about 139 MiB. This is an estimate from one file, not a second measurement.

The same file is the only refusal in the 150 largest JavaScript, TSX and TypeScript memberships. The other 149 complete; the highest measured peak is 33.7 MiB. Quarter and half overload cuts peak at 55.69 and 41.25 MiB. All 20 largest Go and 20 largest Python files complete.

T86 closes LX-54q as a ceiling under ADR-047 decision 7 and RT-107. The daemon remains at 64 MiB; no library or CLI limit setting is added. Promote if a second registered subject reaches the limit, an adopter reports it, or a library tool reads an adopted kit incomplete because of the limit. If promoted, the recorded direction is a supervised-child flag on the standalone command, not an exported library option. LX-54q stays unchecked. The fourth TypeScript holdout remains unnamed until the H-C1, H-C2, H-C3 and H-C4 go lines are confirmed. The foreman confirms them, and the architect rules any H-C1 causes before naming two primaries and two fallbacks (T91-R6, T94-R7).

Evidence source: `tools-a-LX-54q-r1.json`, SHA-256 `1abc4c39715671267a45018f70cefb75b670076eccc7f9d057b0014abcb30695`.
