LX-54c development verdict: PASS

# LX-54c Python exact-node fingerprints

The development proof covers the three pinned Python selections. The fact
reads proven after the T47 and T65 holdouts. LX-54 remains the open breadth row.

## Count before build

Base `03723b6f3`. FastAPI 0.119.1 at `864b569cf8453654fc3bc2c64108c0f644e2918c`,
Flask 3.1.3 at `22d924701a6ae2e4cd01e9a15bbaf3946094af65`, and Django 5.2.9
at peeled commit `c14b756185c88f7f2eb745ff061f3c221fea9de7`. The population
is every regular tracked Python source on the three pins. The first
count used both start and end lines. T43a uses start line, written name
and kind. The delivered node ends at the last token of the final suite
statement, at the CPython AST end.

| Subject | Files | Emitted | Original eligible | T43a eligible | Eligible decorated |
|---|---:|---:|---:|---:|---:|
| fastapi | 1,175 | 9,705 | 6,183 | 6,183 | 1,699 |
| flask | 83 | 2,009 | 1,708 | 1,708 | 623 |
| django | 2,820 | 61,735 | 43,584 | 43,604 | 5,986 |
| **T43a pooled** | **4,078** | **73,449** | **51,475** | **51,495** | **8,308** |

The original eligible share was 70.08%, including 8,307
decorated definitions. The T43a share is 70.11%.
The exact byte-span check admitted every one of the twenty definitions
recovered by the start-only match. Eligibility floors were 200 emitted
symbols and 20% typed eligibility.

| Cause | Original ineligible | T43a ineligible |
|---|---:|---:|
| Class and instance members | 17,682 | 17,682 |
| Chained or unpacked writes | 9 | 9 |
| Native syntax refusal | 2 | 2 |
| No assigned value | 1 | 1 |
| Assignment outside the direct module scope | 183 | 183 |
| Synthetic module symbol | 4,077 | 4,077 |
| End-line match failed, then recovered at the native start | 20 | 0 |
| **Total** | **21,974** | **21,954** |

## Regions and context

Functions, methods and classes start at their inner declaration.
Decorators are outside the node. A direct single-target module assignment
covers its target through the end of the RHS. Its signature includes
an annotation when present. The Python lexical stream preserves logical
statement boundaries and relative suite indentation, with exact bytes
for each literal. An f-string is one token, including replacement-field
comments. Ordinary comments and whitespace outside strings do not enter
the values. The digest is an exact lexical comparison of the admitted
streams. It has no runtime preservation claim.

Context hashes the leading module future imports, the nearest enclosing
class name and the declaration's ordered decorators. A misplaced future
import withholds context. No bytes leave the reader. A non-UTF-8 source,
BOM, non-UTF-8 cookie, incomplete grammar read or syntax shape outside the
cut withholds the exact node.

## Preregistered native counts

CPython 3.13.16 supplied AST and tokenize independently of the product.
The B2 copy inserted spaces only away from first tokens of physical lines,
with whole strings and comments protected. Ruff 0.16.8 used
`format --isolated --target-version py313`.

| Native pool | T43 first count | T43a/T44 recount |
|---|---:|---:|
| B2 changed own span and equal streams | 51,368 | 51,368 |
| B2 pairs with changed streams | 127 | 127 |
| B7 existing exact node bytes, shifted start | 1,606 | 1,606 |

One Django file was refused by CPython. No Ruff or transformed-file
refusals occurred. B7 used FastAPI 0.119.0 `2e721e1b`, Flask 3.1.2
`2c1b30d0`, and Django 5.2.8 `47fe39af` as preceding release commits.
The respective B7 counts are 286, 348 and 972. Three virtual dedents at
the starting boundary had entered the first B7 signature comparison.
The recount treats those enclosing-suite boundaries as outside the node.
One B7 pair has a changed context because its written context changed.
Its body and signature compare equal.

## Development replay

| Bar | Functions | Methods | Classes | Assignments |
|---|---:|---:|---:|---:|
| B1 repeats | 125 | 125 | 125 | 125 |
| B2 | 7405 | 28179 | 11641 | 4270 |
| B3 | 80 | 80 | 80 | 80 |
| B4 | 0 | 0 | 0 | 100 |
| B5 | 55 | 55 | 55 | 55 |
| B6 | 80 | 80 | 80 | 80 |
| B7 | 522 | 829 | 197 | 58 |
| B8 | 7405 | 28179 | 11641 | 4270 |

- B1 keeps the shared length-framed encoder's 200 prefix ambiguity pairs
  and 2,000 seeded streams, and adds 500 Python re-reads.
- B2 matches both sides of the native comparison on all 51,368
  equal-stream changed spans and all 127 changed-stream
  pairs. Both sides require agreement for body, signature and context.
- B3 matches 320 seeded edits, including 41 signature changes and 279
  body changes across the four shapes. Three proposed sites had no
  eligible edit and were counted before projection.
- B4 changes one assignment on each of 50 shared lines. The other
  50 assignments preserve whole ranges relative to the authored input
  and all three values.
- B5 shifts 220 declarations using ordinary comments and blank lines
  and matches all authored offsets and values.
- B6 matches 320 grammar-safe, indentation-preserving ordinary comment
  edits. Thirty-eight assignment candidates and one class lacked an
  interior comment site and were skipped. A preliminary control put continuations at
  column zero; CPython accepted them but the reader withheld or failed
  to emit five symbols. That first result of 315 comparable cases is
  retained. Keeping the continuation at its authored nesting depth
  gives 320 comparable cases with no wrong value on the rerun.
- B7 matches body and signature for every moved span, and compares
  context independently. B8 matches every admitted raw range in the
  three pinned selections in both directions, with no extra range.
- B9 admits 51,495/73,449 emitted symbols and keeps
  all ineligible reasons visible by the existing withheld set.
- The door fixtures cover class renames changing only context, leading
  future imports, withheld context for a misplaced import, decorator
  order and presence, f-string comments, and raw inner spans.

No holdout was run. The architect names two unseen subjects after this
development result. The independent run is still owed.

## FIX 1 physical line coordinates

The first cold review found that a Python definition with bare carriage
returns kept its raw byte range and received LF-only display coordinates.
The Python fingerprint node index now also counts a bare carriage return as
a physical line ending. CRLF counts as one ending, and columns count
authored UTF-8 bytes. The parser input, token bytes and shared coordinate
policy for other readers stay as before.

CPython 3.13.16 agreed with the public reader on all 56 exact node spans
across 28 controls in both transports. The controls cover all 27 combinations
of LF, CRLF and bare CR at three physical boundaries, plus a bare-CR control
ending at EOF. Removing only fingerprint node line and column fields gave
identical r1 and r2 output. Every frozen development replay from B1 through
B8 kept its r1 aggregate result.

## Consumers under T43a and T44

Delta returns the existing Python residuals and compares fingerprints
only for Go. Review keeps the Go gate for symbol entries and properties.
Q14 loads body fingerprints only from files declaring dialect Go. Across
exact baseline and candidate binaries, the Python delta and review
documents and the SQL kit were byte-identical. Q14 returned no rows for
either Python export. Extract, rows, find, at and annotate matched after
projecting out only the newly carried Python fingerprint fields.

Delta would otherwise derive partial from Python's proven read and
partial fingerprint fact. Its Python view evidence caps it at unmeasured
for LX-54d. Review also derives partial from its any-of facts. Its
generic fallback does not cap registered dialects, so a Python-specific
unmeasured review cap is registered under LX-43. No other shipped view
depends on fingerprint or derives from review. The planned treedelta
is outside this delivery.

## Tool identities

- 3.13.16
- python3.13 c2d16fe8332897836229aff307d1d9cb32432d405fa889f342ffe1830b1608c5
- ast.py 7514eb7df98b1b76eab160ca2a83e6e9a9f3219a4659808cd9fd278b524ede1b
- tokenize.py 1369f7f9e57c722d1627333b705aabfaf943c24680920942e773fd4e1776be2e
- token.py 1d2ab814992e6afbd6f1e5323edcddd681f65f7679ad1eb87fe1357a433a5bdf
- Ruff 0.16.8 wheel SHA-256 7ea781c7f2afba8c6a505ea0fb3f994020249e0c450635f5381286fea6b46170
- Ruff executable SHA-256 71f417319c8c4d45562034b44a4ff08e5a1b3dddab5b5c42d5df9800e86a6084
