# LX-54j reproduction pool (T100-R3)

Written 2026-12-12T03:45:32Z. Source of the figure: lane tools-a ESCALATE-30 (LX-54f count, 2026-12-06),
archive tools-a-escalate-30.logs.tar.gz sha256 6ec3fe471d02027cc625b85896d80f91197bd1e517bf967bc159286e40157c0e,
receipt count.jsonl (repeat byte-identical), count base dbd7d443b5a54d73fc6da8be405d5a01c4beb2df,
B2 body region tsx: changed-stream 1,017, equal-changed 224, equal-unchanged 134, absent 2 = 1,377.

## Pins (DEP-M1, calibration/oracles/deps-tsjs/pins.json as frozen in the archive b7-pins.json)
| subject | commit | selected .tsx | grammar-refused (receipt) | pool files | bodies |
|---|---|---:|---:|---:|---:|
| react-bootstrap | 8b1cb721001cb1a47b068002d1bed12d12b8d88b | 216 | 1 | 215 | 488 |
| headlessui | d13526d02a2de92c4ad7b62c15cd980636543fe2 | 115 | 41 | 74 | 889 |
| fp-ts | 669cd3ed7cb5726024331a7a1cf35125669feb30 | 0 | 0 | 0 | 0 |
| rxjs | 72bc92191ab959e27a969dc4476e14d95416573f | 0 | 0 | 0 | 0 |
| total | | 331 | 42 | 289 | 1,377 |

palantir/blueprint: NOT in the pool (no blueprint path in any manifest). The figure reproduces without it, so it stays out (T100-R3).

## File manifests (path + git blob; every blob verified against the clone)
- archive inputs/react-bootstrap/current.json sha256 75965093fb792d21adfe50be9d736a692ded35b42fb03abff155e2b55267a190 (216)
- archive inputs/headlessui/current.json sha256 e23a8bda5fd4b8c286465d673bdbb1606ecec13a5d656ce8a207469f7da71973 (115)
- pool-react-bootstrap.json sha256 ea6aea2d52f5d9d4716f37e08f08e6ba7a412a17c96483d5bf285923f841cdda (215)
- pool-headlessui.json sha256 6167cbb5b293d034fb5779d25ed25ba945f55a254bdbd1a5b9b7dfa1e8c3e21e (74)
- grammar-refused lists from receipt residualFiles: pool-react-bootstrap-grammar-refused.json eff302ce32bc0dae3c86dc42830310fcd2876d560d5445be197e61e8cc4cf547, pool-headlessui-grammar-refused.json 6e2c9b5898179c1b61cd53f01692383592cf8f697e3d3ef8473d13bb56bdfd8a

Body selection: native-ready entries (native.cjs list, no reason) in the 289 files. The receipt shows
nativeEligible == eligible (488, 889) and nativeUnwitnessed 0, so the incumbent witness filter removed
nothing from TSX; the population is reproduced natively with no product reader run.

## Tools
TypeScript 6.0.3, Prettier 3.6.2, Node v24.21.0 darwin-arm64 (runtime.json digests). native.cjs sha256
8718c6f6b834a98040b5bf95a4d5437feccdaab90a12b100c095fe5d9e5e7a0b (= archive count-instruments-final).
Method = archive count.cjs b2(): comma expansion, Prettier format(expanded,{parser:typescript,filepath}), reparse, key+ordinal identity.

## Reproduction (2026-12-12T03:44:59Z)
| | changed-stream | equal-changed | equal-unchanged | absent | total |
|---|---:|---:|---:|---:|---:|
| react-bootstrap | 244 | 176 | 68 | 0 | 488 |
| headlessui | 773 | 48 | 66 | 2 | 889 |
| total | **1,017** | 224 | 134 | 2 | **1,377** |
Signature and context totals also match the receipt per pin. Prettier(original) == Prettier(expanded) for all 209 body-bearing files.
Receipts: run/repro-react-bootstrap.jsonl ab0501f247546a450115525f775d5f88c91dc47acd616e2ff7a5c63e15a1ca06,
run/repro-headlessui.jsonl f0c45034acdc8531d84b24eaa4f272648890a4a249ae3262717b9dccf440633b.

## Addendum (fix round, J5)
"Same bodies" is proven at the level of the receipt, not per body. The ESCALATE-30 receipt has no per-body
records, only per-pin aggregates. What is proven: the pool fingerprint (both file manifests with git blobs,
verified against the clones, and the 42 grammar-refused paths taken from the receipt) and the verdict tables
(per pin, per shape and per region, body/signature/context, equal to count.jsonl). A per-body identity against
the receipt cannot be shown. The pre-addendum text is kept as POOL.v1.md (sha256 4bb7e982...), the digest
DENOMINATORS.md cites.
