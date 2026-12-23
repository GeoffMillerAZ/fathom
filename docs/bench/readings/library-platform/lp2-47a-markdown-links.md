# LP2-47a: Markdown links against lychee

`links -family markdown` against lychee 0.24.2 run `--offline`. The record and the script are in `calibration/oracles/lang-library/lp2-47a/`. The record keeps the agreeing pairs as counts per subject and names each pair that differs.

A pair is one file and one repository path it names. A file's links to itself are left out. lychee runs over a copy of each tree with `![...]` and `<img>` removed, without `--include-fragments`, from an empty folder.

| Subject | Commit | lychee file pairs | Linked and agreeing | Not Markdown | Broken | Directory | Image destinations |
|---|---|---|---|---|---|---|---|
| facebook/docusaurus (`/*.md`, `docs/`, `website/docs/`) | f37f9035 | 298 | 298 | 1 | 33 | 0 | 47 |
| rust-lang/book | 4717cec4 | 376 | 376 | 0 | 508 | 0 | 43 |
| bazel-contrib/rules_go | d8f65021 | 11 | 11 | 6 | 1 | 0 | 1 |
| opencontainers/runtime-spec | daf62c30 | 78 | 78 | 13 | 0 | 1 | 1 |
| open-telemetry/opentelemetry-collector | b9b1982d | 123 | 123 | 32 | 0 | 3 | 93 |
| containerd/nerdctl | 7eeafa7b | 93 | 91 | 21 | 0 | 8 | 3 |
| Total | | 979 | 977 | 73 | 542 | 12 | 188 |

- Precision: 977 of 977 linked pairs, 1.000.
- Recall: 977 of 979, 0.998.
- Broken links reported as linked: 0.
- Image destinations are counted by `markdown_images` and not joined.

The two misses are `srcset` attributes of `<source>` in one README. They name images, and the reader does not read them.

The first two subjects held 1 file pair to a file that is not Markdown, under the 50 of the bar. rules_go and runtime-spec were added, which reached 20. opentelemetry-collector and nerdctl were then added. No link was seeded.

## Limits

- A link with only a fragment or a query names its own file and is not listed.
- A directory reads `directory-target`, also where lychee accepts it.
- A link built by MDX or a site generator (`<Link to>`, a route with no extension) is not resolved.
- A target that differs only by letter case reads `target-not-in-tree`.
- `lang.Result.MarkdownLinks` is not serialized. `view.Links` finds no Markdown link in a result read back from JSON, as from `extract` output or a caller of `pkg/lang/supervise`.
