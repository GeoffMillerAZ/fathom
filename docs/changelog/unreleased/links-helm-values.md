### Added

- `fathom-lang links` (provisional) has a `helm-values` family, experimental. It links a Helm template to the keys of its chart's `values.yaml` that it reads, also through an `include` with a literal name. A declared key is `candidate`, never `linked`, because many reads change no render. A key the file lacks is unknown with `key-not-declared`. A computed name, a `tpl` or a computed `index` is unknown.
