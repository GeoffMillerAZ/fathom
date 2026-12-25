LP2-156 verdict: PASS

# LP2-156: Markdown section lines and levels

The reference is commonmark.js 0.31.2. A heading is its `sourcepos` start line and level. Front
matter is blanked as the reader blanks it, and a leading byte order mark is removed, as a decoder
does. Every `.md` file of each checkout was compared, with no sampling. No heading text was recorded.

| Repository | Commit | License | `.md` files | Native headings | `outline` | `annotate` | `find` |
|---|---|---|---:|---:|---:|---:|---:|
| pnpm/pnpm.io | 9aef634baa81 | MIT | 1187 | 8553 | 8553 | 8553 | 8553 |
| prometheus/docs | 2397028e2a89 | Apache-2.0 | 140 | 1137 | 1137 | 1137 | 1137 |
| vitejs/vite | 744c1c3c6a98 | MIT | 87 | 2134 | 2134 | 2134 | 2134 |
| Total | | | 1414 | 11824 | 11824 | 11824 | 11824 |

Each count is the headings with the same first line and level: 1.000. `outline` listed no section
the reference does not have, and withheld no file.

`find` was asked once per number of slashes in a name, from 0 to 23, because `*` does not match a
slash. `annotate` was asked for the first line of every native heading.

## Counted apart: MDX

pnpm/pnpm.io has 36 `.mdx` files. They hold ESM import lines and JSX components, which are not
CommonMark. The reference finds 39 headings in them and `outline` lists 39. Only the counts were
compared, and MDX is outside the cell.

## Seeded constructs

The trees hold no case of the constructs below. `TestCapabilitiesMarkdownSignature` replays them
from `pkg/lang/testdata/markdown-signature` with recorded reference answers.

| Construct | Before this row | Now |
|---|---|---|
| Heading with no text | dropped, no reason | not listed, read is incomplete |
| Bare CR line ending | later headings lost, no reason | no later section listed, read is incomplete |
| Setext heading that reaches a bare CR line | listed where the reference may have none | not listed, read is incomplete |
| Byte order mark, library read | first heading lost, no reason | listed |
| Setext heading after a link reference definition | one line later than the reference, no reason | not listed, read is incomplete |

The reference starts the last kind on the line of the definition, which is no line of the heading.
A plain ATX heading on the bare CR line stays listed.

Setext headings, ATX headings with trailing `#`, headings in lists and quotes, heading-like lines in
fences, indented code and HTML blocks, front matter and CRLF agree with the reference.

## Not measured

The MDX headings were not compared by line and level. Heading text was not compared.
