### Fixed

- A Go function that uses a package variable holding functions (a dispatch table of commands or handlers) now has a typed edge to that variable. Who-calls, impact and test selection reach the functions in the table. The first ingest after the upgrade runs the typed Go pass again.
