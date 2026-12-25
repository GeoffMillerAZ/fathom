### Changed

- `fathom-lang` commands that read a whole tree now parse in several child processes, the smaller of 4 and the cores by default. `find` and `links` take `-jobs N`, from 1 to 16, and their output does not depend on it. `find` now parses in supervised children rather than in its own process, so a file that ends the parser loses only itself. Each child keeps its own memory limit, so the largest memory a run may hold grows with the number of jobs.
