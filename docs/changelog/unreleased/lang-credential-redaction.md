### Changed

- `fathom-lang` prints a cloud key, a forge token or a URL password as `[redacted:cloud-key]`, `[redacted:forge-token]` or `[redacted:url-password]`, also under `-values`. `annotate` returns its input unchanged. `splice` refuses a merge that holds one with `credential_in_output`. Only known shapes are matched.
