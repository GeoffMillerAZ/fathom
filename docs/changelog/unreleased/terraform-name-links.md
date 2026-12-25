### Changed

- `fathom-lang links` (provisional) now joins Terraform `var.`, `local.`, `module.`, `data.` and resource references to their blocks, and `module.NAME.OUTPUT` to the output of a local child module. `links -broken` lists a name that no block declares.
