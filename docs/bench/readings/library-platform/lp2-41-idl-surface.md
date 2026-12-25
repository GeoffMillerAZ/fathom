LP2-41 verdict: FAIL

# LP2-41: the IDL surface family against buf and oasdiff

Bar: the surface agrees with the buf and oasdiff surface listings at 1.000 on the pinned corpus.

The bar is missed on protobuf. The parser refuses 10 graded files that buf builds. Those files read as incomplete
and give no surface fact, so no `idl.unread` covers their 2082 entries. All other entries agree or are unknown.

| Format | Kind | Native | Agreed | Unknown | Missing, not covered |
| --- | --- | --- | --- | --- | --- |
| protobuf | type | 2472 | 2085 | 0 | 387 |
| protobuf | field | 8947 | 7172 | 82 | 1693 |
| protobuf | operation | 290 | 288 | 0 | 2 |
| OpenAPI | type | 4894 | 4894 | 0 | 0 |
| OpenAPI | field | 23910 | 23900 | 10 | 0 |
| OpenAPI | operation | 3268 | 3268 | 0 | 0 |

Unknown share: protobuf 82 of 11709 (0.007). OpenAPI 10 of 32072 (under 0.001). The share does not count the
entries of the refused files. No listed entry is one the native tool lacks, and no listed required-ness differs.

## Method

`calibration/oracles/lang-library/lp2-41/grade.py` with buf v1.76.0 and oasdiff v1.46.0. It reads the extractor's
document result, not the CLI output, so file routing is not graded.

- Protobuf: `buf build -o -#format=json`, one file with its imports at a time.
- OpenAPI operations and schemas: `oasdiff diff EMPTY SPEC -f json`. Operations, fields and required-ness:
  `oasdiff diff STUB SPEC`, where the stub has empty path items and `{type: object}` named schemas.
- Sample: for each protobuf project, the 150 `.proto` files with the lowest sha256 of their path, or all of them.

| Project | Commit | Files graded | Digest of inputs |
| --- | --- | --- | --- |
| googleapis/googleapis | 172e6463a2df | 150 | f4159c3b6f12 |
| grpc/grpc-proto | a0515b76877f | 27 | 228048105409 |
| protocolbuffers/protobuf (`src`) | b79e03025205 | 105 | 7f5302f8e0c6 |
| github/rest-api-description | 969698b2f8d0 | 1 | b3f649c1d908 |
| stripe/openapi | 2b75040c793d | 1 | a0414330e1d8 |
| kubernetes/kubernetes (`api/openapi-spec/v3`) | 99bf58449c7b | 64 | 76ec4f26b40e |
| OAI/learn.openapis.org (`examples/v3.*`) | e2a7747e4483 | 18 | d7a632dbc1c4 |

Not graded:

- digitalocean/openapi at 535aaebf0833: oasdiff refuses to load it.
- protobuf: buf refused 4 files, and 2 import a file that is not in the corpus.
- stripe's `openapi.spec3.json` is one 5 MB line. The extractor did not finish it in 2 minutes: finding a YAML
  value's position costs time that grows with the square of the line length. The YAML copy at the same commit is
  graded instead. This choice was made after the first run stopped there.

## Files that disagree

Paths are under `src` in protocolbuffers/protobuf. All read as incomplete.

- `google/protobuf/cpp_file_options.proto`
- `google/protobuf/edition_unittest.proto`
- `google/protobuf/json_enumvalue_options.proto`
- `google/protobuf/late_loaded_option_user.proto`
- `google/protobuf/sample_messages_edition.proto`
- `google/protobuf/unittest_legacy_features.proto`
- `google/protobuf/unittest_no_field_presence.proto`
- `google/protobuf/unittest_no_package.proto`
- `google/protobuf/unittest_string_type.proto`
- `google/protobuf/unittest.proto`

## Changed after the first run

A `group` inside an `extend` block declares a message, which was not listed. It is listed now and protobuf and
OpenAPI were graded again from nothing.

A property named `$ref` whose value is a mapping was read as a reference. It is a field now, and both formats were
graded again from nothing.

## What the family does not read

- Enum values, rpc request and response types, field types and field numbers.
- Operation parameters, request bodies and responses.
- Fields of a schema written inline or nested, or that come through `$ref` or composition.
- Operations under `callbacks`, `components.pathItems`, `query` and `additionalOperations`. These are `idl.unread`.
- Fields of a protobuf `extend` block. These are reported.
