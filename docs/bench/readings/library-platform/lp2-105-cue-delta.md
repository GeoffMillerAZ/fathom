# LP2-105: CUE delta, short reading

TestDeltaCUE compares `delta` on CUE with CUE's own parser. It is a short
reading, so the CUE `delta` view reads partial and not proven.

## Counts

| Measure | Count |
| --- | ---: |
| Base fixtures | 1 |
| Seeded edits | 38 |
| Expected entries | 82 |
| Edits whose entries differ from the parser | 0 |
| Edits that read partial | 0 |

Run: `go test ./pkg/lang/view -run TestDeltaCUE`. The test logs no counts.
The two totals are `len(cueDeltaEdits)` and `total` in the test.

## What is compared

Fields reached through plain struct braces, under a name written once. They
are reported as added, changed or removed.

## What is a residual

`delta` compares none of these and names them as residuals:

- the file as a whole, the package clause and imports
- `let` declarations and pattern constraints
- a name written more than once
- a field whose scope is not a plain struct
- a file with CRLF line ends, a byte order mark or a parse error, which has
  no fingerprint

## Limits

- One hand-written fixture. No native corpus and no holdout.
- The oracle and the reader use the same CUE parser.
