### Fixed

- A file of an npm workspace member takes each version from the lockfile of the workspace root. Where that lockfile
  cannot say, the file reads unknown, and a lockfile in the member is not used.
- `treedelta` names a changed commit, host, location or integrity in a lockfile, as `commit_changed`,
  `host_changed`, `location_changed` and `integrity_changed`. A version that cannot be parsed no longer reads as removed.
- `deps` reads `preload`, `load` and `extends` of a GDScript embedded in a Godot scene.
- A Python file that is not a script gets no edge to a sibling file named like a standard module.
- A Go module with a consistent `vendor/modules.txt` resolves its imports.
