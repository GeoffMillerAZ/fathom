### Added

- Verbs that read a whole tree take `-max-entries`, `-max-files`, `-max-bytes` and `-deadline`, with defaults of 200,000 entries, 65,536 files, 512 MiB and 10 minutes (provisional). They skip ignored folders, `node_modules`, `bower_components`, `site-packages` and `.terraform` and list them as `skipped-folder`, unless you pass `-include-ignored`.
- Tree reads parse in several child processes, the smaller of 4 and the core count, and `find` and `links` take `-jobs` from 1 to 16. Each child has its own memory limit, so peak memory grows with the number of jobs.
- The `-git DIR` forms of `extract`, `treedelta` and `review` read revisions from the object store with no git binary or network, and accept unique short ids and `~N` (provisional). An id from `git stash create` reads uncommitted tracked changes, and untracked files are not in it.
