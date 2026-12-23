### Fixed

- `fathom-lang callkeys -table env` also lists the Go reads through `os.ExpandEnv`, one site per variable a literal template writes, and through `syscall.Getenv` and `syscall.Environ`. Code that read only these showed no variable.
