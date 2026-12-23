### Added

- `fathom-lang links` joins Markdown links to the files they name, as the family `markdown`. The default output, and `-kinds links` graphs, grow in a tree with Markdown. A missing file reads `target-not-in-tree` and a directory `directory-target`.
- The `links` report counts Markdown images in `markdown_images`. A Go caller finds the local links in `lang.Result.MarkdownLinks`, which is not serialized.
