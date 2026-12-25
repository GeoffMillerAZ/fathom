LP2-188 verdict: PASS

# LP2-188: end lines of `.proto` declarations

Bar: the start and end lines of messages, enums, services and RPCs equal the source positions of the descriptors the
protobuf compiler builds, at 1.000 in every read file of the pinned corpus of LP2-41, over at least 2,000
declarations.

Met: 3856 of 3856 agree, in 368 read files. No symbol lacks a matching declaration.

| Kind | Declarations |
| --- | --- |
| message | 2910 |
| enum | 451 |
| service | 63 |
| rpc | 432 |

- Compiler: protoc 37.1 with `--include_source_info`.
- Corpus and sample: the protobuf pins of LP2-41 and its rule, up to 150 files of each project, the lowest sha256 of
  the path first.

| Project | Files | Input digest |
| --- | --- | --- |
| googleapis | 150 | f4159c3b6f12 |
| grpc-proto | 27 | 228048105409 |
| opentelemetry | 11 | 205cf445164c |
| protobuf | 108 | 32be4de748fe |
| temporal | 72 | c8fa856d760e |

- Not graded: 1 file of protobuf that the reader does not read whole, and 2 whose imports are not in the corpus.
- Not in the share: 8 proto2 groups, which are not symbols, and 129 `extend` blocks, which are symbols and have no
  descriptor. A test proves the end of an `extend` block.
- No byte range is added. `at`, `window` and `outline` answer from lines.

Run again with `calibration/oracles/lang-library/lp2-188/grade.py WORK PROTOC FATHOM_LANG`.
