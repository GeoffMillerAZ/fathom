### Changed

- The standalone dependency reader (`pkg/lang/deps`, `fathom-lang deps`) and the `fathom-lang pathfilters` inventory accept any tracked path that is valid UTF-8 with no control character, no empty, `.` or `..` component, and at most 512 bytes. Names such as `[...slug]`, `(group)`, `{a,b}` or `#hash` used to be refused as invalid input. They are now read and round-trip literally in JSON and `-export` output. Paths written inside source files keep their existing grammar.
