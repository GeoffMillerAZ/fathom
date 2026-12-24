### Fixed

- Every name a Dockerfile `ARG` or `ENV` declares is a symbol. Names were lost after a shell `RUN` that starts with `[`, past a comment inside a continued line, under a backtick escape and after the first name of an `ARG`, while the read said it was complete.
- A file that ends inside a continued line is read.
- An `ARG` or `ENV` under `ONBUILD` is no longer a symbol, because this build does not declare it.
- A file with an `ARG` or `ENV` whose names cannot be told from its value reads incomplete.
