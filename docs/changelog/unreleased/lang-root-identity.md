### Changed

- `closure -root` joins roots on ecosystem and written package name (provisional). A Go import takes the longest declared module and needs no `require` line. A joining arc carries `pin` and `version_match: unknown`. A nested `package.json` provides a name only as a workspace member of the top one. Cargo no longer joins and reads `ecosystem-unmeasured`. `compose.MatchRootPackages` returns the matches.
