### Added

- `pkg/lang/deps` reads C includes when the caller names the `c` dialect. A quoted include that names a tracked regular file beside the including file is an edge, resting on the compiler convention of searching the including file's directory first. Angle, computed, conditional and other includes are disclosed as unknowns, and a file with a NUL byte or a non-ASCII byte before the first token of a line reads incomplete. The dialect is unmeasured and needs `TrustUnmeasured("c")` to read complete.
