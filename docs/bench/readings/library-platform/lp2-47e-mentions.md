LP2-47e verdict: PASS

# Code spans and the symbols they name

The history is the oracle. A commit renames one declared symbol and changes a code
span from the old name to the new one. At the parent commit the old symbol must be
among the candidates that `view.ResolveMentions` lists for that span.

| Measure | Go | Python | TypeScript | Bar |
|---|---:|---:|---:|---:|
| Pairs | 57 | 82 | 74 | at least 40 |
| Repositories with a pair | 9 | 13 | 15 | at least 2 |
| Renamed symbol is a candidate | 57 (1.000) | 82 (1.000) | 72 (0.973) | at least 0.95 |
| Pairs with one candidate | 37 | 61 | 51 | at least 20 |
| That one is the renamed symbol | 37 (1.000) | 61 (1.000) | 50 (0.980) | at least 0.95 |

No commit gives more than five pairs. The most candidates of one span are 23, 15 and 38.
Both TypeScript misses are uses that universal-ctags tags as declarations.

## Oracle

`calibration/oracles/lang-library/lp2-47e/renames.py` finds the pairs and does not run
fathom. universal-ctags 6.2.0 (nightly 2026.12.22, commit `3baf4380c31c`) says what was
renamed. In one file that both commits hold, one name of one kind is gone and one is
new. The changed line differs only in its code spans. markdown-it-py 4.0.0 says that
the span is an inline code span. The span is the old name, or its ctags scope or
package, a dot and the old name, with or without a trailing call.

These changed spans are left out and counted per repository in the committed files.

| Left out | Go | Python | TypeScript |
|---|---:|---:|---:|
| The commit renames several declarations from the old to the new name | 37 | 42 | 396 |
| The owner is not the ctags scope or package | 1 | 10 | 16 |
| Not an inline code span in CommonMark | 0 | 9 | 2 |
| Over five pairs in one commit | 5 | 100 | 44 |

## The rule was tightened once

The first rule failed the bar. It admitted several renamed declarations per pair and
asked for all of them, and it admitted names declared in function bodies, spans that
start with a dot and indented blocks. It gave these numbers on the first 48 repositories.

| First rule | Go | Python | TypeScript |
|---|---:|---:|---:|
| Pairs | 70 | 101 | 118 |
| Every renamed symbol is a candidate | 57 | 95 | 82 |
| At least one renamed symbol is a candidate | 70 | 95 | 103 |
| One candidate, and it is a renamed symbol | 35 of 35 | 58 of 58 | 44 of 51 |

The final rule reads the row literally: one declared symbol and one inline code span.
`ResolveMentions` did not change between the two grades. After the rule was fixed, 18
repositories were added. They give 9, 8 and 14 pairs. The renamed symbol is a candidate
in all 31, and all 15 single candidates are right. That is too few to pass the bar alone.

## Limits

- Pairs are not spread evenly. cosmos-sdk gives 25 of the 57 Go pairs and pydantic-ai gives 45 of the 82 Python pairs.
- The grade measures spans that name a symbol. It does not measure how often a span that names something else gets a candidate.
- The trees were read with no file bound. The verb reads at most 4,096 files, and two of the graded trees hold more. There the verb reads `unread-code` and exits 1.
- Go interface methods are not in the symbol list, so a span that names only one reads `no-symbol`.
- Text that a site generator indents by four spaces is a code block in CommonMark. Its spans are not listed.
- `.mdx` files are not read. An owner and name of three or more parts reads `not-a-name`.

## Commits searched

Every commit with one parent, reachable from the pinned head, that modifies a Markdown
file and a source file of the language in place.

| Language | Repository | Head | Commits searched | Pairs |
|---|---|---|---:|---:|
| Go | ava-labs/avalanchego | `527b25b89c78` | 553 | 1 |
| Go | celestiaorg/celestia-app | `693fec567209` | 327 | 3 |
| Go | charmbracelet/bubbletea | `5fa601554ac5` | 26 | 0 |
| Go | cometbft/cometbft | `3cab722c416e` | 1,230 | 6 |
| Go | cosmos/cosmos-sdk | `c080468085b3` | 3,451 | 25 |
| Go | cosmos/ibc-go | `f4282c1723b0` | 486 | 3 |
| Go | gardener/gardener | `4fcc29b7ec19` | 1,593 | 0 |
| Go | gofiber/fiber | `080348a7a74a` | 1,348 | 7 |
| Go | grafana/k6 | `b1c03a003d43` | 224 | 0 |
| Go | kubernetes-sigs/cluster-api | `b03cc59876d7` | 691 | 2 |
| Go | kubernetes-sigs/controller-runtime | `2d47743cb31c` | 22 | 0 |
| Go | kubernetes-sigs/kubebuilder | `6d4e3a3c4db0` | 268 | 0 |
| Go | open-telemetry/opentelemetry-collector | `b9b1982ddf5d` | 1,121 | 0 |
| Go | open-telemetry/opentelemetry-go | `a8467500ce9d` | 1,264 | 5 |
| Go | uber-go/fx | `d5da5b04ac90` | 203 | 5 |
| Go | uber-go/zap | `4892335e05f1` | 16 | 0 |
| Python | encode/django-rest-framework | `730d83e14a67` | 554 | 0 |
| Python | encode/httpx | `e347fb5e93b9` | 212 | 2 |
| Python | encode/starlette | `a82d6354056b` | 290 | 2 |
| Python | encode/uvicorn | `2a9369d442e1` | 194 | 0 |
| Python | Farama-Foundation/Gymnasium | `172bc2c9b2ad` | 121 | 0 |
| Python | google/flax | `0cd5f1fae8df` | 294 | 0 |
| Python | huggingface/accelerate | `b87587b67c9e` | 133 | 0 |
| Python | huggingface/diffusers | `e4de37173a69` | 623 | 0 |
| Python | huggingface/peft | `ffbece50fa9b` | 202 | 0 |
| Python | huggingface/smolagents | `536e43b8d73c` | 100 | 1 |
| Python | huggingface/trl | `7835b45d0931` | 649 | 0 |
| Python | kedro-org/kedro | `20195f1b3b32` | 1,086 | 6 |
| Python | keras-team/keras | `dc01a0a3028e` | 181 | 1 |
| Python | langchain-ai/langgraph | `2d0dc8c66c5b` | 235 | 1 |
| Python | Lightning-AI/pytorch-lightning | `a90b8516bb06` | 2,805 | 4 |
| Python | marimo-team/marimo | `0daeb3a54395` | 458 | 6 |
| Python | mkdocs/mkdocs | `2862536793b3` | 239 | 0 |
| Python | modelcontextprotocol/python-sdk | `528341bdd3b0` | 261 | 0 |
| Python | openai/openai-agents-python | `14970b205abd` | 192 | 0 |
| Python | PrefectHQ/fastmcp | `786a4db83ead` | 176 | 0 |
| Python | pydantic/pydantic-ai | `d9f242980ba1` | 3,712 | 45 |
| Python | pydantic/pydantic | `fb76d3a1accd` | 616 | 5 |
| Python | pyg-team/pytorch_geometric | `45d0d08c62e7` | 1,272 | 1 |
| Python | stanfordnlp/dspy | `2c90703aae62` | 190 | 0 |
| Python | strawberry-graphql/strawberry | `d6074982008d` | 227 | 3 |
| Python | Textualize/rich | `7d1483398fac` | 448 | 0 |
| Python | Textualize/textual | `f69e7d783f28` | 1,119 | 5 |
| TypeScript | apollographql/apollo-client | `20ccba6ee6c2` | 779 | 5 |
| TypeScript | colinhacks/zod | `03e2223d5bdf` | 257 | 1 |
| TypeScript | Effect-TS/effect | `41ae3ce37fa4` | 941 | 2 |
| TypeScript | gcanti/fp-ts | `c0a6472121c6` | 1,070 | 7 |
| TypeScript | gcanti/io-ts | `864a3a2f03c5` | 218 | 1 |
| TypeScript | gcanti/monocle-ts | `213e9b192a35` | 94 | 0 |
| TypeScript | inversify/InversifyJS | `fdd9186891e7` | 114 | 5 |
| TypeScript | lit/lit | `42d7d267dfec` | 299 | 0 |
| TypeScript | mikro-orm/mikro-orm | `12f1af8c3ea6` | 610 | 2 |
| TypeScript | pmndrs/jotai | `438018aa6979` | 32 | 0 |
| TypeScript | puppeteer/puppeteer | `bc9321a7792c` | 828 | 0 |
| TypeScript | ReactiveX/rxjs | `aa809af2ec0a` | 118 | 0 |
| TypeScript | reduxjs/redux-toolkit | `e688790c508d` | 139 | 1 |
| TypeScript | reduxjs/reselect | `9bb024cb2b4a` | 19 | 0 |
| TypeScript | remix-run/react-router | `be57755bccfb` | 263 | 3 |
| TypeScript | statelyai/xstate | `fd62350d3bd0` | 337 | 8 |
| TypeScript | TanStack/form | `2b46221c71ec` | 134 | 0 |
| TypeScript | TanStack/query | `40991b1632e4` | 382 | 15 |
| TypeScript | TanStack/router | `037c31fe5bc6` | 423 | 8 |
| TypeScript | TanStack/table | `32ff83bb6abd` | 193 | 12 |
| TypeScript | tldraw/tldraw | `4ef85f278767` | 1,267 | 3 |
| TypeScript | typegoose/typegoose | `2cefb070cf21` | 280 | 0 |
| TypeScript | typeorm/typeorm | `a68efbacdfce` | 497 | 1 |

The full heads, commits, paths and positions are in the `.jsonl` files of the oracle folder.

## Reproduce

Clone each repository bare as `OWNER_NAME.git` into one folder outside this repository.

```sh
python3 -I calibration/oracles/lang-library/lp2-47e/renames.py ctags Go \
  cosmos/cosmos-sdk="$CLONES/cosmos_cosmos-sdk.git@$HEAD" > Go.jsonl
FATHOM_LP247E="$CLONES" go test ./pkg/lang/view -run '^TestMentionsAgreeWithRenameHistory$' -v
```

Every run also resolves and grades two hand-written renames per language. Without
`FATHOM_LP247E` the test holds the committed pairs and grades to the bar and does not
resolve the history again.
