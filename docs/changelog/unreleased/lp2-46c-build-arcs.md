### Added

- The graph verbs of `fathom-lang` accept two opt-in, experimental kinds in `-kinds`: `build-context` (Compose service to Dockerfile, ignore file and local inputs) and `image-name` (image consumer to the Compose service that builds the name). `image-name` arcs carry `"candidate": true`. An unresolved source or name is a stopper with its reason. Default answers do not change.
