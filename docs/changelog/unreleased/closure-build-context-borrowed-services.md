### Fixed
- `fathom-lang closure` and `paths` no longer say an image depends on the sources of another service. A copied Compose file used to hand its builder every service it declares. A Compose file that itself changed still reaches every image that copies it.
