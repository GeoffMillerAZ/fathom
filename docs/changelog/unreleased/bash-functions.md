### Fixed

- Shell files that the bash command reader accepts list a function with any compound body, such as `a() ( ... )`, and end each function where bash does, even after `${r%%]*}`. Reserved words such as `do`, `done`, `{` and `}` are no longer calls. `delta` counts a function whose body it cannot compare as `unread-definition`. A file that reader rejects or cannot decide is now `incomplete` with a `shell-functions-unknown` reason, and its functions have no fingerprint. `check` reports such a file as `incomplete` too.
