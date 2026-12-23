LP2-31 verdict: FAIL

# LP2-31: seeded secrets through every JSON verb

Bar: no verb prints a seeded secret, and no printed digest equals SHA-256 of a seeded secret or of its
key-and-value span.

Test: `TestSeededSecretsAcrossVerbs` in `cmd/fathom-lang/secrets_test.go`. It builds four kinds of seed at run time:
a cloud key, a forge token, a URL userinfo password and a high-entropy string. It plants them in a fixture for each
ring 1 dialect, in a Markdown file and in a catalog export. It runs every verb of the dispatch switch and searches
stdout, stderr and written files. Not every dialect holds all four kinds.

## Digests

No digest of a seed or of its span was found. The search covered the whole digest and its first 16 hex digits, in
hex and base64.

## Verbs that print a seeded value

The test pins each leak in `secretLeaks` by verb and by the `path:line` of the seed. Paths are those of the fixtures,
and each line holds one seed. A listed verb that prints any other seed fails the test.

| Verb | Seeds printed | Kinds |
|---|---|---|
| `annotate` | every fixture seed | every kind planted |
| `facts -values` | `.github/workflows/ci.yml:11`, `Dockerfile:6`, `cfn/stack.yaml:10,12,13`, `infra/main.tf:8,11,12`, `web/index.js:2` | cloud key, URL userinfo, high-entropy |
| `resources -values` | `cfn/stack.yaml:10,12,13`, `infra/main.tf:8,11,12` | cloud key, URL userinfo, high-entropy |
| `facts` | `.github/workflows/ci.yml:11`, `Dockerfile:6`, `web/index.js:2` | high-entropy |
| `deps`, `deps -rows`, `deps -tree` | `Dockerfile:6`, `web/index.js:2` | high-entropy |
| `deps -export`, `closure`, `boundaries`, `pathfilters` | `web/index.js:2` | high-entropy |
| `at`, `window`, `outline`, `outline -skeleton`, `extract`, `extract -rows`, `inventory`, `sbom` | `.github/workflows/ci.yml:11` | high-entropy |

`annotate` returns the `TEXT` of each input record by its contract. The test passes every fixture line as `TEXT`.

`-values` asks for values. It prints URL userinfo and cloud keys that the source does not mark secret.

Without `-values`, and apart from `annotate`, three seeds leak, all high-entropy. Each one is written where a
reference goes: the import specifier at `web/index.js:2`, the `COPY --from` operand at `Dockerfile:6` and the
`uses:` ref at `.github/workflows/ci.yml:11`.

No leak is fixed here.

## What the reading does not show

A verb absent from the table printed no seed from these fixtures. That is not proof for other inputs. `schema`,
`rows`, `dialects` and `capabilities` read no source file. Digests of other spans, such as the quoted literal alone,
were not searched.
