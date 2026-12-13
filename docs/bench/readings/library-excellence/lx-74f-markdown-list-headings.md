LX-74f development reading: every bar held with zero mismatches, and the core floor is met (493 members). This is a development reading. It cannot pass a holdout, and LX-74f's own holdout follows its landing (T143-R6).

# LX-74f Markdown sections around headings held in lists

**What the row claims (T148-R6).** LX-74f answers the sections around list-held headings only where a container heading changes no heading path, name group or ancestor, in the shapes of the two development files that hold them. Every other admitted section around a container heading is counted as a residual and stays inside the published limit. This proves less than the design T146 accepted: that design would have graded, on natural cases, the convention that container headings do not count. This row answers nothing that depends on that convention and grades it on seeded controls alone.

## What changed in the product

- **The reader** no longer withholds a whole file because a heading sits in a list (`markdownContainerWithheld`, `internal/extractor`).
  - A heading held in a list reads `fingerprint_withheld: "container-heading"`.
  - A section whose lines hold the first line of such a list keeps `no-exact-node`.
  - Every other section gains its written range and fingerprints.
  - A file still reads withheld whole when one of its headings is in a block quote, or is not written as an ATX line. That covers a setext heading, and the key lines of a front matter block the reader does not recognize (a changeset file with quoted keys).
- **The delta** reads a side in part only when it has a container heading, an exact section and line tiling (`pkg/lang/view/delta_markdown_partial.go`). Any other side takes today's path, and a malformed partial side is rejected.
- **Candidates read residual.** A candidate is a section whose identity under the two path builds differs, either by name across both sides or by path. It reads `unknown-identity` after each tier's withheld check, in the product and in the predicted document.

## The run

The development reading ran on the pool of design item h: 2,838 revisions, the 2,439 of the earlier five subjects and the 399 of the three spent subjects (S1 rubocop/rubocop, S2 getsentry/sentry-python, S3 apollographql/apollo-server).

| Input | Value |
| --- | --- |
| Product | lane commit `b9d89fdcb`, rebased unchanged onto main `c0ed757c` |
| Candidate adapter | SHA-256 prefix `682d8cb9`, built at the product commit |
| Main adapter | SHA-256 prefix `3229fb2d`, built at `ec147a279` |
| Runner | SHA-256 `e5786aaaf639e04ebb5e089560e596870da04886e5eacabb3f753d165c24cf2a`, sealing every driver |
| Selection | SHA-256 prefix `9a7af7e0` |
| Time and memory | rc 0 in 99 s. The process tree, children included, peaked at 843,440 KiB |

The run took its steps in this order and would have stopped at the first drift:

1. **The oracles alone** reproduced T143-R1: 15,873 repeat endpoints withheld, in 31 revisions, with 190 container headings.
2. **The preflight, with no adapter started,** ran every revision through the oracles and the amended predictor.
   - The T148 reproduction was exact. The rule answers 15,732 of those 15,873 endpoints: 14,628 of 14,628 in S2 and 1,104 of 1,245 in S3.
   - The core floor is 493 members: 427 in S2 and 66 in S3.
   - Candidate parity held on all 178,749 classified members: no class differed, no candidate was answered, no side differed between the oracles, and no LX-74d revision differed.
   - Each revision's inputs were recorded as one digest: sources, the oracle's answer and both native sides with their skip.
3. **The product,** with both adapters started only after the preflight. Every revision read again matched its preflight digest.

## Bars

| Bar | Result |
| --- | --- |
| B-admit, both directions, by cause | 0 mismatches over 182,797 sections. 178,749 admitted, 190 `container-heading`, 77 meeting a heading list (`no-exact-node`), 2,972 file-withheld for a block quote and 809 for setext |
| B-values | 0 |
| B-delta | 0. Every emitted document was compared with the predicted one, records bound to the door |
| Candidate bar | 0 |
| B-identical | 0 of 2,689 documents with no container heading, or with a skipped side, differ from main's bytes |
| B-replay | 0 of 2,838 documents differ |
| Seeded cases | 16, with 0 bar issues. Candidates on both sides and in both tiers each read residual |
| Controls | 16 of 16 rejected, each by its named bar |

Sixty sides were read in part: 41 in S2 and 19 in S3.

**The two natural candidates.** The pool holds two. Both are on the whole side opposite a rejected side, with identity tier `rejected-side`. They read residual and are evidence of that boundary. The candidate bar for an admitted, comparable candidate rests on the seeded controls alone.

**Admission** (design item h). Repeat endpoints in admitted sections on sides with an exact section, over all repeat endpoints:

| Subject | Admitted | Repeat endpoints |
| --- | ---: | ---: |
| S1 | 3,224 | 3,224 |
| S2 | 34,658 | 34,658 |
| S3 | 7,661 | 7,802 |
| docusaurus | 24,500 | 24,500 |
| kit | 1,190 | 1,190 |
| community | 97 | 137 |
| reference | 26 | 26 |
| Pooled | 71,356 | 71,537 |

The whole-file rule admitted 55,624 of the 71,537 (T143-R7 step note).

## Evidence

The lane's evidence packet holds the log, the runner, the source digests, the reproduction, the preflight, the count, the evidence and the full member receipt (SHA-256 prefix `d161ca4e`), under a SHA256SUMS file with prefix `46a0162f`. The product run is the lane's evidence. The foreman's review checked it in four ways: it verified all ten packet hashes, recounted the native, member and admission figures independently from the receipt, recomputed the ordered preflight input digest (prefix `02b0ebba`), and reviewed the sealed product bar report.

**Related records.** LX-74f amends the stated limit in the [LX-74d count record](lx-74d-markdown-paths-count.md) (T141-R3, as T148-R7 narrows it). The [LX-74c record](lx-74c-markdown-delta.md) dates the delta change.
