LX-4b verdict: PASS

# Witnessed search-hit annotation

The command acquires the root once. An absolute hit can use the spelling
supplied to acquire the root or a prefix that identifies the acquired directory.
The command checks the written suffix relative to that root. The suffix admits
direct components and refuses any written `..` component. An ambiguous or
unwitnessed hit carries its original record and a reason. Invalid UTF-8
remains recoverable as base64.

The command reads content once per admitted root-relative file and reuses
the index for subsequent records. It writes one JSON line per complete input
record. Standard Ctrl-C behavior applies during each output write. The
command reuses the LX-4c read and child cancellation machinery.

## Controls

The tests cover a colon in the path, brackets and punctuation in tracked
names, two witnessed splits, an unwitnessed path, a symlink path, an invalid
line number and invalid UTF-8. A symlink followed by a parent traversal in
the root argument acquires the actual directory. An exact absolute spelling
through a root symlink resolves alongside the corresponding relative hit.
A symlink within the suffix and an outside hard link both remain unknown.
The FIX 2 control reproduces native traversal through a search-only directory
on the staged reader. The narrowed reader preserves a direct hit and withholds
written parent steps through directories at modes `0500`, `0100`, and
`0400`. Each refused row retains its input and `unwitnessed-path` reason.
The finite input control compares each
exact result against the matching `at` query, including CRLF and a final
record without a newline. A read error midway through a record preserves
its incomplete bytes as unknown. The embedded schema validates the stream,
and the cookbook executes a search piped into annotation.

## Frozen replay

The preregistered sample takes the first four paths in byte order from each
of the existing 13 pinned tree selections. It checks the selected Git blob
bytes and reads the first, middle and final physical line of each file.
It compares all 156 positions across 52 files with `at` at the same path
and line, then reverses the input order and compares corresponding rows.
This samples the exact-hit behavior. The full tree-reader corpus remains in
the LX-4a reading.

Recorded sample SHA-256
`8609cdf4f5647b7a9574ddfc4052bc89c07fa761b9cb4605cc466ac0650b1579`.

The logical sample digest without checkout paths is `d91b08ee5ccd91a848adbd3e283794a015f4ccf6d3d8b3c89989f5d896ad454d`.

## Local replay results

On the local LX-4c r2 composition, all 156 rows matched the corresponding
`at` outcome, including the enclosure when present. Reversing the input
reversed the rows without changing their content.

| Dialect | Positions | Found | None | Withheld | Files per second across pins | Found rows per second across pins |
|---|---:|---:|---:|---:|---:|---:|
| go | 36 | 23 | 13 | 0 | 57.4–62.6 | 109.6–124.3 |
| python | 36 | 36 | 0 | 0 | 10.9–11.1 | 32.8–33.4 |
| typescript | 48 | 48 | 0 | 0 | 4.4–4.8 | 13.2–14.3 |
| javascript | 36 | 36 | 0 | 0 | 6.0–6.1 | 18.0–18.3 |

The elapsed time includes the standalone reader processes. There is no speed bar.

The FIX 2 replay retained all 156 agreements across 13 pins, with 143 found,
13 none, and zero withheld. All per-subject result counts match the previous
reading. The replay checked the frozen commits, selected file counts, recorded
selection digests and source blob bytes.
