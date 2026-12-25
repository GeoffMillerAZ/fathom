LP2-139 verdict: PASS

# LP2-139: one-line documents

Bar: counted steps grow by at most 2.2 per doubling for a one-line document of 1, 2 and 4 MB. The public
one-line file is read whole in at most 30 s on the build host. Every recorded answer in the tree is unchanged.

## Counted steps

`TestYAMLColumnMarksGrowWithSize` in `internal/extractor`. A step is one character walked to find a column.

| Size | Steps | Ratio |
| --- | --- | --- |
| 1 MiB | 67853866 | |
| 2 MiB | 135711209 | 2.00 |
| 4 MiB | 271427381 | 2.00 |

The count covers the column walk and the marks. It does not cover the walk over a flow collection to its end line,
which reads a byte once for each collection around it.

## Public file

stripe/openapi at 2b75040c793d, `latest/openapi.spec3.json`: 5355670 bytes, no line break, digest 7f66515eac9a.
Read with the `openapi` document dialect (`ExtractDoc`) on a Mac16,1.

| Reader | Time | Result |
| --- | --- | --- |
| Before | over 400 s | stopped by the test timeout |
| After | 0.63 s | complete, 12115 facts |

A CPU profile after the change shows no third place that grows with the square of the line.

`openapi/spec3.json` at the same commit is 8317513 bytes over 212923 lines, so it is not the one-line file.
`fathom-lang extract` skips both files as oversize, because its limit is 2 MiB.

## Other readers

`core.SourceIndex` counts columns in bytes from a search of the line starts. It never walked a line, so it is
unchanged. The JSON reader gives lines only, from the same kind of search, so it is unchanged too.
