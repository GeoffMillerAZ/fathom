### Changed
- `fathom-lang catalog diff` (provisional) also reports changes of type, settability, `write_only`, nesting mode, `min_items`, `max_items`, block form and undeprecation.
- An IAM policy statement in Terraform under `for_each`, a `dynamic` block, or a `count` other than the literal `1` now reads conditional and incomplete.
- `fathom-lang interface -base` (provisional) reads `unknown` when a `.tofu` file shadows or replaces a `.tf` file, and names the files with reason `tofu-shadows-tf`. It then exits 1.
