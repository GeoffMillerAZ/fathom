### Added

- `fathom-lang` (provisional) reads what a Dockerfile downloads. Each remote `ADD` source has a kind and an integrity class. Each `curl` or `wget` command in a `RUN` says whether it is piped to a shell and whether a check command is in the same instruction. No URL or command text is printed.
