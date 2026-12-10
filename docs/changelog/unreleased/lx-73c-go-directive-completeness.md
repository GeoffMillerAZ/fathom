### Changed

- Built-in Go dependency reads can certify imports and embeds when every
  unknown concerns package membership or one of eight admitted directive
  forms, such as
  `//go:generate` or `//go:fix inline`. Kind-filtered dependency graph views
  can pass those files without stopping. Import boundaries can resolve
  rules that previously read unverified, with the verdict reflected in the
  strict exit status.
