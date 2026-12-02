LX-4a verdict: PASS

# Bounded tree reads and exact name search

The SDK inventories a tree up to an entry limit. It reads files in logical
path order and charges attempted bytes against the total budget. A path
skipped at the inventory, file, byte or time bound carries its reason.
An unenumerated directory skip covers its subtree. The in-memory worker
pool defaults to up to four workers, 16,384 inventory entries, 4,096 files,
64 MiB of input, the language door's per-file bound and 30 seconds.

The CLI acquires a directory once and uses that root's filesystem for
the full read. Special entries, symlinks and unreadable paths are
disclosed in the skip summary. The tree's names and bytes are untrusted. The filesystem is assumed unchanged during one read.
Find runs one in-process reader. It emits exact, prefix or glob name
matches from complete file reads. The final JSON Lines summary gives
the number of files read, skipped paths and output truncation. A skip
with invalid UTF-8 has an escaped display path and base64 path_bytes.

## Proofs

- Tree tests cover deterministic ordering, one and four workers,
  bounded inventory, files, bytes and time, and incomplete input.
- Find's public golden and closed JSON Lines schema cover name match
  modes, filters, the output cap, and incomplete input disclosures.
- The cookbook executes find and validates its output against the
  embedded schema. The published schema and API snapshots match.
- Incumbent links and inventory results retain their earlier bytes.

## Pinned throughput

The HLP-1 selection fixes all 13 source snapshots. COV-M3 selects regular tracked Go files. The COV-0 pools select regular tracked Python files and the fixed JavaScript and TypeScript prefixes and extensions. The benchmark checks each full commit, clean checkout, file count and any frozen selection digest using the existing HLP corpus loader. It stages only the selected files to an in-memory filesystem and times one call per subject at one worker followed by one call at four workers, with a two-minute measurement timeout per call. The timing includes tree inventory, admission, reader initialization and extraction. Each pair also compares the entire byte-serialized tree outside the timed interval. These numbers describe in-memory throughput. They set no speed bar.

| Dialect | Subject | Pin | Read | Complete | Symbols | Workers 1 files/s | Workers 1 symbols/s | Workers 4 files/s | Workers 4 symbols/s |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|
| go | cli | `45ffa3c668f7` | 737 | 737 | 9,158 | 2,816.5 | 34,998.3 | 8,585.8 | 106,687.3 |
| go | cobra | `40b5bc1437a5` | 36 | 36 | 775 | 1,659.7 | 35,729.8 | 3,793.8 | 81,672.8 |
| go | prometheus | `9ec59baffb54` | 618 | 618 | 15,833 | 1,583.3 | 40,562.8 | 4,840.8 | 124,018.8 |
| javascript | eslint | `a438ec39512c` | 389 | 389 | 3,363 | 427.9 | 3,699.1 | 475.0 | 4,106.2 |
| javascript | openlayers | `88fc44564552` | 373 | 373 | 4,840 | 302.5 | 3,924.7 | 311.6 | 4,043.7 |
| javascript | webpack | `5a106753839f` | 746 | 746 | 14,602 | 221.9 | 4,343.7 | 229.0 | 4,482.9 |
| python | attrs | `c8bb9bfaa284` | 56 | 56 | 2,916 | 254.2 | 13,237.6 | 333.4 | 17,360.2 |
| python | fastapi | `864b569cf845` | 1,175 | 1,175 | 9,705 | 1,316.7 | 10,875.7 | 1,591.2 | 13,142.3 |
| python | flask | `22d924701a6a` | 83 | 83 | 2,009 | 498.8 | 12,072.2 | 516.0 | 12,489.9 |
| typescript | fp-ts | `669cd3ed7cb5` | 204 | 204 | 9,283 | 133.6 | 6,079.8 | 141.9 | 6,459.4 |
| typescript | headlessui | `d13526d02a2d` | 201 | 201 | 2,528 | 218.0 | 2,741.6 | 224.8 | 2,827.2 |
| typescript | react-bootstrap | `8b1cb721001c` | 233 | 233 | 1,962 | 415.1 | 3,495.0 | 426.3 | 3,589.3 |
| typescript | rxjs | `72bc92191ab9` | 586 | 586 | 6,594 | 459.0 | 5,164.7 | 479.8 | 5,398.4 |

The report matched byte for byte at both worker counts for all 13 subjects.

The 13 selections contain 5,437 files and 83,568 symbols. Compiled find emitted 83,561 byte-equal lines on the same selections, including the summaries.

Reproduce with the pinned HLP manifest using the command below.

`FATHOM_LP8_CORPUS=<manifest> go test -count=1 -v ./pkg/lang/view -run '^TestLX4PinnedTreeThroughput$'`
