# LX-54e TypeScript fingerprint holdout

LX-54e verdict: FAIL

The independent operator ran one campaign on 2026-12-06 with the
LAND-154 reader and LAND-160 instrument. The grader matched 7,855
of 7,857 native declarations. The TypeScript fingerprint capability
remains partial on its T46 development evidence.

| Bar | Native offered | Product graded | Bodyless graded | Result | Recorded observations |
| --- | ---: | ---: | ---: | --- | --- |
| B2 | 7,857 | 7,855 | 506 | FAIL | 2 incomplete reader outcomes. |
| B3 | 336 | 336 | 30 | PASS | 0 disagreements. |
| B5 | 320 | 320 | 30 | PASS | 0 disagreements. |
| B6 | 352 | 352 | 31 | PASS | 0 disagreements. |
| B8 | 7,857 | 7,855 | 506 | FAIL | 1 incomplete reader outcome, 2 missing spans and 5 unexpected fingerprints. |

An incomplete reader outcome is an error, skip, incomplete document or
non-TypeScript result that leaves the grader without a usable document.
The receipt records zero regional value disagreements among graded
pairs. Every non-enum shape met its floor. Enum graded 1, 3, 2, 4 and
1 in B2, B3, B5, B6 and B8, respectively, against a floor of 30.
Its evidence remains development-only.

| Shape | B2 graded | B3 graded | B5 graded | B6 graded | B8 graded |
| --- | ---: | ---: | ---: | ---: | ---: |
| Class | 181 | 48 | 46 | 52 | 181 |
| Enum | 1 | 3 | 2 | 4 | 1 |
| Function | 1,032 | 48 | 46 | 52 | 1,032 |
| Function variable | 278 | 48 | 46 | 52 | 278 |
| Interface | 767 | 48 | 46 | 48 | 767 |
| Method | 1,757 | 48 | 46 | 48 | 1,757 |
| Type alias | 637 | 48 | 44 | 48 | 637 |
| Variable | 3,202 | 45 | 44 | 48 | 3,202 |

B2 graded 3,716 body, 6,414 signature and 7,114 context comparisons
with equal streams and changed spans. It recorded 2,893 changed body
streams and 700 changed signature streams. B3 also graded 1,338
siblings, 16 edited descendants, 35 enclosing declarations and one
owner-context control outside its primary floor. All those controls
agreed. The three native separator controls published zero facts in
both transports. B8 recorded zero native-refused, grammar-accepted
files. The earlier native preflight recorded 19 grammar refusals.

The campaign exited 0 after writing an aggregate result of FAIL.
Standard output and standard error were empty. The one-shot marker
and original evidence remain in operator custody.

## T56 aggregate attribution

The four located instrument cases came from two files whose generated
skip was omitted by native admission. This accounts for the two B2
incomplete outcomes and two B8 missing spans. The remaining B8 incomplete
outcome has only an aggregate receipt because the instrument did not
write a case. The five unexpected fingerprints were TypeScript interface
accessor signatures admitted as ordinary interface methods. T56 repairs
the instrument and withholds those facts while retaining the symbols.
The independent campaign remains FAIL.

## Custody and exact identities

| Input or receipt | Identity |
| --- | --- |
| LAND-154 product commit | `ef3a5b8b5eaffb0efb75eccb6a158d835f6b1add` |
| Clean product binary SHA-256 | `134b4254aec7f4a295c94eb241084c2f2d2a0d3406a1d44dba306b2d26a424c5` |
| LAND-160 instrument commit | `f9f756380d7cd84869e7204b992f676eec09c266` |
| Seven instrument sources SHA-256 | `f35ddf421f71a57e00147367fd59c66e681b8ad741cdc4a961fc99231a9d60a2` |
| Sealed manifest SHA-256 | `598f60a0be9716786d0920009ab2fa7ae66c87a3ef942e7087d2c1bd3a777ab4` |
| Original native plan SHA-256 | `3b33fd062ebe23932fce0ae9fd2e63ad1256e2a09d05979194a4382ed0f70bff` |
| Repeat native plan SHA-256 | `0d2af4585aa5ea944b01684f65cfbdbaf9546a13e03ced7785faad6f2609734a` |
| Aggregate repeat preflight receipt SHA-256 | `b585aa19b44ae91fd7d49ecd8027c254206c6784e9c55089d60e48736ebec6a8` |
| Aggregate campaign result SHA-256 | `2d944390cdd33e0c34647dab6a510dce7dd3ab18c4a596d5f50364cd2b1e1674` |
| Relayed operator reading SHA-256 | `3cf8c7424ddaa35d07d9643e9e4d7c5f396716433a5099ea59370ec322f5f3c2` |

The repeat preflight verified the same selected paths and frozen base
inputs. The runtime and seeds were the same as the original preflight.
The campaign result binds the repeat native plan seal and the clean
product reader identity.

## T66 diagnosis and development repair

The failure remains recorded. The three span mismatches came from the
reader taking a grammar node end through a same-line trailing comment; the
four remaining declaration rows were unexported namespace variables that
its native eligibility instrument had included outside the reader's
inventory. The reader span repair and narrower native eligibility are
recorded in the [T66 development reading](lx-54e-typescript-fingerprints.md).
The third TypeScript holdout is still required before this capability can
move from partial.

## T64 second independent campaign and T66 diagnosis

The second TypeScript campaign ran once on the LAND-166 reader (`b6dcae25c`)
and the reviewed T60-R9 instrument. The aggregate verdict was FAIL: B2 graded
16,548 of 16,555 declarations and missed seven spans; B8 recorded the same
seven missing spans and three unexpected fingerprints. B3 (336), B5 (320) and
B6 (352) passed. Every pooled and per-shape floor was met. The whole-file
census found zero withheld files and zero unknown causes among 2,148
native-accepted files with eligible declarations and 166 without.

The relayed aggregate SHA-256 is
`954397c170cdba5fd89dc0092ec533f3abeb5f8a5cd3c8378de0fdfcd6ccd390`. The
architect's released case-file SHA-256 is
`acb4f3f0e882d230b6d3adbc779f3b11cf6ee93ec9a71d49c8fea86503e0e156`. Its
private rows remain in operator custody and are not reproduced here.

T66 diagnoses the failures as three block-bodied declarations whose spans
extended through trailing same-line comments, and four unexported namespace
variables included by the native eligibility instrument despite having no
product symbols. The reader and instrument corrections, enlarged-pool counts
and regrades are recorded below and in the T66 development reading. The
TypeScript fingerprint capability remains partial pending the third holdout.
