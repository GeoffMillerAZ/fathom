LX-74a development verdict: PASS

# LX-74a Markdown section spans and fingerprints

T53 and note version 3 govern the fact. The standalone door reads an ATX
section from the first byte of its heading line through the end of the
line preceding the next heading of any level. The byte range excludes
the terminating LF when present. Its signature hashes the heading
level and raw text. Its body hashes the exact body lines in order
without terminators or leading and trailing blank lines. An empty
body has no value. This fact carries no ancestor context.

A file-wide `no-exact-node` withhold covers container, setext and
empty headings, bare CR, VT or FF on a heading line, leading byte
order marks, invalid UTF-8 and `.mdx`. The regular document reader
still supplies its headings and links. Generated inputs are skipped
before the document reader.

## Native pool and counts

CommonMark 0.31.2 supplied the headings and raw content. The npm tarball
SHA-256 is
`da3b40eb5a06824b4618ed5a2964bec3f4e6a95fd3dd904715f9293c777828f1`.
The pool uses the two pinned corpus selections and distinct blobs from
both mirror trees on either side of the 23 kit pin commits. The K2
baseline is `0bac74190`. The 463 modified kit path revisions
contributed 670 distinct blobs to that subset of the pool.

| Native population | Files | Headings | Admitted sections |
| --- | ---: | ---: | ---: |
| Rust Book | 479 | 1,450 | 1,164 |
| Docusaurus | 6 | 664 | 664 |
| Kit history | 1,346 | 9,683 | 9,316 |
| Pooled | 1,831 | 11,797 | 11,144 |

K1 found 11,795 ATX headings, two setext headings in one file, 30
container headings in 23 files and no empty headings. The development
files include 75 with front matter, 58 with heading-like lines in
fences and three with heading-like lines inside HTML blocks. The
natural counts for CRLF, a leading byte order mark, bare CR, VT or
FF on a heading line and invalid UTF-8 are all zero.
K4 found 909 repeated-name members, 901 in changelogs. K5 found
159 files with nonblank text before the first section.

The original K2 full-pool result was 367 missing native headings
(3.111%), all in 13 generated catalog blobs. T53 grades the remaining
11,430 of 11,430 headings, both ways. There were zero unexpected
skip reasons. The prior Universal Ctags range comparison agreed
on 2,342 of 2,957 (79.20%). Its hierarchy closes sections at the
next heading of equal or shallower level, while this fact closes
them at the next heading of any level.
[Ctags 6.2.1 range implementation](https://github.com/universal-ctags/ctags/blob/v6.2.1/parsers/markdown.c#L77-L103)

The front matter oracle starts at byte zero with a `---` or `+++`
marker on its own trimmed line. Within 200 following lines it needs
the matching closer or YAML's `...`, with at least one intervening
key line. The key consists of ASCII letters, digits, underscores,
periods or hyphens and is followed by optional ASCII whitespace
and `:` or `=`. Every byte through the closer except CR and LF is
blanked before parsing. Original offsets and line numbers are
preserved.

## Development bars

| Bar | Result |
| --- | --- |
| A1 | 11,144 spans in 1,721 files. Every expected source range and every emitted span matched, including all UTF-8 byte coordinates. |
| A2 | 300 equal-stream pairs with distinct bytes, and 300 near-miss pairs. Each of the six kinds used 50 sites over 30 distinct sections. The native pool contained 4,826 signature classes and 7,395 nonempty body classes. 325 admitted sections had no body value. |
| A3 | 80 each of body changes, heading-level changes, position-only blank-line insertions, heading-like fence insertions and new sections. Zero disagreements. |
| A4 | 23 natural container files and seven seeded ones. Ten seeded files for each other v3 withholding cause. All incumbent symbols in those files withheld. |
| A5 | 65 natural front matter files with a heading. All heading sets matched and no prepended control was needed. |
| A6 | 1,831 incumbent door documents and 1,831 `ExtractDoc` results matched their baseline after removing only the optional new door fields. The Markdown door golden changes by those additions. Extractor Markdown goldens pass. Five schema goldens reflect the published description updates. |
| A7 | The grader rejected all ten mutations, including an admitted setext file and a symbol on a generated file. |
| A8 | 11,144 of 11,797 native headings admitted (94.46%) after 367 generated and 286 M7 withholds. |

The registered seed is 740053. A2 equal-stream pairs comprise 100 each
of CRLF copies, added edge blanks and removed edge blanks. The
near-miss strata cover trailing spaces, interior blank lines, tabs
turned to spaces, fenced byte changes, moved paragraph line breaks
and joined lines. A3 prefers distinct sections, and unused preference
slots can use other sites of the same kind. Required strata retain
their own floors. Both native eligibility and the prepared 1,067
mutation inputs reproduced byte for byte.

The independent operator owns the holdout preflight and the one
released reader campaign. LX-74c owns the Markdown delta and its
matrix evidence.
