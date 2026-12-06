### Changed

- Built-in Go dependency reads can certify imports and embeds with `complete_kinds` when the file's only unknowns concern package membership. Direct import boundaries use that evidence to resolve rules that previously read unverified.
