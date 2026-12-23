### Fixed

- A Dockerfile has one stage for each `FROM`. A repeated base image or stage name, a `FROM` continued over lines and a `FROM` after text the grammar could not read no longer add stages of their own, and a stage keeps its alias. Stages that would share a name read `stage[N]`.
