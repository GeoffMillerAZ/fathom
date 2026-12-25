LP2-41 verdict: PASS

# LP2-41: the IDL surface family against buf and oasdiff

Bar: the surface agrees with the buf and oasdiff surface listings at 1.000 on the pinned corpus.

The second grade, after LP2-140, meets it. No native entry is neither listed nor covered, no listed entry is one
the native tool lacks, and no listed required-ness differs. All 10 files the first grade found refused read whole,
and no graded protobuf file reads incomplete. The bar LP2-140 set was at least 9 of the 10.

| Format | Kind | Native | Agreed | Unknown | Missing, not covered |
| --- | --- | --- | --- | --- | --- |
| protobuf | type | 3420 | 3420 | 0 | 0 |
| protobuf | field | 12302 | 11480 | 822 | 0 |
| protobuf | operation | 432 | 432 | 0 | 0 |
| OpenAPI | type | 4894 | 4894 | 0 | 0 |
| OpenAPI | field | 23910 | 23900 | 10 | 0 |
| OpenAPI | operation | 3268 | 3268 | 0 | 0 |

Unknown share: protobuf 822 of 16154 (0.051). OpenAPI 10 of 32072 (under 0.001). The protobuf unknowns are the
required-ness of fields in two files, `unittest.proto` and `unittest_fuzz_extensions.proto`, which set a presence
default that is not read. The first grade counted 82 of them, because it could not read `unittest.proto`.

The corpus and sample rule are those of the first grade, with two protobuf projects added. They were pinned in
`grade.py` before the run.

| Project | Commit | Files graded | Digest of inputs |
| --- | --- | --- | --- |
| open-telemetry/opentelemetry-proto | 0373fe874d44 | 11 | 205cf445164c |
| temporalio/api | 13ddbfdd06c1 | 72 | c8fa856d760e |

The other seven projects have the file counts and digests of the first grade. The same files are not graded.

## What the parser refused

The parser is github.com/emicklei/proto v1.14.3, the latest version. `blankProtoConstructs` writes spaces over
each construct before the parse. None of them declares a message, field, enum or operation.

| Construct | Parser error | Files under `src/google/protobuf` |
| --- | --- | --- |
| `import option "x";` | `found "option" but expected [import classifier weak\|public\|quoted]` | `edition_unittest`, `late_loaded_option_user`, `sample_messages_edition`, `unittest_legacy_features`, `unittest_no_field_presence`, `unittest_no_package`, `unittest_string_type` |
| `local` or `export` before a message or enum | `found "local" but expected [.proto element ...]` | `cpp_file_options`, `json_enumvalue_options` |
| A comment inside an `extensions` statement | `found "//..." but expected [range integer]` | `unittest` |

A file the parser still cannot read states `idl.unread` for the whole file, with an empty entity.

## First grade, as history

The first grade failed. The parser refused 10 graded files that buf builds. Those files read as incomplete
and gave no surface fact, so no `idl.unread` covered their 2082 entries. All other entries agreed or were unknown.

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

## Method of the first grade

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

## Files that disagreed

Paths are under `src` in protocolbuffers/protobuf. All read as incomplete then.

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
