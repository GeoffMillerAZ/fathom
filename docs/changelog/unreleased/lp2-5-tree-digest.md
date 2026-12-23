### Added

- `fathom-lang treedelta OLD NEW` (provisional) prints `tree_digests`, a SHA-256 tree digest for each root, beside its file-level delta. A digest covers each regular file and symlink by path, mode and content, so one changed byte or one rename changes it and listing order does not. The root `.git` entry is left out. A root with a refusal, residual or other skip, or one that cannot be read, reports `unknown` with a reason instead.
