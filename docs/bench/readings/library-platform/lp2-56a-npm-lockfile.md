LP2-56a verdict: PASS

# LP2-56a: the npm lockfile listing against npm query

Bar: at least 5,000 native entries, 1,000 marked dev, 100 optional and 20 links. The sets are equal on path, name,
version and marks. Each byte range, cut out and parsed by Node, is the object at that path.

Grade: `calibration/oracles/lang-library/lp2-56a/grade.js`, with npm 11.20.0 and Node 26.12.0. It reads pinned
commits, runs `npm query '*' --package-lock-only --offline --ignore-scripts` with the `package.json` files present
and compares it with `fathom-lang lockfile`.

| Project | Commit | Entries | Native | Links | Dev | Optional | Peer | Bundled |
|---|---|---|---|---|---|---|---|---|
| npm/cli | `7acc37758c66` | 1185 | 1169 | 16 | 1017 | 24 | 223 | 286 |
| lerna/lerna | `28d09c00e46d` | 2213 | 2210 | 3 | 606 | 160 | 44 | 0 |
| open-telemetry/opentelemetry-js | `a1964c49a33c` | 1753 | 1704 | 49 | 1544 | 85 | 0 | 0 |
| nestjs/nest | `4f555bf9f80a` | 1610 | 1600 | 10 | 1413 | 91 | 0 | 0 |
| axios/axios | `c044b62edc4e` | 702 | 702 | 0 | 676 | 76 | 37 | 0 |
| total | | 7463 | 7385 | 78 | 5256 | 436 | 304 | 286 |

No failure. Every byte range parsed to the object at its path. A rerun gave the same bytes.

## Limits of the comparison

- npm query reports a link at its target, so a link has no native row. The grade folds links into their targets and
  checks that each target has a row. A link's own name, version and marks have no native check.
- npm query gives no equality check for the optional and peer marks. It prints only dev and bundled. Its `.optional`
  and `.peer` selectors go by the kind of an incoming edge and select more than the marked entries. The grade only
  checks that every marked entry is selected.
- For every entry, the grade also checks that optional, peer and `dev_optional` equal the flags Node parses at that
  path, or at the target for a link. This holds the reader to the file. It is not a second opinion from npm.
- The source classes have no native check.
- Without the workspace `package.json` files npm distrusts the lockfile and computes the marks again. The verb reads
  the marks the file writes.
- The registry class is read from the URL shape (`/-/` and `.tgz`). A registry with another shape reads as archive.

## Secrets

`TestSeededSecretsInLockfile` in `cmd/fathom-lang/secrets_test.go` plants secrets in the fields of a lockfile. None
is printed. A secret that is itself a valid package name or version is printed as that name or version.
