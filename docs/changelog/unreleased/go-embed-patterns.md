### Fixed

- A `//go:embed` glob or directory is now one `embed` edge for each file it embeds, so a changed template or asset reaches its package, the importers and their tests through `deps` and `affected`. It read `unbounded-glob` before. A pattern that matches nothing, a symbolic link, a `vendor` folder or a directory with no file to embed still reads `unbounded-glob`, and more than 4096 listed entries reads `read-limit`.
