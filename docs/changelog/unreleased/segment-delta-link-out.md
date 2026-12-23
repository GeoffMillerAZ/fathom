### Fixed

- `fathom-lang segment` and `delta` no longer read through a link that takes a path written inside `-root` out of it. The file has the error `path escapes from parent`, as `resolve` refuses it. A path written outside the root, absolute or through `..`, is read as given.
