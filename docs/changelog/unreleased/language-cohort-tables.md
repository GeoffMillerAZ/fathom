### Added

- `fathom-lang dialects` carries provisional `cohort_state` and `cohorts`, the release ranges of a dialect that share syntax. Go, Python, TypeScript, Java, C#, Terraform, Dockerfile and Docker Compose have tables. Java (releases 10 to 25) and C# (releases 8 to 14) read `proven`. Every other range reads `unmeasured`. `lang.LoadCohorts` returns the tables, `lang.CohortState` gives a table's state and `schema dialects` prints the output schema.
