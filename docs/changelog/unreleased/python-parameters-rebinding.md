### Fixed

- `fathom-lang delta -parameters` now lists a Python function or method as `unknown` with reason `rebound` in three more cases. The first is an assignment to the attribute that names it, such as `D.f = other`. The second is a later star import in the same file. The third is `setattr(sys.modules[__name__], "name", value)` with a literal name.
