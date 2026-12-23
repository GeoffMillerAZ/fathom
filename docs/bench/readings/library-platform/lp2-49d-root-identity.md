LP2-49d verdict: PASS

# LP2-49d: joining roots on ecosystem and package name

Go and npm met the bar. Cargo was not admitted by LP2-49b, so it joins no roots
and reads `ecosystem-unmeasured`. The Go result depends on one rule applied
after the first grade, described under "Changes after the first grade".

## Method

`calibration/oracles/lang-library/lp2-49d` splits each repository of its
`subjects.json`, at the pinned revision, into one root per workspace member. A
pair is an importing member directory and a target package. Its README gives the
commands. `record.json` holds every pair of both sides. Go 1.27.4 and npm
11.19.0 were used. `google-cloud-go` is limited to 20 listed modules.

## Result

The bar is precision 1.000 and at least 20 native pairs from at least three
repositories.

| Subject | Ecosystem | Roots | Matcher pairs | Agreed | Native pairs |
|---|---|---|---|---|---|
| etcd | go | 14 | 0 | 0 | 34 |
| google-cloud-go | go | 20 | 44 | 44 | 45 |
| grpc-go | go | 11 | 1 | 1 | 16 |
| opentelemetry-go | go | 31 | 0 | 0 | 115 |
| cli | npm | 17 | 27 | 27 | 27 |
| opentelemetry-js | npm | 50 | 51 | 51 | 224 |
| socket.io | npm | 13 | 5 | 5 | 13 |

| Ecosystem | Precision | Recall | Bar |
|---|---|---|---|
| go | 45/45 (1.000) | 45/210 (0.214) | met |
| npm | 83/83 (1.000) | 83/264 (0.314) | met |

The Go precision rests mostly on one repository, `google-cloud-go`.

## Why recall is low

- Go: `etcd`, `grpc-go` and `opentelemetry-go` wire their modules with
  `replace` directives. The dependency reader gives no external edge for a
  replaced module, so there is nothing to match.
- npm: a native pair is a declared dependency, and a matcher pair needs an
  import in source that the reader calls external. The reading does not split
  the missed pairs between these causes.

## Changes after the first grade

- A nested `package.json` now names a package only as a workspace member of the
  root's top manifest. In `cli`, a test fixture named `tap` had taken 16 pairs.
  This is a change to the matcher.
- The npm split now drops non-member directories with a `package.json`. npm does
  not read them, so it could not answer for their imports.
- A matcher pair written only in files that Go builds on none of darwin, linux
  and windows counts toward nothing, as in LP2-49b. It removed one pair, in
  `longrunning`, from a file built only under the `modhack` tag. With that pair
  counted, Go precision is 45/46 and Go misses the bar. The record keeps it
  under `unread`.
- Three oracle faults were fixed: an unresolved checkout path, nested modules
  left in a limited split, and a repository root sharing a member's name.

## Limits

The reading compares names, not versions. An arc says `version_match: unknown`.
A second full run gave a byte-equal record. The offline test replays a
hand-written split through the matcher. It does not rerun the pinned
repositories.
