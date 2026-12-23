### Fixed

- A Compose service now ends after its last line. A block scalar such as `command: |`, or a multi-line string at the end of a service, was left out of the span that `at`, `outline`, `window` and `pack` read.
