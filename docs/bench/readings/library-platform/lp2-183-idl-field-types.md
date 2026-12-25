LP2-183 verdict: MISS

# LP2-183: the declared type of an IDL field

Bar: protobuf types agree with the descriptors at 1.000, OpenAPI types agree with a second walk of the parsed
document at 1.000, and a seeded type change in at least 300 fields is reported in all of them.

Both agreement bars are met. The seeded bar is missed: 1483 of 1512 changes are reported. No miss is silent. Each
of the 29 has an unknown row in `treedelta -facts`.

| Format | Native fields | Compared | Agreed | Of those unknown | Seeded | Reported | Missed, masked | Missed, oversize |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| protobuf | 12302 | 12302 | 12302 | 0 | 1155 | 1136 | 19 | 0 |
| OpenAPI | 23910 | 23910 | 23910 | 3667 | 357 | 347 | 0 | 10 |

- Masked: the field's name reads as a credential name, so the reader masks the value as `***`. The row reads
  `value-withheld`. `idl.field` has had the same mask since LP2-41. A declared type is not a secret, so
  `pkg/lang/redact.go` could exempt these two keys. That file is outside this row.
- Oversize: the github and stripe documents are over the per-file limit of `treedelta`. The path reads `oversize`.
- A field whose type reads unknown on both sides shows no change and no unknown row. This is 3667 of 23910
  OpenAPI fields (0.153): composed, inline, untyped and map forms.

## Method

`calibration/oracles/lang-library/lp2-183/grade.py` with buf v1.76.0. The corpus, pins and sample rule are those
of LP2-41: 365 protobuf files graded and 4 refused by buf, and 85 OpenAPI documents. Types are read from the
extractor's document result. The second walk is in `lp2-183/dump`. It decodes with `encoding/json` and `yaml.v3`
and shares no code with the extractor. A written protobuf type name agrees when it is a suffix of the resolved
name. Seeded changes are up to 5 fields of each file, the lowest sha256 of the name first. Both OpenAPI sides of
a seeded pair are written again as JSON.
