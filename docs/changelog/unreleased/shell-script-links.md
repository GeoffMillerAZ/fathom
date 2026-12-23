### Added

- `fathom-lang links` has a `bash` family: the files a shell script sources (`sources`) and the scripts it runs (`runs`). A computed, absolute or ambiguous path is unknown with its reason. A path that unread text may have changed, such as a relative path after an earlier `source`, is a candidate. `closure -kinds links` follows the linked ones, also in reverse.
- `extract` lists the same uses of a bash file as references with strategy `script-dir`, `invoked-dir` or `relative`, or as unresolved entries.
