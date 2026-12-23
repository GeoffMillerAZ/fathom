### Fixed

- An MSBuild `ProjectReference` written with a wildcard or a property, under a
  condition, or taken back by a `Remove` is no longer stated as a definite
  edge. It is unresolved with that reason, and a `;` list names each project.
  A project file also says that references from imported files are not read.
