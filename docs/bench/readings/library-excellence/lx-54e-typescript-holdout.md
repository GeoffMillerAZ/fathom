# LX-54e TypeScript fingerprint holdout

LX-54e verdict: FAIL

A5 failed-holdout record revision: r3.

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
The A5 third TypeScript holdout also failed. The TypeScript fingerprint capability remains partial.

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
TypeScript fingerprint capability remains partial after the third failed holdout.

## A5 independent holdout (T77)

The single authorized campaign verdict is **FAIL**. It offered 7,486 declarations and graded 4,231; A5 remains the grade. No retry or held-driven change occurred.

| Bar | Native offered | Product graded | Bodyless graded | Issue classes |
| --- | ---: | ---: | ---: | --- |
| B2 | 7,486 | 4,231 | 173 | incomplete-reader-outcome: 3,255 |
| B3 | 336 | 316 | 16 | incomplete-reader-outcome: 29,306 |
| B5 | 320 | 295 | 17 | incomplete-reader-outcome: 25 |
| B6 | 352 | 323 | 17 | incomplete-reader-outcome: 26; missing-span: 3 |
| B8 | 7,486 | 4,231 | 173 | incomplete-reader-outcome: 1; missing-span: 3,255; unknown-whole-file-cause: 1 |

The B2/B8 enum supply is 26/30 and remains inconclusive. The five-bar shape table (native offered / product graded) is:

| Shape | B2 | B3 | B5 | B6 | B8 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Class | 719/719 | 42/42 | 40/40 | 44/44 | 719/719 |
| Enum | 26/26 | 42/42 | 40/40 | 44/44 | 26/26 |
| Function | 689/689 | 42/42 | 40/40 | 44/43 | 689/689 |
| Function variable | 93/93 | 42/42 | 40/40 | 44/44 | 93/93 |
| Interface | 366/363 | 42/42 | 40/39 | 44/44 | 366/363 |
| Method | 4,891/1,649 | 42/22 | 40/19 | 44/21 | 4,891/1,649 |
| Type | 328/318 | 42/42 | 40/37 | 44/41 | 328/318 |
| Variable | 374/374 | 42/42 | 40/40 | 44/42 | 374/374 |

B2 equal-changed body/signature/context comparisons graded 1,366/2,011/2,134. B3 enclosing/sibling/edited-descendant/owner-context supplements were 30/21, 29,697/420, 11/11 and 1/1. B8 accepted 1,111 of 1,114 selected files; one eligible file was withheld whole in both transports with unknown cause. The aggregate does not establish a complete read that lost declarations.

The A5 public reader and instrument identities are: reader commit `1f873a9ccd2cfe3bafeeb1e463a1dd6f5e8878a8`, binary SHA-256 `1fb45fc275604737af637c797967de4f9e42af02975d98a4a3f2f59f6dd884e3`, build binding SHA-256 `4c1633e9c96f39161bd3a211479819dabf2e8ad840554395dc2b965eff722294`, instrument manifest SHA-256 `fcbc651c9efd30f6f831aa9ff7f3225a64d886b8874676332570d291e603c604`, eight-source instrument SHA-256 `b0a130e1a1664672aed6663432123b4e4a3e2e6b4354749e780755941b6e0d82`, runtime inventory SHA-256 `b1142689aed7c5bcc924e04f30ec0df334737b0f3f05ffb9b9fdcfed840cafbd`.

## A5 failed-holdout diagnosis (T79/T81 development evidence)

The A5 verdict remains FAIL. The development run on the three spent subjects is not a regrade and does not expose private held case rows. It offered 7,487 declarations and fingerprinted 4,232, one more than the A5 aggregate's 7,486 offered and 4,231 graded. The difference is recorded without adjustment.

All 3,255 missing declarations are in the pinned ioredis `lib/utils/RedisCommander.ts`: 3,115 overload signatures, 127 interface or type-literal method signatures, 10 type aliases and 3 interfaces. The native TypeScript 6.0.3 parser accepts the file with zero diagnostics. Both the current and pre-T66 readers return the same file-level incomplete result at the 64 MiB grammar memory limit, in in-process and worker transports. No symbol, span or duplicate identity is emitted for those declarations. The other two subjects fingerprint all offers: tsoa 1,308/1,308 and type-graphql 1,701/1,701. ioredis fingerprints 1,223/4,478.

The pre-T66 reader has zero fingerprints for the same missing declarations, so the gap predates T66. This is a reach miss: one accepted file holds 72.7% of ioredis's offered declarations and 43.5% of all development offers, but the reader states the file is incomplete rather than making a false definite statement. T66 is not implicated. T86 closes LX-54q as a ceiling without changing the runtime limit. The fourth TypeScript holdout remains unnamed until the H-C1, H-C2, H-C3 and H-C4 go lines are confirmed. The foreman confirms them, and the architect rules any H-C1 causes before naming two primaries and two fallbacks (T91-R6, T94-R7).

T86-R9 generator-header companion: the pinned [ioredis RedisCommander.ts lines 1–5](https://github.com/redis/ioredis/blob/faa95dbe7abfd548cc61d06ec803c5c5f1c745a1/lib/utils/RedisCommander.ts#L1-L5) carry a JSDoc header. The pinned generated-file sniff accepts // and its required marker phrase within the first three lines; this header does not match that pattern.

The content-addressed development declaration table remains in lane development custody (SHA-256 `d9932b51e24079c372d69edfce266985e637912e2c3fe32ee7aca48d8f5e0a4e`, 3,012,208 bytes). Four D4 transport replays agree (each result SHA-256 `d960c4fd616ca81e8c6fe1e6cafd25782d33e4f949903e56dd3d37f205bf4c81`, 506 bytes; each stderr is empty, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`). D6 frozen-pool coverage SHA-256 is `dd8781bdb5174426118218d373013f0b76e99a4715318c2ea32a76686ac8ea83` (7,951 bytes). These are development diagnosis receipts, not held-case rows. The private held rows remain in operator custody.

## T94 frozen spent-population binding

The digest index for this record is the [A5 diagnosis r3 receipt](lx-54e-a5-diagnosis/A5-diagnosis-r3.json).

The T79-R2 spent subjects are pinned to public commits:

| Public repository | Commit | Selected files |
| --- | --- | ---: |
| `lukeautry/tsoa` | `0c53697c6d8413623a183b4e032859f628aac2a6` | 226 |
| `MichalLytek/type-graphql` | `899ad79ee8d304e6550f48883f61aef161fd8f01` | 439 |
| `redis/ioredis` | `faa95dbe7abfd548cc61d06ec803c5c5f1c745a1` | 449 |

The frozen selection totals 1,114 files. Each selected path is present in its pinned Git tree. T77-R1's accepted native preflight binds 7,486 eligible declarations across these files.

The local released selection source SHA-256 is `04720201b6245c1bbb7e44b12f755c1955501469a7155a981816f07086489742`. T77's aggregate reading SHA-256 is `4b84a158a55b7b61996745363ad5f96e6141b355b3201c2b3146dff95df01857`; its complete manifest and native receipt SHA-256 values are `bbec45fc5e95c75d5dad53e2b2dac904a6ee99e951ef8af18762195201e32b11` and `dcdf9a603eb4f0feac1e0116c2f95d8fd1931482780756797fecc492234f466d`.

The lane's spent-part manifest SHA-256 is `48bc4957b42b6120dfff5002f018ad94c91a76ef5fb59059e31b5f057247c738`. It is the SHA-256 of UTF-8 canonical JSON with sorted keys, compact separators and one final LF. Its inputs include the frozen selection source digest, public repository pins, per-subject path digests and file counts, the T77 complete-manifest receipt `bbec45fc5e95c75d5dad53e2b2dac904a6ee99e951ef8af18762195201e32b11`, and the A5 aggregate reading `4b84a158a55b7b61996745363ad5f96e6141b355b3201c2b3146dff95df01857`. The membership identity SHA-256 is `33966e9aaddae9aa21cda548c9d5a90f6f1f05d6e7c34b698b323809fc7c3c6e`, over sorted UTF-8 `repository<TAB>commit<TAB>path<LF>` identities. Per-subject path digests are SHA-256 over bytewise-sorted UTF-8 paths, each terminated by LF; this differs from the original instrument’s NUL-terminated selection digest and the canonical part manifest encoding. The per-subject path digests are in the linked r3 JSON receipt. No declaration-level rows or private held-case rows are included in this record.
