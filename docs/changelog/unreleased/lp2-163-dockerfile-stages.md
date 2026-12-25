### Fixed

- A Dockerfile stage now covers its `FROM` to the last line of its last instruction, so `at`, `window` and `outline` name the stage for the lines inside it. An `ARG` with one name covers its whole instruction. Re-extract previously indexed Dockerfiles.
