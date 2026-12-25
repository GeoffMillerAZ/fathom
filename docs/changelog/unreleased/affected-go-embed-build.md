### Changed

- `fathom-lang affected` (provisional) now answers a file that `//go:embed` matches from the Go side. It seeds the folder that embeds it, and a deleted file still matches its pattern. The new `-go-config` flag limits the Go answer to one build and adds `go_config` and `outside_build`. Go callers use `compose.AffectedGoBuild` and `compose.ReadGoReading`.
