### Added

- `fathom-lang` prints a cloud key, a forge token or a URL password as a `[redacted:...]` mark, also under `-values`, and `splice` refuses a merge that holds one. Only known shapes are matched, so it is not a secret scanner.
- `fathom-lang` errors and results name a file by its relative path and a fixed error class, never a local path you did not type. A UTF-8 byte order mark does not change what is read, and a link that leads outside the root reads `unknown`.
- A supervised `fathom-lang` reader ends when the process that started it is killed. Ctrl-C keeps the finished results, reports the interrupted read and exits 1.
- A file that is nested too deeply or shaped to take hours to parse reads `Incomplete` with its reason instead of crashing the reader. Only the shapes the reader knows are refused, and every read also ends at a deadline.
