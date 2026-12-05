LX-43d verdict: PASS

# LX-43d expanded Go review B7 reading

The single prospective read under F83 reached the 30-yes floor
for both Go properties with zero false yes. The candidate is a
measurement. Shipped E9 retains its T37 comparison.

[Preregistration](lx-43d-preregistration.md) at `87154f0bf`
fixed the 386 pairs before dispatch. Its integration commit is
`5bf6a2d59`. At the same three Go pins
we preserved the original 86 pairs and added 100 unused
Go-touching first-parent pairs per cohort. The resulting read
covered 125 Cobra, 134 CLI and 127 Prometheus pairs, with zero
refused pairs. It emitted 1,720 complete Go file revisions.
The independent native oracle reported zero mismatches in
entries, populations, residuals or parse results. B1, B8 and B9
reported zero mismatches or uncounted files.

| Go property | Raw yes / no / unknown | Native-attested yes / floor | False yes | Ungraded yes |
| --- | ---: | ---: | ---: | ---: |
| `symbol_set` | 41 / 179 / 166 | 41 / 30 | 0 | 0 |
| `signature_text` | 51 / 75 / 260 | 50 / 30 | 0 | 1 |

The ungraded signature yes is Cobra
`fe08012eddbdf42edd466b8defeee33ec0ec4446`, a byte-identical file
move. It has no complete Go file revision in the native stream and
does not count toward the floor. One move and 131 oversize flags
were reported. All 20 prospective verdicts on the original ten
controls matched their labels. The controls do not enter the
pinned denominator.

| Receipt | SHA-256 |
| --- | --- |
| Registered pair manifest | `3ee15cb3de74022b29784e6cbbdd61fc9dd5f7f4280792fca8ed2df07e995de9` |
| Aggregate | `6d45bd450b25456a50a6f5984cabf455b6afe24ea2f80ecfadca0c2b71e4f82d` |
| File-revision stream | `c4a22f1a49516c92a662c0bfc8a125f2cb55820e0e4daa2cc46a91522909a29f` |
| Native receipt stream | `7168aceac7a08e47e4fadc108ecec80714ab9b76686db14623c07eb32091fda1` |
