### Added

- `fathom-lang` is a new pure Go binary beside `fathom` that reads source trees with no daemon or index, shipped in the release archives for darwin and linux on amd64 and arm64 and installed by `task deploy`. Its JSON output is compatibility surface, and the guide is `docs/use-cases/lang-library.md`.
- The `fathom-lang` Python wheels and npm package (provisional) ship types generated from the published schemas. Importing the Python module needs Python 3.11 or later.
- `fathom-lang help` lists the verbs, `help VERB` and `help -all` print the details, and `version` prints the library version. The schema names are listed at the end of `help`.
- `docs/use-cases/library-agent-cookbook.md` and `examples/lang/agenttools/tools.json` give agent recipes and tool definitions (provisional). A `wasip1` build runs `extract`, `outline` and the other supervised verbs in the calling process with no process boundary.
