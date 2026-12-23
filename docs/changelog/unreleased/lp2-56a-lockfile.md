### Added

- `fathom-lang lockfile FILE` lists every entry of an npm `package-lock.json` or `npm-shrinkwrap.json` of version 2 or 3 (provisional). `deps.ReadLockfile` is the library form. A version 1 file, a broken file and a file over 16 MiB are refused with a reason and no list.
