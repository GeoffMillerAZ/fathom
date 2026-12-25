### Added

- `fathom-lang commands -calls` (provisional) also reads GitLab CI job scripts and shell-form Dockerfile `RUN` lines, with the new call sources `gitlab-ci` and `dockerfile`. A `RUN` call is linked only when a `COPY` of a tree folder fills the folder it runs in. On pinned public projects 0.65 of GitLab calls and 0.37 of `RUN` calls read unknown, over the 0.30 bar.
