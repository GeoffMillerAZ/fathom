### Added

- `fathom-lang` tree commands and `serve` can reuse completed file readings with `-result-cache DIR`. The directory is private and opt-in. Go callers can pass `lang.WithResultCache(ctx, cache)` to tree views.
