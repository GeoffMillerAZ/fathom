LP2-183 verdict: PASS

# LP2-183: the declared type of an IDL field

Bar: protobuf types agree with the descriptors at 1.000, OpenAPI types agree with a second walk of the parsed
document at 1.000, and a seeded type change in at least 300 fields is reported in all of them.

All three bars are met. The seeded share is 1502 of 1502.

| Format | Native fields | Compared | Agreed | Of those unknown | Seeded | In share | Reported | Oversize, apart |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| protobuf | 12302 | 12302 | 12302 | 0 | 1155 | 1155 | 1155 | 0 |
| OpenAPI | 23910 | 23910 | 23910 | 3667 | 357 | 347 | 347 | 10 |

- Oversize: the github and stripe documents are over the read limit of `treedelta`. The path reads `oversize`.
  Their 10 seeded changes are counted apart and are not in the share.
- A type that reads unknown on both sides cannot be compared. This is 3667 of 23910 OpenAPI fields (0.153):
  composed, inline, untyped and map forms. A changed file has one `type-unread` row with their count. A test
  proves the row. The corpus run does not grade it.

## First result: MISS

1483 of 1512 seeded changes were reported. Both agreement bars were met with the counts above.

- 19 protobuf changes were masked. The field's name read as a credential name, so the value read `***`. The
  name of an IDL field no longer masks its presence or type. The other masking rules still apply.
- 10 OpenAPI changes were in the two oversize documents and counted in the share.
- A field that read unknown on both sides had no unknown row.

## Method

`calibration/oracles/lang-library/lp2-183/grade.py` with buf v1.76.0. The corpus, pins and sample rule are those
of LP2-41: 365 protobuf files graded and 4 refused by buf, and 85 OpenAPI documents. Types are read from the
extractor's document result. The second walk is in `lp2-183/dump`. It decodes with `encoding/json` and `yaml.v3`
and shares no code with the extractor. A written protobuf type name agrees when it is a suffix of the resolved
name. Seeded changes are up to 5 fields of each file, the lowest sha256 of the name first. Both OpenAPI sides of
a seeded pair are written again as JSON.
