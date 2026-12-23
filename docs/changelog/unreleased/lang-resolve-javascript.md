### Added

- `fathom-lang resolve` (provisional) answers for JavaScript. It prints a fingerprint where one can be taken and `-expect` refuses a symbol as `stale` when its body changed. A change of parameters or `async` alone is not covered. JSX has no fingerprint, so there `-expect` reads `unread`.
