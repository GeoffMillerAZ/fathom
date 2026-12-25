### Added

- `fathom-lang links` joins the names a GitHub Actions workflow or action and a Compose file use to the names they declare: `needs`, `needs.J`, `steps.ID`, `depends_on` and named volumes, networks, secrets and configs. An undeclared name reads `missing` with the new reason `name-not-declared`, so `links -broken -base` lists a rename. A `depends_on` entry with `required: false` can read unknown with the reason `optional-dependency`.
