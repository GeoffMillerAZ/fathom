# LP2-203: names of nested `.proto` declarations

Date: 2026-12-25. Mark: full names equal those of the protoc descriptors, 1.000 of at least 2,000 messages, enums
and RPCs, with no two declarations of a file on one key. **Met: 3,642 of 3,642, no declaration on a shared key.**

## Method

`calibration/oracles/lang-library/lp2-203/grade.py` with protoc 37.1. A declaration agrees when `fathom-lang extract`
lists its kind, full name without the proto package and start line. `calibration/oracles/protoc-descriptors` was not
used, because it writes short names only. The script reads the descriptor set as LP2-188 does.

Corpus and sample rule are those of LP2-41: the 150 `.proto` files with the lowest sha256 of their path, or all.

| Project | Commit | Files graded | Digest of inputs |
| --- | --- | --- | --- |
| googleapis/googleapis | 172e6463a2df | 150 | f4159c3b6f12 |
| grpc/grpc-proto | a0515b76877f | 27 | 228048105409 |
| protocolbuffers/protobuf (`src`) | b79e03025205 | 108 | 32be4de748fe |
| bufbuild/protovalidate (not in LP2-41) | 4baed765070e | 48 | b3410e8bf17c |

## Result

- Messages 2,982, enums 368, RPCs 292. All agree. No symbol of these kinds lacks a descriptor.
- 12 proto2 groups are not symbols. Declarations inside a group carry the group name.
- 167 `extend` blocks are symbols with no descriptor. They keep the written name. In 59 cases the key of an
  `extend` block equals the key of a declaration of the same file. An extend block is not a declaration, so the mark
  does not count them, but `delta` cannot tell such a pair apart.

## Files not read

- protobuf `google/protobuf/unittest_custom_options.proto`: not read whole by the extractor.
- protobuf `google/protobuf/compiler/ruby/ruby_generated_code.proto` and `ruby_generated_code_proto2.proto`: an
  import is not in the corpus.
- protovalidate, under `tests/migrate` in its proto roots: 25 files import one that is not in the corpus. protoc
  refused `field_msglit.removed`, `message.removed`, `mixed.removed` and `mixed.removed_replaced`.
