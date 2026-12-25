### Changed

- `deps` now reads CUE `@embed` attributes in a file marked `@extern(embed)`. Each file named by `file=` or `glob=` is an `embed` edge, so `affected` sees a changed data file. A path outside the module, an argument form the reader does not know, an unreadable directory and a missing file read unknown with a reason.
