### Added

- `fathom-lang deps` reads CUE files as dialect `cue` (provisional), so `closure` and `affected` follow them: package files, ancestor directories included, imports inside the module, `cue.mod` vendored trees and the module file. A registry module outside the tree, `@embed`, `@if`, a missing module file and a parse error read unknown. A Go caller links the parser by importing `pkg/lang/cue`.
