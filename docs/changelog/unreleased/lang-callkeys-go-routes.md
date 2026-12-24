### Added

- `fathom-lang callkeys -table routes` (provisional) lists the route patterns Go code registers through `Handle` and `HandleFunc` on `net/http` and on a value the file proves to be an `http.ServeMux`. The same call on any other receiver reads `unresolved`.
