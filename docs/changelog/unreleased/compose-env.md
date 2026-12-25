### Added

- `fathom-lang extract` and `facts` read the environment slots and `env_file` paths of Compose services as experimental facts. Merge keys and aliases are resolved inside one file. A slot behind `extends` or an unresolved merge reads unknown.
