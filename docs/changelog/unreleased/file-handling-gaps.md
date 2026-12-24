### Fixed

- `fathom-lang` tree reads and `sbom` give the same answers for a file that starts with a UTF-8 byte order mark as without it. `go.mod` and `go.work` keep the mark, as the Go tool refuses it.
- `fathom-lang extract` and `outline` list the same headings and line numbers for a Markdown file that starts with a byte order mark. Before, a front matter value could show up as a heading name. They read a `package.json` with the mark.
- `extract -archive` (provisional) refuses a tarball that holds more than padding after its end marker, with the reason `data-after-end`. It read only the first of two joined archives.
- A Cargo `members` pattern with `**` matches nested directories.
- The agent configuration readers follow a link only inside the root. A link that leads out reads `unknown`.
