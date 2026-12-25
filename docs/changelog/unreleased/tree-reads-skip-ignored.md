### Changed

- `fathom-lang` tree reads (provisional) do not walk a folder that a `.gitignore` pattern matches, or one named `node_modules`, `bower_components`, `site-packages` or `.terraform`. Each one is listed under `skipped` as `skipped-folder`, and `-include-ignored` walks it. A link or an import into one stops with that reason. The git index is not read, so an ignored folder with a tracked file is skipped too. Go `affected` treats a skipped folder as unread and widens.
- `fathom-lang affected` applies `-max-files` to Go files and names the limit that stopped a read.
