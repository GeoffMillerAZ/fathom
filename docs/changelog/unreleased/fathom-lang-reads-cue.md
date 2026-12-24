### Changed

- `fathom-lang` reads CUE and Timoni files in every verb that reads through the language library, instead of skipping them as `not-linked`. `check` gives a verdict on each from the CUE parser, with no tree needed, A file with syntax errors reads `checked: true`, `clean: false`, `check_state: "unmeasured"` and `advisory: true`, so `check -strict` exits 0 on it. A file nested too deep to hand to the parser reads unchecked. The binary grows from about 46 MB to about 66 MB. `pkg/lang` still links no CUE.
