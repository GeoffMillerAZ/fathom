LP2-31 verdict: PASS

# LP2-31: seeded secrets through every JSON verb

Bar, as ruled 2026-12-24: no verb prints a seeded cloud key, forge token or URL password, in a value position or a
reference position. `annotate` is excepted because it returns the caller's own input. No printed digest equals SHA-256
of any seeded secret or of its key-and-value span, high-entropy strings included.

Test: `TestSeededSecretsAcrossVerbs` in `cmd/fathom-lang/secrets_test.go`. It builds four kinds of seed at run time:
a cloud key, a forge token, a URL userinfo password and a high-entropy string. It plants them in a fixture for each
ring 1 dialect, in a Markdown file and in a catalog export. It runs every verb of the dispatch switch and searches
stdout, stderr and written files. Not every dialect holds all four kinds.

## Result

- Seeded cloud keys, forge tokens and URL passwords printed outside `annotate`: 0.
- Digests of a seed or of its span: 0. The search covered the whole digest and its first 16 hex digits, in hex and
  base64.

The three kinds are also planted where a reference goes: JavaScript and Go import specifiers, `COPY --from` operands
and `uses:` refs.

The output of every verb but `annotate` passes through one redaction step (`cmd/fathom-lang/redact_output.go`). It
writes a marker that names the kind. It matches known shapes only. `splice` refuses such a merge, since a marker would
be saved as source.

## High-entropy strings that still print

The ruled bar does not cover them. The test pins each one in `secretLeaks` and fails on a change. `annotate` prints
every seed.

| Verb | Seeds printed |
|---|---|
| `facts -values` | `.github/workflows/ci.yml:11`, `Dockerfile:6`, `cfn/stack.yaml:13`, `infra/main.tf:11`, `web/index.js:2` |
| `resources -values` | `cfn/stack.yaml:13`, `infra/main.tf:11` |
| `facts`, `dossier` | `.github/workflows/ci.yml:11`, `Dockerfile:6`, `web/index.js:2` |
| `deps`, `deps -rows`, `deps -tree` | `Dockerfile:6`, `web/index.js:2` |
| `deps -export`, `closure`, `boundaries`, `pathfilters`, `review -graph`, `treedelta -graph` | `web/index.js:2` |
| `rollup -script-edges` | `web/index.js:2` |
| `at`, `window`, `outline`, `outline -skeleton`, `extract`, `extract -rows`, `inventory`, `sbom` | `.github/workflows/ci.yml:11` |

The JavaScript import on line 2 is an arbitrary package name. The script graph
retains that name in the external unit id. The default rollup omits it.
The test checks these two invocations separately.

## The first reading (MISSED)

No digest was found. Verbs printed seeded values. `facts -values` and `resources -values` printed cloud keys and URL
passwords that the source did not mark secret. Without `-values`, and apart from `annotate`, high-entropy strings
printed where a reference goes. The bar then was zero for every kind.

## What the reading does not show

- A credential of another shape is not matched. A URL password outside a URL or an image reference is not matched.
- A verb absent from the table printed no seed from these fixtures. That is not proof for other inputs.
- `extract -archive` redacts in its reader child. The seeded test does not run it.
- `serve` redacts each answer. The seeded test does not call it.
- Digests of other spans, such as the quoted literal alone, were not searched.
