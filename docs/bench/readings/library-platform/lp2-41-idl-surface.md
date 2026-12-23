LP2-41 verdict: NOT RUN

# LP2-41: the IDL surface family against buf and oasdiff

Bar: the surface agrees with the buf and oasdiff surface listings at 1.000 on the pinned corpus.

No comparison was made. buf and oasdiff were not installed and no recorded output of them is in the repository. No
corpus was pinned. Only hand-written fixtures hold the family: `internal/extractor/idlsurface_test.go`.

## What the family reads

- `idl.type`: messages, enums and services of a `.proto` file. Named schemas of an OpenAPI or Swagger document.
- `idl.field.<name>`: message fields, and the direct properties of a named schema. The value is `optional`,
  `required` or `unknown`.
- `idl.operation`: rpcs, and method and path pairs under `paths` and `webhooks`.
- `idl.unread`: the reason the facts of an entity may be short.

## What it does not read

- Enum values, rpc request and response types, field types and field numbers.
- Operation parameters, request bodies and responses.
- Fields of a schema written inline or nested. These are reported as `inline` or `nested`.
- Fields that come through `$ref` or composition, and the fields of a protobuf `extend` block. These are reported.
- A protobuf file that does not parse gives no surface facts and reads as incomplete.
