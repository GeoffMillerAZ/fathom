### Changed

- `lang.FormatSymbolAddress` and `lang.SymbolAddresses` publish the symbol address `<path>#<key>[~<disambiguator>]`. `fathom-lang` graph node IDs use it, so the `s:` ID of a symbol with a signature fingerprint now ends in `~` and that fingerprint prefix, symbols that share a key in one file are separate nodes, and a key that ends like a disambiguator writes that `~` as `%7E`. `closure` and `paths` still accept `PATH#KEY` for a key declared once, and also accept `PATH#KEY~DISAMBIGUATOR` (LP2-19).
