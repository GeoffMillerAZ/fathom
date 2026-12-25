# LP2-72b: the fact delta on the IDL surface

This file fixed the commit rule and the change table before the first run.

    go run . -work DIR -protoc PROTOC -oasdiff OASDIFF -lang FATHOM_LANG

protoc 29.3 and oasdiff v1.46.0. DIR receives bare partial clones, one result file per case and `report.txt`.
A second start goes on from the saved cases. `-limit 3` is the timing trial.

## Commit rule

- The projects and pins are in `main.go`. Each has a permissive license.
- Candidates are the non-merge commits of the pin that touch the project's paths, ordered by the SHA-256 of the
  commit id.
- A commit gives its files with status M under those paths, ordered by the SHA-256 of the path, at most 5.
  Renames are off. A commit with no such file is passed over.
- Each project takes the first `quota` commits.
- Proto2 projects take a second set of the same size from the commits whose diff adds or drops a line that starts
  with `required`.
- When a count is short, quotas are raised in the same order before the grade. No commit is seeded or picked by hand.
- A file is left out and named when protoc cannot resolve its imports, or protoc or oasdiff refuses a side.
- protoc include roots: the paths in `main.go`, the folders above the file, and every folder named `proto`.

## Change table

Entity is the name without the protobuf package or the file stem.

| Native change | Template | Counted as |
|---|---|---|
| message, enum, service or named schema added or removed | `idl.type` | type |
| message turned enum or back | `idl.type` changed | type |
| field added or removed | `idl.field.<n>` and `idl.fieldtype.<n>` | field |
| declared type of a field differs | `idl.fieldtype.<n>` changed | field |
| required-ness of a field on both sides differs | `idl.field.<n>` changed | required-ness |
| rpc or `METHOD path` added or removed | `idl.operation` | operation |

Package rule, added for the second reading: when the protobuf package differs, the delta gives one changed
`idl.package` row. That row accounts for every native change of the file that is only the new prefix. Such a change
is one that vanishes when the old names carry the new prefix. Without the row it is absent.

- protobuf: the file's descriptor on each side, source info dropped, paired by full name. The declared type is the
  kind, the type name, `repeated` and the key and value of a map. Required is the `required` label or
  `LEGACY_REQUIRED`. Extension fields are outside the family.
- OpenAPI: `oasdiff diff -f json`. Under `components.schemas` each `$ref` to a schema is first written as
  `title: "#Name"`, so that a change inside a referenced schema is not read as a change of the field that names it.
  Names of fields and operations under an added or removed schema or path are listed from the side that has them.
  A field type differs when oasdiff reports `type`, a listed `format`, a `#` title, `allOf`, `anyOf`, `oneOf`,
  or one of these under `items` or `additionalProperties`. Members of a composed schema and nested fields are
  outside the family.
- A delta row agrees when a native change has the same entity, key and change. `idl.unread` rows are neither a
  surface row nor an unknown. They do count as a row on an equal commit.
- An unknown covers a change when it names the file, its entity is empty or equal, and its template is empty,
  equal, or a `.*` prefix of the key.
- The unknown share is the native changes with a key that is absent but covered, over all native changes.
- An equal commit has every chosen file read, and no native change. It must give no change row.
