LX-55 shared range verdict: PASS

# Authored source ranges

`lang.SourceRange` identifies a position pair by zero-based byte offsets in
one file. Each offset also has a one-based line and UTF-8 byte column.
The start is inclusive and the end exclusive in both representations. The
line and column use uint64 so an exclusive EOF at the largest supported
byte offset has a representable column. The line after an LF begins
at column one. A CR, byte order mark, multibyte identifier, astral character,
escape sequence or invalid UTF-8 contributes its authored bytes.

`lang.NewSourceIndex` derives the two representations from one source read.
It retains the line starts and size. `Range` accepts an empty position pair,
including at EOF, and refuses reversed or out-of-bounds offsets.

`TestSourceRangeUsesAuthoredBytes` checks BOM, CRLF, non-ASCII and astral
spelling, escapes, invalid UTF-8 and two same-line identifiers. It compares
every valid offset pair in the control with a direct byte count.
`TestSourceRangeRepresentsExclusiveEOFAtMaxInt` checks the arithmetic
limit without allocating a large source. `TestSourceRangePublicAliasContract`
pins the public alias fields, field types, JSON names and Range signature.
`TestSourceRangeWire` fixes the additive JSON field names. The existing
line-only results keep their published coordinates. This commit supplies
shared machinery for LX-55a and later position consumers.

The reusable shape is published in `docs/schema/source-range.schema.json`.
