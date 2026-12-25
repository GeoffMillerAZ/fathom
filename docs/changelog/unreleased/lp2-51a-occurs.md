### Added

- `fathom-lang cite -occurs PATH:LINE=NAME` and the claim kind `occurs` of `pkg/lang/claim` say whether a Go or Python line writes a name as an identifier. `yes` gives the ranges. `no` needs a file or a tree read whole and says whether the file or line is missing and whether the name is only in a comment or a string. The claim is provisional (LP2-51a).
