### Added

- `fathom-lang deps` reads Godot `.tscn` and `.tres` files (dialect `godot`, provisional, measured): one `import` edge per `ext_resource` line, to the tree file its path names. A missing target, a uid without a path, a uid the tree gives to another file, a path outside the project and a file with no `project.godot` above it read unknown. `.scn` and `.res` files are named as not read.
