### Fixed

- A serve session keeps up to 64 distinct overlays and 256 MiB of changed file contents. New trees beyond either limit return `overlay-limit`. Earlier trees remain usable. Writing and deleting the same path returns `named-twice` even for unchanged writes.
